package hydro

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// Watch connects only after Fetch has verified the contest and its domain.
// Hydro replies to a text "ping" after installing its record/change listener.
// The first signal closes the gap between the snapshot and the subscription.
// Never forward, log or persist administrator record payloads.
func (h *Client) Watch(ctx context.Context, signal func(isRecord bool)) error {
	reconnecting := h.watched.Swap(true)
	u := *h.boardURL
	origin := u.Scheme + "://" + u.Host
	u.Scheme = "wss"
	if h.boardURL.Scheme == "http" {
		u.Scheme = "ws" // serverURL permits HTTP only on loopback.
	}
	u.Path = strings.TrimSuffix(u.Path, "/contest/"+h.contestID+"/scoreboard") + "/record-conn"
	u.RawQuery = url.Values{"domainId": {h.domain}, "tid": {h.contestID}, "noTemplate": {"true"}}.Encode()
	dialer := websocket.Dialer{
		Jar: h.http.Jar, Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 10 * time.Second,
	}
	conn, res, err := dialer.DialContext(ctx, u.String(), http.Header{"Origin": {origin}})
	if err != nil {
		if res != nil {
			res.Body.Close()
		}
		return errors.New("Hydro 长连接握手失败")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetReadLimit(8 << 20)
	send := func(text string) error {
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, []byte(text))
	}
	if err := send("ping"); err != nil {
		return err
	}
	ready := false
	for {
		timeout := 75 * time.Second // Hydro sends a text ping after 40s of inactivity.
		if !ready {
			timeout = 10 * time.Second
		}
		conn.SetReadDeadline(time.Now().Add(timeout))
		_, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		isRecord := false
		switch string(data) {
		case "ping":
			if err := send("pong"); err != nil {
				return err
			}
			continue
		case "pong":
			if ready {
				continue
			}
		default:
			var msg struct {
				Error json.RawMessage
				Rdoc  struct{ DomainID, Contest string }
			}
			if json.Unmarshal(data, &msg) != nil || len(msg.Error) != 0 {
				return errors.New("Hydro 未接受提交订阅")
			}
			if msg.Rdoc.DomainID != h.domain || msg.Rdoc.Contest != h.contestID {
				continue
			}
			isRecord = true
		}
		if !ready && reconnecting {
			// Rejudging an old attempt can leave the cell's last ID unchanged.
			h.reconcile.Store(true)
		}
		ready = true
		signal(isRecord)
	}
}
