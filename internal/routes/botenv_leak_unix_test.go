//go:build unix

package routes

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/botenv"
	"github.com/lichdotdev/lich/internal/bots"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/logging"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/rage"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/rpc"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/terminal"
	"github.com/lichdotdev/lich/testexec"
)

const uniqueValue = "fake-unique-7d41c09e"

// leakRig is lich's own services wired as main wires them, on a home of their
// own, with an agent that records what it was given in seen, outside that home.
type leakRig struct {
	dispatcher *rpc.Handler
	db         *store.Service
	term       *terminal.Service
	home       string
	lichDir    string
	seen       string

	mu sync.Mutex
	// said is every RPC answer and every event, as the window reads them.
	said bytes.Buffer
}

func newLeakRig(t *testing.T) *leakRig {
	t.Helper()
	r := &leakRig{home: t.TempDir(), seen: t.TempDir(), dispatcher: rpc.New()}
	for _, name := range []string{"HOME", "AppData"} {
		t.Setenv(name, r.home)
	}
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "LICH_DEV"} {
		t.Setenv(name, "")
	}
	t.Setenv("LICH_LOG_LEVEL", "debug")
	t.Chdir(t.TempDir())
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	r.lichDir = filepath.Join(config, "lich")
	if r.db, err = store.New(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.db.Close() })
	was := slog.Default()
	log, err := logging.Init(r.lichDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { slog.SetDefault(was); _ = log.Close() })
	hub := events.New()
	hub.Observe(func(name string, data any) {
		raw, _ := json.Marshal(data)
		r.say(name, raw)
	})
	r.term = terminal.New(r.db, os.Environ(), hub)
	svc := bots.New(r.db, relay.New(r.db, r.term, hub), r.term, hub, nil, filepath.Join(r.home, "bots"),
		func(id string) string { return filepath.Join(r.home, "files", id) }, botenv.New(r.lichDir))
	r.term.SetBot(svc.SpawnOf)
	r.term.SetBotEnv(svc.EnvOf)
	hub.Observe(svc.ObserveEvent)
	Bots(r.dispatcher, svc)
	Store(r.dispatcher, r.db)
	return r
}

func (r *leakRig) say(name string, raw []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.said.WriteString(name + " " + string(raw) + "\n")
}

// call is one RPC, its answer kept, an error's as much as a result's.
func (r *leakRig) call(t *testing.T, method string, options any) (body string, ok bool) {
	t.Helper()
	raw, err := json.Marshal([]any{options})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.dispatcher.ServeHTTP(rec, httptest.NewRequest("POST", "/rpc/"+method, bytes.NewReader(raw)))
	r.say(method, rec.Body.Bytes())
	return rec.Body.String(), rec.Code == 200
}

func (r *leakRig) must(t *testing.T, method string, options any) {
	t.Helper()
	if body, ok := r.call(t, method, options); !ok {
		t.Fatalf("%s: %s", method, body)
	}
}

// agent writes the provider's stand-in: its argv, its variable and whatever
// is typed at it go to seen. Raw as an agent's terminal is: the line discipline
// of macOS drops what goes past 1024 bytes of a line.
func (r *leakRig) agent(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "agent")
	script := `#!/bin/sh
[ -n "$API_TOKEN" ] || exit 0
stty raw -echo 2>/dev/null
d=$(mktemp -d "` + r.seen + `/XXXXXX")
echo "$0 $*" > "$d/argv"
echo "$API_TOKEN" > "$d/env"
exec cat > "$d/typed"
`
	if err := testexec.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// binKey is the setting naming provider id's binary; Claude Code's is older
// than the others'.
func binKey(id string) string {
	if id == providers.Claude {
		return "claude.bin"
	}
	return "provider." + id + ".bin"
}

// seenIn is every file of that name the agents wrote.
func (r *leakRig) seenIn(name string) string {
	var out strings.Builder
	paths, _ := filepath.Glob(filepath.Join(r.seen, "*", name))
	for _, path := range paths {
		raw, _ := os.ReadFile(path)
		out.Write(raw)
	}
	return out.String()
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never happened: %s", what)
		}
	}
}

// holding is every file under the home that holds the value.
func (r *leakRig) holding(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(r.home, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		if raw, err := os.ReadFile(path); err == nil && bytes.Contains(raw, []byte(uniqueValue)) {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// rageBundle is every byte `lich rage` run by the bot's own agent archives.
func (r *leakRig) rageBundle(t *testing.T) string {
	t.Helper()
	var packed bytes.Buffer
	environ := append(os.Environ(), "API_TOKEN="+uniqueValue)
	if _, err := rage.New(filepath.Dir(r.lichDir), "test", environ).Bundle(&packed, "rage"); err != nil {
		t.Fatal(err)
	}
	unzipped, err := gzip.NewReader(&packed)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for archive := tar.NewReader(unzipped); ; {
		head, err := archive.Next()
		if err == io.EOF {
			return out.String()
		}
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(head.Name + "\n")
		if _, err := io.Copy(&out, archive); err != nil {
			t.Fatal(err)
		}
	}
}

// clean is what must never hold the value, at any point of the path.
func (r *leakRig) clean(t *testing.T, when string) {
	t.Helper()
	r.mu.Lock()
	said := r.said.String()
	r.mu.Unlock()
	log, err := os.ReadFile(logging.Path(r.lichDir))
	if err != nil {
		t.Fatal(err)
	}
	for place, text := range map[string]string{
		"an RPC answer or an event": said, "lich.log": string(log), "an argv": r.seenIn("argv"), "what was typed at an agent": r.seenIn("typed"),
	} {
		if strings.Contains(text, uniqueValue) {
			t.Errorf("%s: %s holds the value", when, place)
		}
	}
}

// One value through the whole path on the eight providers: saved, listed, its
// description edited, the bot started in a terminal and a chat, a routine
// handed to it, a start that fails, removed. It is in its own file and in the
// agent's environment, and nowhere else.
func TestABotsValueIsNowhereElse(t *testing.T) {
	r := newLeakRig(t)
	bin, file := r.agent(t), filepath.Join(r.lichDir, "bot-env.json")
	r.must(t, api.StoreAddProject.Name, api.AddProjectOptions{ID: "p1", Name: "p1", Path: t.TempDir()})
	for i, p := range providers.Registry {
		if _, err := r.db.SetSetting(t.Context(), api.SetSettingOptions{Key: binKey(p.ID), Value: bin}); err != nil {
			t.Fatal(err)
		}
		if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: p.ID, Label: p.ID, Kind: p.ID, NextSeq: i + 2}); err != nil {
			t.Fatal(err)
		}
		r.save(t, p.ID)
	}
	r.clean(t, "saved")
	if held := r.holding(t); len(held) != 1 || held[0] != file {
		t.Errorf("saved, the value is in %q, want %q alone", held, file)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v, %v; want 0600", info, err)
	}
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) { r.start(t, p.ID, p.ID, bin) })
	}
	r.clean(t, "started")
	if held := r.holding(t); len(held) != 1 || held[0] != file {
		t.Errorf("started, the value is in %q, want %q alone", held, file)
	}
	if strings.Contains(r.rageBundle(t), uniqueValue) {
		t.Error("lich rage archives the value")
	}
	for _, p := range providers.Registry {
		r.must(t, api.BotsDeleteEnv.Name, api.BotEnvNameOptions{SessionID: p.ID, Name: "API_TOKEN"})
	}
	r.clean(t, "removed")
	if held := r.holding(t); len(held) != 0 {
		t.Errorf("removed, the value is still in %q", held)
	}
}

// save makes id a bot with the variable, and reads back all the window can.
func (r *leakRig) save(t *testing.T, id string) {
	t.Helper()
	r.must(t, api.BotsSetRole.Name, api.SetBotRoleOptions{SessionID: id, Role: "Lead"})
	r.must(t, api.BotsSetEnv.Name, api.SetBotEnvOptions{SessionID: id, Name: "API_TOKEN", Description: "staging", Value: uniqueValue})
	r.must(t, api.BotsSetEnv.Name, api.SetBotEnvOptions{SessionID: id, Name: "API_TOKEN", Description: "production"})
	for _, refused := range []api.SetBotEnvOptions{
		{SessionID: id, Name: uniqueValue, Value: uniqueValue}, {SessionID: id, Name: "PATH", Value: uniqueValue},
		{SessionID: id, Name: "api_token", Value: uniqueValue}, {SessionID: "nobody", Name: "OTHER", Value: uniqueValue},
	} {
		if _, ok := r.call(t, api.BotsSetEnv.Name, refused); ok {
			t.Errorf("%s was taken for %s", refused.Name, refused.SessionID)
		}
	}
	for _, method := range []string{api.BotsEnv.Name, api.BotsFiles.Name, api.BotsMemoryDiff.Name} {
		r.must(t, method, api.SessionIDOptions{ID: id})
	}
	r.must(t, api.BotsList.Name, api.None{})
	r.must(t, api.StoreLoadState.Name, api.None{})
}

// start runs bot id in a chat, in a terminal a routine is handed to, and once
// on a binary that is not there.
func (r *leakRig) start(t *testing.T, id, kind, bin string) {
	t.Helper()
	opts := api.StartOptions{ID: id, ProjectID: "p1", Cwd: t.TempDir(), Kind: kind, Cols: 80, Rows: 24}
	had := strings.Count(r.seenIn("env"), uniqueValue)
	chat, err := r.term.StartChat(t.Context(), opts, terminal.ChatLaunch{})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the chat's agent reads the value", func() bool { return strings.Count(r.seenIn("env"), uniqueValue) == had+1 })
	chat.Close()
	eventually(t, "the chat to be gone", func() bool { _, running := r.term.BotEnvGiven(id); return !running })
	if _, err := r.term.Start(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the terminal's agent reads the value", func() bool { return strings.Count(r.seenIn("env"), uniqueValue) == had+2 })
	r.must(t, api.BotsSaveRoutine.Name, api.SaveRoutineOptions{Routine: api.Routine{SessionID: id, Name: "beat-" + id, Prompt: "look", Every: 30}})
	body, _ := r.call(t, api.BotsList.Name, api.None{})
	var listed []api.Bot
	if err := json.Unmarshal([]byte(body), &listed); err != nil {
		t.Fatal(err)
	}
	for _, b := range listed {
		if b.SessionID == id {
			eventually(t, "the agent's prompt is free", func() bool {
				_, ok := r.call(t, api.BotsRunNow.Name, api.RoutineIDOptions{ID: b.Routines[0].ID})
				return ok
			})
		}
	}
	eventually(t, "the routine names the variable to the agent", func() bool {
		typed := r.seenIn("typed")
		return strings.Contains(typed, "beat-"+id) && strings.Contains(typed, "- API_TOKEN: production")
	})
	if _, err := r.term.Close(t.Context(), api.SessionIDOptions{ID: id}); err != nil {
		t.Fatal(err)
	}
	r.failToStart(t, opts, bin)
}

func (r *leakRig) failToStart(t *testing.T, opts api.StartOptions, bin string) {
	t.Helper()
	set := func(value string) {
		if _, err := r.db.SetSetting(context.Background(), api.SetSettingOptions{Key: binKey(opts.Kind), Value: value}); err != nil {
			t.Fatal(err)
		}
	}
	set(filepath.Join(t.TempDir(), "not-there"))
	defer set(bin)
	_, terminalErr := r.term.Start(context.Background(), opts)
	_, chatErr := r.term.StartChat(context.Background(), opts, terminal.ChatLaunch{})
	for _, err := range []error{terminalErr, chatErr} {
		if err == nil || strings.Contains(err.Error(), uniqueValue) {
			t.Errorf("a binary that is not there: %v, want an error without the value", err)
		}
	}
}
