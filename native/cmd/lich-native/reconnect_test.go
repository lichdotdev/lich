package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

var errDown = errors.New("down")

func TestRetryStopsOnceATryHolds(t *testing.T) {
	tries := 0
	err := backoff{first: time.Millisecond, most: 2 * time.Millisecond, giveUp: 5 * time.Second}.retry(t.Context(), func() error {
		if tries++; tries < 4 {
			return errDown
		}
		return nil
	})
	if err != nil || tries != 4 {
		t.Errorf("retry = %v after %d tries, want nil after 4", err, tries)
	}
}

// A lich that refuses the token is another lich: trying again never helps.
func TestRetryStopsAtAnotherBackend(t *testing.T) {
	tries := 0
	refused := errors.Join(backend.ErrOtherBackend, errDown)
	err := backoff{first: time.Millisecond, most: time.Millisecond, giveUp: 5 * time.Second}.retry(t.Context(), func() error {
		tries++
		return refused
	})
	if !errors.Is(err, backend.ErrOtherBackend) || tries != 1 {
		t.Errorf("retry = %v after %d tries, want ErrOtherBackend after 1", err, tries)
	}
}

func TestRetryGivesUpAfterItsBound(t *testing.T) {
	const giveUp = 30 * time.Millisecond
	tries := 0
	start := time.Now()
	err := backoff{first: time.Millisecond, most: 8 * time.Millisecond, giveUp: giveUp}.retry(t.Context(), func() error {
		tries++
		return errDown
	})
	if !errors.Is(err, errDown) {
		t.Errorf("retry = %v, want the last try's error", err)
	}
	if tries < 2 {
		t.Errorf("gave up after %d tries, want it to wait and try again inside the bound", tries)
	}
	if took := time.Since(start); took > giveUp+time.Second {
		t.Errorf("gave up after %v, want about %v", took, giveUp)
	}
}

func TestRetryEndsWithTheWindow(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	err := backoff{first: time.Hour, most: time.Hour, giveUp: 2 * time.Hour}.retry(ctx, func() error {
		cancel()
		return errDown
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("retry = %v, want context.Canceled", err)
	}
}

// flakyBackend is a gateBackend whose /events each end when told, and that
// can refuse the next ones with a status, the way a restarted lich refuses an
// old token.
type flakyBackend struct {
	*gateBackend
	ends     chan websocket.StatusCode // 0 drops the socket with no close frame
	refuse   atomic.Int32              // the status the next /events answer with, 0 for none
	accepted atomic.Int32
	refused  atomic.Int32
}

func newReconnectWindow(t *testing.T) (*window, *flakyBackend, context.CancelFunc) {
	t.Helper()
	gate := &gateBackend{calls: make(chan string, 64), answer: map[string]any{}, dropEvents: make(chan struct{}),
		state: []backend.Project{{ID: "p", Name: "repo", Path: "/repo"}}}
	b := &flakyBackend{gateBackend: gate, ends: make(chan websocket.StatusCode, 1)}
	gate.srv = httptest.NewServer(http.HandlerFunc(b.serve))
	t.Cleanup(gate.srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	u := windowOn(ctx, gate)
	u.reconnect = backoff{first: time.Millisecond, most: 4 * time.Millisecond, giveUp: 5 * time.Second}
	return u, b, cancel
}

func (b *flakyBackend) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/events":
		if status := b.refuse.Load(); status != 0 {
			b.refused.Add(1)
			http.Error(w, "refused", int(status))
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		b.accepted.Add(1)
		gone := conn.CloseRead(r.Context())
		select {
		case code := <-b.ends:
			if code == 0 {
				conn.CloseNow()
				return
			}
			_ = conn.Close(code, "")
		case <-gone.Done():
		}
	case "/ws":
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		<-conn.CloseRead(r.Context()).Done()
	default:
		b.gateBackend.serve(w, r)
	}
}

// attached starts u on b as connect does, and returns when stayAttached does.
func (b *flakyBackend) attached(t *testing.T, u *window) <-chan struct{} {
	t.Helper()
	s, err := u.dial()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.stayAttached(s)
	}()
	waitFor(t, "the window attached", func() bool { return b.accepted.Load() == 1 })
	return done
}

// A drop is attached again, and what /events carried meanwhile read again:
// the projects and each session's turn, as on the first connect.
func TestADroppedBackendIsAttachedAgainAndReadAgain(t *testing.T) {
	u, b, cancel := newReconnectWindow(t)
	defer cancel()
	b.attached(t, u)
	b.ends <- 0
	b.await(t, api.StoreLoadState.Name)
	b.await(t, api.TerminalTurnStates.Name)
	waitFor(t, "the window attached again", func() bool { return b.accepted.Load() == 2 && !u.model.detached() })
	if u.model.connectionLost() {
		t.Error("the window gave lich up after a drop it recovered from")
	}
}

// Drops keep being recovered from, a tunnel that blips more than once.
func TestEveryDropIsRecoveredFrom(t *testing.T) {
	u, b, cancel := newReconnectWindow(t)
	defer cancel()
	b.attached(t, u)
	for want := int32(2); want <= 4; want++ {
		b.ends <- websocket.StatusGoingAway
		waitFor(t, "the window attached again", func() bool { return b.accepted.Load() == want && !u.model.detached() })
	}
}

// Another window took the socket: taking it back would have the two windows
// take it from each other for good.
func TestAWindowAnotherOneReplacedIsLost(t *testing.T) {
	u, b, cancel := newReconnectWindow(t)
	defer cancel()
	done := b.attached(t, u)
	b.ends <- websocket.StatusCode(api.WindowReplacedStatus)
	<-done
	if !u.model.connectionLost() {
		t.Error("a window another one replaced is not lost")
	}
	if n := b.accepted.Load() + b.refused.Load(); n != 1 {
		t.Errorf("the replaced window dialed /events %d times, want only its first", n)
	}
}

// A lich restarted on the port refuses the old window's token: the window
// never attaches to it, and stops at the first refusal.
func TestAWindowNeverAttachesToAnotherLich(t *testing.T) {
	for _, status := range []int32{http.StatusForbidden, http.StatusUnauthorized} {
		u, b, cancel := newReconnectWindow(t)
		done := b.attached(t, u)
		b.refuse.Store(status)
		b.ends <- 0
		<-done
		if !u.model.connectionLost() {
			t.Errorf("%d: the window is not lost on a lich that refuses its token", status)
		}
		if n := b.refused.Load(); n != 1 {
			t.Errorf("%d: tried the other lich %d times, want 1", status, n)
		}
		cancel()
	}
}

func TestTheWindowGivesUpOnALichThatStaysAway(t *testing.T) {
	u, b, cancel := newReconnectWindow(t)
	defer cancel()
	u.reconnect.giveUp = 30 * time.Millisecond
	done := b.attached(t, u)
	b.refuse.Store(http.StatusServiceUnavailable)
	b.ends <- 0
	<-done
	if !u.model.connectionLost() {
		t.Error("the window never gave up on a lich that stayed away")
	}
	if n := b.refused.Load(); n < 2 {
		t.Errorf("tried %d times before giving up, want it to try again", n)
	}
}

func TestTheWindowClosingIsNoDrop(t *testing.T) {
	u, b, cancel := newReconnectWindow(t)
	done := b.attached(t, u)
	cancel()
	<-done
	if u.model.detached() {
		t.Error("the window closing itself detached it from lich")
	}
	if n := b.accepted.Load() + b.refused.Load(); n != 1 {
		t.Errorf("a closing window dialed /events %d times, want only its first", n)
	}
}

// replayBackend answers terminal.Replay with coming and reports every /ws
// frame the window sends.
func replayBackend(t *testing.T, coming *atomic.Bool) (*terminals, <-chan []byte) {
	t.Helper()
	frames := make(chan []byte, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/rpc/") {
			_ = json.NewEncoder(w).Encode(coming.Load())
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			frames <- data
		}
	}))
	t.Cleanup(srv.Close)
	client := clientOf(srv)
	stream, _, err := client.Terminal(t.Context(), func(string, []byte) {}, func(string, []byte) {})
	if err != nil {
		t.Fatal(err)
	}
	return &terminals{client: client, stream: stream, byID: map[string]*termView{}, invalidate: func() {}}, frames
}

// cursorReport asks the terminal where its cursor is and returns the answer
// the session got.
func cursorReport(t *testing.T, ts *terminals, frames <-chan []byte) string {
	t.Helper()
	ts.onOutput("s", []byte("\x1b[6n"))
	select {
	case got := <-frames:
		return string(got)
	case <-time.After(5 * time.Second):
		t.Fatal("the cursor query was never answered")
		return ""
	}
}

// Output written while the window was away is lost, so a reconnected terminal
// starts over from its session's tail, on a cleared screen.
func TestAReseededTerminalShowsOnlyTheNewTail(t *testing.T) {
	var coming atomic.Bool
	coming.Store(true)
	ts, frames := replayBackend(t, &coming)
	tv := &termView{id: "s", r: fixedCells{}}
	if err := ts.attach(t.Context(), tv, 80, 24); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tv.vt.Close)
	ts.onReplay("s", []byte("a\r\nb\r\nc\r\n"))

	ts.reseed(t.Context(), "")
	ts.onOutput("s", []byte("already in the new tail\r\n"))
	ts.onReplay("s", []byte("x\r\n"))
	if got, want := cursorReport(t, ts, frames), "\x01s\x1b[2;1R"; got != want {
		t.Errorf("after reseeding the cursor is at %q, want %q: the tail on a cleared screen", got, want)
	}
}

// A session with no tail left (its process is gone) keeps what its terminal
// shows: there is nothing to replace it with.
func TestATerminalWithNoTailKeepsItsScreen(t *testing.T) {
	var coming atomic.Bool
	coming.Store(true)
	ts, frames := replayBackend(t, &coming)
	tv := &termView{id: "s", r: fixedCells{}}
	if err := ts.attach(t.Context(), tv, 80, 24); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tv.vt.Close)
	ts.onReplay("s", []byte("a\r\nb\r\nc\r\n"))

	coming.Store(false)
	ts.reseed(t.Context(), "")
	if got, want := cursorReport(t, ts, frames), "\x01s\x1b[4;1R"; got != want {
		t.Errorf("after reseeding with no tail the cursor is at %q, want %q: the screen kept", got, want)
	}
}
