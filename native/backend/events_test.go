package backend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/lichdotdev/lich/api"
)

func clientFor(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return New(Runtime{Port: port, Token: "tok"})
}

// A lich restarted on the same port draws a new token, and refuses the old
// one: /events with 403 from its mount, /ws with 401.
func TestARefusedTokenIsAnotherBackend(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		c := clientFor(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "invalid token", status) })
		if _, _, err := c.Events(t.Context()); !errors.Is(err, ErrOtherBackend) {
			t.Errorf("/events refused with %d: %v, want ErrOtherBackend", status, err)
		}
		if _, _, err := c.Terminal(t.Context(), nil, nil); !errors.Is(err, ErrOtherBackend) {
			t.Errorf("/ws refused with %d: %v, want ErrOtherBackend", status, err)
		}
	}
	c := clientFor(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "busy", http.StatusServiceUnavailable) })
	if _, _, err := c.Events(t.Context()); err == nil || errors.Is(err, ErrOtherBackend) {
		t.Errorf("/events answering 503: %v, want an error that is not ErrOtherBackend", err)
	}
}

func TestEventsReportsWhetherAnotherWindowTookTheSocket(t *testing.T) {
	for _, tc := range []struct {
		name     string
		end      func(*websocket.Conn)
		replaced bool
	}{
		{"replaced", func(c *websocket.Conn) {
			_ = c.Close(websocket.StatusCode(api.WindowReplacedStatus), "another window took over")
		}, true},
		{"closed", func(c *websocket.Conn) { _ = c.Close(websocket.StatusGoingAway, "") }, false},
		{"dropped", func(c *websocket.Conn) { _ = c.CloseNow() }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				tc.end(conn)
			})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			events, replaced, err := c.Events(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for range events {
			}
			if ctx.Err() != nil {
				t.Fatal("the stream never ended")
			}
			if replaced() != tc.replaced {
				t.Errorf("replaced() = %v, want %v", replaced(), tc.replaced)
			}
		})
	}
}
