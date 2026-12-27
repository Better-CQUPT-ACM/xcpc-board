package hydro

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"xcpc-board/internal/model"
)

// Keep Hydro's private response separate from the types the browser can receive.
type hydroBoard struct {
	URL   string
	Error *struct{ Name string }
	Tdoc  struct {
		DomainID, DocID, Rule, Title string
		BeginAt, EndAt, LockAt       time.Time
		Unlocked                     bool
		Pids                         []int
		Balloon                      map[int]json.RawMessage
	}
	Rows  [][]hydroNode
	Udict map[int]hydroUser
}

type hydroUser struct {
	Uname, DisplayName, StudentID, Mail string
}

func (u hydroUser) publicName() string {
	// Hydro can return the same text for displayName and uname. Use only the
	// display field, never a separate login, student number or email field.
	label := strings.TrimSpace(u.DisplayName)
	if label == "" || strings.EqualFold(label, strings.TrimSpace(u.StudentID)) ||
		strings.EqualFold(label, strings.TrimSpace(u.Mail)) {
		return "未设置显示名"
	}
	return label
}

type hydroNode struct {
	Type, Value, Hover, Style string
	Score                     int
	Raw                       json.RawMessage
}

var (
	hexColor     = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	columnLabel  = regexp.MustCompile(`^[A-Z]+$`)
	elapsedText  = regexp.MustCompile(`^(\d+):([0-5]\d):([0-5]\d)$`)
	acceptedText = regexp.MustCompile(`^(?:\+(\d+)|<span class="icon icon-check"></span>)\n\d+:\d\d$`)
	attemptText  = regexp.MustCompile(`^(?:-(\d+))?(?: ?<span style="color:orange">\+(\d+)</span>)?$`)
	objectID     = regexp.MustCompile(`^"[0-9a-fA-F]{24}"$`)
	errRow       = errors.New("Hydro ACM 榜单行格式异常")
)

func balloonColor(raw json.RawMessage) string {
	var balloon struct{ Color string }
	if len(raw) > 0 && raw[0] == '"' {
		_ = json.Unmarshal(raw, &balloon.Color)
	} else if len(raw) > 0 {
		_ = json.Unmarshal(raw, &balloon)
	}
	if hexColor.MatchString(balloon.Color) {
		return balloon.Color
	}
	return ""
}

func opaqueID(text string) string {
	hash := sha256.Sum256([]byte(text))
	return fmt.Sprintf("%x", hash[:8])
}

func (h *Client) parse(data *hydroBoard, now time.Time) (*model.Board, error) {
	d := data.Tdoc
	if !strings.EqualFold(d.DocID, h.contestID) || d.DomainID == "" || h.domain != "" && d.DomainID != h.domain {
		return nil, errors.New("Hydro 返回的域或比赛不匹配")
	}
	if d.Rule != "acm" {
		return nil, errors.New("仅支持 Hydro XCPC（ACM）赛制")
	}
	if d.BeginAt.IsZero() || !d.EndAt.After(d.BeginAt) || strings.TrimSpace(d.Title) == "" {
		return nil, errors.New("Hydro 比赛信息不完整")
	}
	b := &model.Board{
		ID: h.ID(), MatchKeys: make(map[string]string), Title: d.Title, Start: d.BeginAt.Unix(), End: d.EndAt.Unix(), Unlocked: d.Unlocked,
		Problems: []model.Problem{}, Players: []model.Player{},
	}
	if !d.LockAt.IsZero() {
		b.Freeze = d.LockAt.Unix()
	}
	if err := h.parseRows(data, b, now); err != nil {
		if b.Freeze > 0 && !b.Unlocked && now.Unix() >= b.Freeze {
			// Preserve the verified schedule only. A stricter freeze may
			// invalidate even the previous snapshot.
			b.MatchKeys, b.Players, b.Problems = nil, []model.Player{}, []model.Problem{}
			return b, err
		}
		return nil, err
	}
	return b, nil
}

func (h *Client) parseRows(data *hydroBoard, b *model.Board, now time.Time) error {
	d := data.Tdoc
	// A pending contest may have a schedule but no public scoreboard yet.
	if now.Before(d.BeginAt) && len(data.Rows) == 0 {
		return nil
	}
	if len(data.Rows) == 0 || len(data.Rows[0]) != 3+len(d.Pids) {
		return errRow
	}
	header := data.Rows[0]
	if header[0].Type != "rank" || header[1].Type != "user" || header[2].Type != "solved" {
		return errRow
	}
	b.Problems = make([]model.Problem, len(d.Pids))
	for i, pid := range d.Pids {
		col := header[i+3]
		if col.Type != "problem" || string(col.Raw) != strconv.Itoa(pid) || !columnLabel.MatchString(col.Value) {
			return errRow
		}
		b.Problems[i] = model.Problem{Label: col.Value, Color: balloonColor(d.Balloon[pid])}
	}
	// Contest owners can read rows before the public start.
	if now.Before(d.BeginAt) {
		return nil
	}
	seen := make(map[int]bool, len(data.Rows))
	for _, row := range data.Rows[1:] {
		if len(row) != len(header) || row[0].Type != "rank" || row[1].Type != "user" || row[2].Type != "time" {
			return errRow
		}
		uid, err := strconv.Atoi(string(row[1].Raw))
		if err != nil || uid == 0 || seen[uid] {
			return errRow
		}
		seen[uid] = true
		id := opaqueID(h.boardURL.String() + "/" + strconv.Itoa(uid))
		user := data.Udict[uid]
		if key := model.AccountKey(b.ID, user.Uname); key != "" {
			b.MatchKeys[id] = key
		}
		name := user.publicName()
		t := model.Player{ID: id, Name: name, Cells: make([]*model.Cell, len(d.Pids))}
		if t.Rank, err = strconv.Atoi(row[0].Value); err != nil || t.Rank < 0 {
			return errRow
		}
		clock := elapsedText.FindStringSubmatch(row[2].Hover)
		if clock == nil {
			return errRow
		}
		for _, part := range clock[1:] {
			n, err := strconv.Atoi(part)
			if err != nil {
				return errRow
			}
			t.Penalty = t.Penalty*60 + n
		}
		for i, node := range row[3:] {
			c, err := data.cell(node)
			if err != nil {
				return err
			}
			t.Cells[i] = c
			if c != nil && c.AC {
				t.Solved++
			}
		}
		if fmt.Sprintf("%d\n%d:%02d", t.Solved, t.Penalty/3600, t.Penalty/60%60) != row[2].Value {
			return errors.New("Hydro 题格与总成绩尚未同步")
		}
		b.Players = append(b.Players, t)
	}
	return nil
}

func (data *hydroBoard) cell(node hydroNode) (*model.Cell, error) {
	if node.Type != "record" || node.Score != 0 && node.Score != 100 {
		return nil, errRow
	}
	if node.Score == 0 && node.Value == "" {
		return nil, nil
	}
	c := &model.Cell{AC: node.Score == 100, Seconds: -1}
	var parts []string
	if c.AC {
		parts = acceptedText.FindStringSubmatch(node.Value)
		c.First = strings.Contains(node.Style, "rgb(217, 240, 199)")
	} else {
		parts = attemptText.FindStringSubmatch(node.Value)
	}
	if parts == nil {
		return nil, errRow
	}
	var err error
	if parts[1] != "" {
		if c.Wrong, err = strconv.Atoi(parts[1]); err != nil {
			return nil, errRow
		}
	}
	if !c.AC && parts[2] != "" {
		if c.Pending, err = strconv.Atoi(parts[2]); err != nil || c.Pending == 0 {
			return nil, errRow
		}
		if parts[1] == "" {
			return c, nil
		}
	}
	// Only public submissions have a visible record id. Its first four bytes
	// give the time, which also lets us reject an accidentally unmasked result.
	if !objectID.Match(node.Raw) {
		return nil, errRow
	}
	stamp, _ := strconv.ParseInt(string(node.Raw[1:9]), 16, 64)
	submitted := time.Unix(stamp, 0)
	d := &data.Tdoc
	if stamp < d.BeginAt.Unix() || stamp > d.EndAt.Unix() {
		return nil, errRow
	}
	if !d.Unlocked && !d.LockAt.IsZero() && submitted.After(d.LockAt) {
		return nil, errors.New("检测到封榜后的可见判题结果，拒绝更新")
	}
	c.Seconds = max(0, int(submitted.Sub(d.BeginAt)/time.Second))
	return c, nil
}
