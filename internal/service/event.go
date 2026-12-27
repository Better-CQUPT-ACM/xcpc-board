package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"xcpc-board/internal/model"
	"xcpc-board/internal/xcpcio"
)

// Snapshot is immutable once published. Requests copy only slice headers.
type Snapshot struct {
	Body        []byte
	ETag        string
	Updated     int64
	Stale       bool
	PollSeconds int
	StartsIn    int64
	Stream      bool
	Changed     <-chan struct{}
}

type event struct {
	model.Event
	fetch            func(ctx context.Context, includeRecords bool) (*model.Board, error)
	raw              *model.Board
	names            map[string]model.Identity
	snapshot         Snapshot
	xcpc             Snapshot
	timer            *time.Timer
	cancel           context.CancelFunc
	watch            func(context.Context, func(isRecord bool)) error
	stopWatch        context.CancelFunc
	wakeAt, verifyAt time.Time
	pendingPush      pushBatch
	changed          changeSignal
}

func (e *event) status() model.Event {
	status := e.Event
	status.Finished = e.finished()
	status.StartsIn = e.startsIn()
	return status
}

// Filter after the Hydro row/record join, including boards loaded from disk.
// A display name is only a fallback for old caches with no account key.
func excludeAdmin(b *model.Board) (rerank bool) {
	admin := model.AccountKey(b.ID, "admin")
	var first []int
	b.Players = slices.DeleteFunc(b.Players, func(p model.Player) bool {
		key := b.MatchKeys[p.ID]
		isAdmin := key == admin || key == "" && strings.EqualFold(strings.TrimSpace(p.Name), "admin")
		if !isAdmin {
			return false
		}
		delete(b.MatchKeys, p.ID)
		rerank = rerank || p.Rank > 0
		for i, c := range p.Cells {
			if c != nil && c.First {
				first = append(first, i)
			}
		}
		return true
	})
	for _, i := range first {
		var earliest *model.Cell
		for _, p := range b.Players {
			if i >= len(p.Cells) {
				continue
			}
			c := p.Cells[i]
			if c != nil && c.AC && c.Pending == 0 && c.Seconds >= 0 && (earliest == nil || c.Seconds < earliest.Seconds) {
				earliest = c
			}
		}
		if earliest != nil {
			earliest.First = true
		}
	}
	return rerank
}

// After a restart the Hydro client has no record cache yet. Only carry over
// public history for unchanged cells when the record endpoint failed.
func restoreRecords(b, prev *model.Board) {
	if prev == nil || prev.ID != b.ID || prev.Start != b.Start || prev.End != b.End ||
		prev.Unlocked != b.Unlocked || prev.Freeze != b.Freeze || !slices.Equal(prev.Problems, b.Problems) {
		return
	}
	byID := make(map[string]*model.Player, len(prev.Players))
	for i := range prev.Players {
		p := &prev.Players[i]
		byID[p.ID] = p
	}
	for i := range b.Players {
		p := &b.Players[i]
		old := byID[p.ID]
		if old == nil || len(p.Records) != 0 {
			continue
		}
		for _, r := range old.Records {
			j := r.Problem
			if j >= 0 && j < len(p.Cells) && j < len(old.Cells) && p.Cells[j] != nil &&
				old.Cells[j] != nil && *p.Cells[j] == *old.Cells[j] {
				p.Records = append(p.Records, r)
			}
		}
	}
}

// Apply the same freeze boundary to new snapshots and restored disk caches,
// before publishing, matching names or saving any replacement.
func (e *event) setBoard(b *model.Board, updated int64) error {
	now := time.Now().Unix()
	if !b.Unlocked && !e.Unlocked && e.Freeze > 0 && now >= e.Freeze && (b.Freeze == 0 || b.Freeze > e.Freeze) {
		return errors.New("封榜时间变更且尚未解榜，保留原榜单")
	}
	// Hydro sets unlocked before recalculating all rows. A mixed snapshot
	// must not replace the frozen board or its on-disk copy.
	if b.Unlocked || b.Freeze <= 0 {
		for i := range b.Players {
			b.Players[i].Frozen = nil
			for _, c := range b.Players[i].Cells {
				if c != nil && c.Pending > 0 {
					return errors.New("Hydro 正在重算解榜成绩，请稍后再点“立即同步”")
				}
			}
		}
	}
	rerank := excludeAdmin(b)
	if b.RecordsUnavailable {
		restoreRecords(b, e.raw)
	}
	if !b.Unlocked && b.Freeze > 0 {
		locked := now >= b.Freeze
		cutoff := b.Freeze - b.Start
		previous := make(map[string][]model.Submission)
		if locked && e.raw != nil && !e.raw.Unlocked && e.raw.ID == b.ID && e.raw.Start == b.Start && slices.Equal(e.raw.Problems, b.Problems) {
			for _, prev := range e.raw.Players {
				previous[prev.ID] = prev.Records
			}
		}
		// Bound expansion of counts from Hydro or a restored cache.
		remaining := 500_000
		for i := range b.Players {
			player := &b.Players[i]
			player.Frozen = nil
			records := player.Records
			if len(records) == 0 {
				records = previous[player.ID]
			}
			// Restored history must agree with this board, even if the cutoff moved.
			player.Records = nil
			for _, r := range records {
				if r.Seconds < 0 || int64(r.Seconds) > cutoff || r.Problem < 0 || r.Problem >= len(player.Cells) {
					continue
				}
				c := player.Cells[r.Problem]
				if c == nil || c.Seconds >= 0 && r.Seconds > c.Seconds {
					continue
				}
				if r.Verdict == "Accept" && (!c.AC || c.Pending > 0 || c.Seconds != r.Seconds) {
					continue
				}
				player.Records = append(player.Records, r)
			}
			for problem, c := range player.Cells {
				if c == nil {
					continue
				}
				if int64(c.Seconds) > cutoff || c.AC && (c.Seconds < 0 || c.Pending > 0) || c.First && !c.AC {
					return errors.New("封榜数据异常，拒绝发布")
				}
				if c.Pending < 0 || c.Pending > remaining {
					return errors.New("封榜提交次数异常，拒绝更新")
				}
				if c.Pending > 0 {
					c.Seconds = -1
					remaining -= c.Pending
					// Build from public counts only, never from a private record.
					for range c.Pending {
						player.Frozen = append(player.Frozen, model.Submission{Problem: problem, Seconds: -1, Verdict: "Frozen"})
					}
				}
			}
		}
		rerank = rerank || locked
	}
	if rerank {
		b.RankVisible()
	}
	e.raw, e.Updated = b, updated
	return nil
}

func (e *event) present(names map[string]model.Identity) (*model.Board, model.Preview) {
	p := model.Preview{Counts: model.Counts{Rows: len(names)}, Samples: []model.Sample{}}
	if e.raw == nil {
		return nil, p
	}
	b := *e.raw
	if e.Title != "" {
		b.Title = e.Title
	}
	if len(names) > 0 {
		b.Players = slices.Clone(b.Players)
		rerank := false
		for i, player := range b.Players {
			identity, ok := names[b.MatchKeys[player.ID]]
			if !ok {
				continue
			}
			b.Players[i].RealName = identity.Name
			b.Players[i].Members = identity.Members
			b.Players[i].Group = identity.Group
			// A roster may add an exclusion, never undo Hydro's unrank flag.
			if identity.Starred && player.Rank != 0 {
				b.Players[i].Rank = 0
				rerank = true
			}
			identity.Starred = b.Players[i].Rank == 0
			p.Matched++
			if len(p.Samples) < 5 {
				p.Samples = append(p.Samples, model.Sample{DisplayName: player.Name, Identity: identity})
			}
		}
		if rerank {
			b.RankVisible()
		}
	}
	return &b, p
}

// Rotate one shared notification channel per event. Slow readers always
// resume with the latest public snapshot and never accumulate queued boards.
type changeSignal chan struct{}

func (ch *changeSignal) notify() {
	if *ch != nil {
		close(*ch)
	}
	*ch = make(chan struct{})
}

func (e *event) publish() {
	defer e.changed.notify()
	b, p := e.present(e.names)
	e.Roster = nil
	if len(e.names) > 0 {
		e.Roster = &p.Counts
	}
	e.Name = e.Title
	if b == nil {
		if e.Name == "" {
			e.Name = "等待同步"
		}
		return
	}
	e.Name = b.Title
	e.Start, e.End = b.Start, b.End
	e.Freeze, e.Unlocked = b.Freeze, b.Unlocked
	e.Players, e.Problems = len(b.Players), len(b.Problems)
	e.snapshot = newSnapshot(b, e.Updated)
	e.xcpc = Snapshot{}
	if data := xcpcio.Convert(b, e.Mode); data != nil {
		data.SetMedals(e.Medals)
		e.xcpc = newSnapshot(data, e.Updated)
	}
}

// Public boards and the directory contain only JSON-safe, acyclic data.
func newSnapshot(value any, updated int64) Snapshot {
	body, _ := json.Marshal(value)
	return Snapshot{Body: body, ETag: fmt.Sprintf(`"%x"`, sha256.Sum256(body)), Updated: updated}
}

func validate(s *model.Settings) error {
	if s.Medals == nil {
		s.Medals = model.DefaultMedals()
	}
	if _, err := s.Medals.Cutoffs(); err != nil {
		return err
	}
	switch s.Mode {
	case "":
		s.Mode = model.ModeIndividual // Existing event files predate team contests.
	case model.ModeIndividual, model.ModeTeam:
	default:
		return errors.New("请选择单人赛或多人赛")
	}
	s.Title = strings.TrimSpace(s.Title)
	if utf8.RuneCountInString(s.Title) > 128 || strings.IndexFunc(s.Title, unicode.IsControl) != -1 {
		return errors.New("赛事名称请不要超过 128 个字符或包含控制字符")
	}
	return nil
}
