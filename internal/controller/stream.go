package controller

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"xcpc-board/internal/service"
)

// Only send version hints. Eligibility is rechecked for each notification
// and heartbeat. A nil channel denotes a terminal event.
func stream(c *gin.Context, next func(heartbeat bool) (string, <-chan struct{})) {
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("X-Accel-Buffering", "no")
	rc := http.NewResponseController(c.Writer)
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	heartbeat := false
	for {
		message, changed := next(heartbeat)
		if message != "" {
			// Renew only this stream's write deadline. Slow readers still time out.
			rc.SetWriteDeadline(time.Now().Add(25 * time.Second))
			if _, err := fmt.Fprint(c.Writer, message); err != nil || rc.Flush() != nil {
				return
			}
		}
		if changed == nil {
			return
		}
		select {
		case <-c.Request.Context().Done():
			return
		case <-changed:
			heartbeat = false
		case <-tick.C:
			heartbeat = true
		}
	}
}

func BoardStream(load func(string) (service.Snapshot, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		if _, err := load(id); err != nil {
			failure(c, err)
			return
		}
		var tag string
		var stale bool
		stream(c, func(heartbeat bool) (string, <-chan struct{}) {
			s, err := load(id)
			if err != nil {
				return "event: hidden\ndata: {}\n\n", nil
			}
			if !s.Stream {
				return "event: idle\ndata: {}\n\n", nil
			}
			if !heartbeat && tag == s.ETag && stale == s.Stale {
				return "", s.Changed
			}
			tag, stale = s.ETag, s.Stale
			return fmt.Sprintf("data: {\"tag\":%q,\"stale\":%t}\n\n", tag, stale), s.Changed
		})
	}
}

func (h Controller) AdminStream(c *gin.Context) {
	var last uint64
	stream(c, func(heartbeat bool) (string, <-chan struct{}) {
		if !h.Active(c) {
			return "event: unauthorized\ndata: {}\n\n", nil
		}
		version, changed := h.Boards.AdminVersion()
		if heartbeat && version == last {
			return ": keep-alive\n\n", changed
		}
		last = version
		return fmt.Sprintf("data: %d\n\n", version), changed
	})
}
