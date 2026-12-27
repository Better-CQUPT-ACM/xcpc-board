// Package xcpcio builds the board application's allInOne payload from the
// same public snapshot used by the ordinary board.
package xcpcio

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"

	"xcpc-board/internal/model"
)

type Board struct {
	Mode        string       `json:"mode"`
	CanResolve  bool         `json:"canResolve"`
	Frozen      bool         `json:"frozen"`
	Contest     contest      `json:"contest"`
	Teams       []team       `json:"teams"`
	Submissions []submission `json:"submissions"`
}

type contest struct {
	Name         string            `json:"contest_name"`
	Start        int64             `json:"start_time"`
	End          int64             `json:"end_time"`
	Freeze       int64             `json:"freeze_time,omitempty"`
	Penalty      int               `json:"penalty"`
	Medal        string            `json:"medal,omitempty"`
	MedalCutoffs *[3]int           `json:"medal_cutoffs,omitempty"`
	Problems     []problem         `json:"problems"`
	Group        map[string]string `json:"group"`
	Options      map[string]string `json:"options"`
	ShowTimes    map[string]bool   `json:"status_time_display"`
}

// The built-in ccpc rule already counts solved entries, handles ties and
// limits awards to the official group. Only custom thresholds need an override.
func (b *Board) SetMedals(m *model.Medals) {
	if m == nil || !m.Enabled {
		return
	}
	cutoffs, err := m.Cutoffs()
	if err != nil {
		return
	}
	b.Contest.Medal = "ccpc"
	if *m != *model.DefaultMedals() {
		b.Contest.MedalCutoffs = &cutoffs
	}
}

type problem struct {
	ID      string            `json:"id"`
	Label   string            `json:"label"`
	Balloon map[string]string `json:"balloon_color,omitempty"`
}

type team struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Members     []string `json:"members,omitempty"`
	Group       []string `json:"group"`
}

type submission struct {
	Team      string `json:"team_id"`
	Problem   int    `json:"problem_id"`
	Timestamp int64  `json:"timestamp"`
	Status    string `json:"status"`
	Language  string `json:"language,omitempty"`
	Estimated bool   `json:"estimated,omitempty"`
}

// Convert returns nil instead of expanding corrupt counts into an oversized
// payload. The board app assigns submission IDs from the array indices.
func Convert(b *model.Board, mode string) *Board {
	label := "选手"
	if mode == model.ModeTeam {
		label = "队伍"
	} else {
		mode = model.ModeIndividual
	}
	c := contest{
		Name: b.Title, Start: b.Start, End: b.End, Penalty: 20 * 60,
		Problems:  make([]problem, len(b.Problems)),
		Group:     map[string]string{"all": "全部" + label, "official": "正式" + label, "unofficial": "打星" + label},
		Options:   map[string]string{"calculation_of_penalty": "in_seconds", "submission_timestamp_unit": "millisecond"},
		ShowTimes: map[string]bool{"correct": true, "incorrect": true, "pending": false},
	}
	cutoff := b.End - b.Start
	if b.Freeze > 0 && b.Freeze <= b.End {
		c.Freeze = b.Freeze // Keep the boundary available to the resolver after unlocking.
		if !b.Unlocked {
			cutoff = b.Freeze - b.Start
		}
	}
	for i, p := range b.Problems {
		c.Problems[i] = problem{ID: strconv.Itoa(i), Label: p.Label}
		if p.Color != "" {
			c.Problems[i].Balloon = map[string]string{"background_color": p.Color, "color": "#000"}
		}
	}
	now := time.Now().Unix()
	out := &Board{
		Mode: mode, Contest: c, Teams: make([]team, len(b.Players)), Submissions: []submission{},
		Frozen:     !b.Unlocked && c.Freeze > 0 && now >= c.Freeze,
		CanResolve: b.Unlocked && now >= b.End && c.Freeze > b.Start && c.Freeze < b.End,
	}
	for i, p := range b.Players {
		t := team{ID: p.ID, Name: p.Name, Group: []string{"official"}}
		if p.Rank == 0 {
			t.Group[0] = "unofficial"
		}
		if name := strings.TrimSpace(p.Group); name != "" {
			// These keys are used as object properties and in URL query parameters.
			sum := sha256.Sum256([]byte(name))
			id := fmt.Sprintf("group-%x", sum[:8])
			out.Contest.Group[id] = name
			t.Group = append(t.Group, id)
		}
		if p.RealName != "" && p.RealName != p.Name {
			t.Name, t.Description = p.RealName, p.Name
		}
		if mode == model.ModeTeam {
			t.Members = p.Members
		}
		out.Teams[i] = t
		if !out.addPlayer(p, cutoff) {
			return nil
		}
	}
	return out
}

const maxSubmissions = 500_000

// Hydro counts system errors toward the penalty, unlike XCPCIO's SYSTEM_ERROR.
// JUDGEMENT_FAILED is the corresponding counted failure. CE, FE and canceled
// submissions appear in the history without adding to the penalty.
var statuses = map[string]struct {
	name      string
	penalized bool
}{
	"WA":       {"WRONG_ANSWER", true},
	"TLE":      {"TIME_LIMIT_EXCEEDED", true},
	"MLE":      {"MEMORY_LIMIT_EXCEEDED", true},
	"RE":       {"RUNTIME_ERROR", true},
	"OLE":      {"OUTPUT_LIMIT_EXCEEDED", true},
	"Rejected": {"REJECTED", true},
	"SE":       {"JUDGEMENT_FAILED", true},
	"HK":       {"HACKED", true},
	"CE":       {"COMPILATION_ERROR", false},
	"FE":       {"PRESENTATION_ERROR", false},
	"IGN":      {"CANCELED", false},
}

func (b *Board) addPlayer(p model.Player, cutoff int64) bool {
	type attempts struct {
		wrong      int
		acLanguage string
	}
	history := make([]attempts, len(p.Cells))
	for _, r := range p.Records {
		if r.Problem < 0 || r.Problem >= len(p.Cells) || r.Seconds < 0 || int64(r.Seconds) > cutoff {
			continue
		}
		c := p.Cells[r.Problem]
		if c == nil || c.Seconds >= 0 && r.Seconds > c.Seconds {
			continue
		}
		h := &history[r.Problem]
		if r.Verdict == "Accept" {
			if c.AC && r.Seconds == c.Seconds {
				h.acLanguage = r.Language
			}
			continue
		}
		status, ok := statuses[r.Verdict]
		if !ok {
			continue
		}
		if status.penalized {
			if h.wrong >= c.Wrong {
				continue // The public cell wins over stale records after a rejudge.
			}
			h.wrong++
		}
		if len(b.Submissions) >= maxSubmissions {
			return false
		}
		b.Submissions = append(b.Submissions, submission{
			Team: p.ID, Problem: r.Problem, Timestamp: int64(r.Seconds) * 1000, Status: status.name, Language: r.Language,
		})
	}
	for i, c := range p.Cells {
		if c == nil {
			continue
		}
		missing := c.Wrong - history[i].wrong
		left := maxSubmissions - len(b.Submissions)
		at := int64(c.Seconds)
		if c.AC {
			if c.Pending > 0 || at < 0 || at > cutoff {
				return false
			}
			left--
		}
		if missing < 0 || missing > left || c.Pending < 0 || c.Pending > left-missing {
			return false
		}
		if missing > 0 || c.Pending > 0 {
			b.CanResolve = false
		}
		if at < 0 || at > cutoff {
			at = cutoff
		}
		// Old caches or limited Hydro permissions may provide only the count
		// and last visible time. Preserve the score without inventing a verdict.
		for range missing {
			b.Submissions = append(b.Submissions, submission{
				Team: p.ID, Problem: i, Timestamp: at * 1000, Status: "REJECTED", Estimated: true,
			})
		}
		if c.AC {
			// XCPCIO sorts AC first for equal timestamps. One millisecond orders
			// it after failures in the same second without changing the score.
			b.Submissions = append(b.Submissions, submission{
				Team: p.ID, Problem: i, Timestamp: at*1000 + 1, Status: "ACCEPTED", Language: history[i].acLanguage,
			})
		}
		// Frozen times are intentionally unavailable. All placeholders use the
		// same boundary and never copy a record, language or submission ID.
		for range c.Pending {
			b.Submissions = append(b.Submissions, submission{
				Team: p.ID, Problem: i, Timestamp: cutoff * 1000, Status: "FROZEN",
			})
		}
	}
	return true
}
