package store

import (
	"fmt"
	"github.com/lichdotdev/lich/api"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// atClock stamps every close during fn with the given wall clock, so a test can
// order two closes without waiting out a real second.
func atClock(t *testing.T, at time.Time, fn func()) {
	t.Helper()
	previous := now
	now = func() time.Time { return at }
	defer func() { now = previous }()
	fn()
}

// TestClosedSessionsOrdersByCloseNotByInsert is the whole reason closed_at
// exists: rowid dates the insert, so a session opened first and closed last
// would sort to the bottom of a list that claims to be "most recently closed".
func TestClosedSessionsOrdersByCloseNotByInsert(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "first", Label: "opened first", Kind: "claude", Path: "/wt/a", NextSeq: 3})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "second", Label: "opened second", Kind: "claude", Path: "/wt/b", NextSeq: 4})

	// The one inserted first is closed last, so insert order and close order
	// disagree on every row.
	atClock(t, time.Unix(1_700_000_100, 0), func() {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "second", ActiveID: "keep"})
	})
	atClock(t, time.Unix(1_700_000_200, 0), func() {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "first", ActiveID: "keep"})
	})

	closed := mustClosed(t, svc, "")
	if len(closed) != 2 {
		t.Fatalf("got %d closed sessions, want 2", len(closed))
	}
	if closed[0].ID != "first" || closed[1].ID != "second" {
		t.Errorf("order = %q, %q; want the last one closed first", closed[0].ID, closed[1].ID)
	}
	if closed[0].ClosedAt != 1_700_000_200 {
		t.Errorf("ClosedAt = %d, want the close's own stamp", closed[0].ClosedAt)
	}
}

// TestClosedSessionsByPathCountsWhatAPurgeTakes holds the count a worktree's
// removal confirms against the purge it confirms.
func TestClosedSessionsByPathCountsWhatAPurgeTakes(t *testing.T) {
	svc := newTestStore(t)
	for _, p := range []string{"p1", "p2"} {
		_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: p, Name: p, Path: "/tmp/" + p})
		for _, id := range []string{"keep", "one", "two"} {
			_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: p, SessionID: p + id, Label: id, Kind: "claude", Path: "/wt/a", NextSeq: 2})
		}
		for _, id := range []string{"one", "two"} {
			_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: p, SessionID: p + id, ActiveID: p + "keep"})
		}
	}
	counts, err := svc.ClosedSessionsByPath("p1")
	if err != nil || len(counts) != 1 || counts["/wt/a"] != 2 {
		t.Fatalf("counts = %v, %v, want two at /wt/a", counts, err)
	}
	before := len(mustClosed(t, svc, ""))
	if _, err := svc.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1", Path: "/wt/a"}); err != nil {
		t.Fatal(err)
	}
	if gone := before - len(mustClosed(t, svc, "")); gone != counts["/wt/a"] {
		t.Errorf("the purge took %d sessions out of the history, the count said %d", gone, counts["/wt/a"])
	}
}

// The count the question about removing a worktree reads is the total of the
// history asked for one folder: what a purge takes out of it, past one page.
func TestClosedSessionsOfOneFolderCountsWhatAPurgeTakes(t *testing.T) {
	svc := newTestStore(t)
	add := func(project, id, path string) {
		_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: project, SessionID: id, Label: id, Kind: "claude", Path: path, NextSeq: 2})
	}
	shut := func(project, id string) {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: project, SessionID: id})
	}
	for _, p := range []string{"p1", "p2"} {
		_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: p, Name: p, Path: "/tmp/" + p})
	}
	const here = closedSessionLimit + 5
	for i := range here {
		add("p1", fmt.Sprintf("here%d", i), "/wt/a")
		shut("p1", fmt.Sprintf("here%d", i))
	}
	for _, other := range [][3]string{{"p1", "folder", "/wt/a-b"}, {"p1", "below", "/wt/a/sub"}, {"p2", "project", "/wt/a"}} {
		add(other[0], other[1], other[2])
		shut(other[0], other[1])
	}
	add("p1", "open", "/wt/a")
	total := func() int {
		h, err := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{ProjectID: "p1", Path: "/wt/a"})
		if err != nil {
			t.Fatal(err)
		}
		return h.Total
	}
	if got := total(); got != here {
		t.Fatalf("total = %d, want %d", got, here)
	}
	before := mustCount(t, svc)
	if _, err := svc.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1", Path: "/wt/a"}); err != nil {
		t.Fatal(err)
	}
	if gone := before - mustCount(t, svc); gone != here || total() != 0 {
		t.Errorf("the purge took %d sessions out of the history and left %d, the count said %d", gone, total(), here)
	}
}

// mustCount is how many sessions the whole history lists.
func mustCount(t *testing.T, svc *Service) int {
	t.Helper()
	h, err := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return h.Total
}

func TestOpenCheckoutsAreTheOpenProjectsAndTheirOpenSessions(t *testing.T) {
	svc := newTestStore(t)
	for _, p := range []string{"open", "shut"} {
		_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: p, Name: p, Path: "/tmp/" + p})
		for _, id := range []string{"root", "live", "parked"} {
			path := "/wt/" + p + "-" + id
			if id == "root" {
				path = ""
			}
			_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: p, SessionID: p + id, Label: id, Kind: "claude", Path: path, NextSeq: 2})
		}
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: p, SessionID: p + "parked", ActiveID: p + "live"})
	}
	if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "shut"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.OpenCheckouts()
	if err != nil || !slices.Equal(got, []string{"/tmp/open", "/wt/open-live"}) {
		t.Errorf("open checkouts = %v, %v", got, err)
	}
}

// TestClosedSessionsIdentifiesEachRow pins what a history row carries, since
// that is what makes a closed session findable at all: nothing here is derivable
// from the session id the row is keyed by.
func TestClosedSessionsIdentifiesEachRow(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "gone", Label: "Wire the relay inbox", Kind: "shell", Path: "/wt/relay", NextSeq: 3})
	atClock(t, time.Unix(1_700_000_000, 0), func() {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "gone", ActiveID: "keep"})
	})

	closed := mustClosed(t, svc, "")
	if len(closed) != 1 {
		t.Fatalf("got %d closed sessions, want 1", len(closed))
	}
	got := closed[0]
	want := ClosedSession{
		ID: "gone", ProjectID: "p1", ProjectName: "alpha", ProjectPath: "/tmp/alpha",
		Label: "Wire the relay inbox", Kind: "shell", Path: "/wt/relay",
		ClosedAt: 1_700_000_000,
	}
	if got != want {
		t.Errorf("closed session = %+v, want %+v", got, want)
	}
}

// TestClosedSessionsSkipsOpenOnes guards the list against the sessions the user
// is looking at: a history that offered to resume a live card would resume it
// against a PTY already running.
func TestClosedSessionsSkipsOpenOnes(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "live", Label: "Session 1", Kind: "claude", NextSeq: 2})

	closed := mustClosed(t, svc, "")
	if len(closed) != 0 {
		t.Errorf("closed = %+v, want none while the only session is open", closed)
	}
}

// TestClosedSessionsIncludesClosedProjects is the case the join must not drop:
// the work a user goes looking for months later is usually in a project whose
// tab is long gone, and resuming one of its sessions is what reopens it.
func TestClosedSessionsIncludesClosedProjects(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "old", Label: "old work", Kind: "claude", Path: "/wt/old", NextSeq: 3})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "old", ActiveID: "keep"})
	_, _ = svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"})

	closed := mustClosed(t, svc, "")
	if len(closed) != 1 || closed[0].ProjectName != "alpha" {
		t.Errorf("closed = %+v, want the session of the closed project, named", closed)
	}
}

// TestClosedSessionsCapsTheList pins the bound rather than deriving it from the
// constant: the cap is how many rows one call answers with, so a change to it
// has to be a deliberate edit here too.
func TestClosedSessionsCapsTheList(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	for i := range 101 {
		id := "s" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: "work", Kind: "claude", Path: "/wt/" + id, NextSeq: i + 3})
		atClock(t, time.Unix(int64(1_700_000_000+i), 0), func() {
			_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: id, ActiveID: "keep"})
		})
	}

	closed := mustClosed(t, svc, "")
	if len(closed) != 100 {
		t.Errorf("got %d closed sessions, want the list capped at 100", len(closed))
	}
	// The cap keeps the newest, not the first hundred it happened to read.
	if closed[0].ClosedAt != 1_700_000_100 {
		t.Errorf("newest = %d, want the last close of the run", closed[0].ClosedAt)
	}
}

// TestReopenSessionRestoresByID covers the history list's own door: the row is
// picked, not looked up by path, and a project-root session has no path to look
// it up by in the first place.
func TestReopenSessionRestoresByID(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "root", Label: "root work", Kind: "claude", NextSeq: 3})
	_ = svc.SetProviderSession("root", "conv-root")
	_, _ = svc.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "root", Label: "named by hand"})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "root", ActiveID: "keep"})

	restored, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "root", NewSessionID: "fresh"})
	if err != nil {
		t.Fatalf("ReopenSession: %v", err)
	}
	if restored == nil {
		t.Fatal("ReopenSession = nil, want the parked session")
	}
	if restored.ID != "fresh" || restored.Label != "named by hand" {
		t.Errorf("restored = %+v, want a fresh id keeping the chosen label", restored)
	}
	if restored.ProviderSessionID != "conv-root" {
		t.Errorf("ProviderSessionID = %q, want the conversation carried over", restored.ProviderSessionID)
	}

	// It comes back open, in its project, and stops being history.
	projects, _ := svc.LoadState(t.Context(), api.None{})
	if len(projects) != 1 || len(projects[0].Sessions) != 2 {
		t.Fatalf("sessions after resume = %+v, want the kept one and the resumed one", projects)
	}
	closed := mustClosed(t, svc, "")
	if len(closed) != 0 {
		t.Errorf("closed = %+v, want the resumed row out of the history", closed)
	}
}

// TestReopenSessionKeepsTheFilesKey: a resume reinserts the row under a fresh
// id, and the paths of its dropped copies and its artifacts are already said in
// the conversation it carries on, so the directory they name has to stay that
// session's, and go only when the resumed row does.
func TestReopenSessionKeepsTheFilesKey(t *testing.T) {
	svc := newTestStore(t)
	var gone []string
	svc.SetSessionGone(func(key string) { gone = append(gone, key) })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "root", Label: "root work", Kind: "claude", NextSeq: 3})
	if got := svc.SessionFilesKey("root"); got != "root" {
		t.Fatalf("SessionFilesKey before any resume = %q, want the session's own id", got)
	}

	current := "root"
	for _, fresh := range []string{"fresh", "again"} {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: current, ActiveID: "keep"})
		if _, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: current, NewSessionID: fresh}); err != nil {
			t.Fatalf("ReopenSession: %v", err)
		}
		current = fresh
		if got := svc.SessionFilesKey(fresh); got != "root" {
			t.Errorf("SessionFilesKey(%s) = %q, want the key the session was born with", fresh, got)
		}
	}
	if !svc.FilesKeyInUse("root") || svc.FilesKeyInUse("fresh") {
		t.Errorf("FilesKeyInUse(root) = %v, FilesKeyInUse(fresh) = %v; want only the carried key held", svc.FilesKeyInUse("root"), svc.FilesKeyInUse("fresh"))
	}
	if len(gone) != 0 {
		t.Fatalf("resuming reported %v gone", gone)
	}
	if err := svc.DeleteSession("p1", "again", "keep"); err != nil {
		t.Fatal(err)
	}
	if len(gone) != 1 || gone[0] != "root" {
		t.Errorf("reported gone = %v, want the carried key once", gone)
	}
	if svc.FilesKeyInUse("root") {
		t.Error("the key is still held after its row was deleted")
	}
}

func TestOpenFilesKeysListsOnlyOpenSessions(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "root", Label: "root work", Kind: "claude", NextSeq: 3})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "parked", Label: "parked", Kind: "claude", NextSeq: 4})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "root", ActiveID: "keep"})
	_, _ = svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "root", NewSessionID: "fresh"})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "parked", ActiveID: "keep"})

	keys, err := svc.OpenFilesKeys()
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys["keep"] != "keep" || keys["fresh"] != "root" {
		t.Errorf("OpenFilesKeys = %v, want keep and the resumed session under its carried key", keys)
	}
	if got := svc.SessionLabel("fresh"); got != "root work" {
		t.Errorf("SessionLabel(fresh) = %q", got)
	}
	if got := svc.SessionLabel("never"); got != "" {
		t.Errorf("SessionLabel(never) = %q, want empty", got)
	}
}

// TestReopenSessionKeepsThePin: the pin holds until the user takes it off, and
// a park by `lich close` — which the sidebar's withheld close button cannot
// stop — is not that. A resume that dropped it would put the card back in the
// drag order with its close affordances restored, unasked.
func TestReopenSessionKeepsThePin(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "root", Label: "root work", Kind: "claude", NextSeq: 3})
	if _, err := svc.SetSessionPinned(t.Context(), api.SessionPinnedOptions{SessionID: "root", Pinned: true}); err != nil {
		t.Fatalf("SetSessionPinned: %v", err)
	}
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "root", ActiveID: "keep"})

	restored, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "root", NewSessionID: "fresh"})
	if err != nil {
		t.Fatalf("ReopenSession: %v", err)
	}
	if restored == nil || !restored.Pinned {
		t.Fatalf("restored = %+v, want the pin carried over", restored)
	}
	projects, _ := svc.LoadState(t.Context(), api.None{})
	for _, s := range projects[0].Sessions {
		if s.ID == "fresh" && !s.Pinned {
			t.Errorf("reloaded session = %+v, want pinned", s)
		}
	}
}

// TestReopenSessionClearsTheCloseStamp keeps a resumed row from dating its next
// close before it happens — the stamp belongs to the close that made it, and
// carrying it over would sort the row by a close it no longer had.
func TestReopenSessionClearsTheCloseStamp(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "work", Kind: "claude", Path: "/wt/a", NextSeq: 3})
	atClock(t, time.Unix(1_700_000_000, 0), func() {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1", ActiveID: "keep"})
	})

	if _, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "s1", NewSessionID: "s2"}); err != nil {
		t.Fatalf("ReopenSession: %v", err)
	}
	var stamp int64
	if err := svc.db.QueryRow(`SELECT closed_at FROM sessions WHERE id = ?`, "s2").Scan(&stamp); err != nil {
		t.Fatalf("read closed_at: %v", err)
	}
	if stamp != 0 {
		t.Errorf("closed_at after resume = %d, want 0 on an open row", stamp)
	}
}

// TestReopenSessionRefusesALiveOne stops the history's door from reaching a card
// on screen: resuming one would delete and reinsert the row under a new id while
// its PTY is still running against the old one.
func TestReopenSessionRefusesALiveOne(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "live", Label: "Session 1", Kind: "claude", NextSeq: 2})

	restored, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "live", NewSessionID: "fresh"})
	if err != nil {
		t.Fatalf("ReopenSession: %v", err)
	}
	if restored != nil {
		t.Errorf("ReopenSession on an open session = %+v, want nil", restored)
	}
}

// TestReopenWorktreeSessionRefusesTheEmptyPath is PurgeWorktreeSessions' guard
// on the read side. Now that every close parks, a project's own sessions sit in
// the table with no path — and an unguarded lookup would hand one of those to a
// worktree picker that asked for a checkout.
func TestReopenWorktreeSessionRefusesTheEmptyPath(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "root", Label: "root work", Kind: "claude", NextSeq: 3})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "root", ActiveID: "keep"})

	restored, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", NewSessionID: "fresh"})
	if err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}
	if restored != nil {
		t.Errorf("ReopenWorktreeSession(path: \"\") = %+v, want nil", restored)
	}
	// And the parked root session is still there for its own door.
	closed := mustClosed(t, svc, "")
	if len(closed) != 1 || closed[0].ID != "root" {
		t.Errorf("closed = %+v, want the root session still parked", closed)
	}
}

// TestForgetSessionRemovesOneParkedRow covers the only way out for a row whose
// checkout was removed behind lich's back — nothing else ever collects it.
func TestForgetSessionRemovesOneParkedRow(t *testing.T) {
	svc := newTestStore(t)
	var gone []string
	svc.SetSessionGone(func(id string) { gone = append(gone, id) })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "dead", Label: "work", Kind: "claude", Path: "/wt/dead", NextSeq: 3})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "dead", ActiveID: "keep"})

	if _, err := svc.ForgetSession(t.Context(), api.SessionIDOptions{ID: "dead"}); err != nil {
		t.Fatalf("ForgetSession: %v", err)
	}
	closed := mustClosed(t, svc, "")
	if len(closed) != 0 {
		t.Errorf("closed = %+v, want the forgotten row gone", closed)
	}
	if len(gone) != 1 || gone[0] != "dead" {
		t.Errorf("reported gone = %v, want the forgotten session once", gone)
	}
}

// TestForgetSessionRefusesALiveOne is the guard that keeps the verb apart from
// closing: a card on screen is closed, never forgotten, and an id that reached
// here by mistake must not take a running session's row with it.
func TestForgetSessionRefusesALiveOne(t *testing.T) {
	svc := newTestStore(t)
	var gone []string
	svc.SetSessionGone(func(id string) { gone = append(gone, id) })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "live", Label: "Session 1", Kind: "claude", NextSeq: 2})

	if _, err := svc.ForgetSession(t.Context(), api.SessionIDOptions{ID: "live"}); err != nil {
		t.Fatalf("ForgetSession: %v", err)
	}
	projects, _ := svc.LoadState(t.Context(), api.None{})
	if len(projects) != 1 || len(projects[0].Sessions) != 1 {
		t.Errorf("sessions = %+v, want the live one untouched", projects)
	}
	if len(gone) != 0 {
		t.Errorf("reported gone = %v, want nothing reported for a row that stayed", gone)
	}
}

// TestForgetSessionOnAMissingRowIsNotAnError keeps the action idempotent: two
// windows can forget the same row, and the second must not raise.
func TestForgetSessionOnAMissingRowIsNotAnError(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.ForgetSession(t.Context(), api.SessionIDOptions{ID: "never-existed"}); err != nil {
		t.Errorf("ForgetSession on a missing row = %v, want nil", err)
	}
}

// park closes one session of project p1 at a fixed clock, so a search test can
// name what it is looking for and when it was parked in one line.
func park(t *testing.T, svc *Service, id, label string, at int64) {
	t.Helper()
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: label, Kind: "claude", Path: "/wt/" + id})
	atClock(t, time.Unix(at, 0), func() {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: id, ActiveID: "keep"})
	})
}

// searchStore is a store with a keep-open session and three parked ones, closed
// oldest first.
func searchStore(t *testing.T) *Service {
	t.Helper()
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	park(t, svc, "s1", "Wire the relay inbox", 1_700_000_100)
	park(t, svc, "s2", "relay ticket lifecycle", 1_700_000_200)
	park(t, svc, "s3", "Split groups design", 1_700_000_300)
	return svc
}

func ids(closed []ClosedSession) []string {
	got := make([]string, len(closed))
	for i, c := range closed {
		got[i] = c.ID
	}
	return got
}

// TestClosedSessionsSearchesByName is the search itself: a term narrows the list
// to the rows whose name contains it, whatever their case.
func TestClosedSessionsSearchesByName(t *testing.T) {
	svc := searchStore(t)

	for _, term := range []string{"relay", "RELAY", "ReLaY"} {
		// Newest first, the same order the unfiltered list is in.
		if got := ids(mustClosed(t, svc, term)); len(got) != 2 || got[0] != "s2" || got[1] != "s1" {
			t.Errorf("ClosedSessions(%q) = %v, want [s2 s1]", term, got)
		}
	}
}

// TestClosedSessionsOfOneProject is the chat's /resume: a ProjectID keeps that
// project's parked sessions alone, with or without a term.
func TestClosedSessionsOfOneProject(t *testing.T) {
	svc := searchStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "beta", Path: "/tmp/beta"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p2", SessionID: "keep2", Label: "Session 1", Kind: "claude", NextSeq: 1})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p2", SessionID: "b1", Label: "relay in beta", Kind: "codex", Path: "/wt/b1"})
	atClock(t, time.Unix(1_700_000_400, 0), func() {
		_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p2", SessionID: "b1", ActiveID: "keep2"})
	})
	for _, c := range []struct {
		project, term string
		want          []string
		total         int
	}{
		{"", "relay", []string{"b1", "s2", "s1"}, 3},
		{"p1", "relay", []string{"s2", "s1"}, 2},
		{"p1", "", []string{"s3", "s2", "s1"}, 3},
		{"p2", "", []string{"b1"}, 1},
	} {
		h, err := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{Term: c.term, ProjectID: c.project})
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(h.Sessions); !slices.Equal(got, c.want) || h.Total != c.total {
			t.Errorf("ClosedSessions(%q in %q) = %v of %d, want %v of %d", c.term, c.project, got, h.Total, c.want, c.total)
		}
	}
}

// TestClosedSessionsSearchesEveryWord pins the term's reading against the
// palette's own filter, which requires every word and not the phrase.
func TestClosedSessionsSearchesEveryWord(t *testing.T) {
	svc := searchStore(t)

	if got := ids(mustClosed(t, svc, "inbox relay")); len(got) != 1 || got[0] != "s1" {
		t.Errorf(`ClosedSessions("inbox relay") = %v, want [s1] whatever the word order`, got)
	}
	if got := ids(mustClosed(t, svc, "relay split")); len(got) != 0 {
		t.Errorf(`ClosedSessions("relay split") = %v, want none: no row carries both`, got)
	}
	// The project's name and the checkout path are part of the haystack, so a
	// term the window would have matched is not dropped before it gets there.
	if got := ids(mustClosed(t, svc, "alpha s3")); len(got) != 1 || got[0] != "s3" {
		t.Errorf(`ClosedSessions("alpha s3") = %v, want [s3] by project and path`, got)
	}
}

// TestClosedSessionsSearchEscapesWildcards is why the term is escaped: LIKE
// reads % and _ as patterns, so an unescaped name containing either would match
// rows that have nothing to do with it.
func TestClosedSessionsSearchEscapesWildcards(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	park(t, svc, "pct", "100% done", 1_700_000_100)
	park(t, svc, "und", "hand_off", 1_700_000_200)
	park(t, svc, "esc", `back\slash`, 1_700_000_300)
	// The decoys are what an unescaped term matches: % swallows the trailing
	// zero, _ stands in for the X, and a bare backslash is an escape sequence
	// SQLite refuses outright.
	park(t, svc, "wide", "1000 lines", 1_700_000_400)
	park(t, svc, "any", "handXoff", 1_700_000_500)

	cases := []struct {
		term string
		want string
	}{
		{"100%", "pct"},
		{"hand_off", "und"},
		{`back\slash`, "esc"},
	}
	for _, tc := range cases {
		got := ids(mustClosed(t, svc, tc.term))
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("ClosedSessions(%q) = %v, want [%s] only", tc.term, got, tc.want)
		}
	}
}

// TestClosedSessionsSearchReachesPastTheCap is the ceiling this search closed: a
// session parked further back than one page of history is still findable by
// name, which is the whole point of matching in the query.
func TestClosedSessionsSearchReachesPastTheCap(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	park(t, svc, "needle", "the oldest work", 1_700_000_000)
	for i := range closedSessionLimit + 5 {
		park(t, svc, fmt.Sprintf("s%d", i), "newer work", int64(1_700_001_000+i))
	}

	if got := ids(mustClosed(t, svc, "")); len(got) != closedSessionLimit {
		t.Fatalf("unfiltered list = %d rows, want %d", len(got), closedSessionLimit)
	} else if slices.Contains(got, "needle") {
		t.Fatal("the oldest row is inside the unfiltered page; the test proves nothing")
	}
	if got := ids(mustClosed(t, svc, "oldest")); len(got) != 1 || got[0] != "needle" {
		t.Errorf(`ClosedSessions("oldest") = %v, want [needle] from past the cap`, got)
	}
}

// TestClosedSessionsSearchCapsMatches pins that the cap outlives the search: a
// term matching everything is still one page of rows.
func TestClosedSessionsSearchCapsMatches(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	for i := range closedSessionLimit + 5 {
		park(t, svc, fmt.Sprintf("s%d", i), "work", int64(1_700_000_000+i))
	}

	closed := mustClosed(t, svc, "work")
	if len(closed) != closedSessionLimit {
		t.Fatalf("got %d matches, want the list capped at %d", len(closed), closedSessionLimit)
	}
	if closed[0].ClosedAt != int64(1_700_000_000+closedSessionLimit+4) {
		t.Errorf("newest match = %d, want the last close of the run", closed[0].ClosedAt)
	}
}

// TestEscapeLike covers the escape on its own, since the backslash has to be
// doubled before the wildcards are escaped with it.
func TestEscapeLike(t *testing.T) {
	cases := map[string]string{
		"plain": "plain",
		"50%":   `50\%`,
		"a_b":   `a\_b`,
		`c\d`:   `c\\d`,
		`\%_`:   `\\\%\_`,
		"":      "",
	}
	for in, want := range cases {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

// mustClosed is the history's rows alone, for the tests that are about the rows
// and not about the count beside them.
func mustClosed(t *testing.T, svc *Service, term string) []ClosedSession {
	t.Helper()
	history, err := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{Term: term})
	if err != nil {
		t.Fatalf("ClosedSessions(%q): %v", term, err)
	}
	return history.Sessions
}

// TestCloseSessionRecordsTheBranch is what makes a branch searchable at all: the
// history query runs in SQL over the row, so a branch nothing wrote down at the
// close cannot be typed to find the row showing it.
func TestCloseSessionRecordsTheBranch(t *testing.T) {
	svc := newTestStore(t)
	svc.SetBranchOf(func(path string) string {
		return map[string]string{
			"/wt/relay":  "feat/relay-inbox",
			"/tmp/alpha": "main",
		}[path]
	})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wt", Label: "worktree work", Kind: "claude", Path: "/wt/relay", NextSeq: 2})
	// No path of its own: this one runs in the project's directory, which is the
	// checkout whose branch it is parked on.
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "root", Label: "root work", Kind: "claude", NextSeq: 3})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wt", ActiveID: "keep"})
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "root", ActiveID: "keep"})

	branches := map[string]string{}
	for _, row := range mustClosed(t, svc, "") {
		branches[row.ID] = row.ParkedBranch
	}
	if branches["wt"] != "feat/relay-inbox" {
		t.Errorf("worktree row branch = %q, want the checkout's own", branches["wt"])
	}
	if branches["root"] != "main" {
		t.Errorf("project-root row branch = %q, want the project's", branches["root"])
	}
}

// TestCloseSessionWithoutBranchWiringStillParks: reading the branch is a
// convenience for the search, never a condition of parking. A store with no
// seam — every test but the one above, and a lich whose wiring has not run —
// parks the row with an empty branch and loses nothing else.
func TestCloseSessionWithoutBranchWiringStillParks(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wt", Label: "work", Kind: "claude", Path: "/wt/relay", NextSeq: 2})
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wt", ActiveID: "keep"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}

	closed := mustClosed(t, svc, "")
	if len(closed) != 1 || closed[0].ParkedBranch != "" {
		t.Errorf("closed = %+v, want the row parked with no branch", closed)
	}
}

// TestClosedSessionsSearchesByBranch is the ceiling this column closed: the
// branch is on screen and was the one part of a row no term could reach.
func TestClosedSessionsSearchesByBranch(t *testing.T) {
	svc := newTestStore(t)
	svc.SetBranchOf(func(path string) string {
		return map[string]string{"/wt/s1": "feat/relay-inbox", "/wt/s2": "fix/split-groups"}[path]
	})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	park(t, svc, "s1", "one", 1_700_000_100)
	park(t, svc, "s2", "two", 1_700_000_200)

	// Nothing but the branch says "relay" — not the label, not the path.
	if got := ids(mustClosed(t, svc, "relay-inbox")); len(got) != 1 || got[0] != "s1" {
		t.Errorf(`ClosedSessions("relay-inbox") = %v, want [s1] by branch`, got)
	}
	// And the branch joins the rest of the haystack rather than replacing it.
	if got := ids(mustClosed(t, svc, "split two")); len(got) != 1 || got[0] != "s2" {
		t.Errorf(`ClosedSessions("split two") = %v, want [s2] by branch and label`, got)
	}
}

// TestClosedSessionsCountsTheWholeMatch is what lets the list say it was cut: a
// page of closedSessionLimit rows is otherwise indistinguishable from a match
// that happened to be exactly that big.
func TestClosedSessionsCountsTheWholeMatch(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 1})
	for i := range closedSessionLimit + 5 {
		park(t, svc, fmt.Sprintf("s%d", i), "work", int64(1_700_000_000+i))
	}
	park(t, svc, "odd", "something else", 1_700_100_000)

	history, err := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{Term: "work"})
	if err != nil {
		t.Fatalf("ClosedSessions: %v", err)
	}
	if len(history.Sessions) != closedSessionLimit {
		t.Errorf("rows = %d, want the page capped at %d", len(history.Sessions), closedSessionLimit)
	}
	if history.Total != closedSessionLimit+5 {
		t.Errorf("Total = %d, want the whole match behind the page", history.Total)
	}

	// A match that fits reports itself, so the list has nothing to say was cut.
	fits, _ := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{Term: "something"})
	if len(fits.Sessions) != 1 || fits.Total != 1 {
		t.Errorf("small match = %d rows, Total %d; want 1 and 1", len(fits.Sessions), fits.Total)
	}
	// And an empty history counts nothing rather than the page it did not fill.
	none, _ := svc.ClosedSessions(t.Context(), api.ClosedSessionsOptions{Term: "nothing-matches-this"})
	if len(none.Sessions) != 0 || none.Total != 0 {
		t.Errorf("empty match = %d rows, Total %d; want 0 and 0", len(none.Sessions), none.Total)
	}
}

// TestClosedSessionsMatch pins the SQL a term turns into, and above all the
// order its arguments are bound in: the CTE's MATCH is written before the WHERE
// it feeds, so its argument has to come first, and a term with nothing for the
// index binds no MATCH at all.
func TestClosedSessionsMatch(t *testing.T) {
	tests := []struct {
		name     string
		term     string
		wantWith bool
		wantArgs []any
	}{
		{name: "an empty term is the plain history", term: "", wantArgs: []any{}},
		{
			name: "a word asks the index first and the names second",
			term: "adopt", wantWith: true, wantArgs: []any{`"adopt"*`, "%adopt%"},
		},
		{
			name: "punctuation alone searches names alone",
			term: "%_", wantArgs: []any{`%\%\_%`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := closedSessionsMatch(tt.term)
			if got := m.with != ""; got != tt.wantWith {
				t.Errorf("with = %q, want a CTE: %v", m.with, tt.wantWith)
			}
			if (m.join != "") != tt.wantWith || (m.said != "0") != tt.wantWith {
				t.Errorf("join = %q, said = %q: the CTE and what reads it disagree", m.join, m.said)
			}
			if !reflect.DeepEqual(m.args, tt.wantArgs) {
				t.Errorf("args = %#v, want %#v", m.args, tt.wantArgs)
			}
			if !strings.HasPrefix(m.where, "WHERE s.is_open = 0") {
				t.Errorf("where = %q does not start from the parked rows", m.where)
			}
		})
	}
}

// TestClosedSessionsListsAConversationOnce: copies of one conversation (a
// `/resume` typed into another card, then both closed) are one entry to
// resume, the newest park, and a conversation still running in a card is not
// history at all: reopening it only focuses that card. A row with no
// conversation is listed on its own, as it always was.
func TestClosedSessionsListsAConversationOnce(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	park(t, svc, "older", "older copy", 100)
	park(t, svc, "newer", "newer copy", 200)
	park(t, svc, "shell", "a shell", 300)
	park(t, svc, "copy", "copy of the open one", 400)
	_ = svc.SetProviderSession("older", "conv-parked")
	_ = svc.SetProviderSession("newer", "conv-parked")
	_ = svc.SetProviderSession("copy", "conv-open")
	_ = svc.SetProviderSession("keep", "conv-open")

	var ids []string
	for _, c := range mustClosed(t, svc, "") {
		ids = append(ids, c.ID)
	}
	if !slices.Equal(ids, []string{"shell", "newer"}) {
		t.Errorf("history = %v, want [shell newer]", ids)
	}
}

// TestForgetSessionForgetsEveryCopyOfItsConversation: the history shows one
// row per conversation, so forgetting that row forgets the conversation; a
// copy left behind would take its place in the list the moment it was gone.
func TestForgetSessionForgetsEveryCopyOfItsConversation(t *testing.T) {
	svc := newTestStore(t)
	var gone []string
	svc.SetSessionGone(func(id string) { gone = append(gone, id) })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "keep", Label: "Session 1", Kind: "claude", NextSeq: 2})
	park(t, svc, "older", "older copy", 100)
	park(t, svc, "newer", "newer copy", 200)
	park(t, svc, "other", "another conversation", 300)
	_ = svc.SetProviderSession("older", "conv-parked")
	_ = svc.SetProviderSession("newer", "conv-parked")
	_ = svc.SetProviderSession("other", "conv-other")

	if _, err := svc.ForgetSession(t.Context(), api.SessionIDOptions{ID: "newer"}); err != nil {
		t.Fatalf("ForgetSession: %v", err)
	}
	closed := mustClosed(t, svc, "")
	if len(closed) != 1 || closed[0].ID != "other" {
		t.Errorf("closed = %+v, want only the other conversation left", closed)
	}
	slices.Sort(gone)
	if !slices.Equal(gone, []string{"newer", "older"}) {
		t.Errorf("reported gone = %v, want both copies", gone)
	}
}
