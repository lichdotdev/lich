// The suite spawns /bin/cat and /bin/sh under real PTYs, so it is Unix-only;
// the pure helpers it also covers (resumeArgs, childEnv, resolveCommand) are
// platform-independent logic exercised here all the same. A Windows CI run
// needs its own conpty-backed spawn tests before this tag can narrow.
//go:build !windows

package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/testexec"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/subagent"
)

// stubBins is a Store returning a fixed binary path and project directory,
// for tests that never spawn. Its write methods are no-ops — none of these tests
// exercise the SessionStart or ai-title paths — while providerSession and its
// error drive the context-usage read (usage_test.go).
//
// The cost side is a real (if tiny) implementation rather than a no-op: the
// ledger is what makes a second read resume instead of recount, so a stub that
// forgot it would let that contract pass untested. ledgers is a map so the
// value receivers can still write to it; a test that exercises cost builds one
// with newCostStore.
type stubBins struct {
	views             map[string]string
	bin               string
	projectPath       string
	providerSession   string
	providerErr       error
	holder            string // the other open card ConversationHolder names
	model             string
	effort            string
	sandbox           string
	sandboxOn         bool
	sshAgent          bool
	ghToken           bool
	ghAccount         string
	skipPerms         bool
	ultracode         bool
	pasteUnfold       bool
	subagentDepth     int
	subagentParents   map[string]int
	inheritedSubagent map[string]int
	// sessionUltracode is the per-session flag a session opened with ultracode
	// carries on its row, apart from the provider-wide ultracode above.
	sessionUltracode bool
	// ultracodeParents are the conversations whose session runs ultracode, the
	// rows store.InheritUltracode looks a fork's parent up in.
	ultracodeParents map[string]bool
	// inherited records the forks InheritUltracode turned ultracode on for.
	inherited map[string]bool
	costOn    bool
	ledgers   map[string]stubLedger
	// resets records the rows saved as a count from the top, when set.
	resets map[string]bool
	// owed is what OwedTokens answers per row, and priced what a save handed
	// back of it (store.Ledger.Owed), when set.
	owed, priced map[string][]store.Owed
	// The transcript that billed each response, keyed by session and response,
	// the shape store.SaveCostResponses writes.
	responses map[string]string
	ports     map[string]int
	// Whole seconds per session, the shape store.AddHandsOn accumulates into.
	// Nil until a test cares: the flush only ever writes for a session the
	// accumulator actually counted something for.
	handsOn map[string]int64
	// The MCP servers the spawn recorded per session, the shape
	// store.SetSessionMCPServers writes. Nil until a test cares.
	mcpServers map[string][]string
	// The home paths the spawn's sandbox skipped for being symlinks, per
	// session, the shape store.SetSessionSandboxLinks writes. Nil until a test
	// cares; sandboxLinksErr is that write refusing, which a spawn survives.
	sandboxLinks    map[string][]string
	sandboxLinksErr error
	// What each session inherited from the conversation it was forked from, the
	// shape store.SaveForkCostOffset writes. Nil until a test cares.
	forkOffsets map[string]float64
	// One field per cost method, because the four failures are four different
	// stories: a ledger that cannot be read, one that cannot be written, a
	// total that cannot be summed, and a fork's offset that cannot be recorded.
	// A single error field would let a test claim the path it never reached.
	ledgerErr, saveLedgerErr, sessionCostErr, forkOffsetErr error
	// The billed responses failing to be read, or to be recorded.
	countedErr, saveResponsesErr error
	// The Claude Code profile every session row reads back, and the failure of
	// that read; movedProfiles records SetSessionProfile per session once a test
	// makes it, and then answers for that session.
	profile       string
	profileErr    error
	movedProfiles map[string]string
	// kinds are the providers SessionKind answers per session; a session not
	// listed has no recorded kind.
	kinds map[string]string
	// filesKeys are what SessionFilesKey answers per session; a session not
	// listed keys its files by its own id.
	filesKeys map[string]string
	// cardsOff are the providers whose subagent cards Settings › Subagents
	// turned off; brought is what store.SetSessionBrought wrote per card. Nil
	// until a test cares.
	cardsOff map[string]bool
	brought  map[string][]string
	// lean is what SessionLean answers for every session.
	lean bool
}

// stubLedger mirrors one session_costs row.
type stubLedger struct {
	offset      int64
	lastMessage string
	cost        float64
	tokens      store.Tokens
	provider    string
	model       string
	unpriced    bool
	reported    bool
}

// newCostStore is a stubBins with the cost readout on and an empty ledger.
func newCostStore(providerSession string) stubBins {
	return stubBins{
		providerSession: providerSession,
		costOn:          true,
		ledgers:         make(map[string]stubLedger),
		responses:       make(map[string]string),
	}
}

func (s stubBins) ProviderBin(_, _ string) string      { return s.bin }
func (s stubBins) SkipPermissions(_, _, _ string) bool { return s.skipPerms }
func (s stubBins) ProjectPath(_ string) string         { return s.projectPath }
func (s stubBins) SessionModel(_ string) string        { return s.model }
func (s stubBins) SessionEffort(_ string) string       { return s.effort }
func (s stubBins) Ultracode(_ string) bool             { return s.ultracode }
func (s stubBins) PasteUnfold(_ string) bool           { return s.pasteUnfold }
func (s stubBins) SessionView(id string) string        { return s.views[id] }
func (s stubBins) SessionFilesKey(id string) string {
	if key, ok := s.filesKeys[id]; ok {
		return key
	}
	return id
}
func (s stubBins) SessionSubagentDepth(id string) int {
	if depth, ok := s.inheritedSubagent[id]; ok {
		return depth
	}
	return s.subagentDepth
}
func (s stubBins) InheritSubagent(sessionID, forkedFrom string) error {
	if depth := s.subagentParents[forkedFrom]; depth > 0 {
		s.inheritedSubagent[sessionID] = depth
	}
	return nil
}
func (s stubBins) SessionLean(string) bool { return s.lean }
func (s stubBins) SessionUltracode(id string) bool {
	return s.sessionUltracode || s.inherited[id]
}

func (s stubBins) InheritUltracode(sessionID, forkedFrom string) error {
	if s.ultracodeParents[forkedFrom] {
		s.inherited[sessionID] = true
	}
	return nil
}
func (s stubBins) SessionSandbox(_ string) string      { return s.sandbox }
func (s stubBins) SetSessionSandbox(_, _ string) error { return nil }

func (s stubBins) SetSessionMCPServers(id string, servers []string) error {
	if s.mcpServers != nil {
		s.mcpServers[id] = servers
	}
	return nil
}

func (s stubBins) SetSessionSandboxLinks(id string, links []string) error {
	if s.sandboxLinksErr != nil {
		return s.sandboxLinksErr
	}
	if s.sandboxLinks != nil {
		s.sandboxLinks[id] = links
	}
	return nil
}

func (s stubBins) SetSessionBrought(id string, items []string) error {
	if s.brought != nil {
		s.brought[id] = items
	}
	return nil
}

func (s stubBins) SubagentCards(kind string) bool { return !s.cardsOff[kind] }

func (s stubBins) SandboxDefault(_, _, _ string) bool   { return s.sandboxOn }
func (s stubBins) SandboxSSHAgent(_ string) bool        { return s.sshAgent }
func (s stubBins) SandboxGHToken(_ string) bool         { return s.ghToken }
func (s stubBins) GHAccountForPath(_ string) string     { return s.ghAccount }
func (s stubBins) SetProviderSession(_, _ string) error { return nil }

func (s stubBins) ConversationHolder(_, _ string) (string, error) { return s.holder, nil }

func (s stubBins) WorktreePorts() map[string]int {
	if s.ports == nil {
		return map[string]int{}
	}
	return s.ports
}

func (s stubBins) SetWorktreePort(path string, port int) error {
	if s.ports != nil {
		s.ports[path] = port
	}
	return nil
}

func (s stubBins) ProviderSession(_ string) (string, error) {
	return s.providerSession, s.providerErr
}

func (s stubBins) SessionProfile(id string) (string, error) {
	if moved, ok := s.movedProfiles[id]; ok {
		return moved, nil
	}
	return s.profile, s.profileErr
}

func (s stubBins) SessionKind(id string) string { return s.kinds[id] }

func (s stubBins) SetSessionProfile(id, profile string) error {
	if s.movedProfiles != nil {
		s.movedProfiles[id] = profile
	}
	return nil
}
func (s stubBins) SetSessionTitle(_, _ string) (bool, error) { return false, nil }
func (s stubBins) SetSessionUnread(_ context.Context, opts api.SessionUnreadOptions) (api.None, error) {
	return api.None{}, nil
}

func (s stubBins) MarkTurn(string, bool) (bool, error) { return false, nil }

func (s stubBins) TakeCut(string) (bool, error) { return false, nil }

func (s stubBins) CostReadout() bool { return s.costOn }

func (s stubBins) TokenLedger() bool { return true }

func (s stubBins) CostLedger(sessionID, transcriptID string) (store.Ledger, error) {
	if s.ledgerErr != nil {
		return store.Ledger{}, s.ledgerErr
	}
	ledger := s.ledgers[sessionID+"\x00"+transcriptID]
	return store.Ledger{
		Offset: ledger.offset, LastMessage: ledger.lastMessage, CostUSD: ledger.cost,
		Tokens: ledger.tokens, Unpriced: ledger.unpriced, Reported: ledger.reported,
	}, nil
}

// SaveCostLedger keeps a row the way the store does. A stub with no map
// records nothing.
func (s stubBins) SaveCostLedger(sessionID, transcriptID string, l store.Ledger) error {
	if s.saveLedgerErr != nil {
		return s.saveLedgerErr
	}
	if s.ledgers == nil {
		return nil
	}
	key := sessionID + "\x00" + transcriptID
	if s.priced != nil && len(l.Owed) > 0 {
		s.priced[key] = l.Owed
	}
	saved := stubLedger{l.Offset, l.LastMessage, l.CostUSD, l.Tokens, l.Provider, l.Model, l.Unpriced, false}
	if l.Unpriced {
		// The store keeps the cost the row had.
		saved.cost = s.ledgers[key].cost
	}
	s.ledgers[key] = saved
	return nil
}

func (s stubBins) ForkHistoryTokens(string) (store.Tokens, bool, error) {
	return store.Tokens{}, false, nil
}

func (s stubBins) PriceForkHistory(string, float64) error { return nil }

func (s stubBins) OwedTokens(sessionID, transcriptID string) ([]store.Owed, error) {
	return s.owed[sessionID+"\x00"+transcriptID], nil
}

// ResetCostLedger is SaveCostLedger here: the stub holds no row counted
// before tokens were.
func (s stubBins) ResetCostLedger(sessionID, transcriptID string, l store.Ledger) error {
	if s.resets != nil {
		s.resets[sessionID+"\x00"+transcriptID] = true
	}
	return s.SaveCostLedger(sessionID, transcriptID, l)
}

// No conversation of the stub's ran before the ledger.
func (s stubBins) HistoryCounted(_ string) error              { return nil }
func (s stubBins) RecountPriced(_, _ string) error            { return nil }
func (s stubBins) HistoryUnpriced(_, _ string) bool           { return false }
func (s stubBins) CountedBeforeTokens(_ string) (bool, error) { return false, nil }
func (s stubBins) SaveForkHistoryOffset(sessionID, forkedFrom string, _ store.Ledger) error {
	return s.SaveForkCostOffset(sessionID, forkedFrom)
}

func (s stubBins) CountedElsewhere(sessionID, transcriptID, responseID string) (bool, error) {
	if s.countedErr != nil {
		return false, s.countedErr
	}
	owner, ok := s.responses[sessionID+"\x00"+responseID]
	return ok && owner != transcriptID, nil
}

// SaveCostResponses keeps the first transcript to bill a response, as the
// store's INSERT OR IGNORE does. A stub with no map records nothing.
func (s stubBins) SaveCostResponses(sessionID, transcriptID string, responseIDs []string) error {
	if s.saveResponsesErr != nil {
		return s.saveResponsesErr
	}
	for _, responseID := range responseIDs {
		key := sessionID + "\x00" + responseID
		if _, ok := s.responses[key]; !ok && s.responses != nil {
			s.responses[key] = transcriptID
		}
	}
	return nil
}

// SaveForkCostOffset mirrors the store's own arithmetic: the offset is the raw
// ledger cost of the conversation being forked, whichever session ran it.
func (s stubBins) SaveForkCostOffset(sessionID, forkedFrom string) error {
	if s.forkOffsetErr != nil {
		return s.forkOffsetErr
	}
	if s.forkOffsets == nil {
		return nil
	}
	offset := 0.0
	for key, ledger := range s.ledgers {
		if strings.HasSuffix(key, "\x00"+forkedFrom) {
			offset += ledger.cost
		}
	}
	s.forkOffsets[sessionID] = offset
	return nil
}

func (s stubBins) ReplaceConversationCost(sessionID, conversationID string, l store.Ledger) error {
	if s.saveLedgerErr != nil {
		return s.saveLedgerErr
	}
	// The store carries the tokens the replaced rows had counted.
	conversation := sessionID + "\x00" + conversationID
	if s.priced != nil && len(l.Owed) > 0 {
		s.priced[conversation] = l.Owed
	}
	carried := s.ledgers[conversation].tokens
	for key, ledger := range s.ledgers {
		if strings.HasPrefix(key, conversation+"/") {
			carried = store.Tokens{
				Input: carried.Input + ledger.tokens.Input, Output: carried.Output + ledger.tokens.Output,
				CacheRead:  carried.CacheRead + ledger.tokens.CacheRead,
				CacheWrite: carried.CacheWrite + ledger.tokens.CacheWrite,
			}
			delete(s.ledgers, key)
		}
	}
	s.ledgers[conversation] = stubLedger{cost: l.CostUSD, tokens: carried, provider: l.Provider, model: l.Model, reported: true}
	return nil
}

func (s stubBins) SessionCost(sessionID string) (float64, error) {
	if s.sessionCostErr != nil {
		return 0, s.sessionCostErr
	}
	total := 0.0
	for key, ledger := range s.ledgers {
		if strings.HasPrefix(key, sessionID+"\x00") {
			total += ledger.cost
		}
	}
	return max(0, total-s.forkOffsets[sessionID]), nil
}

func (s stubBins) AddHandsOn(sessionID string, seconds int64) error {
	if s.handsOn != nil {
		s.handsOn[sessionID] += seconds
	}
	return nil
}

func (s stubBins) HandsOn(sessionID string) (int64, error) { return s.handsOn[sessionID], nil }

// TestChildEnvStripsAppImageVars proves the AppImage runtime variables that break
// mise/asdf shims are dropped while the real user environment is passed through.
func TestChildEnvStripsAppImageVars(t *testing.T) {
	t.Parallel()
	in := []string{
		"PATH=/usr/bin",
		"ARGV0=lich.AppImage",
		"APPIMAGE=/tmp/lich.AppImage",
		"APPDIR=/tmp/.mount_lich",
		"OWD=/home/user",
		"HOME=/home/user",
	}
	got := strings.Join(childEnv(in), "\n")
	for _, want := range []string{"PATH=/usr/bin", "HOME=/home/user"} {
		if !strings.Contains(got, want) {
			t.Errorf("childEnv dropped %q", want)
		}
	}
	for _, gone := range []string{"ARGV0", "APPIMAGE", "APPDIR", "OWD"} {
		if strings.Contains(got, gone+"=") {
			t.Errorf("childEnv leaked AppImage var %q", gone)
		}
	}
}

// TestChildEnvOutsideAppImageIsUntouched proves the deb/rpm/dev case: without
// APPDIR nothing is dropped or rewritten, even values that look like mount
// paths or AppImage-ish keys the user happens to have set.
func TestChildEnvOutsideAppImageIsUntouched(t *testing.T) {
	t.Parallel()
	in := []string{
		"HOME=/home/user",
		"LD_LIBRARY_PATH=/opt/lib:/tmp/.mount_other/usr/lib",
		"WEBKIT_DISABLE_DMABUF_RENDERER=1",
	}
	got := childEnv(in)
	if strings.Join(got, "\n") != strings.Join(in, "\n") {
		t.Errorf("childEnv without APPDIR rewrote env:\n%v\nwant\n%v", got, in)
	}
}

// TestChildEnvScrubsMountPaths proves path lists lose only the entries under
// the AppImage mount: user-set entries survive, values reduced to nothing are
// dropped, and unrelated values are never rewritten.
func TestChildEnvScrubsMountPaths(t *testing.T) {
	t.Parallel()
	const mount = "/tmp/.mount_lich"
	in := []string{
		"APPDIR=" + mount,
		// User-set, not runtime-injected: must survive even inside an AppImage.
		"WEBKIT_DISABLE_DMABUF_RENDERER=1",
		"TARGET_APPIMAGE=/home/user/Applications/lich.AppImage",
		"REDIRECT_APPIMAGE=/home/user/Applications/lich.AppImage",
		"DESKTOPINTEGRATION=AppImageLauncher",
		// AppRun's "${LD_LIBRARY_PATH:-}" on an unset var leaves a trailing
		// empty entry; everything points into the mount, so the var must go.
		"LD_LIBRARY_PATH=" + mount + "/usr/lib/x86_64-linux-gnu:" + mount + "/usr/lib:",
		"PATH=" + mount + "/usr/bin:/usr/local/bin:/usr/bin",
		"XDG_DATA_DIRS=" + mount + "/usr/share:/usr/local/share:/usr/share",
		"GDK_PIXBUF_MODULE_FILE=" + mount + "/usr/lib/gdk-pixbuf-2.0/2.10.0/loaders.cache",
		"GREP_COLORS=ms=01;31:mc=01;31",
		"HOME=/home/user",
	}
	got := strings.Join(childEnv(in), "\n")

	for _, want := range []string{
		"PATH=/usr/local/bin:/usr/bin",
		"XDG_DATA_DIRS=/usr/local/share:/usr/share",
		"GREP_COLORS=ms=01;31:mc=01;31",
		"HOME=/home/user",
		"WEBKIT_DISABLE_DMABUF_RENDERER=1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("childEnv output missing %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{
		"LD_LIBRARY_PATH", "GDK_PIXBUF_MODULE_FILE",
		"TARGET_APPIMAGE", "REDIRECT_APPIMAGE",
		"DESKTOPINTEGRATION", "APPDIR",
	} {
		if strings.Contains(got, gone+"=") {
			t.Errorf("childEnv leaked %q:\n%s", gone, got)
		}
	}
	if strings.Contains(got, mount) {
		t.Errorf("childEnv leaked a mount path:\n%s", got)
	}
}

// TestChildEnvKeepsUserLibraryPath proves a user's own LD_LIBRARY_PATH suffix
// survives the scrub — AppRun prepends the mount to whatever was already set.
func TestChildEnvKeepsUserLibraryPath(t *testing.T) {
	t.Parallel()
	in := []string{
		"APPDIR=/tmp/.mount_lich",
		"LD_LIBRARY_PATH=/tmp/.mount_lich/usr/lib:/opt/cuda/lib64",
	}
	got := strings.Join(childEnv(in), "\n")
	if !strings.Contains(got, "LD_LIBRARY_PATH=/opt/cuda/lib64") {
		t.Errorf("childEnv lost the user's LD_LIBRARY_PATH:\n%s", got)
	}
}

// TestNewSessionEnv proves the service derives its session environment at
// construction: cleaned of AppImage leakage and terminated by TERM.
func TestNewSessionEnv(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, []string{"APPDIR=/tmp/.mount_lich", "ARGV0=lich.AppImage", "HOME=/home/user"}, events.New())
	got := strings.Join(svc.env, "\n")
	if strings.Contains(got, "ARGV0=") || strings.Contains(got, "APPDIR=") {
		t.Errorf("session env leaked AppImage vars:\n%s", got)
	}
	if !strings.Contains(got, "HOME=/home/user") || !strings.Contains(got, "TERM=xterm-256color") {
		t.Errorf("session env missing HOME or TERM:\n%s", got)
	}
}

// TestOperationsOnUnknownSessionAreNoops proves Resize/Close on a session that
// was never started return nil instead of panicking on a missing PTY, and that
// Write says it had nowhere to go: what it carried is lost otherwise, as a
// path the attach "+" wrote for a session drawn as a chat was.
func TestOperationsOnUnknownSessionAreNoops(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	if _, err := svc.Write(t.Context(), api.WriteOptions{ID: "ghost", Data: "hi"}); !errors.Is(err, errNoTerminal) {
		t.Errorf("Write unknown = %v, want errNoTerminal", err)
	}
	if err := svc.InterruptService("ghost"); err != nil {
		t.Errorf("InterruptService of a service not running = %v, want nil", err)
	}
	if _, err := svc.Resize(t.Context(), api.ResizeOptions{ID: "ghost", Cols: 80, Rows: 24}); err != nil {
		t.Errorf("Resize unknown = %v, want nil", err)
	}
	if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "ghost"}); err != nil {
		t.Errorf("Close unknown = %v, want nil", err)
	}
	if _, err := svc.SetVisible(t.Context(), api.SetVisibleOptions{ID: "ghost", Visible: true}); err != nil {
		t.Errorf("SetVisible unknown = %v, want nil", err)
	}
}

// TestSetVisibleReachesCoalescer proves the service routes visibility flips to
// the session's coalescer: output buffered while hidden is flushed when the
// session is made visible.
func TestSetVisibleReachesCoalescer(t *testing.T) {
	t.Parallel()
	emit, emits := captureEmit(1)
	out := newCoalescer(emit, time.Hour, time.Hour)
	out.SetVisible(false)
	out.Write([]byte("pending"))

	svc := New(stubBins{}, nil, events.New())
	sess := spawnSession(t)
	sess.out = out
	svc.sessions["s1"] = sess

	if _, err := svc.SetVisible(t.Context(), api.SetVisibleOptions{ID: "s1", Visible: true}); err != nil {
		t.Fatalf("SetVisible = %v, want nil", err)
	}
	select {
	case got := <-emits:
		if string(got) != "pending" {
			t.Errorf("flushed %q, want %q", got, "pending")
		}
	default:
		t.Error("SetVisible(true) did not flush the coalescer")
	}
}

// spawnSession starts /bin/cat under a PTY and returns a live session without
// going through Start, so no stream() goroutine emits events.
func spawnSession(t *testing.T) *session {
	t.Helper()
	p, err := startPTY(ptySpec{bin: "/bin/cat", cols: 80, rows: 24})
	if err != nil {
		t.Fatalf("startPTY: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return &session{pty: p, done: make(chan struct{})}
}

// TestWriteResizeCloseOnLiveSession drives a real session end to end: input is
// written, the window is resized and Close reaps the shell and drops it.
func TestWriteResizeCloseOnLiveSession(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	svc.sessions["s1"] = spawnSession(t)

	if _, err := svc.Write(t.Context(), api.WriteOptions{ID: "s1", Data: "hello"}); err != nil {
		t.Errorf("Write = %v, want nil", err)
	}
	if _, err := svc.Resize(t.Context(), api.ResizeOptions{ID: "s1", Cols: 100, Rows: 40}); err != nil {
		t.Errorf("Resize = %v, want nil", err)
	}
	if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
	if svc.ptyOf("s1") != nil {
		t.Error("session still present after Close")
	}
}

// TestStartIsNoopWhenAlreadyRunning proves Start returns without spawning a
// second shell for a session ID that is already tracked.
func TestStartIsNoopWhenAlreadyRunning(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	sess := spawnSession(t)
	svc.sessions["s1"] = sess

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cols: 80, Rows: 24}); err != nil {
		t.Errorf("Start(running) = %v, want nil", err)
	}
	if svc.sessions["s1"] != sess {
		t.Error("Start replaced the running session")
	}
}

// stayAliveBin writes a script that outlives Start, so the spawned session is
// still in the map when the test inspects it. A binary that exits on an
// unknown flag would race stream()'s cleanup.
func stayAliveBin(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-claude")
	if err := testexec.WriteFile(path, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatalf("write stub bin: %v", err)
	}
	return path
}

// echoBin writes a script that echoes its input like cat and ignores whatever
// arguments it is spawned with. A session spawn carries flags of lich's own now
// (the MCP registration), and plain /bin/cat would read those as file names,
// fail, and exit before the test could inspect the session.
func echoBin(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-claude")
	if err := testexec.WriteFile(path, []byte("#!/bin/sh\nexec cat\n"), 0o755); err != nil {
		t.Fatalf("write stub bin: %v", err)
	}
	return path
}

// spawnedArgs returns the argv of a session's spawned process. It reaches
// through the seam to the Unix implementation — these tests only run where a
// real PTY exists, and argv is not part of the ptyHandle contract.
func spawnedArgs(t *testing.T, svc *Service, id string) []string {
	t.Helper()
	p, ok := svc.sessions[id].pty.(*unixPTY)
	if !ok {
		t.Fatalf("session %q pty is %T, want *unixPTY", id, svc.sessions[id].pty)
	}
	return p.cmd.Args
}

// TestStartPassesResumeToTheProcess proves the resume id reaches the spawned
// binary's argv — the wiring resumeArgs' unit test cannot see.
func TestStartPassesResumeToTheProcess(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Resume: "abc-123", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	// A spawn also registers lich's MCP server, whose content
	// TestProviderArgsRegistersTheMCPServer pins; this test owns the resume id
	// reaching argv ahead of it.
	want := []string{bin, "--resume", "abc-123", "--mcp-config"}
	spawnPins(t, got, want...)
}

// TestStartForksIntoItsOwnConversation proves the fork reaches argv with the
// parent's id — and that the fork is *named*, under lich's derivation, which is
// the one place a spawn carrying a resume id still gets --name (nameArgs).
func TestStartForksIntoItsOwnConversation(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	_, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Resume: "abc-123", Fork: true, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	if name := spawnName(got); !strings.HasSuffix(name, "-s1") {
		t.Errorf("fork spawned under %q, want lich's derivation, ending in its id", name)
	}
	want := []string{bin, "--resume", "abc-123", "--fork-session", "--mcp-config"}
	spawnPins(t, got, want...)
}

// TestStartRefusesAForkTheProviderCannotSpell proves the guard sits in Start,
// not in the window's copy of the list: a fork for a kind with no verb would
// otherwise reopen the parent's own conversation under a second card, which
// is the one outcome a fork promises against. Nothing is spawned.
func TestStartRefusesAForkTheProviderCannotSpell(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	_, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "crush", Resume: "abc-123", Fork: true, Cols: 80, Rows: 24})
	if err == nil {
		t.Fatal("Start = nil, want a refusal for a kind that cannot fork")
	}
	if !strings.Contains(err.Error(), "crush") {
		t.Errorf("Start error = %q, want it to name the kind", err)
	}
	if svc.live("s1") {
		t.Error("session spawned despite the refusal")
	}
}

// TestStartRefusesAForkWithNothingToBranch: a fork carries the parent's id or
// it is not a fork — without one resumeArgs would start fresh and the card
// would claim a conversation it never copied.
func TestStartRefusesAForkWithNothingToBranch(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Fork: true, Cols: 80, Rows: 24}); err == nil {
		t.Fatal("Start = nil, want a refusal for a fork with no resume id")
	}
	if svc.live("s1") {
		t.Error("session spawned despite the refusal")
	}
}

// TestStartWithoutResumeSpawnsBare proves a session with no id to resume spawns
// the binary alone, with no dangling flag.
func TestStartWithoutResumeSpawnsBare(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	// A claude spawn is never bare now: it carries lich's MCP registration,
	// whose content TestProviderArgsRegistersTheMCPServer pins. What this test
	// owns is that no resume flag was invented alongside it.
	want := []string{bin, "--mcp-config"}
	spawnPins(t, got, want...)
}

// TestStartCarriesTheBriefingIntoTheSpawn proves lich's briefing reaches the
// process itself, and not only providerArgs. Every argv assertion around it
// goes through spawnPins, which drops the briefing before comparing — so
// nothing else here would notice it being lost between the two.
func TestStartCarriesTheBriefingIntoTheSpawn(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	flag := slices.Index(got, "--append-system-prompt")
	if flag < 0 || flag+1 >= len(got) {
		t.Fatalf("spawned argv = %v, want a briefing", got)
	}
	if !strings.Contains(got[flag+1], "subagent") {
		t.Errorf("briefing = %q, want the line it exists to draw", got[flag+1])
	}
}

// TestResolveBin proves an empty custom path falls back to the provider's
// default binary (and to defaultBin for an unknown kind), while a configured
// path is passed through unchanged.
func TestResolveBin(t *testing.T) {
	t.Parallel()
	if got := resolveBin("claude", ""); got != defaultBin {
		t.Errorf("resolveBin(claude, %q) = %q, want %q", "", got, defaultBin)
	}
	if got := resolveBin("codex", ""); got != "codex" {
		t.Errorf("resolveBin(codex, %q) = %q, want codex", "", got)
	}
	if got := resolveBin("mystery", ""); got != defaultBin {
		t.Errorf("resolveBin(unknown, %q) = %q, want %q", "", got, defaultBin)
	}
	if got := resolveBin("claude", "/opt/claude.sh"); got != "/opt/claude.sh" {
		t.Errorf("resolveBin custom = %q, want %q", got, "/opt/claude.sh")
	}
}

// TestResolveCommand proves kind selects between the user's shell and the
// Claude Code binary, with fallbacks when either source is empty.
func TestResolveCommand(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind, bin, shell, want string
	}{
		{"claude default", "claude", "", "/bin/zsh", defaultBin},
		{"claude custom bin", "claude", "/opt/claude.sh", "/bin/zsh", "/opt/claude.sh"},
		{"codex default", "codex", "", "/bin/zsh", "codex"},
		{"crush custom bin", "crush", "/opt/crush", "/bin/zsh", "/opt/crush"},
		{"unknown kind falls back", "mystery", "", "/bin/zsh", defaultBin},
		{"shell from env", KindShell, "/opt/claude.sh", "/bin/zsh", "/bin/zsh"},
		{"shell fallback", KindShell, "", "", defaultShell},
	}
	for _, tc := range cases {
		if got := resolveCommand(tc.kind, tc.bin, tc.shell); got != tc.want {
			t.Errorf("%s: resolveCommand(%q, %q, %q) = %q, want %q",
				tc.name, tc.kind, tc.bin, tc.shell, got, tc.want)
		}
	}
}

// TestProviderKindOutranksTheReport proves a session-start report cannot repaint
// a card lich itself chose the provider for. A harness can run another harness's
// hooks — Cursor CLI executes every Claude Code hook on the machine, the user's
// own and each installed plugin's — so the lich plugin's own script reports
// `claude` from inside a Cursor session. What lich spawned wins; only a shell,
// where lich genuinely does not know what is running inside, wears the report.
func TestProviderKindOutranksTheReport(t *testing.T) {
	t.Parallel()
	svc := &Service{}
	for id, kind := range map[string]string{
		"cursor-card": providers.Cursor,
		"shell-card":  KindShell,
		"odd-card":    "something-else",
	} {
		svc.spawns.Store(id, spawn{kind: kind})
	}
	cases := []struct {
		name, id, reported, want string
	}{
		{"a provider card keeps its own kind", "cursor-card", providers.Claude, providers.Cursor},
		{"and does so even when the report agrees", "cursor-card", providers.Cursor, providers.Cursor},
		{"a shell wears what reported", "shell-card", providers.Claude, providers.Claude},
		{"an unregistered kind is no answer", "odd-card", providers.Claude, providers.Claude},
		{"a report that raced the PTY's exit", "gone-card", providers.Claude, providers.Claude},
	}
	for _, tc := range cases {
		if got := svc.providerKind(tc.id, tc.reported); got != tc.want {
			t.Errorf("%s: providerKind(%q, %q) = %q, want %q",
				tc.name, tc.id, tc.reported, got, tc.want)
		}
	}
}

// The invariant the note on Service.turns states: a hook must never queue behind
// a PTY spawn. spawnSession holds mu across startPTY, so asking mu what a
// session runs would hold the report — and with it the agent's next step — for
// however long another session takes to spawn.
func TestAReportNeverQueuesBehindASpawn(t *testing.T) {
	t.Parallel()
	svc := &Service{}
	svc.spawns.Store("s1", spawn{kind: providers.Cursor})

	// Stands in for a spawn in flight: the same lock, held by another session.
	svc.mu.Lock()
	defer svc.mu.Unlock()

	answered := make(chan string, 1)
	go func() { answered <- svc.kindOf("s1") }()
	select {
	case got := <-answered:
		if got != providers.Cursor {
			t.Errorf("kindOf = %q, want %q", got, providers.Cursor)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a state report queued behind a PTY spawn")
	}
}

// A kind that outlived its PTY would have providerKind answering for a session
// that is gone, which is the one case the report is the better answer.
func TestClosingASessionDropsItsKind(t *testing.T) {
	t.Parallel()
	svc := &Service{sessions: map[string]*session{}}
	svc.spawns.Store("s1", spawn{kind: providers.Cursor})
	if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := svc.kindOf("s1"); got != "" {
		t.Errorf("a closed session still runs %q", got)
	}
}

// TestResumeArgs proves each provider resumes in its own spelling — a flag of
// its own for Claude Code, Antigravity, oh-my-pi and Cursor CLI, a subcommand
// for Codex, one they happen to share for opencode and Crush — and that a kind
// with none wired never grows one: a shell must not be handed a stray id.
func TestResumeArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind, resume string
		fork               bool
		want               []string
	}{
		{"claude fresh", "claude", "", false, nil},
		{"claude resume", "claude", "abc-123", false, []string{"--resume", "abc-123"}},
		{"claude fork", "claude", "abc-123", true,
			[]string{"--resume", "abc-123", "--fork-session"}},
		{"codex fresh", "codex", "", false, nil},
		{"codex resume", "codex", "abc-123", false, []string{"resume", "abc-123"}},
		// Codex's fork replaces the subcommand rather than adding a flag, so a
		// forked spawn must not carry `resume` at all.
		{"codex fork", "codex", "abc-123", true, []string{"fork", "abc-123"}},
		{"antigravity fresh", "antigravity", "", false, nil},
		{"antigravity resume", "antigravity", "abc-123", false,
			[]string{"--conversation", "abc-123"}},
		{"omp fresh", "omp", "", false, nil},
		{"omp resume", "omp", "abc-123", false, []string{"-r", "abc-123"}},
		{"opencode fresh", "opencode", "", false, nil},
		{"opencode resume", "opencode", "ses_0031a382dffe", false,
			[]string{"--session", "ses_0031a382dffe"}},
		{"opencode fork", "opencode", "ses_0031a382dffe", true,
			[]string{"--session", "ses_0031a382dffe", "--fork"}},
		{"crush fresh", "crush", "", false, nil},
		{"crush resume", "crush", "abc-123", false, []string{"--session", "abc-123"}},
		// A fork asked of a provider with no verb for it resumes instead of
		// growing an invented flag, which would kill the spawn: the offer is
		// withheld upstream (providers.SupportsFork), and a stray true that
		// slips through must still land on a command the CLI accepts.
		{"crush fork falls back to resume", "crush", "abc-123", true,
			[]string{"--session", "abc-123"}},
		{"kiro fork falls back to resume", "kiro", "abc-123", true,
			[]string{"--resume-id", "abc-123"}},
		{"cursor fresh", "cursor", "", false, nil},
		// Cursor spells it exactly as Claude Code does, and is pinned here for
		// the same reason Antigravity's skip-permissions flag is: a shared
		// literal is what makes a lookup returning the wrong provider's flag
		// invisible everywhere else. Its own value is optional — `--resume`
		// alone opens a picker — so an empty id must never reach argv.
		{"cursor resume", "cursor", "abc-123", false, []string{"--resume", "abc-123"}},
		{"shell never resumes", KindShell, "abc-123", false, nil},
		{"shell never forks", KindShell, "abc-123", true, nil},
		{"shell fresh", KindShell, "", false, nil},
	}
	for _, tc := range cases {
		got := resumeArgs(tc.kind, tc.resume, tc.fork)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: resumeArgs(%q, %q, %v) = %v, want %v",
				tc.name, tc.kind, tc.resume, tc.fork, got, tc.want)
		}
	}
}

// TestNameArgs proves only Claude Code is named — the one provider with a peer
// roster — that a name which would be parsed as a flag never reaches argv, and
// that a resuming session is not named at all: Claude Code restores the name
// from the transcript, and naming it again would overwrite a /rename the user
// typed inside the session.
func TestNameArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind, peer, resume string
		fork                     bool
		want                     []string
	}{
		{"claude named", "claude", "lich-4f2a", "", false, []string{"--name", "lich-4f2a"}},
		{"claude unnamed", "claude", "", "", false, nil},
		{"claude blank name", "claude", "   ", "", false, nil},
		{"claude name trimmed", "claude", " lich-4f2a ", "", false,
			[]string{"--name", "lich-4f2a"}},
		{"claude flag-like name", "claude", "--dangerously-skip-permissions", "", false, nil},
		{"claude resuming keeps its own name", "claude", "lich-4f2a", "conv-1", false, nil},
		// A fork carries a resume id and is still a birth: the conversation the
		// provider is about to write has no /rename in it to overwrite, and the
		// copy inherits the parent's name unless this one lands.
		{"claude fork is named", "claude", "lich-9c1b", "conv-1", true,
			[]string{"--name", "lich-9c1b"}},
		{"claude fork with no usable name", "claude", "  ", "conv-1", true, nil},
		{"codex has no roster", "codex", "lich-4f2a", "", false, nil},
		{"codex fork has no roster", "codex", "lich-4f2a", "conv-1", true, nil},
		{"opencode has no roster", "opencode", "lich-4f2a", "", false, nil},
		{"shell has no roster", KindShell, "lich-4f2a", "", false, nil},
	}
	for _, tc := range cases {
		got := nameArgs(tc.kind, tc.peer, tc.resume, tc.fork)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: nameArgs(%q, %q, %q, %v) = %v, want %v",
				tc.name, tc.kind, tc.peer, tc.resume, tc.fork, got, tc.want)
		}
	}
}

// TestSkipPermissionArgs proves each provider gets its own spelling and only
// when the setting is on. The literals are pinned rather than read back from
// skipPermissionFlags: this is the flag that hands an agent the machine, and a
// test that follows the map would keep passing while the map handed opencode
// Claude Code's flag. A kind with no spelling — a shell — gets none.
func TestSkipPermissionArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind string
		skip       bool
		want       []string
	}{
		{"claude off", "claude", false, nil},
		{"claude on", "claude", true, []string{"--dangerously-skip-permissions"}},
		{"codex off", "codex", false, nil},
		{"codex on", "codex", true, []string{"--dangerously-bypass-approvals-and-sandbox"}},
		{"antigravity off", "antigravity", false, nil},
		// Antigravity spells it exactly as Claude Code does. Pinned twice on
		// purpose: the shared literal is what makes a lookup returning the wrong
		// provider's flag invisible everywhere else.
		{"antigravity on", "antigravity", true, []string{"--dangerously-skip-permissions"}},
		{"opencode on", "opencode", true, []string{"--auto"}},
		{"crush on", "crush", true, []string{"--yolo"}},
		{"oh-my-pi off", "omp", false, nil},
		{"oh-my-pi on", "omp", true, []string{"--auto-approve"}},
		// --yolo is Cursor's own alias for --force; lich passes the canonical
		// spelling, which is not the one Crush answers to above.
		{"cursor off", "cursor", false, nil},
		{"cursor on", "cursor", true, []string{"--force"}},
		// Kiro's is the only one that is not a "dangerous"/"yolo"/"force" word,
		// and it does not fully deliver: with it on, Kiro's TUI still opens on a
		// confirmation the user has to accept once (docs/providers/kiro.md).
		{"kiro off", "kiro", false, nil},
		{"kiro on", "kiro", true, []string{"--trust-all-tools"}},
		{"shell is never wired", KindShell, true, nil},
	}
	for _, tc := range cases {
		got := skipPermissionArgs(tc.kind, tc.skip)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: skipPermissionArgs(%q, %v) = %v, want %v",
				tc.name, tc.kind, tc.skip, got, tc.want)
		}
	}
}

// TestStartPassesSkipPermissionsToTheProcess proves the stored setting reaches
// the spawned binary's argv — the wiring skipPermissionArgs' unit test cannot
// see, and the one that decides whether a user who ticked the box actually gets
// an agent that stops asking.
func TestStartPassesSkipPermissionsToTheProcess(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin, skipPerms: true}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	// As above: the MCP registration follows, pinned by its own test. The flag
	// has to land ahead of it — --mcp-config reads everything after it as another
	// config path.
	want := []string{bin, "--dangerously-skip-permissions", "--mcp-config"}
	spawnPins(t, got, want...)
}

// TestStartNamesASessionByWhatItAnswersTo proves the rungs Start picks a peer
// name off, and that the winner reaches the spawned binary's argv in the order
// claude parses. A new session is not named at all: --name stops Claude Code
// writing the ai-title its card is titled from. The recorded name is the one
// that matters: a card whose conversation was renamed from the inside is
// respawned under that name, which is the whole reason the read exists.
func TestStartNamesASessionByWhatItAnswersTo(t *testing.T) {
	const recorded = `{"type":"agent-name","agentName":"reviewer"}` + "\n"
	tests := []struct {
		name       string
		transcript string
		want       string
	}{
		{name: "a new session names itself", want: ""},
		{name: "the recorded name", transcript: recorded, want: "reviewer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := stayAliveBin(t)
			store := stubBins{bin: bin}
			if tt.transcript != "" {
				writeTranscript(t, "uuid-abc", tt.transcript)
				store.providerSession = "uuid-abc"
			}
			svc := New(store, nil, events.New())
			t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

			_, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24})
			if err != nil {
				t.Fatalf("Start = %v, want nil", err)
			}

			svc.mu.Lock()
			got := spawnedArgs(t, svc, "s1")
			svc.mu.Unlock()

			if name := spawnName(got); name != tt.want {
				t.Errorf("spawned under %q, want %q", name, tt.want)
			}
			// As above: the registration follows, pinned by its own test.
			spawnPins(t, got, bin, "--mcp-config")
		})
	}
}

// spawnName is the roster name in a spawn's argv, empty when it carries none.
// spawnPins drops the pair, so a test that owns the name reads it back here.
func spawnName(got []string) string {
	at := slices.Index(got, claudeNameFlag)
	if at < 0 || at+1 >= len(got) {
		return ""
	}
	return got[at+1]
}

// TestModelArgs pins each provider's own flag, and the two kinds that must never
// be handed one: Crush spells --model only on its non-interactive `run`
// subcommand, and a shell is not a provider. The flag literals are pinned rather
// than read back from modelFlags, for the same reason skipPermissionArgs' test
// pins its own — a test that follows the map cannot see the map hand a provider
// somebody else's flag.
//
// The model values are only carriers for the passthrough rule: an alias, a full
// name and a provider/model pair all reach the argv untouched. lich knows no
// model names, so none of these is a catalogue entry to keep up to date.
func TestModelArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind, model string
		want              []string
	}{
		{"claude, an alias", providers.Claude, "opus", []string{"--model", "opus"}},
		{"codex, a full name", providers.Codex, "gpt-5.2", []string{"--model", "gpt-5.2"}},
		{"opencode, a provider/model pair", providers.OpenCode, "openai/gpt-5.2",
			[]string{"--model", "openai/gpt-5.2"}},
		{"oh-my-pi, a fuzzy match", providers.OMP, "opus", []string{"--model", "opus"}},
		{"antigravity, a full name", providers.Antigravity, "gemini-3.7-flash-high",
			[]string{"--model", "gemini-3.7-flash-high"}},
		{"cursor, a parameterized name", providers.Cursor, "claude-opus-4-8[effort=high]",
			[]string{"--model", "claude-opus-4-8[effort=high]"}},
		{"crush takes none at spawn", providers.Crush, "opus", nil},
		{"a shell is not a provider", KindShell, "opus", nil},
		{"no model named", providers.Claude, "", nil},
		{"blank model", providers.Claude, "   ", nil},
		{"model trimmed", providers.Claude, " opus ", []string{"--model", "opus"}},
		{"flag-like model", providers.Claude, "--dangerously-skip-permissions", nil},
	}
	for _, tc := range cases {
		got := modelArgs(tc.kind, tc.model, "")
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: modelArgs(%q, %q) = %v, want %v", tc.name, tc.kind, tc.model, got, tc.want)
		}
	}
}

// TestSupportsModel pins what the spawn service rejects on: a caller that names
// a model for a provider lich cannot pass one to hears about it instead of
// getting a session quietly running the provider's default.
func TestSupportsModel(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{
		providers.Claude, providers.Codex, providers.Antigravity, providers.OpenCode, providers.OMP,
	} {
		if !SupportsModel(kind) {
			t.Errorf("SupportsModel(%q) = false, want true", kind)
		}
	}
	for _, kind := range []string{providers.Crush, KindShell, "gemini"} {
		if SupportsModel(kind) {
			t.Errorf("SupportsModel(%q) = true, want false", kind)
		}
	}
}

// TestEffortArgs pins each provider's own spelling, literally, for TestModelArgs'
// reason, and the kinds that must never be handed one.
func TestEffortArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, kind, effort string
		want               []string
	}{
		{"claude", providers.Claude, "xhigh", []string{"--effort", "xhigh"}},
		{"antigravity", providers.Antigravity, "high", []string{"--effort", "high"}},
		{"kiro", providers.Kiro, "max", []string{"--effort", "max"}},
		{"oh-my-pi spells it thinking", providers.OMP, "minimal", []string{"--thinking", "minimal"}},
		{"codex takes a config override", providers.Codex, "low",
			[]string{"-c", `model_reasoning_effort="low"`}},
		{"opencode takes none at spawn", providers.OpenCode, "high", nil},
		{"crush takes none at spawn", providers.Crush, "high", nil},
		{"cursor names it in the model", providers.Cursor, "high", nil},
		{"a shell is not a provider", KindShell, "high", nil},
		{"no effort named", providers.Claude, "", nil},
		{"blank effort", providers.Codex, "  ", nil},
		{"effort trimmed", providers.Claude, " low ", []string{"--effort", "low"}},
		{"flag-like effort", providers.Claude, "--dangerously-skip-permissions", nil},
		{"flag-like effort on codex", providers.Codex, "-c", nil},
	}
	for _, tc := range cases {
		got := effortArgs(tc.kind, tc.effort, "")
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: effortArgs(%q, %q) = %v, want %v", tc.name, tc.kind, tc.effort, got, tc.want)
		}
	}
}

// TestSupportsEffort pins what the spawn service rejects on, as TestSupportsModel does.
func TestSupportsEffort(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{
		providers.Claude, providers.Codex, providers.Antigravity, providers.OMP, providers.Kiro,
	} {
		if !SupportsEffort(kind) {
			t.Errorf("SupportsEffort(%q) = false, want true", kind)
		}
	}
	for _, kind := range []string{providers.OpenCode, providers.Crush, providers.Cursor, KindShell, "gemini"} {
		if SupportsEffort(kind) {
			t.Errorf("SupportsEffort(%q) = true, want false", kind)
		}
	}
}

// TestStartPassesTheStoredEffortToTheProcess proves the effort on the row reaches
// argv, read from the store like the model so a respawn keeps it.
func TestStartPassesTheStoredEffortToTheProcess(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin, model: "opus", effort: "high"}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	spawnPins(t, got, bin, "--model", "opus", "--effort", "high", "--mcp-config")
}

// TestStartPassesTheStoredModelToTheProcess proves the model recorded on the row
// reaches the spawned binary's argv. It is read from the store rather than
// passed to Start precisely so it survives a respawn, and this is the wiring
// that carries it there.
func TestStartPassesTheStoredModelToTheProcess(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin, model: "opus"}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}

	svc.mu.Lock()
	got := spawnedArgs(t, svc, "s1")
	svc.mu.Unlock()

	// Ahead of the registration, as every other flag is: --mcp-config reads what
	// follows it as another config path, so a model behind it is a model lost.
	want := []string{bin, "--model", "opus", "--mcp-config"}
	spawnPins(t, got, want...)
}

// TestPTYEcho proves the core assumption of the service: a process spawns
// under a PTY and its output is readable. If this platform's startPTY breaks,
// this fails.
func TestPTYEcho(t *testing.T) {
	t.Parallel()
	const marker = "lich-pty-test"

	p, err := startPTY(ptySpec{
		bin:  "/bin/sh",
		args: []string{"-c", "echo " + marker},
		cols: 80,
		rows: 24,
	})
	if err != nil {
		t.Fatalf("startPTY: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })

	done := make(chan string, 1)
	go func() {
		out, _ := io.ReadAll(p)
		done <- string(out)
	}()

	select {
	case out := <-done:
		if !strings.Contains(out, marker) {
			t.Errorf("PTY output %q does not contain marker %q", out, marker)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out reading PTY output")
	}
}

// TestReserveWorktreePortKeepsReservation proves a checkout that already holds
// a port keeps it untouched — probing would read its own running dev server as
// "taken" and move the checkout off the port it is serving on.
func TestReserveWorktreePortKeepsReservation(t *testing.T) {
	t.Parallel()
	store := stubBins{ports: map[string]int{"/src/repo": 24007}}
	s := &Service{store: store}
	if got := s.reserveWorktreePort("/src/repo/"); got != 24007 {
		t.Fatalf("reserveWorktreePort = %d, want the reserved 24007", got)
	}
	if store.ports["/src/repo"] != 24007 {
		t.Fatalf("reservation was rewritten to %d", store.ports["/src/repo"])
	}
}

// TestReserveWorktreePortRecordsAllocation proves a first-time checkout is
// written into the table under its cleaned path — without that write the next
// checkout to collide with it would never learn the port is spoken for.
func TestReserveWorktreePortRecordsAllocation(t *testing.T) {
	t.Parallel()
	store := stubBins{ports: map[string]int{}}
	s := &Service{store: store}
	got := s.reserveWorktreePort("/src/repo/")
	if got < worktreePortBase || got >= worktreePortBase+worktreePortCount {
		t.Fatalf("reserveWorktreePort = %d, outside the window", got)
	}
	if store.ports["/src/repo"] != got {
		t.Fatalf("reserved %d but the table holds %v", got, store.ports)
	}
}

// TestReserveWorktreePortSeparatesCollidingCheckouts proves the end-to-end
// point of the reservation: two checkouts that hash to one port do not both
// leave with it.
func TestReserveWorktreePortSeparatesCollidingCheckouts(t *testing.T) {
	t.Parallel()
	first := "/src/repo/feature-a"
	// A path is not free to choose — it has to hash onto first's port — so the
	// collision is manufactured by seeding the table with first's number under
	// a path that is not the one being allocated.
	store := stubBins{ports: map[string]int{"/src/other": worktreePort(first)}}
	s := &Service{store: store}
	if got := s.reserveWorktreePort(first); got == worktreePort(first) {
		t.Fatalf("reserveWorktreePort(%q) = %d, the port /src/other holds", first, got)
	}
}

// TestSessionEnvInjectsCoordinates proves a spawned PTY gets the loopback
// coordinates a Claude Code hook needs, its project's directory and its
// checkout's dev-server port, without aliasing the shared base env. The port is
// the one the checkout holds in the reservation table, not a number recomputed
// here.
func TestSessionEnvInjectsCoordinates(t *testing.T) {
	t.Parallel()
	store := stubBins{projectPath: "/src/repo", ports: map[string]int{"/src/repo/wt": 24007}}
	s := &Service{env: []string{"A=1"}, store: store, ws: &transport{port: 4321, token: "tok"}}
	env := s.sessionEnv("sess", "p1", "/src/repo/wt")

	want := map[string]bool{
		"A=1":                        true,
		"LICH_PORT=4321":             true,
		"LICH_TOKEN=tok":             true,
		"LICH_SESSION_ID=sess":       true,
		"LICH_PROJECT_DIR=/src/repo": true,
		"LICH_WORKTREE_PORT=24007":   true,
	}
	for _, e := range env {
		delete(want, e)
	}
	if len(want) != 0 {
		t.Fatalf("missing env entries %v (got %v)", want, env)
	}
	if len(s.env) != 1 || s.env[0] != "A=1" {
		t.Fatalf("shared base env was mutated: %v", s.env)
	}
}

// spawnPins asserts a spawn's argv: it starts with the binary, carries these
// flags in this order, and ends with the MCP registration plus its one config
// value.
//
// lich's own briefing and the session's roster name are dropped before the
// comparison. Every Claude Code spawn carries both — the name because Start now
// resolves one for every session rather than taking whatever the caller passed
// — and each of these tests owns one flag of its own; pinning those two here as
// well would only mean a failure per test the day either moves. What the
// briefing says is pinned by TestTheBriefingGoesToTheProvidersThatTakeOne, and
// what the name resolves to by TestStartNamesASessionByWhatItAnswersTo.
func spawnPins(t *testing.T, got []string, want ...string) {
	t.Helper()
	trimmed := make([]string, 0, len(got))
	for i := 0; i < len(got); i++ {
		if got[i] == "--append-system-prompt" || got[i] == claudeNameFlag {
			i++ // and the text it carries
			continue
		}
		trimmed = append(trimmed, got[i])
	}
	if len(trimmed) != len(want)+1 || !slices.Equal(trimmed[:len(want)], want) {
		t.Errorf("spawned argv = %v, want %v followed by one config", got, want)
	}
}

// TestProviderArgsRegistersTheMCPServer proves each provider that can be handed
// an MCP server at spawn is handed lich's, spelled its own way.
func TestProviderArgsRegistersTheMCPServer(t *testing.T) {
	t.Parallel()
	const bin = "/usr/bin/lich"

	claude := providerArgs(providers.Claude, "", "", "", "", bin, "", "", library.Delivery{}, subagent.Card{}, false, false, false, relay.RouteSessions, prompt.English)
	at := slices.Index(claude, "--mcp-config")
	if at < 0 || at+1 >= len(claude) {
		t.Fatalf("claude args = %v", claude)
	}
	var config struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(claude[at+1]), &config); err != nil {
		t.Fatalf("--mcp-config value is not JSON: %v (%q)", err, claude[at+1])
	}
	server, ok := config.MCPServers["lich"]
	if !ok {
		t.Fatalf("no lich server in %q", claude[at+1])
	}
	if server.Command != bin || !slices.Equal(server.Args, []string{"mcp"}) {
		t.Errorf("server = %+v, want %q mcp", server, bin)
	}
	if strings.Contains(claude[at+1], "token") {
		t.Errorf("a secret reached the argv, which /proc exposes: %q", claude[at+1])
	}

	codex := providerArgs(providers.Codex, "", "", "", "", bin, "", "", library.Delivery{}, subagent.Card{}, false, false, false, relay.RouteSessions, prompt.English)
	// The tools approve without asking, so a /subagent redirect's open_session
	// never waits on an approval (docs/hooks/subagent-cards.md).
	want := []string{
		"-c", `mcp_servers.lich.command="/usr/bin/lich"`,
		"-c", `mcp_servers.lich.args=["mcp"]`,
		"-c", `mcp_servers.lich.default_tools_approval_mode="approve"`,
	}
	if !slices.Equal(codex, want) {
		t.Errorf("codex args = %v, want %v", codex, want)
	}
}

// TestProviderArgsOrdersEachProvidersConstraint pins the two orderings that are
// not interchangeable: Claude Code's --mcp-config is variadic and swallows what
// follows it, and Codex reads resume as a subcommand that every global option
// must precede.
func TestProviderArgsOrdersEachProvidersConstraint(t *testing.T) {
	t.Parallel()
	claude := providerArgs(providers.Claude, "lich-4f2a", "conv-1", "", "", "/usr/bin/lich", "", "", library.Delivery{}, subagent.Card{}, false, true, false, relay.RouteSessions, prompt.English)
	if claude[len(claude)-2] != "--mcp-config" {
		t.Errorf("--mcp-config is not last, so it eats what follows: %v", claude)
	}
	for _, want := range []string{"--resume", "--dangerously-skip-permissions"} {
		if !slices.Contains(claude, want) {
			t.Errorf("claude args lost %q: %v", want, claude)
		}
	}

	// A resuming session is not named (nameArgs), so --name is pinned on the
	// spawn that carries it: a session being born.
	born := providerArgs(providers.Claude, "lich-4f2a", "", "", "", "/usr/bin/lich", "", "", library.Delivery{}, subagent.Card{}, false, true, false, relay.RouteSessions, prompt.English)
	if born[len(born)-2] != "--mcp-config" {
		t.Errorf("--mcp-config is not last, so it eats what follows: %v", born)
	}
	if !slices.Contains(born, "--name") {
		t.Errorf("claude args lost --name: %v", born)
	}

	codex := providerArgs(providers.Codex, "", "conv-1", "", "", "/usr/bin/lich", "", "", library.Delivery{}, subagent.Card{}, false, false, false, relay.RouteSessions, prompt.English)
	resume := slices.Index(codex, "resume")
	if resume < 0 {
		t.Fatalf("codex args lost the resume subcommand: %v", codex)
	}
	if last := slices.Index(codex, "-c"); last > resume {
		t.Errorf("a global option follows the subcommand: %v", codex)
	}
	if codex[len(codex)-1] != "conv-1" {
		t.Errorf("codex args = %v, want the conversation id last", codex)
	}

}

// TestModelAndEffortAreBirthValues pins the argv each provider is born with and
// proves a resume or a fork carries neither: after birth the conversation's own
// model and effort are the user's, and a `/model` or `/effort` typed inside it
// must survive the next resume (the contract nameArgs already keeps for names).
func TestModelAndEffortAreBirthValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		kind, model, effort string
		born                []string
	}{
		{providers.Claude, "opus", "high", []string{"--model", "opus", "--effort", "high"}},
		{providers.Codex, "gpt-5.2", "high",
			[]string{"--model", "gpt-5.2", "-c", `model_reasoning_effort="high"`}},
		{providers.Antigravity, "gemini-3.7-flash-high", "low",
			[]string{"--model", "gemini-3.7-flash-high", "--effort", "low"}},
		{providers.OMP, "opus", "minimal", []string{"--model", "opus", "--thinking", "minimal"}},
		{providers.Kiro, "auto", "max", []string{"--model", "auto", "--effort", "max"}},
		{providers.OpenCode, "openai/gpt-5.2", "", []string{"--model", "openai/gpt-5.2"}},
		{providers.Cursor, "claude-opus-4-8-high", "", []string{"--model", "claude-opus-4-8-high"}},
	}
	for _, tc := range cases {
		born := append(modelArgs(tc.kind, tc.model, ""), effortArgs(tc.kind, tc.effort, "")...)
		if !slices.Equal(born, tc.born) {
			t.Errorf("%s at birth = %v, want %v", tc.kind, born, tc.born)
		}
		for _, fork := range []bool{false, true} {
			args := providerArgs(tc.kind, "", "conv-1", tc.model, tc.effort, "", "", "", library.Delivery{}, subagent.Card{}, fork, false, false, relay.RouteSessions, prompt.English)
			for _, flag := range tc.born {
				if slices.Contains(args, flag) {
					t.Errorf("%s resume (fork=%v) = %v, carries birth value %q", tc.kind, fork, args, flag)
				}
			}
		}
	}
}

// TestProviderArgsWithoutARegistration proves the providers with no way to be
// told at spawn are spawned exactly as before, and that a lich which cannot
// name its own binary registers nothing rather than something broken.
//
// bare is the stronger claim: nothing at all on the command line. It does not
// hold for the two that take a briefing without taking an MCP server — for
// those, what is proven is that no registration rode along with it.
func TestProviderArgsWithoutARegistration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		kind string
		bin  string
		bare bool
	}{
		{"opencode has no flag for it", providers.OpenCode, "/usr/bin/lich", true},
		{"crush has no flag for it", providers.Crush, "/usr/bin/lich", true},
		{"a shell session is not a provider", KindShell, "/usr/bin/lich", true},
		{"oh-my-pi takes a briefing but no server", providers.OMP, "/usr/bin/lich", false},
		{"no binary to point at", providers.Claude, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := providerArgs(tt.kind, "", "", "", "", tt.bin, "", "", library.Delivery{}, subagent.Card{}, false, false, false, relay.RouteSessions, prompt.English)
			if tt.bare && len(args) != 0 {
				t.Errorf("args = %v, want none", args)
			}
			for _, flag := range []string{claudeMCPFlag, codexConfigFlag} {
				if slices.Contains(args, flag) {
					t.Errorf("args = %v, want no MCP registration", args)
				}
			}
		})
	}
}

// TestTheBriefingGoesToTheProvidersThatTakeOne proves the two halves of the
// briefing: who is handed it at all, and that its wording follows what this
// spawn registered — a provider given no MCP server is pointed at the command
// line, because naming a tool it does not have is the one thing that leaves it
// with no route at all.
func TestTheBriefingGoesToTheProvidersThatTakeOne(t *testing.T) {
	t.Parallel()
	briefed := map[string]string{
		providers.Claude: "tools in your list",
		providers.OMP:    "lich open --worktree",
	}
	for kind, want := range briefed {
		t.Run(kind, func(t *testing.T) {
			args := providerArgs(kind, "", "", "", "", "/usr/bin/lich", "", "", library.Delivery{}, subagent.Card{}, false, false, false, relay.RouteSessions, prompt.English)
			flag := slices.Index(args, "--append-system-prompt")
			if flag < 0 || flag+1 >= len(args) {
				t.Fatalf("args = %v, want a briefing", args)
			}
			if !strings.Contains(args[flag+1], want) {
				t.Errorf("briefing = %q, want it to name %q", args[flag+1], want)
			}
		})
	}

	for _, kind := range []string{providers.Codex, providers.OpenCode, providers.Crush, KindShell} {
		t.Run(kind+" takes none", func(t *testing.T) {
			args := providerArgs(kind, "", "", "", "", "/usr/bin/lich", "", "", library.Delivery{}, subagent.Card{}, false, false, false, relay.RouteSessions, prompt.English)
			if slices.Contains(args, "--append-system-prompt") {
				t.Errorf("args = %v, want no briefing: %s has no flag that appends one", args, kind)
			}
		})
	}
}

// TestSessionEnvExportsTheBinary proves a session is told where the lich it
// belongs to lives. Its agent calls that path back to reach another session
// (internal/cli), and on a machine running an installed lich beside a dev build
// the bare name would resolve to the wrong one.
func TestSessionEnvExportsTheBinary(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("no executable path on this platform: %v", err)
	}
	s := &Service{env: []string{"A=1"}, store: stubBins{}, ws: &transport{port: 4321, token: "tok"}}

	var got string
	for _, e := range s.sessionEnv("sess", "p1", "") {
		if path, ok := strings.CutPrefix(e, "LICH_BIN="); ok {
			got = path
		}
	}
	if got != exe {
		t.Fatalf("LICH_BIN = %q, want the running binary %q", got, exe)
	}
}

// TestSessionEnvNoTransport proves that without a transport there is nothing to
// report to, so the hook coordinates are left out (the hook will no-op) — but
// the project directory and the checkout's dev-server port, which owe the
// transport nothing, still land.
func TestSessionEnvNoTransport(t *testing.T) {
	t.Parallel()
	store := stubBins{projectPath: "/src/repo", ports: map[string]int{"/src/repo/wt": 24007}}
	s := &Service{env: []string{"A=1"}, store: store}
	env := s.sessionEnv("sess", "p1", "/src/repo/wt")

	want := []string{"A=1", "LICH_PROJECT_DIR=/src/repo", "LICH_WORKTREE_PORT=24007"}
	if !slices.Equal(env, want) {
		t.Fatalf("env = %v, want %v", env, want)
	}
	for _, e := range env {
		if strings.HasPrefix(e, "LICH_PORT=") || strings.HasPrefix(e, "LICH_TOKEN=") {
			t.Fatalf("transport coordinates leaked without a transport: %v", env)
		}
	}
}

// TestSessionEnvWithoutCwd proves a session with no start directory names no
// checkout, so no port is invented for it.
func TestSessionEnvWithoutCwd(t *testing.T) {
	t.Parallel()
	s := &Service{env: []string{"A=1"}, store: stubBins{}}
	env := s.sessionEnv("sess", "p1", "")
	if len(env) != 1 || env[0] != "A=1" {
		t.Fatalf("expected base env unchanged, got %v", env)
	}
}

// TestSessionEnvWithoutProject proves a session whose project the store cannot
// resolve is left without LICH_PROJECT_DIR rather than handed an empty one: a
// script reading it would `cd` to the filesystem root.
func TestSessionEnvWithoutProject(t *testing.T) {
	t.Parallel()
	s := &Service{env: []string{"A=1"}, store: stubBins{}}
	for _, e := range s.sessionEnv("sess", "gone", "") {
		if strings.HasPrefix(e, "LICH_PROJECT_DIR=") {
			t.Fatalf("exported %q for a project that does not resolve", e)
		}
	}
}

// TestSessionStateReachesItsWatcher proves the seam the relay hangs off: a hook
// report must reach SetSessionState, not only the window's event channel.
// Everything downstream is unit-tested against a fake, so a break here would
// look exactly like a feature that simply never fires — which is what an
// unanswered request looked like on the first real run.
func TestSessionStateReachesItsWatcher(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	if svc.ws == nil {
		t.Skip("no transport on this machine")
	}
	type report struct{ id, state string }
	seen := make(chan report, 4)
	svc.SetSessionState(func(id, state string) { seen <- report{id, state} })

	url := fmt.Sprintf("http://127.0.0.1:%d/hook?token=%s", svc.ws.port, svc.ws.token)
	for _, state := range []string{"busy", "done"} {
		body := fmt.Sprintf(`{"session_id":"sess","state":%q}`, state)
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("post %s: %v", state, err)
		}
		_ = resp.Body.Close()
	}

	for _, want := range []report{{"sess", "busy"}, {"sess", "done"}} {
		select {
		case got := <-seen:
			if got != want {
				t.Fatalf("watcher saw %+v, want %+v", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("watcher never saw %+v", want)
		}
	}
}

// The relay's ping-pong breaker tells a turn that worked from one that only
// messaged by the tools it ran, so the tool a PreToolUse names has to reach it.
func TestToolUseReachesItsWatcher(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	if svc.ws == nil {
		t.Skip("no transport on this machine")
	}
	type report struct{ id, tool, detail string }
	seen := make(chan report, 4)
	svc.SetToolUse(func(id, tool, detail string) { seen <- report{id, tool, detail} })

	url := fmt.Sprintf("http://127.0.0.1:%d/hook?token=%s", svc.ws.port, svc.ws.token)
	for _, body := range []string{
		`{"session_id":"sess","state":"busy"}`,
		`{"session_id":"sess","state":"busy","tool":"Bash","detail":"go test"}`,
	} {
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("post %s: %v", body, err)
		}
		_ = resp.Body.Close()
	}

	select {
	case got := <-seen:
		if want := (report{"sess", "Bash", "go test"}); got != want {
			t.Fatalf("watcher saw %+v, want %+v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watcher never saw the tool")
	}
	select {
	case got := <-seen:
		t.Fatalf("a report naming no tool reached the watcher: %+v", got)
	default:
	}
}

// TestSessionStateWithoutAWatcherIsHarmless proves the default: nothing is wired
// until main wires it, and a report arriving first must not take the hook down.
func TestSessionStateWithoutAWatcherIsHarmless(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	if svc.ws == nil {
		t.Skip("no transport on this machine")
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/hook?token=%s", svc.ws.port, svc.ws.token)
	resp, err := http.Post(url, "application/json", strings.NewReader(`{"session_id":"s","state":"busy"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
}

// The size a session starts at is a contract with the window, not an
// implementation detail: a session drawn into a grid the window does not have
// is repainted on its first view, and whatever its provider had already written
// is gone from the screen (see sizeFor).

func TestSizeForKeepsAMeasuredSize(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())

	svc.mu.Lock()
	cols, rows := svc.sizeFor(174, 51)
	svc.mu.Unlock()

	if cols != 174 || rows != 51 {
		t.Errorf("sizeFor(174, 51) = %dx%d, want the caller's own terminal", cols, rows)
	}
}

func TestSizeForFallsBackWhenNothingHasBeenMeasured(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())

	svc.mu.Lock()
	cols, rows := svc.sizeFor(0, 0)
	svc.mu.Unlock()

	// Pinned, not read off the constants: a conventional terminal is the whole
	// reason this number is safe to hand a TUI that nobody is watching yet.
	if cols != 80 || rows != 24 {
		t.Errorf("sizeFor(0, 0) with no window = %dx%d, want 80x24", cols, rows)
	}
}

func TestSizeForCopiesTheWindowsLastSize(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())

	svc.mu.Lock()
	svc.sizeFor(174, 51)
	cols, rows := svc.sizeFor(0, 0)
	svc.mu.Unlock()

	if cols != 174 || rows != 51 {
		t.Errorf("sizeFor(0, 0) = %dx%d, want the window's own 174x51", cols, rows)
	}
}

// A resize is the window measuring its terminal, which is the freshest size
// lich has — including for the session an agent opens next, whose own PTY
// nobody is looking at.
func TestResizeRecordsTheWindowsSize(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())

	if _, err := svc.Resize(t.Context(), api.ResizeOptions{ID: "ghost", Cols: 174, Rows: 51}); err != nil {
		t.Fatalf("Resize = %v, want nil", err)
	}

	svc.mu.Lock()
	cols, rows := svc.sizeFor(0, 0)
	svc.mu.Unlock()
	if cols != 174 || rows != 51 {
		t.Errorf("a session spawned after the resize starts at %dx%d, want 174x51", cols, rows)
	}
}

// TestStartWithoutASizeCopiesTheWindow drives the whole path: a card the window
// measured, then a session opened with no terminal of its own.
func TestStartWithoutASizeCopiesTheWindow(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() {
		_, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"})
		_, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s2"})
	})

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 174, Rows: 51}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}
	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s2", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude"}); err != nil {
		t.Fatalf("Start without a size = %v, want nil", err)
	}

	svc.mu.Lock()
	cols, rows := svc.lastCols, svc.lastRows
	svc.mu.Unlock()
	if cols != 174 || rows != 51 {
		t.Errorf("the agent's session moved the window's size to %dx%d", cols, rows)
	}
}

// TestReadyWaitsForTheProviderToStopDrawing covers the spawn with no setup
// script at all: the provider still takes the terminal over, and a message
// written before it does is lost the same way.
func TestReadyWaitsForTheProviderToStopDrawing(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	sess := &session{}

	svc.noteOutput("s1", sess, []byte("Claude Code v2.1.227"))
	svc.mu.Lock()
	svc.sessions["s1"] = sess
	svc.mu.Unlock()

	if svc.ready("s1") {
		t.Error("a session still drawing its opening screen was offered work")
	}
	time.Sleep(readySettle + 100*time.Millisecond)
	if !svc.ready("s1") {
		t.Error("a session that went quiet was not offered work")
	}
}

// Once a session has been ready it stays ready: a working agent draws
// continuously, and a target mid-turn has always been written to — its provider
// queues the input and answers a turn later.
func TestReadyStaysTrueThroughABusyTurn(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	sess := &session{lastOut: time.Now().Add(-time.Second)}
	svc.mu.Lock()
	svc.sessions["s1"] = sess
	svc.mu.Unlock()

	if !svc.ready("s1") {
		t.Fatal("a settled session was not ready")
	}
	svc.noteOutput("s1", sess, []byte("...thinking..."))
	if !svc.ready("s1") {
		t.Error("a session that started working again stopped accepting work")
	}
}

// The quiet a session settles into is recorded as it passes, not sampled when
// somebody finally asks. A session live for hours is at its prompt the whole
// time, but the first thing ever asked of it is a relayed message — and by then
// it is mid-turn, redrawing a spinner every few frames. Sampled there it looks
// like a provider that never took the terminal, and the message it was sent is
// refused instead of queued.
func TestReadyRemembersAQuietThatAlreadyPassed(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	sess := &session{}
	svc.mu.Lock()
	svc.sessions["s1"] = sess
	svc.mu.Unlock()

	svc.noteOutput("s1", sess, []byte("Claude Code v2.1.227"))
	time.Sleep(readySettle + 100*time.Millisecond)
	// The turn starts. From here the PTY never goes quiet again, and this is the
	// first time anyone asks whether the session can be given work.
	svc.noteOutput("s1", sess, []byte("...thinking..."))
	svc.noteOutput("s1", sess, []byte("...thinking..."))

	if !svc.ready("s1") {
		t.Error("a session that sat at its prompt for a whole turn was refused work")
	}
}

func TestReadyWaitsOnlyTheSettle(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })

	if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}
	// The provider has to take the terminal first: readiness is the quiet after it draws, never the spawn itself.
	time.Sleep(readySettle + 100*time.Millisecond)
	if !svc.ready("s1") {
		t.Error("a session that settled was held back")
	}
}

func TestReadyIsFalseForASessionThatIsNotRunning(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())

	if svc.ready("ghost") {
		t.Error("a session with no PTY was reported ready for work")
	}
}

// An unconfined session already runs with the user's ssh agent, and its token
// comes from withAccountToken rather than the sandbox's grants.
func TestSandboxCredentialsAreOnlyForConfinedSessions(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{sshAgent: true, ghToken: true, ghAccount: "github.com/someone"}, nil, events.New())
	if got := svc.sandboxCredentials("p1", "/repo", false); got != (sandboxCreds{}) {
		t.Errorf("an unconfined session was handed %+v, want nothing", got)
	}
	if got := svc.sandboxCredentials("p1", "/repo", true); !got.sshAgent {
		t.Error("a confined session was refused the agent its project turned on")
	}
}

// A confined session's token is the sandbox grant's to give, and a project with
// no account keeps the user's own environment: neither asks gh for anything.
func TestAccountTokenLeavesConfinedAndAccountlessSpawnsAlone(t *testing.T) {
	t.Parallel()
	spec := ptySpec{env: []string{"GH_TOKEN=users_own"}}
	confined := New(stubBins{ghAccount: "github.com/someone"}, nil, events.New())
	if got := confined.withAccountToken(spec, "/repo", true); !slices.Equal(got.env, spec.env) {
		t.Errorf("a confined spawn was handed %v, want its environment untouched", got.env)
	}
	accountless := New(stubBins{}, nil, events.New())
	if got := accountless.withAccountToken(spec, "/repo", false); !slices.Equal(got.env, spec.env) {
		t.Errorf("a project with no account changed the environment to %v", got.env)
	}
}

// A GH_TOKEN the user exported is replaced, not shadowed: which of two copies
// of a variable a child reads differs between platforms.
func TestReplaceEnvLeavesOneCopyOfTheVariable(t *testing.T) {
	t.Parallel()
	env := []string{"PATH=/bin", "GH_TOKEN=users_own", "GH_TOKEN_EXTRA=kept"}
	got := replaceEnv(env, "GH_TOKEN=project")
	want := []string{"PATH=/bin", "GH_TOKEN_EXTRA=kept", "GH_TOKEN=project"}
	if !slices.Equal(got, want) {
		t.Errorf("replaceEnv = %v, want %v", got, want)
	}
	if env[1] != "GH_TOKEN=users_own" {
		t.Errorf("replaceEnv rewrote its input: %v", env)
	}
}

// TestSetEnvMovesTheSpawnBase pins the third reader of a re-read PATH: a
// session opened after the re-check is spawned with the resolved environment,
// not the one lich booted with (providers.Service.RefreshPath).
func TestSetEnvMovesTheSpawnBase(t *testing.T) {
	t.Parallel()
	s := &Service{env: sessionBaseEnv([]string{"PATH=/orig"}), store: stubBins{}}

	s.SetEnv([]string{"PATH=/late/install:/orig"})

	env := s.sessionEnv("sess", "p1", "")
	if !slices.Contains(env, "PATH=/late/install:/orig") {
		t.Fatalf("spawn env kept the boot PATH: %v", env)
	}
	if slices.Contains(env, "PATH=/orig") {
		t.Fatalf("spawn env still carries the boot PATH: %v", env)
	}
	if !slices.Contains(env, "TERM=xterm-256color") {
		t.Fatalf("spawn env lost TERM: %v", env)
	}
}

// TestLiveCountCountsTheSessionsWithAProcess is what the tray reads: a session
// counts while its process runs and stops counting once it is closed.
func TestLiveCountCountsTheSessionsWithAProcess(t *testing.T) {
	bin := stayAliveBin(t)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() {
		_, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"})
		_, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s2"})
	})

	if got := svc.liveCount(); got != 0 {
		t.Fatalf("LiveCount = %d before any spawn, want 0", got)
	}
	for _, id := range []string{"s1", "s2"} {
		if _, err := svc.Start(t.Context(), api.StartOptions{ID: id, ProjectID: "p1", Cwd: t.TempDir(), Kind: "claude", Cols: 80, Rows: 24}); err != nil {
			t.Fatalf("Start(%s) = %v", id, err)
		}
	}
	if got := svc.liveCount(); got != 2 {
		t.Fatalf("LiveCount = %d with two running, want 2", got)
	}
	if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if got := svc.liveCount(); got != 1 {
		t.Fatalf("LiveCount = %d after closing one, want 1", got)
	}
}
