package events

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/lichdotdev/lich/api"
)

func TestEmitDropsWithoutClient(t *testing.T) {
	hub := New()
	hub.Emit("session-touched", nil) // must not panic
}

func TestObserversSeeEveryEventWithOrWithoutAClient(t *testing.T) {
	hub := New()
	var seen []string
	hub.Observe(func(name string, data any) { seen = append(seen, name+"="+data.(string)) })
	hub.Emit("session-status", "busy")
	hub.Emit("session-title", "x")
	if got := strings.Join(seen, ","); got != "session-status=busy,session-title=x" {
		t.Errorf("observed %q", got)
	}
}

func TestEmitDeliversToConnectedClient(t *testing.T) {
	hub := New()
	server := httptest.NewServer(hub)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()

	waitForAttach(t, hub)
	hub.Emit("session-title", map[string]string{"id": "s1", "label": "x"})

	_, payload, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(payload, &env); err != nil || env.Name != "session-title" {
		t.Fatalf("envelope: %s (%v)", payload, err)
	}
}

func TestEmitDropsDeadClient(t *testing.T) {
	hub := New()
	server := httptest.NewServer(hub)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	waitForAttach(t, hub)
	_ = conn.CloseNow()

	// The write to a dead peer may take one emit to surface; the hub must
	// eventually detach the connection instead of retrying it forever.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		hub.Emit("session-touched", map[string]string{"id": "s1"})
		hub.mu.Lock()
		detached := hub.conn == nil
		hub.mu.Unlock()
		if detached {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("dead client never detached")
}

// TestReplacedClientDoesNotSilenceHub models a second window connecting: a second /events
// socket opens, the hub replaces the first, and the first's read loop then
// drops the connection it was reading. The live client must keep receiving —
// forgetting the replaced connection must not forget the current one. A hub
// that goes silent here never closes the live socket either, so the window
// behind it stays dark with nothing telling it that it was dropped.
func TestReplacedClientDoesNotSilenceHub(t *testing.T) {
	hub := New()
	server := httptest.NewServer(hub)
	defer server.Close()

	swapped, cancelSwap := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelSwap()
	url := "ws" + strings.TrimPrefix(server.URL, "http")

	first, _, err := websocket.Dial(swapped, url, nil)
	if err != nil {
		t.Fatalf("dial first: %v", err)
	}
	defer first.CloseNow()
	waitForAttach(t, hub)
	hub.mu.Lock()
	replaced := hub.conn
	hub.mu.Unlock()

	second, _, err := websocket.Dial(swapped, url, nil)
	if err != nil {
		t.Fatalf("dial second: %v", err)
	}
	defer second.CloseNow()

	// attach swaps the hub's connection before it closes the one it replaced,
	// so the first client's read failing proves the second one is already the
	// hub's client. Polling hub.conn would be the worse signal: without the
	// identity guard the read loop nils it out, and the wait would fail on its
	// own before the assertion below ever ran.
	if _, _, err := first.Read(swapped); err == nil {
		t.Fatal("the hub never closed the replaced client")
	}

	// The replaced connection's read loop calls drop on its own the moment it
	// notices attach closed it; calling drop here asserts on that outcome
	// instead of racing the goroutine for it. Under the identity guard the
	// second call is the no-op the first one already was.
	hub.drop(replaced)

	hub.Emit("session-title", map[string]string{"id": "s1", "label": "x"})

	// Its own deadline: sharing the one above would let a slow swap eat this
	// wait's budget and report a silent hub that is merely late.
	delivered, cancelDelivery := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelDelivery()
	_, payload, err := second.Read(delivered)
	if err != nil {
		t.Fatalf("live client received nothing after the replaced one was dropped: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(payload, &env); err != nil || env.Name != "session-title" {
		t.Fatalf("envelope: %s (%v)", payload, err)
	}
}

func waitForAttach(t *testing.T, hub *Hub) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		hub.mu.Lock()
		attached := hub.conn != nil
		hub.mu.Unlock()
		if attached {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("client never attached")
}
func TestAttachedFollowsTheClient(t *testing.T) {
	hub := New()
	if hub.Attached() {
		t.Fatal("Attached with no client ever connected")
	}
	server := httptest.NewServer(hub)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	waitForAttach(t, hub)
	if !hub.Attached() {
		t.Fatal("not Attached with a client connected")
	}
	_ = conn.CloseNow()
	deadline := time.Now().Add(5 * time.Second)
	for hub.Attached() {
		if time.Now().After(deadline) {
			t.Fatal("still Attached after the client closed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// lich waits on Gone after telling the window to close: on Windows an update
// cannot replace lich-native.exe while the window's process still runs.
func TestGoneClosesOnceTheClientLeaves(t *testing.T) {
	hub := New()
	select {
	case <-hub.Gone():
	default:
		t.Fatal("Gone is open with no client ever connected")
	}
	server := httptest.NewServer(hub)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	waitForAttach(t, hub)
	gone := hub.Gone()
	select {
	case <-gone:
		t.Fatal("Gone is closed with a client connected")
	default:
	}
	_ = conn.CloseNow()
	select {
	case <-gone:
	case <-ctx.Done():
		t.Fatal("Gone still open after the client closed")
	}
}

// A window replaced by another one is gone too: whoever waited on it is not
// left waiting on a connection that no longer exists.
func TestGoneClosesWhenAnotherClientTakesOver(t *testing.T) {
	hub := New()
	server := httptest.NewServer(hub)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	first, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer first.CloseNow()
	waitForAttach(t, hub)
	gone := hub.Gone()
	second, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer second.CloseNow()
	select {
	case <-gone:
	case <-ctx.Done():
		t.Fatal("Gone of the replaced client still open")
	}
}

// The replaced window learns why its socket ended: a window that reconnected
// after any drop would take the socket back from the one that replaced it.
func TestReplacedClientIsToldAnotherWindowTookOver(t *testing.T) {
	hub := New()
	server := httptest.NewServer(hub)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	first, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer first.CloseNow()
	waitForAttach(t, hub)
	second, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer second.CloseNow()
	_, _, err = first.Read(ctx)
	if got := websocket.CloseStatus(err); got != websocket.StatusCode(api.WindowReplacedStatus) {
		t.Fatalf("replaced client ended with %v (status %d), want status %d", err, got, api.WindowReplacedStatus)
	}
}
