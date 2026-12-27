package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"xcpc-board/internal/model"
)

const fallbackSeconds = 15

func (e *event) startsIn() int64 {
	return max(0, e.Start-time.Now().Unix())
}

func (e *event) finished() bool {
	return e.End > 0 && time.Now().Unix() >= e.End
}

func (e *event) stopTimer() {
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
}

func (m *Manager) Start(parent context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ctx, m.cancel = context.WithCancel(parent)
	m.changed = make(changeSignal)
	m.publishDirectory()
	for _, e := range m.events {
		if e.Paused || e.finished() {
			continue
		}
		if e.startsIn() > 0 {
			// The cached schedule is sufficient until the opening bell.
			m.schedule(e)
		} else {
			m.fetch(e, false)
		}
	}
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.cancel()
	for _, e := range m.events {
		e.stopTimer()
		// A shutdown may interrupt the current push batch before its log entry.
		if e.pendingPush.count > 0 || e.Syncing && e.LastPushAt != 0 {
			m.saveMonitor(e)
		}
		m.disconnect(e)
	}
	m.mu.Unlock()
	m.workers.Wait()
}

// Before the start only the schedule is visible. Once underway, shorten
// the next interval to sample the freeze boundary and the end of play.
func (e *event) nextSync(now time.Time) time.Time {
	if e.Start > now.Unix() {
		return time.Unix(e.Start, 0)
	}
	interval := fallbackSeconds * time.Second
	if e.Live && e.Error == "" {
		interval = time.Minute
	}
	next := now.Add(interval)
	for _, due := range []time.Time{e.wakeAt, e.verifyAt} {
		if !due.IsZero() && due.Before(next) {
			next = due
		}
	}
	if !e.Unlocked && e.Freeze > now.Unix() && next.After(time.Unix(e.Freeze, 0)) {
		next = time.Unix(e.Freeze, 0)
	}
	if e.End > 0 && next.After(time.Unix(e.End, 0)) {
		return time.Unix(e.End, 0)
	}
	return next
}

func (m *Manager) schedule(e *event) {
	e.stopTimer()
	if m.once || e.Paused || e.Blocked || e.finished() || m.ctx.Err() != nil {
		m.disconnect(e)
		return
	}
	if e.Syncing {
		return
	}
	if e.startsIn() > 0 {
		m.disconnect(e)
	} else if e.watch != nil && e.stopWatch == nil && e.raw != nil && e.Error == "" {
		ctx, cancel := context.WithCancel(m.ctx)
		e.stopWatch = cancel
		m.workers.Go(func() { m.listen(ctx, e) })
	}
	delay := time.Until(e.nextSync(time.Now()))
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if e.timer == timer {
			m.fetch(e, false)
		}
	})
	e.timer = timer
}

func (m *Manager) Sync(id string) (model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.find(id)
	if e == nil {
		return model.Event{}, model.ErrNotFound
	}
	// A click before the deadline cannot authorize a later reveal.
	m.fetch(e, e.finished())
	return e.status(), nil
}

// Called with m.mu held. The network request runs outside the lock. A
// concurrent roster edit is applied to the new result when it arrives.
func (m *Manager) fetch(e *event, allowUnlock bool) {
	if e.Syncing || m.ctx.Err() != nil {
		return
	}
	e.stopTimer()
	started := time.Now()
	// An automatic closing fetch must not download the hidden record pages
	// if Hydro opens its board while this request is in flight.
	hold := !allowUnlock && e.Freeze > 0 && !e.Unlocked && started.Unix() >= e.Freeze
	previousUpdate := e.Updated
	// Only credit pushes received before this fetch. Later records wait
	// for the next batch, even if they arrive before this one publishes.
	push := e.pendingPush
	e.pendingPush = pushBatch{}
	e.wakeAt = time.Time{}
	if !e.verifyAt.After(started) {
		e.verifyAt = time.Time{}
	}
	ctx, cancel := context.WithCancel(m.ctx)
	e.cancel, e.Syncing = cancel, true
	m.workers.Go(func() {
		defer cancel()
		b, err := e.fetch(ctx, !hold)
		m.mu.Lock()
		defer m.mu.Unlock()
		e.Syncing, e.cancel = false, nil
		if ctx.Err() != nil {
			return
		}
		defer m.notifyAdmin()
		defer func() {
			// A request started just before the deadline may still contain
			// pre-finish rows. Always take exactly one closing snapshot.
			if !m.once && !e.Paused && !e.Blocked && started.Unix() < e.End && e.finished() {
				m.disconnect(e)
				m.fetch(e, false)
				return
			}
			m.schedule(e)
		}()
		now := time.Now().Unix()
		frozen := e.Freeze > 0 && !e.Unlocked && now >= e.Freeze
		if err == nil {
			// The closing request may race an unlock on Hydro. Only an
			// explicit post-contest sync may release a previously frozen board.
			if frozen && b.Unlocked && !allowUnlock {
				m.logLive(e, "Hydro 已解榜，等待管理员手动同步")
				return
			}
			err = e.setBoard(b, now)
		}
		unauthorized := errors.Is(err, model.ErrUnauthorized)
		e.Blocked = unauthorized || (errors.Is(err, model.ErrSchedule) && e.startsIn() == 0)
		if err != nil {
			if push.count > 0 {
				m.logLive(e, fmt.Sprintf("收到 %d 条推送，榜单同步失败", push.count))
			}
			e.Error = err.Error()
			e.changed.notify()
			if unauthorized {
				e.Error += "，已停止自动重试"
			}
			log.Printf("赛事 %s 同步失败，%s", e.ID, e.Error)
			// A re-lock or an earlier freeze can invalidate even the last
			// successful snapshot. Keep only the verified schedule in that case.
			if b == nil || b.Unlocked || b.Freeze <= 0 || now < b.Freeze || e.raw == nil {
				return
			}
			if !e.Unlocked && e.Freeze > 0 && e.Freeze <= b.Freeze && e.Start == b.Start {
				return
			}
			b.MatchKeys, b.Players, b.Problems = nil, []model.Player{}, []model.Problem{}
			e.raw, e.Updated = b, now
		} else {
			e.Error = ""
			switch {
			case frozen && b.Unlocked:
				m.logLive(e, "已手动同步解榜成绩")
			case !b.Unlocked && b.Freeze > 0 && now >= b.Freeze && (!frozen || previousUpdate < b.Freeze):
				m.logLive(e, "榜单已封榜，后续提交逐条显示为 Frozen")
			}
		}
		previous := e.listing()
		e.publish()
		if previous != e.listing() {
			m.publishDirectory()
		}
		if err == nil && push.count > 0 {
			delay := time.Since(push.last).Milliseconds()
			e.SyncDelayMs = &delay
			m.logLive(e, fmt.Sprintf("收到 %d 条推送，榜单已同步，用时 %d 毫秒", push.count, delay))
		}
		if m.store != nil && m.store.SaveBoard(b) != nil {
			e.Error = "已同步，但无法将最新榜单保存到本机"
			log.Printf("赛事 %s %s", e.ID, e.Error)
		}
	})
}
