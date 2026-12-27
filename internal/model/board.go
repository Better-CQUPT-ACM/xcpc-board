package model

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrUnauthorized means retries require new credentials or permissions.
var ErrUnauthorized = errors.New("榜单访问未授权")

// AccountKey indexes a contest's roster without retaining login names in snapshots.
func AccountKey(id, account string) string {
	account = strings.TrimSpace(account)
	if account == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(id+"\x00"+account)))
}

type Board struct {
	RecordsUnavailable bool              `json:"-"` // This fetch failed to load Hydro's record pages.
	MatchKeys          map[string]string `json:"-"`
	ID                 string            `json:"id"`
	Title              string            `json:"title"`
	Start              int64             `json:"start"`
	End                int64             `json:"end"`
	Freeze             int64             `json:"freeze"`
	Unlocked           bool              `json:"unlocked"`
	Problems           []Problem         `json:"problems"`
	Players            []Player          `json:"players"`
}

type Problem struct {
	Label string `json:"label"`
	Color string `json:"color"`
}

type Player struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	RealName string       `json:"realName,omitempty"`
	Members  []string     `json:"members,omitempty"`
	Group    string       `json:"group,omitempty"`
	Rank     int          `json:"rank"`
	Solved   int          `json:"solved"`
	Penalty  int          `json:"penalty"` // seconds
	Cells    []*Cell      `json:"cells"`
	Records  []Submission `json:"records,omitempty"`
	// Separate placeholders so clients open before an upgrade don't count them twice.
	Frozen []Submission `json:"frozen,omitempty"`
}

// Submission is the only record data that can leave the server.
// Problem is the column index, not Hydro's internal problem ID.
type Submission struct {
	Problem  int    `json:"problem"`
	Seconds  int    `json:"seconds"`
	Verdict  string `json:"verdict"`
	Language string `json:"language,omitempty"`
}

type Cell struct {
	AC      bool `json:"ac,omitempty"`
	First   bool `json:"first,omitempty"`
	Wrong   int  `json:"wrong,omitempty"`
	Pending int  `json:"pending,omitempty"`
	Seconds int  `json:"seconds"` // time since start, -1 if unavailable
}

// RankVisible scores only the accepted cells that may be published.
// Rank zero is Hydro's exclusion flag, even when the player solved problems.
func (b *Board) RankVisible() {
	for i := range b.Players {
		p := &b.Players[i]
		p.Solved, p.Penalty = 0, 0
		for _, c := range p.Cells {
			if c != nil && c.AC {
				p.Solved++
				p.Penalty += c.Seconds + c.Wrong*20*60
			}
		}
	}
	sort.Slice(b.Players, func(i, j int) bool {
		a, c := b.Players[i], b.Players[j]
		if a.Solved != c.Solved {
			return a.Solved > c.Solved
		}
		if a.Penalty != c.Penalty {
			return a.Penalty < c.Penalty
		}
		// Do not use the order of private results to break public ties.
		return a.ID < c.ID
	})
	var prev *Player
	n := 0
	for i := range b.Players {
		t := &b.Players[i]
		if t.Rank == 0 {
			continue
		}
		n++
		t.Rank = n
		if prev != nil && t.Solved == prev.Solved && t.Penalty == prev.Penalty {
			t.Rank = prev.Rank
		}
		prev = t
	}
}
