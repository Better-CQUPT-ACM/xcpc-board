// Package roster handles individual and team rosters keyed by contest account.
package roster

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"xcpc-board/internal/model"
)

const MaxBytes = 5 << 20
const maxXMLBytes = 32 << 20
const maxRows = 10000

type Entry struct {
	Account, Name string
	Members       []string
	Starred       bool
	Group         string
}
type Table []Entry

func (t Table) Index(id string) map[string]model.Identity {
	index := make(map[string]model.Identity, len(t))
	for _, r := range t {
		index[model.AccountKey(id, r.Account)] = model.Identity{Name: r.Name, Members: r.Members, Group: r.Group, Starred: r.Starred}
	}
	return index
}

var badSheet = errors.New("请使用有效的 XLSX 文件，名单须放在首张工作表")

func headers(mode string) []string {
	if mode == model.ModeTeam {
		return []string{"账户", "队名", "队员姓名", "是否打星", "榜单分组"}
	}
	return []string{"比赛账号", "姓名", "榜单分组"}
}

func columns(head, fields []string) ([]int, error) {
	cols := make([]int, len(fields)) // Excel uses 1-based columns. Zero indicates an absent field.
	var nameCol int
	for i, v := range head {
		label := strings.TrimSpace(strings.TrimPrefix(v, "\uFEFF"))
		if label == "账户" || label == "账号" || label == "比赛账号" || strings.EqualFold(label, "uname") {
			label = fields[0]
		} else if label == "打星" {
			label = "是否打星"
		} else if label == "队员" {
			label = "队员姓名"
		} else if label == "姓名" && fields[1] == "队名" {
			if nameCol != 0 {
				return cols, errors.New("姓名列重复")
			}
			nameCol = i + 1
			continue
		}
		n := slices.Index(fields, label)
		if n < 0 {
			continue
		}
		if cols[n] != 0 {
			return cols, fmt.Errorf("%s列重复", label)
		}
		cols[n] = i + 1
	}
	if cols[0] == 0 || cols[1] == 0 {
		return cols, fmt.Errorf("XLSX 首张工作表须包含%s和%s", fields[0], fields[1])
	}
	// A credential export may have 姓名 alongside an explicit member list.
	if nameCol != 0 && cols[2] == 0 {
		cols[2] = nameCol
	}
	return cols, nil
}

func valid(value string, limit int) bool {
	return value != "" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit &&
		strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}

// Only the first worksheet is used. Other columns (including passwords in
// credential exports) are never copied into the saved workbook.
func Read(r io.Reader, mode string) (Table, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: maxXMLBytes, UnzipXMLSizeLimit: maxXMLBytes})
	if err != nil {
		return nil, badSheet
	}
	defer f.Close()
	sheet := f.GetSheetName(0)
	rows, err := f.Rows(sheet)
	if err != nil {
		return nil, badSheet
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, badSheet
	}
	header, err := rows.Columns()
	if err != nil {
		return nil, badSheet
	}
	fields := headers(mode)
	cols, err := columns(header, fields)
	if err != nil {
		return nil, err
	}
	type position struct{ index, line, memberChars int }
	seen := make(map[string]position)
	team := mode == model.ModeTeam
	remaining := maxXMLBytes // One shared string can be referenced by thousands of rows.
	var table Table
	for line := 2; rows.Next(); line++ {
		if line > maxRows+1 {
			return nil, fmt.Errorf("名单最多支持 %d 行", maxRows)
		}
		row, err := rows.Columns()
		if err != nil {
			return nil, badSheet
		}
		if len(row) == 0 {
			continue
		}
		var values [5]string
		for i, col := range cols {
			if col == 0 {
				continue
			}
			cell, _ := excelize.CoordinatesToCellName(col, line)
			formula, err := f.GetCellFormula(sheet, cell)
			if err != nil || formula != "" {
				return nil, fmt.Errorf("第 %d 行%s须为文本，不支持公式", line, fields[i])
			}
			if col <= len(row) {
				values[i] = strings.TrimSpace(row[col-1])
			}
			if i == 1 && team && values[i] == "" {
				continue // The team name may be on another row for this account.
			}
			if i < 2 && !valid(values[i], 128) {
				return nil, fmt.Errorf("第 %d 行%s为空、过长或包含控制字符", line, fields[i])
			}
		}
		account, name, group := values[0], values[1], values[len(fields)-1]
		if group != "" && !valid(group, 32) {
			return nil, fmt.Errorf("第 %d 行榜单分组不能超过 32 个字符或包含控制字符", line)
		}
		first, found := seen[account]
		if !found {
			first = position{index: len(table), line: line}
			table = append(table, Entry{Account: account})
		} else if !team {
			return nil, fmt.Errorf("第 %d 行和第 %d 行的%s重复", first.line, line, fields[0])
		}
		entry := &table[first.index]
		if entry.Name != "" && name != "" && entry.Name != name {
			return nil, fmt.Errorf("第 %d 行队名与同一账户的其他行不一致", line)
		}
		if entry.Group != "" && group != "" && entry.Group != group {
			return nil, fmt.Errorf("第 %d 行榜单分组与同一账户的其他行不一致", line)
		}
		entry.Name = cmp.Or(entry.Name, name)
		entry.Group = cmp.Or(entry.Group, group)
		if team {
			switch strings.ToLower(values[3]) {
			case "是", "1", "true", "*":
				entry.Starred = true
			case "", "否", "0", "false":
			default:
				return nil, fmt.Errorf("第 %d 行是否打星请填“是”、“否”或留空", line)
			}
			remaining -= len(values[2])
			if remaining < 0 {
				return nil, fmt.Errorf("第 %d 行队员名单超出工作表容量", line)
			}
			for member := range strings.FieldsFuncSeq(values[2], func(r rune) bool { return strings.ContainsRune("、,，", r) }) {
				member = strings.TrimSpace(member)
				if !valid(member, 128) {
					return nil, fmt.Errorf("第 %d 行队员姓名为空、过长或包含控制字符", line)
				}
				// All members are saved in one cell, separated by a single delimiter.
				first.memberChars += utf8.RuneCountInString(member) + 1
				if first.memberChars-1 > excelize.TotalCellChars {
					return nil, fmt.Errorf("第 %d 行的账户合并后队员名单过长", line)
				}
				entry.Members = append(entry.Members, member)
			}
		}
		seen[account] = first
	}
	if rows.Error() != nil {
		return nil, badSheet
	}
	if len(table) == 0 {
		return nil, errors.New("名单至少需要一行数据")
	}
	if team {
		for _, entry := range table {
			if entry.Name == "" {
				return nil, fmt.Errorf("第 %d 行的账户缺少队名，同一账户至少填写一次队名", seen[entry.Account].line)
			}
		}
	}
	return table, nil
}

// Workbook also generates the blank import template when called on an empty table.
func (t Table) Workbook(mode string) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Sheet1"
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		return nil, err
	}
	row := headers(mode)
	last, _ := excelize.ColumnNumberToName(len(row))
	if err = f.SetColStyle(sheet, "A:"+last, text); err != nil {
		return nil, err
	}
	if err = f.SetColWidth(sheet, "A", last, 24); err != nil {
		return nil, err
	}
	for i := 0; i <= len(t); i++ {
		if i > 0 {
			row[0], row[1] = t[i-1].Account, t[i-1].Name
			row[len(row)-1] = t[i-1].Group
			if mode == model.ModeTeam {
				row[2] = strings.Join(t[i-1].Members, "、")
				row[3] = ""
				if t[i-1].Starred {
					row[3] = "是"
				}
			}
		}
		if err = f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+1), &row); err != nil {
			return nil, err
		}
	}
	if mode == model.ModeTeam && len(t) == 0 {
		if err := formatTeamTemplate(f, sheet); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatTeamTemplate(f *excelize.File, sheet string) error {
	header, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF", Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"204766"}},
		Alignment: &excelize.Alignment{Vertical: "center", Horizontal: "center"},
	})
	if err != nil {
		return err
	}
	if err := f.SetCellStyle(sheet, "A1", "E1", header); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheet, 1, 28); err != nil {
		return err
	}
	if err := f.SetColWidth(sheet, "B", "B", 36); err != nil {
		return err
	}
	if err := f.SetColWidth(sheet, "D", "D", 16); err != nil {
		return err
	}
	hints := []string{
		"每行必填。每名队员一行，同队重复填写同一个 Hydro 登录账户（uname）。保留大小写和前导零。",
		"每个账户至少填一次。队名显示在公开榜单上。同一账户重复填写时，队名须一致。",
		"每行填写一名队员。点击榜单上的队名可查看全队成员。不公开姓名时可留空。",
		"选填。同一账户任一行选“是”，整队打星，不参与正式排名和评奖。选“否”或留空沿用 Hydro。",
		"选填。每队只需填一次，最多 32 个字符。同一账户的分组须一致。",
	}
	for i, hint := range hints {
		col, _ := excelize.ColumnNumberToName(i + 1)
		rule := excelize.NewDataValidation(true)
		rule.SetSqref(fmt.Sprintf("%s2:%s%d", col, col, maxRows+1))
		rule.SetInput(headers(model.ModeTeam)[i], hint)
		if col == "D" {
			if err := rule.SetDropList([]string{"是", "否"}); err != nil {
				return err
			}
		}
		if err := f.AddDataValidation(sheet, rule); err != nil {
			return err
		}
	}
	return f.SetSheetName(sheet, "队伍名单")
}
