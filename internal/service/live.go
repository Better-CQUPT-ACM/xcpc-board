package service

import (
	"context"
	"log"
	"time"

	"xcpc-board/internal/model"
)

const liveLogLimit = 50

type pushBatch struct {
	last  time.Time
	count int
}

// The admin API encodes status copies after releasing the manager lock.
// Keep earlier slices immutable and drop the oldest entry at the limit.
func (m *Manager) logLive(e *event, message string) {
	entries := make([]model.LiveEntry, min(len(e.LiveLog)+1, liveLogLimit))
	entries[0] = model.LiveEntry{At: time.Now().UnixMilli(), Message: message}
	copy(entries[1:], e.LiveLog)
	e.LiveLog = entries
	m.saveMonitor(e)
}

func (m *Manager) saveMonitor(e *event) {
	if m.store != nil && m.store.SaveMonitor(e.ID, e.Monitor) != nil {
		log.Printf("赛事 %s 无法保存连接监控记录", e.ID)
	}
}

// Called with the manager lock held, including on pause, deletion and shutdown.
func (m *Manager) disconnect(e *event) {
	if e.stopWatch != nil {
		e.stopWatch()
		e.stopWatch = nil
		switch {
		case e.Paused:
			m.logLive(e, "已暂停自动同步")
		case e.Blocked:
			m.logLive(e, "同步受阻，已停止连接")
		case e.finished():
			m.logLive(e, "比赛结束，已停止订阅 Hydro 提交")
		}
	}
	e.Live = false
	e.wakeAt, e.verifyAt = time.Time{}, time.Time{}
	e.pendingPush = pushBatch{}
}

func (m *Manager) listen(ctx context.Context, e *event) {
	backoff := time.Second
	connectedBefore := false
	for ctx.Err() == nil {
		// The first signal also arrives on reconnection. Re-read the ordinary
		// scoreboard to cover messages missed during an outage.
		e.watch(ctx, func(isRecord bool) {
			now := time.Now()
			m.mu.Lock()
			defer m.mu.Unlock()
			if ctx.Err() != nil || e.finished() {
				return
			}
			// Notify at most once per burst, then again on publication.
			if !e.Live || e.wakeAt.IsZero() {
				m.notifyAdmin()
			}
			if !e.Live {
				if connectedBefore {
					e.Reconnects++
					m.logLive(e, "已重新连接 Hydro，开始核对榜单")
				} else {
					m.logLive(e, "已连接 Hydro")
				}
				connectedBefore, e.Live = true, true
			}
			if isRecord {
				// A record can arrive before the initial pong. Hydro may
				// broadcast it before committing the contest totals.
				e.LastPushAt, e.pendingPush.last = now.UnixMilli(), now
				e.pendingPush.count++
				e.verifyAt = now.Add(2 * time.Second)
			}
			if e.wakeAt.IsZero() {
				// Fixed window, not a sliding debounce: a busy contest still
				// advances. A signal during a fetch schedules another pass.
				e.wakeAt = now.Add(500 * time.Millisecond)
				m.schedule(e)
			}
		})
		m.mu.Lock()
		if ctx.Err() != nil || e.finished() {
			m.mu.Unlock()
			return
		}
		if e.Live {
			e.Live = false
			m.logLive(e, "Hydro 连接中断，正在重连")
			backoff = time.Second
			m.schedule(e)
			m.notifyAdmin()
		} else if backoff == time.Second {
			m.logLive(e, "暂时无法连接 Hydro，正在重试")
			m.notifyAdmin()
		}
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			backoff = min(30*time.Second, 2*backoff)
		}
	}
}
