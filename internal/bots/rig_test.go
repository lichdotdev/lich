package bots

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/store"
)

// fakes stand in for the relay, the terminal and the window: the boundary a
// bot reaches a session and the person through.
type fakes struct {
	mu        sync.Mutex
	delivered map[string][]string
	busy      map[string]bool
	down      map[string]bool
	final     map[string]string
	events    []string
	notified  []string
	attached  bool
	failSend  bool
}

func (f *fakes) Deliver(id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failSend {
		return os.ErrDeadlineExceeded
	}
	f.delivered[id] = append(f.delivered[id], text)
	return nil
}

func (f *fakes) Deliverable(id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.busy[id], nil
}

func (f *fakes) Lang() prompt.Lang { return prompt.English }

func (f *fakes) Reachable(_ context.Context, o api.SessionIDOptions) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.down[o.ID], nil
}

func (f *fakes) FinalMessage(id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.final[id], true
}

func (f *fakes) Emit(name string, _ any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, name)
}

func (f *fakes) Attached() bool { return f.attached }

func (f *fakes) set(m *map[string]bool, id string, v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	(*m)[id] = v
}

func (f *fakes) sent(id string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.delivered[id]...)
}

type rig struct {
	*Service
	f   *fakes
	db  *store.Service
	now time.Time
}

func newRig(t *testing.T, sessions ...string) *rig {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	t.Setenv("HOME", root)
	if dir, err := os.UserConfigDir(); err != nil || !strings.HasPrefix(dir, root) {
		t.Fatalf("config dir %q is outside the test's temp dir %q (%v)", dir, root, err)
	}
	db, err := store.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: root}); err != nil {
		t.Fatal(err)
	}
	for i, id := range sessions {
		if _, err := db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: "claude", NextSeq: i + 2}); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakes{delivered: map[string][]string{}, busy: map[string]bool{}, down: map[string]bool{}, final: map[string]string{}, attached: true}
	r := &rig{f: f, db: db, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)}
	r.Service = New(db, f, f, f, func(summary, detail string) {
		f.mu.Lock()
		f.notified = append(f.notified, summary+": "+detail)
		f.mu.Unlock()
	}, func(id string) string { return root + "/files/" + id })
	r.Service.now = func() time.Time { return r.now }
	return r
}

func (r *rig) bot(t *testing.T, id string) {
	t.Helper()
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: id, Role: "Team lead"}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) routine(t *testing.T, sessionID string, rt api.Routine) api.Routine {
	t.Helper()
	rt.SessionID = sessionID
	if rt.Name == "" {
		rt.Name = "heartbeat"
	}
	if rt.Prompt == "" {
		rt.Prompt = "look around"
	}
	saved, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func (r *rig) advance(d time.Duration) {
	r.now = r.now.Add(d)
	r.tick()
}

func (r *rig) runs(t *testing.T, id string) []api.RoutineRun {
	t.Helper()
	runs, err := r.Runs(t.Context(), api.BotRunsOptions{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

// turn plays a turn's state reports, ending on final.
func (r *rig) turn(id, final string, end string) {
	r.f.mu.Lock()
	r.f.final[id] = final
	r.f.mu.Unlock()
	r.Observe(id, stateBusy)
	r.Observe(id, end)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}
