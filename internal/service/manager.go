// Package service manages contest settings, one fetch at a time per contest,
// and public snapshots. No viewer request can cause an upstream fetch.
package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"sync"
	"time"

	"xcpc-board/internal/config"
	"xcpc-board/internal/demo"
	"xcpc-board/internal/hydro"
	"xcpc-board/internal/model"
	"xcpc-board/internal/repository"
	"xcpc-board/internal/roster"
)

type Manager struct {
	mu               sync.RWMutex
	events           []*event
	store            *repository.Files
	upstream         config.Hydro
	once             bool
	ctx              context.Context
	cancel           context.CancelFunc
	workers          sync.WaitGroup
	revision         uint64
	changed          changeSignal
	directory        Snapshot
	directoryChanged changeSignal
}

func New(cfg config.Config) (*Manager, error) {
	m := &Manager{upstream: cfg.Hydro, once: cfg.Once}
	if cfg.Demo {
		start := time.Now().Truncate(time.Minute).Add(-210 * time.Minute)
		for _, mode := range []string{model.ModeIndividual, model.ModeTeam} {
			e := &event{Event: model.Event{ID: mode + "-2026", Settings: model.Settings{Public: true, Mode: mode, Medals: model.DefaultMedals()}}}
			e.fetch = func(context.Context, bool) (*model.Board, error) {
				return demo.Generate(start, time.Now(), mode), nil
			}
			m.events = append(m.events, e)
		}
		return m, nil
	}
	origin, err := hydro.Origin(cfg.Hydro)
	if err != nil {
		return nil, err
	}
	m.upstream.Origin = origin
	var items []model.Settings
	if cfg.Trial {
		items = []model.Settings{{URL: cfg.Hydro.ContestURL, Public: true}}
	} else {
		m.store, err = repository.Open(cfg.DataDir)
		if err != nil {
			return nil, model.ErrStorage
		}
		items, err = m.store.Events()
		if os.IsNotExist(err) {
			err = m.save(nil)
		}
		if err != nil {
			return nil, fmt.Errorf("初始化赛事配置失败，%w", err)
		}
	}
	for _, item := range items {
		e, err := m.prepare(item)
		if err != nil {
			return nil, err
		}
		if m.store != nil {
			names, err := m.store.Roster(e.ID, e.Mode)
			if err != nil {
				return nil, fmt.Errorf("读取名单 %s.xlsx 失败，%w", e.ID, err)
			}
			e.names = names.Index(e.ID)
			if monitor, err := m.store.LoadMonitor(e.ID); err == nil {
				monitor.LiveLog = monitor.LiveLog[:min(len(monitor.LiveLog), liveLogLimit)]
				e.Monitor = monitor
			} else {
				log.Printf("赛事 %s 的连接监控记录不可用", e.ID)
			}
			cached, updated, err := m.store.LoadBoard(e.ID)
			if err == nil && cached != nil {
				err = e.setBoard(cached, updated)
			}
			if err != nil {
				log.Printf("赛事 %s 缓存不可用，等待重新同步", e.ID)
			}
		}
		e.publish()
		m.events = append(m.events, e)
	}
	return m, nil
}

func (m *Manager) prepare(item model.Settings) (*event, error) {
	if err := validate(&item); err != nil {
		return nil, err
	}
	cfg := m.upstream
	cfg.ContestURL = item.URL
	h, err := hydro.New(cfg)
	if err != nil {
		return nil, err
	}
	if m.find(h.ID()) != nil {
		return nil, model.ErrConflict
	}
	item.URL = h.URL()
	return &event{Event: model.Event{ID: h.ID(), Settings: item}, fetch: h.Fetch, watch: h.Watch}, nil
}

func (m *Manager) find(id string) *event {
	for _, e := range m.events {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (m *Manager) save(events []*event) error {
	settings := make([]model.Settings, len(events))
	for i, e := range events {
		settings[i] = e.Settings
	}
	if m.store == nil || m.store.SaveEvents(settings) != nil {
		return model.ErrStorage
	}
	return nil
}

type List struct {
	Events []model.Event `json:"events"`
	Origin string        `json:"origin"`
	Once   bool          `json:"once"`
}

// Mutations and the corresponding wake-up happen under the same lock.
func (m *Manager) notifyAdmin() {
	m.revision++
	m.changed.notify()
}

func (m *Manager) AdminVersion() (uint64, <-chan struct{}) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.revision, m.changed
}

func (m *Manager) List() List {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l := List{Origin: m.upstream.Origin, Once: m.once, Events: make([]model.Event, len(m.events))}
	for i, e := range m.events {
		l.Events[i] = e.status()
		l.Events[i].LiveLog = nil // Only the detail view needs the history.
	}
	return l
}

func (m *Manager) Event(id string) (model.Event, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e := m.find(id)
	if e == nil {
		return model.Event{}, model.ErrNotFound
	}
	return e.status(), nil
}

// Only these fields may appear on the unauthenticated homepage.
type listing struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Mode     string `json:"mode"`
	Start    int64  `json:"start"`
	End      int64  `json:"end"`
	Freeze   int64  `json:"freeze"`
	Unlocked bool   `json:"unlocked"`
}

func (e *event) listing() listing {
	if !e.Public || e.xcpc.Body == nil {
		return listing{}
	}
	return listing{e.ID, e.Name, e.Mode, e.Start, e.End, e.Freeze, e.Unlocked}
}

// Publish once per change to a public title, schedule or visibility. A score
// update must not cause every visitor on the homepage to reload its list.
func (m *Manager) publishDirectory() {
	items := make([]listing, 0, len(m.events))
	for _, e := range m.events {
		if item := e.listing(); item.ID != "" {
			items = append(items, item)
		}
	}
	m.directoryChanged.notify()
	m.directory = newSnapshot(items, time.Now().Unix())
	m.directory.Changed = m.directoryChanged
	m.directory.Stream = !m.once
}

// XCPCIO and the legacy board share notifications but have different ETags.
func (m *Manager) XCPCIO(id string) (Snapshot, error) {
	return m.publicSnapshot(id, true)
}

// The collection routes have no :id and share the board snapshot/SSE protocol.
func (m *Manager) Public(id string) (Snapshot, error) {
	return m.publicSnapshot(id, false)
}

func (m *Manager) publicSnapshot(id string, xcpc bool) (Snapshot, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if id == "" && !xcpc {
		return m.directory, nil
	}
	e := m.find(id)
	if e == nil || !e.Public {
		return Snapshot{}, model.ErrNotFound
	}
	s := e.snapshot
	if xcpc {
		// Local roster edits and visibility changes can arrive even after a contest.
		s = e.xcpc
		s.Stream = !m.once
	} else if !m.once {
		// Keep legacy pages connected for manual reveal and re-lock.
		startsIn := e.startsIn()
		s.Stream = e.raw != nil && startsIn == 0 && (e.Freeze > 0 || !e.finished() || e.Syncing || e.timer != nil)
		if !e.Paused && !e.Blocked && !e.finished() {
			s.StartsIn = startsIn
			if startsIn == 0 {
				s.PollSeconds = fallbackSeconds // Pages left open across a live upgrade.
			}
		}
	}
	s.Changed = e.changed
	s.Stale = e.Error != ""
	return s, nil
}

func (m *Manager) Create(item model.Settings) (model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.prepare(item)
	if err != nil {
		return model.Event{}, err
	}
	next := append(m.events, e)
	if err = m.save(next); err != nil {
		return model.Event{}, err
	}
	m.events = next
	m.notifyAdmin()
	e.publish()
	m.fetch(e, false)
	return e.status(), nil
}

func (m *Manager) Update(id string, item model.Settings) (model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.find(id)
	if e == nil {
		return model.Event{}, model.ErrNotFound
	}
	if item.URL != e.URL {
		return model.Event{}, errors.New("不可修改已有赛事的 Hydro 地址")
	}
	if item.Mode == "" {
		item.Mode = e.Mode
	}
	if item.Medals == nil {
		item.Medals = e.Medals // Preserve the rule when an older admin page toggles visibility.
	}
	if err := validate(&item); err != nil {
		return model.Event{}, err
	}
	if item.Mode != e.Mode && len(e.names) != 0 {
		return model.Event{}, errors.New("请先移除当前名单，再切换赛事类型")
	}
	previous := e.listing()
	old := e.Settings
	e.Settings = item
	if err := m.save(m.events); err != nil {
		e.Settings = old
		return model.Event{}, err
	}
	e.publish()
	if previous != e.listing() {
		m.publishDirectory()
	}
	m.notifyAdmin()
	if old.Paused && !e.Paused && !m.once && !e.Blocked && !e.finished() && e.startsIn() == 0 {
		// A paused board restored from disk may have no Hydro session yet.
		m.fetch(e, false)
	} else if old.Paused != item.Paused {
		m.schedule(e)
	}
	return e.status(), nil
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.find(id)
	if e == nil {
		return model.ErrNotFound
	}
	next := slices.DeleteFunc(slices.Clone(m.events), func(v *event) bool { return v == e })
	if err := m.save(next); err != nil {
		return err
	}
	m.events = next
	if e.listing().ID != "" {
		m.publishDirectory()
	}
	e.stopTimer()
	m.disconnect(e)
	e.changed.notify()
	m.notifyAdmin()
	if e.cancel != nil {
		e.cancel()
	}
	if err := m.store.Purge(id); err != nil {
		return model.ErrStorage
	}
	return nil
}

var errModeChanged = errors.New("赛事类型已变更，请刷新页面并重新导入名单")

func (m *Manager) Preview(id string, table roster.Table, mode string) (model.Preview, error) {
	index := table.Index(id)
	m.mu.RLock()
	defer m.mu.RUnlock()
	e := m.find(id)
	if e == nil {
		return model.Preview{}, model.ErrNotFound
	}
	if e.Mode != mode {
		return model.Preview{}, errModeChanged
	}
	_, p := e.present(index)
	return p, nil
}

func (m *Manager) SetRoster(id string, table roster.Table, mode string) (model.Event, error) {
	var data []byte
	if len(table) > 0 {
		var err error
		data, err = table.Workbook(mode)
		if err != nil {
			return model.Event{}, model.ErrStorage
		}
	}
	index := table.Index(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.find(id)
	if e == nil {
		return model.Event{}, model.ErrNotFound
	}
	if len(table) > 0 && e.Mode != mode {
		return model.Event{}, errModeChanged
	}
	if m.store == nil || m.store.SaveRoster(e.ID, data) != nil {
		return model.Event{}, model.ErrStorage
	}
	e.names = index
	e.publish()
	m.notifyAdmin()
	return e.status(), nil
}
