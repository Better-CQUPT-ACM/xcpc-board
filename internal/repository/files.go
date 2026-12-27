// Package repository keeps the board deployable without a database server.
// File names come from a validated contest ID, never a browser-supplied path.
package repository

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"xcpc-board/internal/model"
	"xcpc-board/internal/roster"
)

type Files struct{ dir string }

func Open(dir string) (*Files, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Files{dir: dir}, nil
}

func (f *Files) write(name string, data []byte) error {
	temp, err := os.CreateTemp(f.dir, ".board-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(f.dir, name))
}

func (f *Files) Events() ([]model.Settings, error) {
	b, err := os.ReadFile(filepath.Join(f.dir, "events.json"))
	if err != nil {
		return nil, err
	}
	var events []model.Settings
	if json.Unmarshal(b, &events) != nil || events == nil {
		return nil, errors.New("events.json 格式无效")
	}
	return events, nil
}

func (f *Files) SaveEvents(events []model.Settings) error {
	b, err := json.MarshalIndent(events, "", "  ")
	if err != nil {
		return err
	}
	return f.write("events.json", b)
}

func (f *Files) Roster(id, mode string) (roster.Table, error) {
	file, err := os.Open(filepath.Join(f.dir, id+".xlsx"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return roster.Read(file, mode)
}

func (f *Files) SaveRoster(id string, b []byte) error {
	if b == nil {
		return f.remove(id + ".xlsx")
	}
	return f.write(id+".xlsx", b)
}

func (f *Files) remove(name string) error {
	err := os.Remove(filepath.Join(f.dir, name))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (f *Files) Purge(id string) error {
	return errors.Join(f.remove(id+".xlsx"), f.remove(id+".json"), f.remove(id+".monitor.json"))
}

// Monitor updates must not change the board file's last successful sync time.
func (f *Files) LoadMonitor(id string) (model.Monitor, error) {
	data, err := os.ReadFile(filepath.Join(f.dir, id+".monitor.json"))
	if os.IsNotExist(err) {
		return model.Monitor{}, nil
	}
	var monitor model.Monitor
	if err == nil {
		err = json.Unmarshal(data, &monitor)
	}
	return monitor, err
}

func (f *Files) SaveMonitor(id string, monitor model.Monitor) error {
	data, err := json.Marshal(monitor)
	if err != nil {
		return err
	}
	return f.write(id+".monitor.json", data)
}

// The disk cache contains the unmodified display names and per-contest
// account hashes only. Clearing an XLSX never requires contacting Hydro.
type diskBoard struct {
	Board *model.Board      `json:"board"`
	Keys  map[string]string `json:"keys,omitempty"`
}

func (f *Files) LoadBoard(id string) (*model.Board, int64, error) {
	file, err := os.Open(filepath.Join(f.dir, id+".json"))
	if os.IsNotExist(err) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	var cached diskBoard
	if json.NewDecoder(file).Decode(&cached) != nil || cached.Board == nil || cached.Board.ID != id {
		return nil, 0, fmt.Errorf("比赛 %s 的榜单缓存无效", id)
	}
	cached.Board.MatchKeys = cached.Keys
	return cached.Board, info.ModTime().Unix(), nil
}

func (f *Files) SaveBoard(b *model.Board) error {
	data, err := json.Marshal(diskBoard{Board: b, Keys: b.MatchKeys})
	if err != nil {
		return err
	}
	name := b.ID + ".json"
	path := filepath.Join(f.dir, name)
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, data) {
		now := time.Now()
		return os.Chtimes(path, now, now)
	}
	return f.write(name, data)
}
