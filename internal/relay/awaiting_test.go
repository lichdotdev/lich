package relay

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// awaitEvents records the awaiting marks the relay announced, in order.
type awaitEvents struct {
	mu   sync.Mutex
	sent []AwaitingEvent
}

func (a *awaitEvents) Emit(name string, data any) {
	if e, ok := data.(AwaitingEvent); ok && name == api.SessionAwaitingEvent.Name {
		a.mu.Lock()
		a.sent = append(a.sent, e)
		a.mu.Unlock()
	}
}

func (a *awaitEvents) last() (AwaitingEvent, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.sent) == 0 {
		return AwaitingEvent{}, false
	}
	return a.sent[len(a.sent)-1], true
}

// awaitOn blocks until the last mark says id waits on want.
func (a *awaitEvents) awaitOn(t *testing.T, id string, want ...string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if e, ok := a.last(); ok && e.ID == id && slices.Equal(e.On, want) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	e, _ := a.last()
	t.Fatalf("last awaiting mark = %+v, want %s on %v", e, id, want)
}

func TestWaitAnnouncesWhoTheCallerIsBlockedOn(t *testing.T) {
	t.Parallel()
	ev := &awaitEvents{}
	svc := newRelay(workspace(), newFakeTerminal("s1", "s2"), ev)
	plant(svc, "t1", "s1", "s2", "docs")

	done := make(chan error, 1)
	go func() {
		_, err := svc.Wait(context.Background(), WaitOptions{Ticket: "t1", WaitSeconds: 5})
		done <- err
	}()
	ev.awaitOn(t, "s1", "s2")
	if _, err := svc.Reply(t.Context(), ReplyOptions{Ticket: "t1", Answer: "green"}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Wait: %v", err)
	}
	ev.awaitOn(t, "s1")
}

func TestCollectAnnouncesEverySessionStillOwing(t *testing.T) {
	t.Parallel()
	ev := &awaitEvents{}
	svc := newRelay(workspace(), newFakeTerminal("s1", "s2", "s3"), ev)
	plant(svc, "t1", "s1", "s2", "docs")
	plant(svc, "t2", "s1", "s3", "api")
	plantPrivate(svc, "t3", "s1", "s4", "tests")

	done := make(chan error, 1)
	go func() {
		_, err := svc.Collect(context.Background(), CollectOptions{From: "s1", WaitSeconds: 5})
		done <- err
	}()
	// The private errand is not one a collect drains, so it is not waited on.
	ev.awaitOn(t, "s1", "s2", "s3")
	if _, err := svc.Reply(t.Context(), ReplyOptions{Ticket: "t1", Answer: "green"}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Collect: %v", err)
	}
	ev.awaitOn(t, "s1")
}

func TestAwaitHoldsATargetUntilTheLastWaitLetsGo(t *testing.T) {
	t.Parallel()
	ev := &awaitEvents{}
	svc := newRelay(workspace(), newFakeTerminal("s1"), ev)

	svc.beginAwait("s1", []string{"s2"})
	svc.beginAwait("s1", []string{"s2", "s3"})
	ev.awaitOn(t, "s1", "s2", "s3")
	svc.endAwait("s1", []string{"s2", "s3"})
	ev.awaitOn(t, "s1", "s2")
	svc.endAwait("s1", []string{"s2"})
	ev.awaitOn(t, "s1")
	if len(svc.awaiting.on) != 0 {
		t.Errorf("awaiting kept %v after every wait let go", svc.awaiting.on)
	}
}

func TestAwaitAnnouncesNothingWithoutACallerSession(t *testing.T) {
	t.Parallel()
	ev := &awaitEvents{}
	svc := newRelay(workspace(), newFakeTerminal("s1"), ev)
	svc.beginAwait("", []string{"s2"})
	svc.beginAwait("s1", nil)
	if _, ok := ev.last(); ok {
		t.Errorf("announced %+v for a wait with no caller or no target", ev.sent)
	}
}

// wakeCollectors wakes fromID's collects with nothing for them, and returns
// once one has gone back to waiting.
func wakeCollectors(t *testing.T, svc *Service, fromID string) {
	t.Helper()
	svc.mu.Lock()
	woken := svc.collectors[fromID]
	for _, ch := range woken {
		ch <- struct{}{}
	}
	svc.mu.Unlock()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		svc.mu.Lock()
		back := len(svc.collectors[fromID]) > 0 && !slices.Contains(woken, svc.collectors[fromID][0])
		svc.mu.Unlock()
		if back {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the collect never went back to waiting")
}

// A collect woken with nothing for it goes back to waiting without the
// window hearing the wait end and start again, and a new errand opened
// meanwhile joins the set the same way.
func TestCollectWokenForNothingKeepsItsWaitUnbroken(t *testing.T) {
	t.Parallel()
	ev := &awaitEvents{}
	svc := newRelay(workspace(), newFakeTerminal("s1", "s2", "s3", "s4"), ev)
	plant(svc, "t1", "s1", "s2", "docs")
	plant(svc, "t2", "s1", "s3", "api")

	done := make(chan error, 1)
	go func() {
		_, err := svc.Collect(context.Background(), CollectOptions{From: "s1", WaitSeconds: 5})
		done <- err
	}()
	ev.awaitOn(t, "s1", "s2", "s3")
	wakeCollectors(t, svc, "s1")
	plant(svc, "t3", "s1", "s4", "tests")
	wakeCollectors(t, svc, "s1")
	ev.awaitOn(t, "s1", "s2", "s3", "s4")
	if _, err := svc.Reply(t.Context(), ReplyOptions{Ticket: "t1", Answer: "green"}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Collect: %v", err)
	}
	ev.awaitOn(t, "s1")

	ev.mu.Lock()
	defer ev.mu.Unlock()
	want := [][]string{{"s2", "s3"}, {"s2", "s3", "s4"}, {"s2", "s3", "s4"}, {}}
	if len(ev.sent) != len(want) {
		t.Fatalf("announced %+v, want %v", ev.sent, want)
	}
	for i, e := range ev.sent {
		if !slices.Equal(e.On, want[i]) {
			t.Errorf("mark %d = %v, want %v", i, e.On, want[i])
		}
	}
}
