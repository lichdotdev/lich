// Package events pushes app events (session status, titles, touched —
// anything the backend pushes to the UI) to the local WebSocket
// client on /events (see docs/native-window.md). While no client is
// connected events are dropped — the window owns the connection, so nobody
// is listening anyway. It is also the delivery channel terminal I/O falls
// back to when the dedicated /ws transport is down.
package events

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/lichdotdev/lich/api"
)

// writeTimeout bounds a send to the local client; a stalled write drops the
// connection instead of blocking every subsequent emit.
const writeTimeout = 5 * time.Second

// Envelope is one pushed event as it crosses the /events socket.
type Envelope struct {
	Name string `json:"name"`
	Data any    `json:"data,omitempty"`
}

type Hub struct {
	mu   sync.Mutex
	conn *websocket.Conn
	// gone is closed once conn leaves: dropped, or replaced by another client.
	gone      chan struct{}
	observers []func(name string, data any)
}

func New() *Hub {
	gone := make(chan struct{})
	close(gone)
	return &Hub{gone: gone}
}

// Observe hands fn every event emitted from now on, a client connected or
// not. fn runs on the emitter's goroutine and must not block.
func (h *Hub) Observe(fn func(name string, data any)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.observers = append(h.observers, fn)
}

// Emit pushes one event to the connected client; without one it is dropped.
func (h *Hub) Emit(name string, data any) {
	h.mu.Lock()
	conn, observers := h.conn, h.observers
	h.mu.Unlock()
	for _, observe := range observers {
		observe(name, data)
	}
	if conn == nil {
		return
	}
	payload, err := json.Marshal(Envelope{Name: name, Data: data})
	if err != nil {
		slog.Warn("events: marshal", "event", name, "err", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
		h.drop(conn)
	}
}

// Gone is closed once the client connected now leaves, and already closed
// with none connected. The client's process ends with its connection, so this
// is how lich waits for the window it told to close.
func (h *Hub) Gone() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.gone
}

// Attached reports whether a client is connected to hear what is emitted.
func (h *Hub) Attached() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conn != nil
}

func (h *Hub) attach(conn *websocket.Conn) {
	h.mu.Lock()
	previous := h.conn
	h.conn = conn
	if previous != nil {
		close(h.gone)
	}
	h.gone = make(chan struct{})
	h.mu.Unlock()
	if previous != nil {
		// Off this goroutine: a graceful close waits for the replaced window's
		// reply before it lets go, and the new window's read loop starts here.
		go func() { _ = previous.Close(websocket.StatusCode(api.WindowReplacedStatus), "another window took over") }()
	}
}

func (h *Hub) drop(conn *websocket.Conn) {
	h.mu.Lock()
	if h.conn == conn {
		h.conn = nil
		close(h.gone)
	}
	h.mu.Unlock()
	_ = conn.CloseNow()
}

// ServeHTTP upgrades /events. One client is expected (the shell); a new
// connection replaces the previous one. The read loop only watches for close.
// Token auth is applied by the transport mount, like every mounted handler.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		slog.Warn("events: accept", "err", err)
		return
	}
	h.attach(conn)
	ctx := context.Background()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			h.drop(conn)
			return
		}
	}
}
