package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/routes"
	"github.com/lichdotdev/lich/internal/rpc"
	"github.com/lichdotdev/lich/internal/spawn"
	"github.com/lichdotdev/lich/internal/store"
)

// The tests above answer the CLI with canned JSON, which proves what it prints
// but not that the app understands what it asks. These drive the real
// dispatcher over a real socket, so an argument that moves position or changes
// type fails here rather than in a terminal.

type wiredSessions struct{}

func (wiredSessions) LoadState(_ context.Context, _ api.None) ([]store.Project, error) {
	return []store.Project{{ID: "p1", Name: "lich", Sessions: []store.Session{
		{ID: "s1", Label: "sender", Kind: "claude"},
		{ID: "s2", Label: "docs", Kind: "codex"},
	}}}, nil
}

// Nothing here schedules a prompt; the relay only ever calls this to clear one.
func (wiredSessions) SetSessionSchedule(string, int64, string) error { return nil }

// No checkout here has a branch git could name.
func (wiredSessions) SessionBranch(string) string { return "" }

// Nobody here was opened as a subagent.
func (wiredSessions) SessionSubagentDepth(string) int { return 0 }

// Nobody here works for a bot.
func (wiredSessions) BotSession(string) (bool, error) { return false, nil }

type wiredTerminal struct {
	mu    sync.Mutex
	typed string
}

// Pointer receiver like Write's: a value receiver would copy the mutex beside
// it on every call, which is a race the moment the two are used together.
func (*wiredTerminal) Live(_ context.Context, opts api.SessionIDOptions) (bool, error) {
	return true, nil
}

func (*wiredTerminal) Reachable(_ context.Context, opts api.SessionIDOptions) (bool, error) {
	return true, nil
}

func (*wiredTerminal) Ready(_ context.Context, opts api.SessionIDOptions) (bool, error) {
	return true, nil
}

func (*wiredTerminal) AtPrompt(string) bool { return true }

func (*wiredTerminal) QuietFor(string) time.Duration { return time.Hour }

// Nothing renamed itself in these tests, so the roster stays on the name lich
// derives — which is the one the wiring under test addresses.
func (*wiredTerminal) AgentName(string) string { return "" }

func (*wiredTerminal) Status(string) api.SessionStatus { return api.SessionStatus{} }

// Nobody is typing at these sessions, so the hold has nothing to keep back.
func (*wiredTerminal) HoldInput(string) func() { return func() {} }

// No session here is drawn as a chat, so every message is typed and recorded.
func (*wiredTerminal) ChatPrompt(string, string, []api.DropAttachment) (relay.HandedPrompt, error) {
	return relay.HandedPrompt{}, relay.ErrNoChat
}

func (*wiredTerminal) ChatSteer(string, string) (bool, error) { return false, nil }
func (*wiredTerminal) ChatOpened(string) bool                 { return false }
func (*wiredTerminal) Chat(string) bool                       { return false }
func (*wiredTerminal) FinalMessage(string) (string, bool)     { return "", false }
func (*wiredTerminal) Took(string, string) (bool, bool)       { return false, false }
func (*wiredTerminal) BackgroundWork(string) bool             { return false }
func (*wiredTerminal) ContextTokens(string) (int, bool)       { return 0, false }

func (w *wiredTerminal) Write(_ context.Context, opts api.WriteOptions) (api.None, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.typed += opts.Data
	return api.None{}, nil
}

func (w *wiredTerminal) message() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.typed
}

// wiredLich serves the relay behind the real RPC dispatcher and returns the
// session environment a PTY would carry, plus the terminal it types into.
func wiredLich(t *testing.T) (func(string) string, *wiredTerminal) {
	t.Helper()
	term := &wiredTerminal{}
	dispatcher := rpc.New()
	// No events sink: these tests are about the wire between the CLI and the
	// dispatcher, and the window is not on this side of it.
	routes.Relay(dispatcher, relay.New(wiredSessions{}, term, nil))

	server := httptest.NewServer(dispatcher)
	t.Cleanup(server.Close)

	port := strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)
	return sessionEnv(port), term
}

// sessionEnv is the environment a PTY of the lich listening on port carries,
// for the session "s1".
func sessionEnv(port string) func(string) string {
	return func(key string) string {
		switch key {
		case "LICH_PORT":
			return port
		case "LICH_TOKEN":
			return "tok"
		case "LICH_SESSION_ID":
			return "s1"
		}
		return ""
	}
}

func TestSessionsOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, _ := wiredLich(t)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"sessions"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "docs\tlich\tcodex") {
		t.Errorf("stdout = %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "sender") {
		t.Errorf("the caller listed itself: %q", stdout.String())
	}
}

// TestInsertOverTheRealDispatcher is the journey an editor's selection takes:
// the text is pasted at the other session's prompt, bracketed so its newlines
// are not submissions, and nothing presses Enter behind it.
func TestInsertOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, term := wiredLich(t)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"insert", "--session", "docs", "a\nb"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if got := term.message(); got != "\x1b[200~a\nb\x1b[201~" {
		t.Errorf("typed = %q, want one bracketed paste and no Enter", got)
	}
}

func TestFocusOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, _ := wiredLich(t)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"focus", "--json", "docs"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"label":"docs"`) {
		t.Errorf("stdout = %q, want the session it focused", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"focus", "nobody"}, "test", env, &stdout, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "docs") {
		t.Errorf("exit = %d, stderr = %q, want a refusal naming the live sessions", code, stderr.String())
	}
}

func TestSendAndReplyOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, term := wiredLich(t)

	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Run([]string{"send", "--timeout", "20", "docs", "run the tests"}, "test", env, &stdout, &stderr)
	}()

	ticketID := ticketFrom(term)
	if ticketID == "" {
		t.Fatal("the message never reached the target's terminal")
	}

	var replyOut, replyErr bytes.Buffer
	if code := Run([]string{"reply", ticketID, "3 failures"}, "test", env, &replyOut, &replyErr); code != 0 {
		t.Fatalf("reply exit = %d, stderr = %q", code, replyErr.String())
	}
	if code := <-done; code != 0 {
		t.Fatalf("send exit = %d, stderr = %q", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != "3 failures" {
		t.Errorf("send printed %q, want the answer the other session typed", stdout.String())
	}
}

// TestSendPrivateOverTheRealDispatcher is the whole journey of a private
// errand: the send runs out and leaves a ticket, the answer lands with nobody
// waiting, a no-ticket wait from the same session finds nothing, and the ticket
// still collects it.
func TestSendPrivateOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, term := wiredLich(t)

	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Run([]string{"send", "--private", "--timeout", "1", "docs", "run the tests"}, "test", env, &stdout, &stderr)
	}()
	ticketID := ticketFrom(term)
	if ticketID == "" {
		t.Fatal("the message never reached the target's terminal")
	}
	if code := <-done; code != ExitPending {
		t.Fatalf("send exit = %d, want pending; stderr = %q", code, stderr.String())
	}

	var out, errOut bytes.Buffer
	if code := Run([]string{"reply", ticketID, "3 failures"}, "test", env, &out, &errOut); code != 0 {
		t.Fatalf("reply exit = %d, stderr = %q", code, errOut.String())
	}
	out.Reset()
	if code := Run([]string{"wait", "--json"}, "test", env, &out, &errOut); code != 0 {
		t.Fatalf("collect exit = %d, stderr = %q", code, errOut.String())
	}
	if strings.Contains(out.String(), "3 failures") {
		t.Errorf("a no-ticket wait took the private answer: %s", out.String())
	}
	out.Reset()
	if code := Run([]string{"wait", ticketID}, "test", env, &out, &errOut); code != 0 {
		t.Fatalf("wait exit = %d, stderr = %q", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "3 failures" {
		t.Errorf("wait printed %q, want the private answer", out.String())
	}
}

// ticketFrom pulls the ticket out of the message the relay typed at the target,
// which is the only place the receiving agent ever learns it.
func ticketFrom(term *wiredTerminal) string {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, after, found := strings.Cut(term.message(), ` ticket="`)
		if found {
			id, _, _ := strings.Cut(after, `"`)
			return id
		}
		time.Sleep(time.Millisecond)
	}
	return ""
}

// spawnStore is the workspace `lich open` writes into, over the real dispatcher.
type spawnStore struct {
	mu        sync.Mutex
	rows      int
	model     string
	effort    string
	ultracode bool
	subagent  bool
	// insertFolder is the folder the last insert wrote with its row.
	insertFolder string
	// renamed is the session id and label the last rename wrote.
	renamed [2]string
	// filed is the session id and folder the last filing wrote, refolded the
	// project, old name and new name of the last folder rename, and colored the
	// project, folder and color of the last folder painted.
	filed    [2]string
	refolded [3]string
	colored  [3]string
	// closedProject is the project the last project close marked closed.
	closedProject string
	// confines is what the sandbox rung answers a caller with nobody to ask.
	confines bool
}

func (*spawnStore) LoadState(_ context.Context, _ api.None) ([]store.Project, error) {
	return []store.Project{{ID: "p1", Name: "lich", Path: "/src/lich", NextSeq: 4, Sessions: []store.Session{
		{ID: "s1", Label: "sender", Kind: "claude"},
		{ID: "s2", Label: "auth-fix", Kind: "claude", Path: "/wt/auth-fix", Folder: "Apps"},
	}}}, nil
}

func (s *spawnStore) AddSessionFrom(_ context.Context, opts api.AddSessionFromOptions) (api.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows++
	s.insertFolder = opts.Folder
	return api.None{}, nil
}

func (s *spawnStore) SetSessionSubagentDepth(string, int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subagent = true
	return nil
}

func (*spawnStore) BotSession(string) (bool, error) { return false, nil }

func (s *spawnStore) SessionSubagentDepth(string) int {
	return 0
}

func (s *spawnStore) SetSessionModel(_, model string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.model = model
	return nil
}

func (s *spawnStore) SetSessionEffort(_, effort string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.effort = effort
	return nil
}

func (s *spawnStore) SetSessionUltracode(_ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ultracode = true
	return nil
}

func (*spawnStore) SessionModel(string) string             { return "" }
func (*spawnStore) SessionEffort(string) string            { return "" }
func (*spawnStore) SessionUltracode(string) bool           { return false }
func (*spawnStore) SessionProfile(string) (string, error)  { return "", nil }
func (*spawnStore) SetSessionProfile(string, string) error { return nil }

func (s *spawnStore) SetRunEntrypoint(_, _ string) error { return nil }

func (*spawnStore) SessionRefused(string) error { return nil }

func (*spawnStore) SetSessionSandbox(string, string) error { return nil }
func (*spawnStore) SetSessionGitBot(string, string) error  { return nil }

func (s *spawnStore) SandboxDefault(_, _, _ string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.confines
}

func (s *spawnStore) DeleteSession(_, _, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows--
	return nil
}

func (s *spawnStore) RenameSession(_ context.Context, opts api.LabelSessionOptions) (api.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renamed = [2]string{opts.SessionID, opts.Label}
	return api.None{}, nil
}

func (s *spawnStore) SetSessionFolder(_ context.Context, opts api.SessionFolderOptions) (api.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filed = [2]string{opts.SessionID, opts.Folder}
	return api.None{}, nil
}

func (s *spawnStore) RenameFolder(_ context.Context, opts api.RenameProjectFolderOptions) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refolded = [3]string{opts.ProjectID, opts.From, opts.To}
	return []string{"s2"}, nil
}

func (s *spawnStore) ColorFolder(projectID, folder, color string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.colored = [3]string{projectID, folder, color}
	return []string{"s2"}, nil
}

func (*spawnStore) SetSessionColor(_ context.Context, opts api.SessionColorOptions) (api.None, error) {
	return api.None{}, nil
}

func (*spawnStore) CloseSession(_ context.Context, opts api.ParkSessionOptions) (api.None, error) {
	return api.None{}, nil
}

func (*spawnStore) RecentProjects(_ context.Context, opts api.SearchTermOptions) ([]store.Recent, error) {
	return nil, nil
}

// The wire tests never open a project: what they prove is the arguments a
// command posts, and the workspace this fixture answers with is already open.
func (*spawnStore) AddProject(_ context.Context, opts api.AddProjectOptions) (api.None, error) {
	return api.None{}, nil
}

func (s *spawnStore) CloseProject(_ context.Context, opts api.ProjectIDOptions) (api.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closedProject = opts.ID
	return api.None{}, nil
}

func (*spawnStore) SessionFilesKey(id string) string { return id }

func (*spawnStore) SetSessionFilesKey(string, string) error { return nil }
func (*spawnStore) SetSessionLean(string) error             { return nil }
func (*spawnStore) OpenSeatFor(string, string) func()       { return func() {} }

func (*spawnStore) MarkForked(context.Context, api.SessionIDOptions) (api.None, error) {
	return api.None{}, nil
}

func (*spawnStore) PurgeWorktreeSessions(_ context.Context, opts api.WorktreeSessionsOptions) (api.None, error) {
	return api.None{}, nil
}

// spawnGit stands in for the repository: creating a checkout is refused because
// the wire is what these tests prove, and running git would prove something else
// in a temporary directory. What it lists, reports dirty and records removed is
// the fixture each test sets.
type spawnGit struct {
	checkouts []project.Worktree
	dirty     bool
	removed   string
	forced    bool
}

func (*spawnGit) Branch(string) string { return "main" }

func (*spawnGit) BaseFreshness(_ context.Context, opts api.PathBranchOptions) (project.BaseFreshness, error) {
	return project.BaseFreshness{}, nil
}

func (*spawnGit) ListBranches(_ context.Context, opts api.PathOptions) (project.Branches, error) {
	return project.Branches{}, nil
}

func (*spawnGit) CreateWorktree(_ context.Context, opts api.CreateWorktreeOptions) (*project.Worktree, error) {
	return nil, errors.New("no git here")
}

func (g *spawnGit) ListCheckouts(_ context.Context, opts api.PathOptions) ([]project.Worktree, error) {
	return g.checkouts, nil
}

func (g *spawnGit) RemoveWorktree(_ context.Context, opts api.RemoveWorktreeOptions) (api.None, error) {
	g.removed, g.forced = opts.WorktreePath, opts.Force
	return api.None{}, nil
}

func (g *spawnGit) WorktreeDirty(_ context.Context, opts api.PathOptions) (bool, error) {
	return g.dirty, nil
}

func (*spawnGit) NestedWorktree(context.Context, api.PathOptions) (string, error) { return "", nil }

func (*spawnGit) WorktreeAdopted(_ context.Context, opts api.PathOptions) (bool, error) {
	return false, nil
}

type spawnTerminal struct {
	mu     sync.Mutex
	kind   string
	cwd    string
	closed string
	// took is the last message handed to a session's chat, and tookOn that
	// session.
	took   string
	tookOn string
}

// spawnTerminal is the chat too: auth-fix (s2) is drawn as one.
func (*spawnTerminal) Drawn(id string) bool { return id == "s2" }

func (*spawnTerminal) Open(context.Context, string) error { return nil }

func (s *spawnTerminal) Take(id, text string, _ []api.DropAttachment) (relay.HandedPrompt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.took, s.tookOn = text, id
	return relay.HandedPrompt{Await: func(context.Context) relay.PromptReceipt {
		return relay.PromptReceipt{State: relay.PromptAcked}
	}}, nil
}

func (*spawnTerminal) SteerRunning(string, string) (bool, error) { return false, nil }

func (*spawnTerminal) Cancel(context.Context, api.SessionIDOptions) (api.None, error) {
	return api.None{}, nil
}

func (*spawnTerminal) Options(context.Context, api.SessionIDOptions) ([]api.ChatOption, error) {
	return nil, nil
}

func (*spawnTerminal) SetOption(context.Context, api.ChatSetOptionOptions) (api.None, error) {
	return api.None{}, nil
}

func (s *spawnTerminal) Start(_ context.Context, opts api.StartOptions) (api.None, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cwd, s.kind = opts.Cwd, opts.Kind
	return api.None{}, nil
}

// Nothing renamed itself here either, so a session is addressed by the name
// lich derives for it.
func (*spawnTerminal) AgentName(string) string { return "" }

func (*spawnTerminal) Resumable(string, string, string) bool { return true }

func (*spawnTerminal) CompactCommand(context.Context, api.SessionIDOptions) (string, error) {
	return "/compact", nil
}

func (*spawnTerminal) New(context.Context, api.SessionIDOptions) (api.None, error) {
	return api.None{}, nil
}

func (*spawnTerminal) SuggestProfile(string, string) error { return nil }

func (s *spawnTerminal) CloseBy(id, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = id
	return nil
}

// wiredSpawn serves spawn behind the real RPC dispatcher and returns the session
// environment a PTY would carry, plus the workspace and the terminal it drives.
func wiredSpawn(t *testing.T, git *spawnGit) (func(string) string, *spawnStore, *spawnTerminal) {
	t.Helper()
	rows := &spawnStore{}
	term := &spawnTerminal{}
	dispatcher := rpc.New()
	svc := spawn.New(rows, git, term, nil)
	svc.SetChat(term)
	routes.Spawn(dispatcher, svc)

	server := httptest.NewServer(dispatcher)
	t.Cleanup(server.Close)
	port := strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)
	return sessionEnv(port), rows, term
}

// TestOpenOverTheRealDispatcher proves the options `lich open` posts land on
// spawn.Open's fields — a misnamed tag here would otherwise drop the option
// in silence and open the session on its default.
func TestOpenOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, term := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"open", "--kind", "codex", "--model", "gpt-5.2", "--effort", "high", "--folder", "Apps"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"Session 4"`) {
		t.Errorf("stdout = %q, want the label the project's counter gave it", stdout.String())
	}
	if rows.rows != 1 {
		t.Errorf("wrote %d rows, want 1", rows.rows)
	}
	if term.kind != "codex" || term.cwd != "/src/lich" {
		t.Errorf("started %q in %q, want codex in the project directory", term.kind, term.cwd)
	}
	if rows.model != "gpt-5.2" {
		t.Errorf("row model = %q, want the one the flag named", rows.model)
	}
	if rows.effort != "high" {
		t.Errorf("row effort = %q, want the one the flag named", rows.effort)
	}
	if rows.insertFolder != "Apps" || rows.filed != [2]string{} {
		t.Errorf("inserted under %q, filed %v; want the folder the flag named on the insert itself",
			rows.insertFolder, rows.filed)
	}
}

// TestOpenUltracodeOverTheRealDispatcher proves the trailing boolean lands on
// spawn.Open's ultracode, the one argument the codex case above cannot carry.
func TestOpenUltracodeOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, term := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"open", "--kind", "claude", "--effort", "medium", "--ultracode"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if term.kind != "claude" {
		t.Errorf("started %q, want claude", term.kind)
	}
	if !rows.ultracode {
		t.Error("row ultracode = false, want the flag recorded")
	}
	if rows.effort != "medium" {
		t.Errorf("row effort = %q, want medium beside ultracode", rows.effort)
	}
}

// TestOpenSubagentOverTheRealDispatcher proves the options `lich open
// --subagent` posts land on spawn.OpenSubagent's fields.
func TestOpenSubagentOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, term := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{
		"open", "--subagent", "--kind", "claude", "--model", "opus", "--effort", "high",
		"--ultracode", "--json", "--prompt", "port the parser",
	}
	// The hand-off has no relay behind this dispatcher, so it fails after the
	// open, which is the part under test.
	Run(args, "test", env, &stdout, &stderr)
	if rows.rows != 1 || !rows.subagent {
		t.Fatalf("rows %d, subagent %v; want one marked row (stderr %q)", rows.rows, rows.subagent, stderr.String())
	}
	if term.kind != "claude" || term.cwd != "/src/lich" {
		t.Errorf("started %q in %q, want claude in the caller's checkout", term.kind, term.cwd)
	}
	if rows.model != "opus" || rows.effort != "high" || !rows.ultracode {
		t.Errorf("row %q %q %v, want every override", rows.model, rows.effort, rows.ultracode)
	}
	if rows.filed[1] != "sender" {
		t.Errorf("filed = %v, want the caller's label", rows.filed)
	}
}

// TestCloseOverTheRealDispatcher proves the options `lich close` posts land on
// spawn.Close's fields. It closes the last session in a dirty checkout, the
// case that reads every one of them: a worktree word in the project's field
// resolves no session at all, and a --force that misses its own is a removal
// refused rather than the one the caller asked for.
func TestCloseOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	git := &spawnGit{dirty: true}
	env, _, term := wiredSpawn(t, git)

	var stdout, stderr bytes.Buffer
	args := []string{"close", "--project", "lich", "--worktree", "remove", "--force", "auth-fix"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if term.closed != "s2" {
		t.Errorf("closed terminal %q, want the target session's", term.closed)
	}
	if git.removed != "/wt/auth-fix" || !git.forced {
		t.Errorf("removed %q (forced %v), want the target's checkout, forced", git.removed, git.forced)
	}
	if !strings.Contains(stdout.String(), "/wt/auth-fix") {
		t.Errorf("stdout = %q, want the checkout that went with the session", stdout.String())
	}
}

// TestCloseProjectOverTheRealDispatcher proves the options `lich close-project`
// posts land on spawn.CloseProject's fields: the project resolves, and the
// caller's session, which runs in it, is what refuses the close.
func TestCloseProjectOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, term := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"close-project", "lich"}, "test", env, &stdout, &stderr); code == 0 {
		t.Fatalf("closed the project the command runs in; stdout = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), `"lich" is the project this session runs in`) {
		t.Errorf("stderr = %q, want the caller's own project refused", stderr.String())
	}
	if rows.closedProject != "" || term.closed != "" {
		t.Errorf("closed project %q, terminal %q, for a refused close", rows.closedProject, term.closed)
	}
}

// TestRenameOverTheRealDispatcher proves the options `lich rename` posts land
// on spawn.Rename's fields. Target and label are two strings side by side, and
// swapped the command renames the wrong session to the name of the right one.
func TestRenameOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"rename", "--project", "lich", "auth-fix", "the login bug"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if rows.renamed != [2]string{"s2", "the login bug"} {
		t.Errorf("renamed = %v, want the target session under the new name", rows.renamed)
	}
	if !strings.Contains(stdout.String(), `"auth-fix" to "the login bug"`) {
		t.Errorf("stdout = %q, want both ends of the change", stdout.String())
	}
}

// TestRenameWithoutATargetRenamesTheCallersOwnSession proves the one-argument
// form reads the label rather than a session: LICH_SESSION_ID is the target, and
// a client that posted the name in the target's slot would resolve no session.
func TestRenameWithoutATargetRenamesTheCallersOwnSession(t *testing.T) {
	t.Parallel()
	env, rows, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"rename", "planner"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if rows.renamed != [2]string{"s1", "planner"} {
		t.Errorf("renamed = %v, want the calling session under the new name", rows.renamed)
	}
}

// TestControlOverTheRealDispatcher proves the options `lich control` posts land
// on spawn.Control's fields: the action, the name and its arguments are strings
// side by side, and a misnamed tag would run the wrong command.
func TestControlOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, _, term := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"control", "--project", "lich", "auth-fix", "command", "/compact", "keep the plan"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if term.tookOn != "s2" || term.took != "/compact keep the plan" {
		t.Errorf("took %q on %q, want the command and its arguments on s2", term.took, term.tookOn)
	}
	if stdout.String() != "\"auth-fix\" started a turn on /compact.\n" {
		t.Errorf("stdout = %q", stdout.String())
	}
}

// TestWorktreesOverTheRealDispatcher proves `lich worktrees` posts the caller's
// session and the project name in their own fields: swapped, the app resolves
// the project by a session id and finds none.
func TestWorktreesOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	git := &spawnGit{dirty: true, checkouts: []project.Worktree{{Name: "auth-fix", Path: "/wt/auth-fix"}}}
	env, _, _ := wiredSpawn(t, git)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"worktrees", "--project", "lich"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "auth-fix\tuncommitted\tauth-fix") {
		t.Errorf("stdout = %q, want the checkout, its state and the session in it", stdout.String())
	}
}

// TestFileOverTheRealDispatcher proves the options `lich file` posts land on
// spawn.File's fields. Target and folder are two strings side by side, and
// swapped the command files the wrong session under the name of the right one.
func TestFileOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"file", "--project", "lich", "auth-fix", "Infra"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if rows.filed != [2]string{"s2", "Infra"} {
		t.Errorf("filed = %v, want the target session under the folder", rows.filed)
	}
	if !strings.Contains(stdout.String(), `"auth-fix" under "Infra"`) {
		t.Errorf("stdout = %q, want where the session is now", stdout.String())
	}
}

// TestFileWithoutATargetFilesTheCallersOwnSession proves the one-argument form
// reads the folder rather than a session, as rename's does.
func TestFileWithoutATargetFilesTheCallersOwnSession(t *testing.T) {
	t.Parallel()
	env, rows, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"file", "Planning"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if rows.filed != [2]string{"s1", "Planning"} {
		t.Errorf("filed = %v, want the calling session under the folder", rows.filed)
	}
}

// TestFoldersOverTheRealDispatcher proves `lich folders` posts the caller's
// session and the project name in their own fields, as `lich worktrees` does.
func TestFoldersOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, _, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"folders", "--project", "lich"}, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Apps\tauth-fix") {
		t.Errorf("stdout = %q, want the folder and the session in it", stdout.String())
	}
}

// TestRenameFolderOverTheRealDispatcher proves the options `lich rename-folder`
// posts land on spawn.RenameFolder's fields: the old name and the new one
// swapped would match no folder.
func TestRenameFolderOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"rename-folder", "--project", "lich", "Apps", "Applications"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if rows.refolded != [3]string{"p1", "Apps", "Applications"} {
		t.Errorf("refolded = %v, want the project's folder under the new name", rows.refolded)
	}
	if !strings.Contains(stdout.String(), `"auth-fix" from folder "Apps" to "Applications"`) {
		t.Errorf("stdout = %q, want every session that moved", stdout.String())
	}
}

// TestColorFolderOverTheRealDispatcher proves the options `lich color-folder`
// posts land on spawn.ColorFolder's fields: the folder and the color swapped
// would be refused as no such folder.
func TestColorFolderOverTheRealDispatcher(t *testing.T) {
	t.Parallel()
	env, rows, _ := wiredSpawn(t, &spawnGit{})

	var stdout, stderr bytes.Buffer
	args := []string{"color-folder", "--project", "lich", "Apps", "teal"}
	if code := Run(args, "test", env, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if rows.colored != [3]string{"p1", "Apps", "teal"} {
		t.Errorf("colored = %v, want the project's folder painted teal", rows.colored)
	}
	if !strings.Contains(stdout.String(), `Painted "auth-fix" in folder "Apps" teal.`) {
		t.Errorf("stdout = %q, want every session painted", stdout.String())
	}
}

// TestOpenAcrossVersions proves spawn.Open and spawn.OpenSubagent take what a
// newer or an older lich posts: a package manager replaces the binary under a
// running backend, so the CLI and `lich mcp` routinely speak to a backend of
// another release. An option the backend does not know yet is dropped, and one
// the client does not know yet is its zero value.
func TestOpenAcrossVersions(t *testing.T) {
	t.Parallel()
	bodies := map[string]string{
		"spawn.Open newer client":         `[{"from":"s1","kind":"codex","folder":"Apps","optionFromTheFuture":true}]`,
		"spawn.Open older client":         `[{"from":"s1","kind":"codex"}]`,
		"spawn.OpenSubagent newer client": `[{"from":"s1","kind":"codex","effort":"high","optionFromTheFuture":true}]`,
		"spawn.OpenSubagent older client": `[{"from":"s1","kind":"codex"}]`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			method, _, _ := strings.Cut(name, " ")
			term := &spawnTerminal{}
			dispatcher := rpc.New()
			routes.Spawn(dispatcher, spawn.New(&spawnStore{}, &spawnGit{}, term, nil))

			recorder := httptest.NewRecorder()
			dispatcher.ServeHTTP(recorder, httptest.NewRequest("POST", "/rpc/"+method, strings.NewReader(body)))
			if recorder.Code != 200 {
				t.Fatalf("status = %d, body = %q", recorder.Code, recorder.Body.String())
			}
			if term.kind != "codex" {
				t.Errorf("started %q, want codex", term.kind)
			}
		})
	}
}

// postRaw posts body to method on dispatcher as a client of another release
// would, fails the test unless the call succeeds, and returns what it answered.
func postRaw(t *testing.T, dispatcher *rpc.Handler, method, body string) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	dispatcher.ServeHTTP(recorder, httptest.NewRequest("POST", "/rpc/"+method, strings.NewReader(body)))
	if recorder.Code != 200 {
		t.Fatalf("status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	return recorder.Body.String()
}

// TestSpawnCallsAcrossVersions is TestOpenAcrossVersions for the rest of the
// spawn calls a session makes: each body carries a field the backend does not
// know and leaves out one it does, and the call still lands on the target.
func TestSpawnCallsAcrossVersions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		method, body string
		landed       func(rows *spawnStore, term *spawnTerminal, answer string) bool
	}{
		{
			"spawn.Close",
			`[{"from":"s1","target":"auth-fix","project":"lich","worktree":"remove","optionFromTheFuture":true}]`,
			func(_ *spawnStore, term *spawnTerminal, _ string) bool { return term.closed == "s2" },
		},
		{
			"spawn.Control",
			`[{"from":"s1","target":"auth-fix","project":"lich","action":"command","value":"/compact","optionFromTheFuture":true}]`,
			func(_ *spawnStore, term *spawnTerminal, _ string) bool {
				return term.tookOn == "s2" && term.took == "/compact"
			},
		},
		{
			"spawn.File",
			`[{"from":"s1","target":"auth-fix","folder":"Infra","optionFromTheFuture":true}]`,
			func(rows *spawnStore, _ *spawnTerminal, _ string) bool { return rows.filed == [2]string{"s2", "Infra"} },
		},
		{
			"spawn.Rename",
			`[{"from":"s1","target":"auth-fix","label":"planner","optionFromTheFuture":true}]`,
			func(rows *spawnStore, _ *spawnTerminal, _ string) bool {
				return rows.renamed == [2]string{"s2", "planner"}
			},
		},
		{
			"spawn.Folders",
			`[{"from":"s1","optionFromTheFuture":true}]`,
			func(_ *spawnStore, _ *spawnTerminal, answer string) bool { return strings.Contains(answer, "Apps") },
		},
		{
			"spawn.RenameFolder",
			`[{"from":"s1","folder":"Apps","to":"Applications","optionFromTheFuture":true}]`,
			func(rows *spawnStore, _ *spawnTerminal, _ string) bool {
				return rows.refolded == [3]string{"p1", "Apps", "Applications"}
			},
		},
		{
			"spawn.ColorFolder",
			`[{"from":"s1","folder":"Apps","color":"teal","optionFromTheFuture":true}]`,
			func(rows *spawnStore, _ *spawnTerminal, _ string) bool {
				return rows.colored == [3]string{"p1", "Apps", "teal"}
			},
		},
		{
			"spawn.Worktrees",
			`[{"from":"s1","optionFromTheFuture":true}]`,
			func(_ *spawnStore, _ *spawnTerminal, answer string) bool { return strings.HasPrefix(answer, "[") },
		},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			rows, term := &spawnStore{}, &spawnTerminal{}
			dispatcher := rpc.New()
			svc := spawn.New(rows, &spawnGit{}, term, nil)
			svc.SetChat(term)
			routes.Spawn(dispatcher, svc)

			answer := postRaw(t, dispatcher, tc.method, tc.body)
			if !tc.landed(rows, term, answer) {
				t.Errorf("the call did not land: rows %+v, terminal %+v, answer %q", rows, term, answer)
			}
		})
	}
}

// TestSendsAcrossVersions is the same for the three ways to send: a field the
// backend does not know is dropped, and the project left out searches them all.
func TestSendsAcrossVersions(t *testing.T) {
	t.Parallel()
	for _, method := range []string{"relay.Send", "relay.SendPrivate", "relay.SendSubagent"} {
		t.Run(method, func(t *testing.T) {
			term := &wiredTerminal{}
			dispatcher := rpc.New()
			routes.Relay(dispatcher, relay.New(wiredSessions{}, term, nil))

			postRaw(t, dispatcher, method,
				`[{"from":"s1","target":"docs","prompt":"run the tests","waitSeconds":1,"optionFromTheFuture":true}]`)
			if !strings.Contains(term.message(), "run the tests") {
				t.Errorf("typed %q, want the prompt", term.message())
			}
		})
	}
}

// TestRelayCallsAcrossVersions is the same for the rest of the relay calls a
// session makes, each body with a field the backend does not know.
func TestRelayCallsAcrossVersions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		method, body string
		landed       func(term *wiredTerminal, answer string) bool
	}{
		{"relay.Peers", `[{"from":"s1","optionFromTheFuture":true}]`,
			func(_ *wiredTerminal, answer string) bool { return strings.Contains(answer, `"docs"`) }},
		{"relay.Self", `[{"from":"s1","optionFromTheFuture":true}]`,
			func(_ *wiredTerminal, answer string) bool { return strings.Contains(answer, `"sender"`) }},
		{"relay.Collect", `[{"from":"s1","optionFromTheFuture":true}]`,
			func(_ *wiredTerminal, answer string) bool { return strings.HasPrefix(answer, "{") }},
		{"relay.CollectNow", `[{"from":"s1","optionFromTheFuture":true}]`,
			func(_ *wiredTerminal, answer string) bool { return strings.HasPrefix(answer, "{") }},
		{"relay.Insert", `[{"from":"s1","target":"docs","text":"hello","optionFromTheFuture":true}]`,
			func(term *wiredTerminal, _ string) bool { return strings.Contains(term.message(), "hello") }},
		{"relay.Focus", `[{"from":"s1","target":"docs","optionFromTheFuture":true}]`,
			func(_ *wiredTerminal, answer string) bool { return strings.Contains(answer, `"docs"`) }},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			term := &wiredTerminal{}
			dispatcher := rpc.New()
			routes.Relay(dispatcher, relay.New(wiredSessions{}, term, nil))

			if answer := postRaw(t, dispatcher, tc.method, tc.body); !tc.landed(term, answer) {
				t.Errorf("the call did not land: typed %q, answer %q", term.message(), answer)
			}
		})
	}
}

// TestErrandAcrossVersions takes one errand through relay.Wait and relay.Reply
// as a client of another release would post them: the reply leaves the ticket
// out, which answers the one errand open against the replier.
func TestErrandAcrossVersions(t *testing.T) {
	t.Parallel()
	dispatcher := rpc.New()
	routes.Relay(dispatcher, relay.New(wiredSessions{}, &wiredTerminal{}, nil))

	var sent relay.Result
	answer := postRaw(t, dispatcher, "relay.Send", `[{"from":"s1","target":"docs","prompt":"run the tests","waitSeconds":1}]`)
	if err := json.Unmarshal([]byte(answer), &sent); err != nil || sent.Ticket == "" {
		t.Fatalf("send answered %q, want a ticket", answer)
	}
	postRaw(t, dispatcher, "relay.Wait", `[{"ticket":"`+sent.Ticket+`","waitSeconds":1,"optionFromTheFuture":true}]`)
	postRaw(t, dispatcher, "relay.Reply", `[{"from":"s2","answer":"3 failures","optionFromTheFuture":true}]`)

	waited := postRaw(t, dispatcher, "relay.Wait", `[{"ticket":"`+sent.Ticket+`","waitSeconds":1}]`)
	if !strings.Contains(waited, "3 failures") {
		t.Errorf("wait answered %q, want the reply", waited)
	}
}
