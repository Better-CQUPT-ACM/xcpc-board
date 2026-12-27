package hydro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"xcpc-board/internal/model"
)

// Hydro's list projection has no need for source code, test cases or identities
// beyond the temporary join with the ordinary scoreboard.
type judgeRecord struct {
	ID                string `json:"_id"`
	DomainID, Contest string
	UID, PID, Status  int
	Lang              string
}

var verdicts = map[int]string{
	1: "Accept", 2: "WA", 3: "TLE", 4: "MLE", 5: "OLE", 6: "RE", 7: "CE", 8: "SE",
	9: "IGN", 10: "Rejected", 11: "HK", 30: "IGN", 31: "FE",
}

// Hydro uses the part after the dot for the compiler variant.
var languages = map[string]string{
	"cc": "C++", "cpp": "C++", "c": "C", "java": "Java", "py": "Python 3", "python": "Python 3",
	"pas": "Pascal", "go": "Go", "rs": "Rust", "rust": "Rust", "kt": "Kotlin", "kotlin": "Kotlin",
	"js": "JavaScript", "ts": "TypeScript", "cs": "C#", "rb": "Ruby", "php": "PHP", "hs": "Haskell",
}

type recordPage struct {
	URL       string
	Page      int
	FilterTid string
	Tdoc      struct{ DocID, DomainID string }
	Rdocs     []judgeRecord
}

func (h *Client) recordPage(ctx context.Context, page int, domain string) ([]judgeRecord, error) {
	base := strings.TrimSuffix(h.URL(), "/contest/"+h.contestID)
	res, err := h.request(ctx, fmt.Sprintf("%s/record?tid=%s&page=%d", base, h.contestID, page), nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if loginRequired(res) || res.StatusCode == http.StatusForbidden {
		return nil, errExpired
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Hydro 提交列表 HTTP %d", res.StatusCode)
	}
	var data recordPage
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&data); err != nil {
		return nil, err
	}
	if isLogin(data.URL) {
		return nil, errExpired
	}
	if data.Page != page || data.FilterTid != h.contestID || data.Tdoc.DocID != h.contestID || data.Tdoc.DomainID != domain || data.Rdocs == nil {
		return nil, errors.New("Hydro 提交列表与请求不符")
	}
	return data.Rdocs, nil
}

type recordKey struct{ uid, pid int }
type visibleCell struct {
	player, problem int
	last            string
}

// A record must correspond to a visible scoreboard cell and cannot be newer
// than that cell's public record. Unfinished judgements are retried later.
func (h *Client) attachRecords(ctx context.Context, data *hydroBoard, b *model.Board, now time.Time) {
	targets := make(map[recordKey]visibleCell)
	changed, full := false, now.Unix() >= b.End
	for i, p := range b.Players {
		row := data.Rows[i+1]
		uid, _ := strconv.Atoi(string(row[1].Raw))
		for j, c := range p.Cells {
			if c == nil || c.Seconds < 0 {
				continue
			}
			last := strings.Trim(string(row[j+3].Raw), `"`)
			targets[recordKey{uid, data.Tdoc.Pids[j]}] = visibleCell{i, j, last}
			if old, ok := h.records[last]; !ok {
				changed = true
			} else if (old.Status == 1) != c.AC {
				// A rejudged record can be older than the first page.
				full = true
			}
		}
	}
	locked := b.Freeze > 0 && !b.Unlocked && now.Unix() >= b.Freeze
	if len(targets) > 0 && !locked {
		// Consume before fetching so another reconnect during pagination
		// cannot be cleared by this pass. Never read pages during a freeze.
		full = h.reconcile.Swap(false) || full
		if changed || full {
			b.RecordsUnavailable = !h.syncRecords(ctx, targets, data.Tdoc.DomainID, full)
			if full && b.RecordsUnavailable {
				h.reconcile.Store(true)
			}
		}
	}
	for _, r := range h.records {
		t, ok := targets[recordKey{r.UID, r.PID}]
		if !ok || r.ID > t.last {
			continue
		}
		p := &b.Players[t.player]
		c := p.Cells[t.problem]
		if (r.Status == 1) != (r.ID == t.last && c.AC) {
			continue
		}
		stamp, _ := strconv.ParseInt(r.ID[:8], 16, 64)
		if stamp < b.Start || stamp > b.End || !b.Unlocked && b.Freeze > 0 && stamp > b.Freeze {
			continue
		}
		lang, _, _ := strings.Cut(r.Lang, ".")
		p.Records = append(p.Records, model.Submission{
			Problem: t.problem, Seconds: int(stamp - b.Start), Verdict: verdicts[r.Status], Language: languages[lang],
		})
	}
	for i := range b.Players {
		records := b.Players[i].Records
		sort.Slice(records, func(i, j int) bool {
			a, b := records[i], records[j]
			if a.Seconds != b.Seconds {
				return a.Seconds > b.Seconds
			}
			if a.Problem != b.Problem {
				return a.Problem < b.Problem
			}
			return a.Verdict < b.Verdict
		})
	}
}

// Each contest has one fetcher. Stop at previously loaded records during live
// updates. A failed record page never prevents displaying the ordinary board.
func (h *Client) syncRecords(ctx context.Context, targets map[recordKey]visibleCell, domain string, full bool) bool {
	timeout := 5 * time.Second
	if full || len(h.records) == 0 {
		timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	next := make(map[string]judgeRecord)
	var pageSize int
	var last string
	// A public scoreboard may remain accessible after the record session
	// expires. Retry only the affected page and keep the batch atomic.
	retried := false
	for page := 1; ; page++ {
		rows, err := h.recordPage(ctx, page, domain)
		if errors.Is(err, errExpired) && !retried && h.password != "" && time.Now().After(h.recordLoginAfter) {
			retried = true
			if err = h.login(ctx); err == nil {
				rows, err = h.recordPage(ctx, page, domain)
			}
		}
		if err != nil {
			// Do not keep logging in every poll if the account lacks access.
			if retried && (errors.Is(err, errExpired) || errors.Is(err, model.ErrUnauthorized)) {
				h.recordLoginAfter = time.Now().Add(time.Minute)
			}
			return false
		}
		if page == 1 {
			pageSize = len(rows)
		}
		reached := false
		for _, r := range rows {
			if r.DomainID != domain || r.Contest != h.contestID || !objectID.MatchString(`"`+r.ID+`"`) {
				continue
			}
			if _, known := h.records[r.ID]; known && !full {
				reached = true
			}
			if t, visible := targets[recordKey{r.UID, r.PID}]; visible && r.ID <= t.last && verdicts[r.Status] != "" {
				next[r.ID] = r
			}
		}
		if reached {
			for id, r := range next {
				h.records[id] = r
			}
			return true
		}
		if len(rows) == 0 || len(rows) < pageSize {
			break
		}
		tail := rows[len(rows)-1].ID
		if last != "" && tail >= last {
			return false
		}
		last = tail
	}
	h.records = next
	return true
}
