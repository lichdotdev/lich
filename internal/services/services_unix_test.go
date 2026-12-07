//go:build !windows

package services

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/terminal"
)

// memStore is the services' store in memory, over projects that exist only
// when listed.
type memStore struct {
	mu       sync.Mutex
	projects map[string]string
	closed   map[string]bool
	configs  []api.ServiceConfig
	settings map[string]string
}

func (m *memStore) GetSetting(_ context.Context, opts api.GetSettingOptions) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings[opts.Key], nil
}

func (m *memStore) SetSetting(_ context.Context, opts api.SetSettingOptions) (api.None, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings[opts.Key] = opts.Value
	return api.None{}, nil
}

func (m *memStore) Services() ([]api.ServiceConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.configs), nil
}

func (m *memStore) SaveService(c api.ServiceConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.configs {
		if m.configs[i].ID == c.ID {
			m.configs[i] = c
			return nil
		}
	}
	m.configs = append(m.configs, c)
	return nil
}

func (m *memStore) DeleteService(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.configs = slices.DeleteFunc(m.configs, func(c api.ServiceConfig) bool { return c.ID == id })
	return nil
}

func (m *memStore) ProjectName(id string) string {
	if m.projects[id] == "" {
		return ""
	}
	return id + "-name"
}

func (m *memStore) ProjectPath(id string) string { return m.projects[id] }

func (m *memStore) ProjectOpen(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.projects[id] != "" && !m.closed[id]
}

func (m *memStore) setClosed(id string, closed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed[id] = closed
}

// termStore is the terminal's store for a PTY that only runs services: the
// project path is all StartService reads, and any other call panics on the
// nil interface, which is the test failing loudly.
type termStore struct{ terminal.Store }

func (termStore) ProjectPath(string) string { return "" }

type emitted struct {
	mu   sync.Mutex
	last []api.Service
	n    int
}

func (e *emitted) emit(name string, data any) {
	if name != api.ServicesEvent.Name {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.last, _ = data.([]api.Service)
	e.n++
}

func newTestServices(t *testing.T) (*Service, *memStore, *emitted) {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	st := &memStore{projects: map[string]string{"p1": t.TempDir(), "p2": t.TempDir()}, closed: map[string]bool{}, settings: map[string]string{}}
	em := &emitted{}
	svc := New(st, terminal.New(termStore{}, nil, events.New()), em.emit)
	t.Cleanup(func() { svc.Shutdown(time.Second) })
	return svc, st, em
}

func save(t *testing.T, svc *Service, project, name, command string, withLich bool) api.Service {
	t.Helper()
	v, err := svc.Save(context.Background(), api.SaveServiceOptions{ProjectID: project, Name: name, Command: command, StartWithLich: withLich})
	if err != nil {
		t.Fatalf("Save %s: %v", name, err)
	}
	return v
}

func stateOf(t *testing.T, svc *Service, id string) api.Service {
	t.Helper()
	list, err := svc.List(context.Background(), api.None{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("service %s is not listed", id)
	return api.Service{}
}

func waitState(t *testing.T, svc *Service, id, state string) api.Service {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if v := stateOf(t, svc, id); v.State == state {
			return v
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("service %s never became %s, is %s", id, state, stateOf(t, svc, id).State)
	return api.Service{}
}

func TestSaveValidatesAndAnnounces(t *testing.T) {
	svc, _, em := newTestServices(t)
	v := save(t, svc, "p1", "  tailscale ", " docker compose up tailscale ", true)
	if v.ID == "" || v.Name != "tailscale" || v.Command != "docker compose up tailscale" || v.State != api.ServiceStopped {
		t.Errorf("saved = %+v", v)
	}
	if v.ProjectName != "p1-name" || v.Terminal != "service-"+v.ID {
		t.Errorf("saved view = %+v", v)
	}
	if em.n != 1 || len(em.last) != 1 {
		t.Errorf("announced %d times with %d services", em.n, len(em.last))
	}
	bad := []api.SaveServiceOptions{
		{ProjectID: "p1", Name: " ", Command: "x"},
		{ProjectID: "p1", Name: "web", Command: " "},
		{ProjectID: "nope", Name: "web", Command: "x"},
		{ProjectID: "p1", Name: "TailScale", Command: "x"},
		{ID: v.ID, ProjectID: "p2", Name: "moved", Command: "x"},
	}
	for _, opts := range bad {
		if _, err := svc.Save(context.Background(), opts); err == nil {
			t.Errorf("Save(%+v) succeeded", opts)
		}
	}
	if _, err := svc.Save(context.Background(), api.SaveServiceOptions{ProjectID: "p2", Name: "tailscale", Command: "x"}); err != nil {
		t.Errorf("the same name in another project: %v", err)
	}
	if _, err := svc.Save(context.Background(), api.SaveServiceOptions{ID: v.ID, ProjectID: "p1", Name: "tailscale", Command: "y"}); err != nil {
		t.Errorf("an edit keeping its own name: %v", err)
	}
}

func TestAServiceThatExitsStopsOrFails(t *testing.T) {
	svc, _, _ := newTestServices(t)
	ok := save(t, svc, "p1", "ok", "echo done", false)
	bad := save(t, svc, "p1", "bad", "echo broken; exit 3", false)
	for _, id := range []string{ok.ID, bad.ID} {
		if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	got := waitState(t, svc, ok.ID, api.ServiceStopped)
	if got.ExitCode == nil || *got.ExitCode != 0 || got.StartedAt == 0 || got.StoppedAt < got.StartedAt {
		t.Errorf("clean exit = %+v", got)
	}
	failed := waitState(t, svc, bad.ID, api.ServiceFailed)
	if failed.ExitCode == nil || *failed.ExitCode != 3 {
		t.Errorf("failed exit = %+v", failed)
	}
	out, _ := svc.Output(context.Background(), api.ServiceIDOptions{ID: bad.ID})
	if !strings.Contains(string(out), "broken") {
		t.Errorf("Output = %q, want what the run printed", out)
	}
}

func TestStopIsAStopWhateverTheExitCode(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "sleeper", "sleep 30", false)
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, v.ID, api.ServiceRunning)
	if out, _ := svc.Output(context.Background(), api.ServiceIDOptions{ID: v.ID}); out != nil {
		t.Errorf("Output while running = %q", out)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := svc.Stop(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, v.ID, api.ServiceStopped)
}

func TestForceStopEndsACommandThatIgnoresStop(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "stubborn", "trap '' INT TERM; while :; do sleep 1; done", false)
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	_, _ = svc.Stop(context.Background(), api.ServiceIDOptions{ID: v.ID})
	waitState(t, svc, v.ID, api.ServiceStopping)
	if _, err := svc.ForceStop(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	if got := waitState(t, svc, v.ID, api.ServiceStopped); got.ExitCode != nil {
		t.Errorf("a killed run has exit code %d", *got.ExitCode)
	}
}

func TestRestartRunsAgain(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "sleeper", "sleep 30", false)
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	first := waitState(t, svc, v.ID, api.ServiceRunning)
	time.Sleep(200 * time.Millisecond)
	if _, err := svc.Restart(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if got := stateOf(t, svc, v.ID); got.State == api.ServiceRunning && got.StartedAt > first.StartedAt {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("never ran again: %+v", stateOf(t, svc, v.ID))
}

func TestDeleteRefusesARunningService(t *testing.T) {
	svc, st, _ := newTestServices(t)
	v := save(t, svc, "p1", "sleeper", "sleep 30", false)
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Delete(context.Background(), api.ServiceIDOptions{ID: v.ID}); err == nil {
		t.Error("a running service was deleted")
	}
	time.Sleep(200 * time.Millisecond)
	_, _ = svc.Stop(context.Background(), api.ServiceIDOptions{ID: v.ID})
	waitState(t, svc, v.ID, api.ServiceStopped)
	if _, err := svc.Delete(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	if configs, _ := st.Services(); len(configs) != 0 {
		t.Errorf("left %+v", configs)
	}
}

func TestBootStartsOnlyThoseSavedToStartWithLich(t *testing.T) {
	svc, _, _ := newTestServices(t)
	auto := save(t, svc, "p1", "auto", "sleep 30", true)
	manual := save(t, svc, "p1", "manual", "sleep 30", false)
	svc.Boot()
	waitState(t, svc, auto.ID, api.ServiceRunning)
	if got := stateOf(t, svc, manual.ID).State; got != api.ServiceStopped {
		t.Errorf("manual service is %s after boot", got)
	}
	if running := svc.Running(); len(running) != 1 || running[0].ID != auto.ID {
		t.Errorf("Running() = %+v", running)
	}
}

func start(t *testing.T, svc *Service, id string) {
	t.Helper()
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: id}); err != nil {
		t.Fatalf("Start %s: %v", id, err)
	}
	waitState(t, svc, id, api.ServiceRunning)
}

// successor is the lich after a restart: the same database, nothing running.
func successor(t *testing.T, st *memStore) *Service {
	t.Helper()
	next := New(st, terminal.New(termStore{}, nil, events.New()), (&emitted{}).emit)
	t.Cleanup(func() { next.Shutdown(time.Second) })
	return next
}

func TestRestartBringsBackWhatWasRunning(t *testing.T) {
	svc, st, _ := newTestServices(t)
	manual := save(t, svc, "p1", "manual", "sleep 30", false)
	idle := save(t, svc, "p1", "idle", "sleep 30", false)
	start(t, svc, manual.ID)
	svc.ShutdownForRestart(time.Second)

	next := successor(t, st)
	next.BootAfterRestart(10 * time.Second)
	waitState(t, next, manual.ID, api.ServiceRunning)
	if got := stateOf(t, next, idle.ID).State; got != api.ServiceStopped {
		t.Errorf("service never started by hand is %s after the restart", got)
	}
	if got := st.settings[restartRunningKey]; got != "" {
		t.Errorf("record left after the boot that read it: %q", got)
	}
}

func TestRestartWaitsForTheOutgoingLichToStopItsServices(t *testing.T) {
	svc, st, _ := newTestServices(t)
	manual := save(t, svc, "p1", "manual", "sleep 30", false)
	auto := save(t, svc, "p1", "auto", "sleep 30", true)
	start(t, svc, manual.ID)

	next := successor(t, st)
	next.BootAfterRestart(10 * time.Second)
	time.Sleep(100 * time.Millisecond)
	for _, id := range []string{manual.ID, auto.ID} {
		if got := stateOf(t, next, id).State; got != api.ServiceStopped {
			t.Errorf("%s is %s while the outgoing lich is still stopping it", id, got)
		}
	}

	svc.ShutdownForRestart(time.Second)
	waitState(t, next, manual.ID, api.ServiceRunning)
	waitState(t, next, auto.ID, api.ServiceRunning)
}

func TestPlainLaunchIgnoresAndConsumesARestartRecord(t *testing.T) {
	svc, st, _ := newTestServices(t)
	manual := save(t, svc, "p1", "manual", "sleep 30", false)
	start(t, svc, manual.ID)
	svc.ShutdownForRestart(time.Second)

	next := successor(t, st)
	next.Boot()
	time.Sleep(100 * time.Millisecond)
	if got := stateOf(t, next, manual.ID).State; got != api.ServiceStopped {
		t.Errorf("plain launch started the recorded service: %s", got)
	}
	if got := st.settings[restartRunningKey]; got != "" {
		t.Errorf("record survived a plain launch: %q", got)
	}
}

func TestRestartSkipsADeletedServiceAndAClosedProject(t *testing.T) {
	svc, st, _ := newTestServices(t)
	deleted := save(t, svc, "p1", "deleted", "sleep 30", false)
	kept := save(t, svc, "p1", "kept", "sleep 30", false)
	closed := save(t, svc, "p2", "closed", "sleep 30", false)
	for _, id := range []string{deleted.ID, kept.ID, closed.ID} {
		start(t, svc, id)
	}
	svc.ShutdownForRestart(time.Second)
	if _, err := svc.Delete(context.Background(), api.ServiceIDOptions{ID: deleted.ID}); err != nil {
		t.Fatal(err)
	}
	st.setClosed("p2", true)

	next := successor(t, st)
	next.BootAfterRestart(10 * time.Second)
	waitState(t, next, kept.ID, api.ServiceRunning)
	if got := stateOf(t, next, closed.ID).State; got != api.ServiceStopped {
		t.Errorf("service of a closed project is %s", got)
	}
	if running := next.Running(); len(running) != 1 {
		t.Errorf("Running() = %+v", running)
	}
}

func TestRestartLeavesDownAServiceAlreadyStopping(t *testing.T) {
	svc, st, _ := newTestServices(t)
	stubborn := save(t, svc, "p1", "stubborn", "trap '' INT; sleep 30", false)
	start(t, svc, stubborn.ID)
	if _, err := svc.Stop(context.Background(), api.ServiceIDOptions{ID: stubborn.ID}); err != nil {
		t.Fatal(err)
	}
	svc.ShutdownForRestart(100 * time.Millisecond)

	next := successor(t, st)
	next.BootAfterRestart(10 * time.Second)
	time.Sleep(100 * time.Millisecond)
	if got := stateOf(t, next, stubborn.ID).State; got != api.ServiceStopped {
		t.Errorf("a service the user was stopping came back: %s", got)
	}
}

func TestRestartStartsThoseSavedToStartWithLichWhenNoRecordArrives(t *testing.T) {
	svc, st, _ := newTestServices(t)
	auto := save(t, svc, "p1", "auto", "sleep 30", true)

	next := successor(t, st)
	next.BootAfterRestart(50 * time.Millisecond)
	waitState(t, next, auto.ID, api.ServiceRunning)
}

func TestStartAllAndStopAllStayInTheirProject(t *testing.T) {
	svc, _, _ := newTestServices(t)
	a := save(t, svc, "p1", "a", "sleep 30", false)
	b := save(t, svc, "p1", "b", "sleep 30", false)
	other := save(t, svc, "p2", "c", "sleep 30", false)
	if _, err := svc.StartAll(context.Background(), api.ProjectIDOptions{ID: "p1"}); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, a.ID, api.ServiceRunning)
	waitState(t, svc, b.ID, api.ServiceRunning)
	if got := stateOf(t, svc, other.ID).State; got != api.ServiceStopped {
		t.Errorf("p2's service is %s", got)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := svc.StopAll(context.Background(), api.ProjectIDOptions{ID: "p1"}); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, a.ID, api.ServiceStopped)
	waitState(t, svc, b.ID, api.ServiceStopped)
}

func TestShutdownKillsWhatOutstaysTheGrace(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "stubborn", "trap '' INT TERM; while :; do sleep 1; done", false)
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	svc.Shutdown(300 * time.Millisecond)
	if running := svc.Running(); len(running) != 0 {
		t.Errorf("still running after Shutdown: %+v", running)
	}
}

func TestAStartThatCannotSpawnFailsWithTheReason(t *testing.T) {
	svc, st, _ := newTestServices(t)
	v := save(t, svc, "p1", "web", "true", false)
	st.projects["p1"] = "/nonexistent/lich-test-dir"
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err == nil {
		t.Fatal("a start in a missing directory succeeded")
	}
	got := stateOf(t, svc, v.ID)
	if got.State != api.ServiceFailed {
		t.Errorf("state = %s", got.State)
	}
	if out, _ := svc.Output(context.Background(), api.ServiceIDOptions{ID: v.ID}); len(out) == 0 {
		t.Error("the failed start left nothing on the console")
	}
}

func TestBootLeavesClosedProjectsDown(t *testing.T) {
	svc, st, _ := newTestServices(t)
	open := save(t, svc, "p1", "open", "sleep 30", true)
	shut := save(t, svc, "p2", "shut", "sleep 30", true)
	st.setClosed("p2", true)
	svc.Boot()
	waitState(t, svc, open.ID, api.ServiceRunning)
	if got := stateOf(t, svc, shut.ID).State; got != api.ServiceStopped {
		t.Errorf("a closed project's service is %s after boot", got)
	}
}

func TestAServiceLivesAsLongAsItsProjectsTab(t *testing.T) {
	svc, st, _ := newTestServices(t)
	auto := save(t, svc, "p1", "auto", "sleep 30", true)
	manual := save(t, svc, "p1", "manual", "sleep 30", false)
	other := save(t, svc, "p2", "other", "sleep 30", false)
	for _, id := range []string{auto.ID, manual.ID, other.ID} {
		if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: id}); err != nil {
			t.Fatal(err)
		}
		waitState(t, svc, id, api.ServiceRunning)
	}
	time.Sleep(200 * time.Millisecond)
	st.setClosed("p1", true)
	svc.ProjectChanged(api.ProjectClosedEvent.Name, api.ProjectClosed{ID: "p1"})
	waitState(t, svc, auto.ID, api.ServiceStopped)
	waitState(t, svc, manual.ID, api.ServiceStopped)
	if got := stateOf(t, svc, other.ID).State; got != api.ServiceRunning {
		t.Errorf("another project's service is %s", got)
	}
	st.setClosed("p1", false)
	svc.ProjectChanged(api.ProjectAddedEvent.Name, api.ProjectAdded{ID: "p1"})
	waitState(t, svc, auto.ID, api.ServiceRunning)
	if got := stateOf(t, svc, manual.ID).State; got != api.ServiceStopped {
		t.Errorf("a service started by hand came back with its project: %s", got)
	}
}

func TestClosingAProjectKillsWhatOutstaysTheGrace(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "stubborn", "trap '' INT TERM; while :; do sleep 1; done", false)
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	svc.stopProject("p1", 300*time.Millisecond)
	if got := stateOf(t, svc, v.ID).State; got != api.ServiceStopped {
		t.Errorf("after closing its project the service is %s", got)
	}
}

// LiveOutput reads a running service's console as it is at the call, and
// nothing once the run is over: Output has it then.
func TestLiveOutputReadsARunningService(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "talker", "echo listening; sleep 30", false)
	if out, _ := svc.LiveOutput(context.Background(), api.ServiceIDOptions{ID: v.ID}); out != nil {
		t.Errorf("LiveOutput before any run = %q", out)
	}
	if _, err := svc.Start(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var out []byte
	for time.Now().Before(deadline) && !bytes.Contains(out, []byte("listening")) {
		out, _ = svc.LiveOutput(context.Background(), api.ServiceIDOptions{ID: v.ID})
		time.Sleep(20 * time.Millisecond)
	}
	if !bytes.Contains(out, []byte("listening")) {
		t.Fatalf("LiveOutput = %q, want what the run printed so far", out)
	}
	if _, err := svc.ForceStop(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, v.ID, api.ServiceStopped)
	if out, _ := svc.LiveOutput(context.Background(), api.ServiceIDOptions{ID: v.ID}); out != nil {
		t.Errorf("LiveOutput after the run = %q", out)
	}
}

// A service's address is read from what it prints, a color change or a split
// read inside it included, and a new run looks for its own.
func TestAServiceShowsTheAddressItPrints(t *testing.T) {
	svc, _, _ := newTestServices(t)
	v := save(t, svc, "p1", "web", `printf 'Local: \033[36mhttp://local'; sleep 0.3; printf 'host:\033[1m5173\033[22m/\033[0m\n'; sleep 30`, false)
	start(t, svc, v.ID)
	deadline := time.Now().Add(10 * time.Second)
	for stateOf(t, svc, v.ID).URL == "" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := stateOf(t, svc, v.ID).URL; got != "http://localhost:5173/" {
		t.Fatalf("URL = %q, want http://localhost:5173/", got)
	}
	if _, err := svc.ForceStop(context.Background(), api.ServiceIDOptions{ID: v.ID}); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, v.ID, api.ServiceStopped)
	if _, err := svc.Save(context.Background(), api.SaveServiceOptions{ID: v.ID, ProjectID: "p1", Name: "web", Command: "sleep 30"}); err != nil {
		t.Fatal(err)
	}
	start(t, svc, v.ID)
	if got := stateOf(t, svc, v.ID).URL; got != "" {
		t.Errorf("a new run that printed nothing shows %q", got)
	}
}
