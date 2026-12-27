package model

import (
	"errors"
	"math"
)

var (
	ErrSchedule = errors.New("Hydro 尚未开放榜单，无法确定下次同步时间，请在开放后手动同步")
	ErrNotFound = errors.New("赛事不存在或未公开")
	ErrConflict = errors.New("该比赛已存在")
	ErrStorage  = errors.New("无法读写榜单数据，请检查 data 目录及文件权限")
)

const (
	ModeIndividual = "individual"
	ModeTeam       = "team"
)

// Settings are the only event fields an administrator can edit.
type Settings struct {
	URL    string  `json:"url"`
	Title  string  `json:"title"`
	Mode   string  `json:"mode"`
	Medals *Medals `json:"medals,omitempty"`
	Public bool    `json:"public"`
	Paused bool    `json:"paused"`
}

// Percentages are per medal. The public board receives only the cumulative
// cutoffs, in basis points, and applies them to its visible official standings.
type Medals struct {
	Enabled bool    `json:"enabled"`
	Gold    float64 `json:"gold"`
	Silver  float64 `json:"silver"`
	Bronze  float64 `json:"bronze"`
}

func DefaultMedals() *Medals {
	return &Medals{Enabled: true, Gold: 10, Silver: 20, Bronze: 30}
}

func (m Medals) Cutoffs() ([3]int, error) {
	var cutoffs [3]int
	total := 0
	for i, percent := range []float64{m.Gold, m.Silver, m.Bronze} {
		points := math.Round(percent * 100)
		if percent < 0 || percent > 100 || points/100 != percent {
			return cutoffs, errors.New("各奖牌比例须在 0% 到 100% 之间，最多保留两位小数")
		}
		total += int(points)
		cutoffs[i] = total
	}
	if total > 10000 || m.Enabled && total == 0 {
		return cutoffs, errors.New("奖牌比例合计须大于 0% 且不超过 100%")
	}
	return cutoffs, nil
}

type Counts struct {
	Rows    int `json:"rows"`
	Matched int `json:"matched"`
}

type Identity struct {
	Name    string   `json:"name"`
	Members []string `json:"members,omitempty"`
	Starred bool     `json:"starred,omitempty"`
	Group   string   `json:"group,omitempty"`
}

type Sample struct {
	DisplayName string `json:"displayName"`
	Identity
}

type Preview struct {
	Counts
	Samples []Sample `json:"samples"`
}

// LiveEntry is an in-memory, administrator-only summary. Never attach record payloads.
type LiveEntry struct {
	At      int64  `json:"at"`
	Message string `json:"message"`
}

type Event struct {
	Settings
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Start       int64       `json:"start"`
	End         int64       `json:"end"`
	Freeze      int64       `json:"freeze"`
	Unlocked    bool        `json:"unlocked"`
	Players     int         `json:"players"`
	Problems    int         `json:"problems"`
	Updated     int64       `json:"updated"`
	Finished    bool        `json:"finished"`
	StartsIn    int64       `json:"startsIn"`
	Blocked     bool        `json:"blocked"`
	Syncing     bool        `json:"syncing"`
	Live        bool        `json:"live"`
	LastPushAt  int64       `json:"lastPushAt"` // Unix milliseconds, zero until the first contest record.
	SyncDelayMs *int64      `json:"syncDelayMs"`
	Reconnects  int         `json:"reconnects"`
	LiveLog     []LiveEntry `json:"liveLog,omitempty"`
	Error       string      `json:"error"`
	Roster      *Counts     `json:"roster"`
}
