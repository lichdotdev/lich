//go:build !windows

package servers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/rpc"
	"github.com/lichdotdev/lich/internal/singleton"
	"github.com/lichdotdev/lich/testexec"
)

// waitFor bounds every wait on the fake server; a connect spawns a handful of
// processes and copies the test binary, which takes well under it.
const waitFor = 20 * time.Second

// rig is a Service connecting through the fake ssh to a fake server: a home
// directory standing in for the server's, steered by the files in ctl.
type rig struct {
	t         *testing.T
	svc       *Service
	exe       string
	home, ctl string

	mu   sync.Mutex
	sent [][]api.Server
}

func newRig(t *testing.T) *rig {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, exe: exe, home: t.TempDir(), ctl: t.TempDir()}
	path := t.TempDir()
	writeFile(t, filepath.Join(path, "ssh"), fmt.Sprintf("#!/bin/sh\nexec '%s' fake-ssh \"$@\"\n", exe), 0o755)
	t.Setenv("PATH", path+":"+os.Getenv("PATH"))
	t.Setenv(fakeEnv, "1")
	t.Setenv(fakeHomeEnv, r.home)
	t.Setenv(fakeCtlEnv, r.ctl)
	r.steer(ctlOS, "Linux")
	r.steer(ctlArch, "x86_64")

	d := rpc.New()
	backend := httptest.NewServer(d)
	t.Cleanup(backend.Close)
	port := backend.Listener.Addr().(*net.TCPAddr).Port
	r.svc = New(&memStore{}, fakeVersion, func() (int, string) { return port, "tok" }, r.record)
	rpc.Handle(d, api.ServersAsk, r.svc.Ask)
	r.svc.exe, r.svc.goos, r.svc.goarch, r.svc.home = exe, "linux", "amd64", r.home
	r.svc.healthEvery = 100 * time.Millisecond
	t.Cleanup(func() {
		r.svc.Shutdown()
		if info := r.running(); info != nil {
			_ = syscall.Kill(info.PID, syscall.SIGKILL)
		}
	})
	return r
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := testexec.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) steer(name, value string) {
	writeFile(r.t, filepath.Join(r.ctl, name), value, 0o644)
}

func (r *rig) record(name string, data any) {
	if name != api.ServersEvent.Name {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, data.([]api.Server))
}

func (r *rig) add(name string) string {
	r.t.Helper()
	s, err := r.svc.Save(context.Background(), api.SaveServerOptions{Name: name, Destination: name})
	if err != nil {
		r.t.Fatal(err)
	}
	return s.ID
}

// mark is how many lists were sent so far, for since.
func (r *rig) mark() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sent)
}

// since is server id as each list sent from mark on had it.
func (r *rig) since(mark int, id string) []api.Server {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []api.Server
	for _, list := range r.sent[mark:] {
		for _, s := range list {
			if s.ID == id {
				out = append(out, s)
			}
		}
	}
	return out
}

func states(views []api.Server) []string {
	var out []string
	for _, v := range views {
		if len(out) == 0 || out[len(out)-1] != v.State {
			out = append(out, v.State)
		}
	}
	return out
}

// await waits until a list sent from mark on has server id as ok wants it.
func (r *rig) await(mark int, id string, ok func(api.Server) bool) api.Server {
	r.t.Helper()
	deadline := time.Now().Add(waitFor)
	for time.Now().Before(deadline) {
		for _, v := range r.since(mark, id) {
			if ok(v) {
				return v
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.t.Fatalf("server %s never got there; states sent: %v", id, states(r.since(mark, id)))
	return api.Server{}
}

func (r *rig) running() *singleton.Info {
	data, err := os.ReadFile(filepath.Join(r.home, ".config", "lich", "runtime.json"))
	if err != nil {
		return nil
	}
	var info singleton.Info
	if json.Unmarshal(data, &info) != nil || syscall.Kill(info.PID, 0) != nil {
		return nil
	}
	return &info
}

func (r *rig) conn(id string) *conn {
	r.svc.mu.Lock()
	defer r.svc.mu.Unlock()
	return r.svc.conns[id]
}

func (r *rig) installed() string {
	return filepath.Join(r.home, ".local", "share", "lich", "bin", "lich")
}

func TestConnectInstallsStartsAndForwardsThenDisconnectLeavesLichRunning(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	mark := r.mark()
	got, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !singleton.Ping(got.Port, got.Token) {
		t.Fatalf("lich on the server does not answer on %d with its token", got.Port)
	}
	views := r.since(mark, id)
	if want := []string{api.ServerConnecting, api.ServerSignedIn, api.ServerInstalling, api.ServerStarting, api.ServerReady}; !slices.Equal(states(views), want) {
		t.Errorf("states = %v, want %v", states(views), want)
	}
	exe, _ := os.Stat(r.exe)
	if !slices.ContainsFunc(views, func(v api.Server) bool {
		return v.State == api.ServerInstalling && v.Received == exe.Size() && v.Total == exe.Size()
	}) {
		t.Errorf("no install progress reached the binary's %d bytes", exe.Size())
	}
	if _, err := os.Stat(r.installed()); err != nil {
		t.Errorf("lich was not installed on the server: %v", err)
	}
	running := r.running()

	mark = r.mark()
	if _, err := r.svc.Disconnect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerDisconnected && v.Port == 0 })
	if singleton.Ping(got.Port, got.Token) {
		t.Error("the tunnel still answers after Disconnect")
	}
	if r.running() == nil {
		t.Fatal("Disconnect ended lich on the server")
	}

	mark = r.mark()
	again, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if again.Token != running.Token {
		t.Errorf("connecting again started another lich (token %q, was %q)", again.Token, running.Token)
	}
	if slices.Contains(states(r.since(mark, id)), api.ServerInstalling) {
		t.Error("connecting again installed lich again")
	}
}

func TestConnectUsesTheLichOnPathAtTheSameVersion(t *testing.T) {
	r := newRig(t)
	if err := os.MkdirAll(filepath.Join(r.home, ".fake-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(r.exe, filepath.Join(r.home, ".fake-bin", "lich")); err != nil {
		t.Fatal(err)
	}
	id := r.add("devbox")
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(states(r.since(0, id)), api.ServerInstalling) {
		t.Error("installed lich with the same version on PATH")
	}
	if _, err := os.Stat(r.installed()); err == nil {
		t.Error("wrote lich's own copy with the same version on PATH")
	}
}

func TestConnectReplacesALichOfAnotherVersion(t *testing.T) {
	r := newRig(t)
	writeFile(t, r.installed(), "#!/bin/sh\necho 'lich 0.9.0'\n", 0o755)
	id := r.add("devbox")
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(states(r.since(0, id)), api.ServerInstalling) {
		t.Error("kept a lich of another version")
	}
	r.svc.disconnect(id)

	// The lich left running is an older one with no session: it is quit and
	// this version starts.
	old := r.running()
	writeFile(t, filepath.Join(r.home, ".config", "lich", "fake-server-version"), "0.9.0", 0o644)
	got, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if got.Token == old.Token || syscall.Kill(old.PID, 0) == nil {
		t.Errorf("the lich of another version still runs (pid %d)", old.PID)
	}
}

// olderLichRunning connects once, so a lich runs on the server, and leaves it
// running as version 0.9.0 with sessions as fake-sessions says.
func (r *rig) olderLichRunning(id, sessions string) *singleton.Info {
	r.t.Helper()
	if _, err := r.svc.Connect(r.t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		r.t.Fatal(err)
	}
	r.svc.disconnect(id)
	writeFile(r.t, filepath.Join(r.home, ".config", "lich", "fake-server-version"), "0.9.0", 0o644)
	writeFile(r.t, filepath.Join(r.home, ".config", "lich", "fake-sessions"), sessions, 0o644)
	return r.running()
}

func TestConnectStopsAtALichOfAnotherVersionRunningSessions(t *testing.T) {
	for _, tc := range []struct {
		name, sessions string
		want           int
	}{
		{"two sessions", "2", 2},
		{"sessions it cannot count", "fail", api.ServerSessionsUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			id := r.add("devbox")
			old := r.olderLichRunning(id, tc.sessions)
			mark := r.mark()
			_, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
			if err == nil || !strings.Contains(err.Error(), "runs lich 0.9.0") {
				t.Fatalf("err = %v, want one naming the version running there", err)
			}
			v := r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerOutdated })
			if v.Version != "0.9.0" || v.Sessions != tc.want || v.Error != err.Error() {
				t.Errorf("outdated = version %q, sessions %d, error %q; want 0.9.0, %d", v.Version, v.Sessions, v.Error, tc.want)
			}
			if syscall.Kill(old.PID, 0) != nil || r.conn(id) != nil {
				t.Error("Connect ended the lich running there, or kept the connection")
			}
			if slices.Contains(states(r.since(mark, id)), api.ServerInstalling) {
				t.Error("Connect installed over the lich running there")
			}
		})
	}
}

func TestUpdateReplacesALichOfAnotherVersionAndConnects(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	old := r.olderLichRunning(id, "2")
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err == nil {
		t.Fatal("Connect replaced a lich running sessions")
	}
	got, err := r.svc.Update(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if syscall.Kill(old.PID, 0) == nil || got.Token == old.Token || !singleton.Ping(got.Port, got.Token) {
		t.Errorf("Update left lich %d running, or this version does not answer on %d", old.PID, got.Port)
	}
}

func TestStopQuitsALichOfAnotherVersionWithoutConnecting(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	old := r.olderLichRunning(id, "2")
	mark := r.mark()
	if _, err := r.svc.Stop(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if syscall.Kill(old.PID, 0) == nil {
		t.Error("lich still runs on the server after Stop")
	}
	if got := states(r.since(mark, id)); slices.Contains(got, api.ServerInstalling) || got[len(got)-1] != api.ServerDisconnected {
		t.Errorf("states = %v, want no install and disconnected at the end", got)
	}
}

func TestReconnectStopsAtALichOfAnotherVersion(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	// Somebody replaced lich on the server under the connection.
	writeFile(t, filepath.Join(r.home, ".config", "lich", "fake-server-version"), "0.9.0", 0o644)
	writeFile(t, filepath.Join(r.home, ".config", "lich", "fake-sessions"), "1", 0o644)
	running := r.running()
	mark := r.mark()
	r.conn(id).kill()
	r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerOutdated && v.Sessions == 1 })
	if syscall.Kill(running.PID, 0) != nil {
		t.Error("the reconnect ended the lich running there")
	}
	deadline := time.Now().Add(waitFor)
	for r.conn(id) != nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if r.conn(id) != nil {
		t.Error("an outdated connection keeps reconnecting")
	}
}

func TestConnectAsksTheWindowWhatSSHAsks(t *testing.T) {
	for _, tc := range []struct {
		name, prompt, answer string
		confirm              bool
	}{
		{"password", "ana@devbox's password: ", "hunter2", false},
		{"host key", "The authenticity of host 'devbox' can't be established.\nED25519 key fingerprint is SHA256:p2Qx.\n" +
			"Are you sure you want to continue connecting (yes/no/[fingerprint])? ", "yes", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.steer(ctlAsk, tc.prompt)
			r.steer(ctlWant, tc.answer)
			id := r.add("devbox")
			go func() {
				v := r.await(0, id, func(v api.Server) bool { return v.Question != nil })
				if v.Question.Prompt != tc.prompt || v.Question.Confirm != tc.confirm {
					t.Errorf("question = %+v, want the prompt with confirm %v", v.Question, tc.confirm)
				}
				_, _ = r.svc.Answer(context.Background(), api.AnswerServerOptions{ID: v.Question.ID, Answer: tc.answer})
			}()
			if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
				t.Fatal(err)
			}
			list, _ := r.svc.List(t.Context(), api.None{})
			if list[0].Question != nil {
				t.Errorf("the answered question is still asked: %+v", list[0].Question)
			}
		})
	}
}

func TestConnectFailsWithSSHsErrorWhenTheQuestionIsRefused(t *testing.T) {
	r := newRig(t)
	r.steer(ctlAsk, "Password: ")
	r.steer(ctlWant, "hunter2")
	id := r.add("devbox")
	go func() {
		v := r.await(0, id, func(v api.Server) bool { return v.Question != nil })
		_, _ = r.svc.Answer(context.Background(), api.AnswerServerOptions{ID: v.Question.ID, Cancel: true})
	}()
	_, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("err = %v, want ssh's refusal", err)
	}
	if v := r.await(0, id, func(v api.Server) bool { return v.State == api.ServerFailed }); v.Error != err.Error() {
		t.Errorf("failed state error = %q, want %q", v.Error, err)
	}
}

func TestConnectFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(r *rig)
		want  string
	}{
		{"ssh cannot reach it", func(r *rig) {
			r.steer(ctlFail, "ssh: Could not resolve hostname devbox: Name or service not known")
		}, "Could not resolve hostname devbox"},
		{"not linux", func(r *rig) { r.steer(ctlOS, "Darwin") }, "devbox runs Darwin, and lich runs projects only on Linux servers"},
		{"unknown processor", func(r *rig) { r.steer(ctlArch, "riscv64") }, "riscv64 processor"},
		{"a dev build for another platform", func(r *rig) { r.svc.version, r.svc.goos = "dev", "darwin" },
			"development build, which installs only itself, and it is built for darwin/amd64, not linux/amd64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			tc.setup(r)
			id := r.add("devbox")
			_, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one that says %q", err, tc.want)
			}
			r.await(0, id, func(v api.Server) bool { return v.State == api.ServerFailed && v.Error == err.Error() })
			if r.conn(id) != nil {
				t.Error("a failed connection is still held")
			}
		})
	}
}

func TestReconnectsOnTheSamePortWhenSSHDrops(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	got, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	mark := r.mark()
	r.conn(id).kill()
	r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerReconnecting })
	v := r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerReady })
	if v.Port != got.Port || v.Token != got.Token {
		t.Errorf("reconnected on %d/%s, want the same port and lich, %d/%s", v.Port, v.Token, got.Port, got.Token)
	}
	if !singleton.Ping(v.Port, v.Token) {
		t.Error("the reconnected tunnel does not answer")
	}
}

func TestStartsLichAgainWhenItStopsOnTheServer(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	got, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	mark := r.mark()
	_ = syscall.Kill(r.running().PID, syscall.SIGKILL)
	v := r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerReady })
	if v.Token == got.Token || !singleton.Ping(v.Port, v.Token) {
		t.Errorf("lich was not started again behind the tunnel (port %d, token %q)", v.Port, v.Token)
	}
}

func TestStopQuitsLichOnTheServer(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	running := r.running()
	mark := r.mark()
	if _, err := r.svc.Stop(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if syscall.Kill(running.PID, 0) == nil {
		t.Error("lich still runs on the server after Stop")
	}
	if last := r.since(mark, id); last[len(last)-1].State != api.ServerDisconnected {
		t.Errorf("state after Stop = %s, want disconnected", last[len(last)-1].State)
	}
}

func TestDeleteDisconnectsAndForgets(t *testing.T) {
	r := newRig(t)
	id := r.add("devbox")
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Delete(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.svc.List(t.Context(), api.None{}); len(list) != 0 || r.conn(id) != nil {
		t.Errorf("after Delete: list %+v, connection %v", list, r.conn(id))
	}
	if r.running() == nil {
		t.Error("Delete ended lich on the server")
	}
}

// release serves a release of fakeVersion holding archive for linux/amd64,
// with sum as its checksum ("" for the archive's own).
func (r *rig) release(archive []byte, sum string) {
	r.t.Helper()
	if sum == "" {
		h := sha256.Sum256(archive)
		sum = hex.EncodeToString(h[:])
	}
	name := "lich-v" + fakeVersion + "-linux-amd64.tar.zst"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/v" + fakeVersion + "/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", sum, name)
		case "/v" + fakeVersion + "/" + name:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, req)
		}
	}))
	r.t.Cleanup(srv.Close)
	r.svc.releaseBase = srv.URL + "/"
	r.svc.goos = "darwin"
}

// archive is a release archive as the release job builds it: lich, the test
// binary, at its top.
func (r *rig) archive() []byte {
	r.t.Helper()
	dir := r.t.TempDir()
	data, err := os.ReadFile(r.exe)
	if err != nil {
		r.t.Fatal(err)
	}
	writeFile(r.t, filepath.Join(dir, "lich"), string(data), 0o755)
	out := filepath.Join(r.t.TempDir(), "lich.tar.zst")
	if msg, err := exec.Command("tar", "--zstd", "-C", dir, "-cf", out, "lich").CombinedOutput(); err != nil {
		r.t.Fatalf("build the release archive: %v: %s", err, msg)
	}
	archive, err := os.ReadFile(out)
	if err != nil {
		r.t.Fatal(err)
	}
	return archive
}

func TestInstallsTheReleaseWhenThisLichIsBuiltForAnotherPlatform(t *testing.T) {
	r := newRig(t)
	archive := r.archive()
	r.release(archive, "")
	id := r.add("devbox")
	got, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !singleton.Ping(got.Port, got.Token) {
		t.Error("lich from the release does not answer")
	}
	if !slices.ContainsFunc(r.since(0, id), func(v api.Server) bool {
		return v.State == api.ServerInstalling && v.Received == int64(len(archive))
	}) {
		t.Errorf("no install progress reached the archive's %d bytes", len(archive))
	}
}

func TestReleaseInstallFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(r *rig)
		want  string
	}{
		{"checksum", func(r *rig) { r.release([]byte("not lich"), strings.Repeat("0", 64)) }, "the release says " + strings.Repeat("0", 64)},
		{"no build for the processor", func(r *rig) {
			r.release([]byte("not lich"), "")
			r.steer(ctlArch, "aarch64")
		}, "lich 1.2.3 has no release build for linux/arm64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			tc.setup(r)
			_, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: r.add("devbox")})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one that says %q", err, tc.want)
			}
		})
	}
}

func (r *rig) saved(id string) api.ServerConfig {
	r.t.Helper()
	configs, _ := r.svc.store.Servers()
	for _, c := range configs {
		if c.ID == id {
			return c
		}
	}
	r.t.Fatalf("server %s is not saved", id)
	return api.ServerConfig{}
}

func TestReconnectConnectsTheServersLeftConnectedWhenLichClosed(t *testing.T) {
	r := newRig(t)
	id, idle := r.add("devbox"), r.add("idle")
	before := time.Now()
	if _, err := r.svc.Connect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	ready := r.await(0, id, func(v api.Server) bool { return v.State == api.ServerReady })
	if ready.Seen.Version != fakeVersion || ready.Seen.At.Before(before) {
		t.Errorf("ready server seen = %+v, want version %s at or after %v", ready.Seen, fakeVersion, before)
	}
	r.svc.Shutdown()
	if !r.saved(id).Reconnect {
		t.Fatal("closing lich forgot the server was connected")
	}

	mark := r.mark()
	r.svc.Reconnect()
	r.await(mark, id, func(v api.Server) bool { return v.State == api.ServerReady })
	for _, v := range r.since(mark, idle) {
		if v.State != api.ServerDisconnected {
			t.Errorf("a server never connected went %s on start", v.State)
		}
	}

	if _, err := r.svc.Disconnect(t.Context(), api.ServerIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	if r.saved(id).Reconnect {
		t.Error("a server disconnected on purpose would connect again on start")
	}
}
