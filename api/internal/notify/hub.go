// Package notify delivers live events (new notifications, finished uploads) over WebSockets.
//
// Each API instance keeps its own sockets. Events are published to one Redis pub/sub channel, every
// instance receives them and writes to the sockets it holds for that user — so a user connected to
// instance A still gets an event produced on instance B.
package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/metrics"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/redis/go-redis/v9"
)

const Channel = "bg:live"

type Event struct {
	UserID int64           `json:"userId"`
	Type   string          `json:"type"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type conn struct {
	ws   *websocket.Conn
	send chan []byte
}

type Hub struct {
	rdb   *redis.Client
	mu    sync.RWMutex
	conns map[int64]map[*conn]struct{}
}

func NewHub(rdb *redis.Client) *Hub {
	return &Hub{rdb: rdb, conns: map[int64]map[*conn]struct{}{}}
}

// Publish sends an event to every instance (and so to every socket of that user).
func Publish(ctx context.Context, rdb *redis.Client, userID int64, typ string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	b, err := json.Marshal(Event{UserID: userID, Type: typ, Data: raw})
	if err != nil {
		return err
	}
	return rdb.Publish(ctx, Channel, b).Err()
}

// Run relays pub/sub messages to local sockets until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	sub := h.rdb.Subscribe(ctx, Channel)
	defer sub.Close()
	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var ev Event
			if json.Unmarshal([]byte(msg.Payload), &ev) != nil {
				continue
			}
			h.deliver(ev.UserID, []byte(msg.Payload))
		}
	}
}

func (h *Hub) deliver(userID int64, b []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.conns[userID] {
		select {
		case c.send <- b:
		default: // slow client: drop rather than block everyone
		}
	}
}

func (h *Hub) add(userID int64, c *conn) {
	h.mu.Lock()
	if h.conns[userID] == nil {
		h.conns[userID] = map[*conn]struct{}{}
	}
	h.conns[userID][c] = struct{}{}
	h.mu.Unlock()
	metrics.WSConnections.Inc()
}

func (h *Hub) remove(userID int64, c *conn) {
	h.mu.Lock()
	delete(h.conns[userID], c)
	if len(h.conns[userID]) == 0 {
		delete(h.conns, userID)
	}
	h.mu.Unlock()
	metrics.WSConnections.Dec()
}

// Serve upgrades the request. The client must send {"type":"auth","token":"<access token>"} first;
// tokens never go in the URL, where proxies would log them.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, verify func(string) (int64, error), originPatterns []string) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: originPatterns})
	if err != nil {
		return
	}
	ws.SetReadLimit(4096)
	ctx := r.Context()

	authCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	var hello struct {
		Type  string `json:"type"`
		Token string `json:"token"`
	}
	err = wsjson.Read(authCtx, ws, &hello)
	cancel()
	if err != nil || hello.Type != "auth" {
		ws.Close(websocket.StatusPolicyViolation, "auth required")
		return
	}
	userID, err := verify(hello.Token)
	if err != nil {
		ws.Close(4001, "invalid token")
		return
	}

	c := &conn{ws: ws, send: make(chan []byte, 32)}
	h.add(userID, c)
	defer h.remove(userID, c)
	_ = wsjson.Write(ctx, ws, map[string]string{"type": "ready"})

	// Reader: detects disconnects and lets the client re-authenticate with a fresh token.
	readCtx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		defer stop()
		for {
			var msg struct {
				Type  string `json:"type"`
				Token string `json:"token"`
			}
			if err := wsjson.Read(readCtx, ws, &msg); err != nil {
				return
			}
			if msg.Type == "auth" {
				if id, err := verify(msg.Token); err != nil || id != userID {
					return
				}
			}
		}
	}()

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-readCtx.Done():
			ws.Close(websocket.StatusNormalClosure, "")
			return
		case b := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Write(wctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			cancel()
			if err != nil {
				slog.Debug("ws ping failed", "user", userID)
				return
			}
		}
	}
}
