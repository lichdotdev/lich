package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// newTestStore opens a throwaway database under the test's temp directory.
func newTestStore(t testing.TB) *Service {
	t.Helper()
	svc, err := open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

// The directory holds prompts and session text, so an install made before the
// directory was private is tightened on the next start.
func TestOpenMakesTheDatabaseDirectoryPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX modes")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "lich")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	svc, err := open(filepath.Join(dir, "lich.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	for path, want := range map[string]os.FileMode{dir: 0o700, parent: 0o755} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

// TestOpenCommitsWithoutAJournalFilePerWrite pins the journal setup: the
// default rollback journal creates, syncs and deletes a file on every commit,
// which costs tens of milliseconds each on Windows.
func TestOpenCommitsWithoutAJournalFilePerWrite(t *testing.T) {
	svc := newTestStore(t)
	var mode string
	var synchronous int
	if err := svc.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if err := svc.db.QueryRow("PRAGMA synchronous").Scan(&synchronous); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	if synchronous != 1 {
		t.Errorf("synchronous = %d, want 1 (NORMAL)", synchronous)
	}
}

// TestFilesKeyInUseSpansParkedRows: the answer is what internal/drop and
// internal/artifact ask before deleting a session's files, and a parked
// session is one a resume walks straight back into, so its files are still
// worth keeping and parking must not read as gone. Only the delete does.
func TestFilesKeyInUseSpansParkedRows(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "one", Kind: providers.Claude}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}

	if !svc.FilesKeyInUse("s1") {
		t.Error("an open session reads as gone")
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	if !svc.FilesKeyInUse("s1") {
		t.Error("a parked session reads as gone")
	}
	if err := svc.DeleteSession("p1", "s1", ""); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if svc.FilesKeyInUse("s1") {
		t.Error("a deleted session still reads as there")
	}
	if svc.FilesKeyInUse("never-existed") {
		t.Error("an unknown key reads as held")
	}
}

// FilesKeyInUse answers internal/drop and internal/artifact, which delete on a
// false, so an unreadable store must not read as a key no row holds.
func TestFilesKeyInUseFailsOpenOnAnUnreadableStore(t *testing.T) {
	svc := newTestStore(t)
	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !svc.FilesKeyInUse("s1") {
		t.Error("a store that cannot be read reads as a files key no row holds")
	}
}

func TestLoadStateRestoresOpenProjectsAndSessions(t *testing.T) {
	svc := newTestStore(t)

	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(projects) != 1 {
		t.Fatalf("got %d projects, want 1", len(projects))
	}
	p := projects[0]
	if p.ID != "p1" || p.Name != "alpha" || p.Path != "/tmp/alpha" {
		t.Errorf("project metadata = %+v", p)
	}
	if p.NextSeq != 3 {
		t.Errorf("NextSeq = %d, want 3", p.NextSeq)
	}
	if p.ActiveSessionID != "s2" {
		t.Errorf("ActiveSessionID = %q, want s2", p.ActiveSessionID)
	}
	if len(p.Sessions) != 2 || p.Sessions[0].ID != "s1" || p.Sessions[1].Label != "Session 2" {
		t.Errorf("sessions = %+v", p.Sessions)
	}
}

// The window reads the model a session was born on from LoadState, to tell
// it apart from the model its provider reports running.
func TestLoadStateCarriesTheBirthModel(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	for _, id := range []string{"s1", "s2"} {
		if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: providers.Claude, NextSeq: 2}); err != nil {
			t.Fatalf("AddSession: %v", err)
		}
	}
	if err := svc.SetSessionModel("s1", "opus"); err != nil {
		t.Fatalf("SetSessionModel: %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	got := map[string]string{}
	for _, sess := range projects[0].Sessions {
		got[sess.ID] = sess.Model
	}
	if got["s1"] != "opus" || got["s2"] != "" {
		t.Errorf("models = %v, want s1 on opus and s2 on the default", got)
	}
}

func TestLoadStateHydratesProjectProviderDefaults(t *testing.T) {
	svc := newTestStore(t)
	for _, id := range []string{"override", "empty", "missing"} {
		if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: id, Name: id, Path: "/tmp/" + id}); err != nil {
			t.Fatalf("AddProject(%q): %v", id, err)
		}
	}
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: providerDefaultKey, ProjectID: globalScope, Value: providers.Claude}); err != nil {
		t.Fatalf("SetSetting(global): %v", err)
	}
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: providerDefaultKey, ProjectID: "override", Value: providers.Codex}); err != nil {
		t.Fatalf("SetSetting(override): %v", err)
	}
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: providerDefaultKey, ProjectID: "empty"}); err != nil {
		t.Fatalf("SetSetting(empty): %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	want := map[string]string{"override": providers.Codex, "empty": "", "missing": ""}
	for _, project := range projects {
		if project.DefaultProvider != want[project.ID] {
			t.Errorf("project %q default = %q, want %q", project.ID, project.DefaultProvider, want[project.ID])
		}
	}
}

func TestLoadStateIgnoresProjectProviderDefaultReadFailure(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.db.Exec(`DROP TABLE settings`); err != nil {
		t.Fatalf("drop settings: %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(projects) != 1 || projects[0].DefaultProvider != "" {
		t.Fatalf("projects = %+v, want restored project inheriting its provider", projects)
	}
}

// TestSessionPathPersistsAndDefaults proves a worktree session's path survives
// a reload and that rows written before the column existed load as "".
func TestSessionPathPersistsAndDefaults(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "mellow-otter", Kind: "claude", Path: "/data/wt/mellow-otter", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	// Row without the path column, as written before the migration.
	if _, err := svc.db.Exec(
		`INSERT INTO sessions (id, project_id, label, kind) VALUES ('s2', 'p1', 'Session 2', 'claude')`,
	); err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	sessions := projects[0].Sessions
	if sessions[0].Path != "/data/wt/mellow-otter" || sessions[1].Path != "" {
		t.Errorf("paths = %q, %q; want /data/wt/mellow-otter, empty", sessions[0].Path, sessions[1].Path)
	}
}

// TestSessionKindPersistsAndDefaults proves kind survives a reload and that an
// empty kind falls back to "claude" (rows written before the column existed).
func TestSessionKindPersistsAndDefaults(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", Kind: "shell", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	sessions := projects[0].Sessions
	if sessions[0].Kind != "shell" || sessions[1].Kind != "claude" {
		t.Errorf("kinds = %q, %q; want shell, claude", sessions[0].Kind, sessions[1].Kind)
	}
}

// TestSetProviderSessionPersistsAndDefaults proves the provider session id survives
// a reload, defaults to "" before the SessionStart hook reports it, and that a
// re-report overwrites with the latest id.
func TestSetProviderSessionPersistsAndDefaults(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})

	if err := svc.SetProviderSession("s1", "uuid-abc"); err != nil {
		t.Fatalf("SetProviderSession: %v", err)
	}
	// Re-report (e.g. after a resume) overwrites with the newest id.
	if err := svc.SetProviderSession("s1", "uuid-def"); err != nil {
		t.Fatalf("SetProviderSession re-report: %v", err)
	}

	sessions := mustLoadSessions(t, svc)
	if sessions[0].ProviderSessionID != "uuid-def" {
		t.Errorf("s1 claude id = %q, want uuid-def", sessions[0].ProviderSessionID)
	}
	if sessions[1].ProviderSessionID != "" {
		t.Errorf("s2 claude id = %q, want empty", sessions[1].ProviderSessionID)
	}
}

// TestSessionModelRoundTrips pins the pair the terminal service spawns off: the
// model written when the session was opened is what every later spawn reads
// back, a session opened without one reads "", and so does a session that is not
// there at all — the read has no error to report with, and the provider's own
// default is what "" means.
func TestSessionModelRoundTrips(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", Kind: "claude", NextSeq: 3})

	if err := svc.SetSessionModel("s1", "opus"); err != nil {
		t.Fatalf("SetSessionModel: %v", err)
	}
	if got := svc.SessionModel("s1"); got != "opus" {
		t.Errorf("SessionModel(s1) = %q, want opus", got)
	}
	if got := svc.SessionModel("s2"); got != "" {
		t.Errorf("SessionModel(s2) = %q, want empty", got)
	}
	if got := svc.SessionModel("ghost"); got != "" {
		t.Errorf("SessionModel(ghost) = %q, want empty", got)
	}
}

// TestChatSessionBornOnProviderPreference pins what a new session is born on:
// the model and effort Settings › Providers names for its provider when it is
// drawn as a chat, and nothing when it is a terminal, which runs on the
// provider's own configuration. A pick in a chat stays that session's.
func TestChatSessionBornOnProviderPreference(t *testing.T) {
	svc := newTestStore(t)
	svc.SetChatKinds(func(kind, _ string) bool { return kind != providers.Crush })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	seq := 1
	add := func(id, kind string) {
		t.Helper()
		seq++
		if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: kind, NextSeq: seq}); err != nil {
			t.Fatalf("AddSession(%s): %v", id, err)
		}
	}
	set := func(key, value string) {
		t.Helper()
		if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: key, Value: value}); err != nil {
			t.Fatalf("SetSetting(%s): %v", key, err)
		}
	}
	born := func(id, wantModel, wantEffort string) {
		t.Helper()
		if got := svc.SessionModel(id); got != wantModel {
			t.Errorf("%s model = %q, want %q", id, got, wantModel)
		}
		if got := svc.SessionEffort(id); got != wantEffort {
			t.Errorf("%s effort = %q, want %q", id, got, wantEffort)
		}
	}

	add("oc1", providers.OpenCode)
	born("oc1", "", "")
	if err := svc.SetSessionModel("oc1", "anthropic/claude-sonnet"); err != nil {
		t.Fatalf("SetSessionModel: %v", err)
	}
	add("oc2", providers.OpenCode)
	born("oc2", "", "")

	set("provider.opencode.model", "anthropic/claude-opus")
	set("provider.opencode.effort", "high")
	add("oc3", providers.OpenCode)
	born("oc3", "anthropic/claude-opus", "high")
	add("cc1", providers.Claude)
	born("cc1", "", "")
	add("cr1", providers.Crush)
	set("provider.crush.model", "gpt")
	add("cr2", providers.Crush)
	born("cr2", "", "")

	set(SessionViewKey, api.ViewTerminal)
	add("oc4", providers.OpenCode)
	born("oc4", "", "")
}

// TestProviderChoicesReadAsJSON pins the shape Settings › Providers reads the
// last chat's choices in: a JSON list under provider.<id>.<category>.choices.
func TestProviderChoicesReadAsJSON(t *testing.T) {
	svc := newTestStore(t)
	choices := []api.ChatChoice{{ID: "opus", Label: "Opus"}, {ID: "sonnet", Label: "Sonnet"}}
	if err := svc.SetProviderChoices(providers.Claude, api.OptionModel, choices); err != nil {
		t.Fatalf("SetProviderChoices: %v", err)
	}
	got, err := svc.GetSetting(t.Context(), api.GetSettingOptions{Key: "provider.claude.model.choices"})
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if want := `[{"id":"opus","label":"Opus"},{"id":"sonnet","label":"Sonnet"}]`; got != want {
		t.Errorf("choices = %s, want %s", got, want)
	}
}

// TestSessionEffortRoundTrips pins the effort the same way: what was written is
// what a spawn reads back, and no effort or no row reads "".
func TestSessionEffortRoundTrips(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", Kind: "claude", NextSeq: 3})

	if err := svc.SetSessionEffort("s1", "xhigh"); err != nil {
		t.Fatalf("SetSessionEffort: %v", err)
	}
	if got := svc.SessionEffort("s1"); got != "xhigh" {
		t.Errorf("SessionEffort(s1) = %q, want xhigh", got)
	}
	if got := svc.SessionEffort("s2"); got != "" {
		t.Errorf("SessionEffort(s2) = %q, want empty", got)
	}
	if got := svc.SessionEffort("ghost"); got != "" {
		t.Errorf("SessionEffort(ghost) = %q, want empty", got)
	}
	if err := svc.SetSessionEffort("ghost", "high"); err != nil {
		t.Errorf("SetSessionEffort unknown = %v, want nil", err)
	}
}

// A closed database is the one failure both halves can meet: the write reports
// it, and the read falls back to the provider's default.
func TestSessionEffortOnAClosedStore(t *testing.T) {
	svc := newTestStore(t)
	_ = svc.Close()

	if err := svc.SetSessionEffort("s1", "high"); err == nil {
		t.Error("SetSessionEffort on a closed store = nil, want an error")
	}
	if got := svc.SessionEffort("s1"); got != "" {
		t.Errorf("SessionEffort on a closed store = %q, want empty", got)
	}
}

// A model reported for a session whose row is gone matches nothing and is not an
// error, exactly as the provider session id is.
func TestSetSessionModelUnknownSessionNoop(t *testing.T) {
	svc := newTestStore(t)
	if err := svc.SetSessionModel("ghost", "opus"); err != nil {
		t.Errorf("SetSessionModel unknown = %v, want nil", err)
	}
}

// TestSetProviderSessionUnknownSessionNoop proves reporting for a session whose
// row does not exist (the hook racing persistence) is not an error.
func TestSetProviderSessionUnknownSessionNoop(t *testing.T) {
	svc := newTestStore(t)
	if err := svc.SetProviderSession("ghost", "uuid-x"); err != nil {
		t.Errorf("SetProviderSession unknown = %v, want nil", err)
	}
}

// TestProviderSessionReadsBackWhatWasReported pins the read half of the pair the
// context-usage readout depends on: the terminal service resolves a transcript
// by this id after every non-idle hook, so it has to answer the newest reported
// id and it has to answer "" — never an error — for the three shapes of "not
// yet": no row, no report, and a session that never had one.
func TestProviderSessionReadsBackWhatWasReported(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "shell", Label: "Shell", Kind: "shell", NextSeq: 3})

	_ = svc.SetProviderSession("s1", "uuid-abc")
	_ = svc.SetProviderSession("s1", "uuid-def")
	got, err := svc.ProviderSession("s1")
	if err != nil || got != "uuid-def" {
		t.Errorf("ProviderSession(s1) = (%q, %v), want (uuid-def, nil)", got, err)
	}

	// A shell session never reports one, and a session that does not exist at
	// all is the hook racing persistence — both are "keep the last value", not
	// a failure the caller has to handle.
	for _, id := range []string{"shell", "ghost"} {
		got, err := svc.ProviderSession(id)
		if err != nil || got != "" {
			t.Errorf("ProviderSession(%s) = (%q, %v), want (\"\", nil)", id, got, err)
		}
	}
}

// mustLoadSessions loads the single test project's sessions or fails.
func mustLoadSessions(t *testing.T, svc *Service) []Session {
	t.Helper()
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(projects) != 1 {
		t.Fatalf("got %d projects, want 1", len(projects))
	}
	return projects[0].Sessions
}

func TestCloseProjectHidesButKeepsSessions(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})

	if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"}); err != nil {
		t.Fatalf("CloseProject: %v", err)
	}

	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(projects) != 0 {
		t.Fatalf("closed project still loaded: %+v", projects)
	}

	// Reopening restores the stored session, proving close did not cascade.
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	projects, _ = svc.LoadState(t.Context(), api.None{})
	if len(projects) != 1 || len(projects[0].Sessions) != 1 {
		t.Fatalf("reopened project lost its sessions: %+v", projects)
	}
}

func TestDeleteSessionRemovesRowAndUpdatesActive(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})

	if err := svc.DeleteSession("p1", "s2", "s1"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	projects, _ := svc.LoadState(t.Context(), api.None{})
	p := projects[0]
	if len(p.Sessions) != 1 || p.Sessions[0].ID != "s1" {
		t.Errorf("sessions after delete = %+v", p.Sessions)
	}
	if p.ActiveSessionID != "s1" {
		t.Errorf("ActiveSessionID = %q, want s1", p.ActiveSessionID)
	}
}

func TestRenameAndActivateSession(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})

	if _, err := svc.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "s1", Label: "build"}); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	if _, err := svc.SetActiveSession(t.Context(), api.ActiveSessionOptions{ProjectID: "p1", SessionID: "s1"}); err != nil {
		t.Fatalf("SetActiveSession: %v", err)
	}

	projects, _ := svc.LoadState(t.Context(), api.None{})
	p := projects[0]
	if p.Sessions[0].Label != "build" {
		t.Errorf("label = %q, want build", p.Sessions[0].Label)
	}
	if p.ActiveSessionID != "s1" {
		t.Errorf("ActiveSessionID = %q, want s1", p.ActiveSessionID)
	}
}

// TestSetSessionTitleRespectsManualRename proves the ai-title only sets the
// label while it is still automatic: it applies to a fresh session, reports
// that it changed, and no-ops (reporting false) once the user has renamed.
func TestSetSessionTitleRespectsManualRename(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})

	applied, err := svc.SetSessionTitle("s1", "Fixing the auth bug")
	if err != nil {
		t.Fatalf("SetSessionTitle: %v", err)
	}
	if !applied {
		t.Fatal("SetSessionTitle on an auto label = false, want true")
	}
	if got := mustLoadSessions(t, svc)[0].Label; got != "Fixing the auth bug" {
		t.Errorf("label = %q, want the title", got)
	}

	// A user rename clears the auto flag; the next title must not stomp it.
	if _, err := svc.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "s1", Label: "my build"}); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	applied, err = svc.SetSessionTitle("s1", "A different title")
	if err != nil {
		t.Fatalf("SetSessionTitle after rename: %v", err)
	}
	if applied {
		t.Fatal("SetSessionTitle after a manual rename = true, want false")
	}
	if got := mustLoadSessions(t, svc)[0].Label; got != "my build" {
		t.Errorf("manual label was stomped: %q", got)
	}
}

// The Stop hook re-reports the same derived title on every turn for providers
// that never change it. An unchanged label is not applied, so the caller does
// not take the write lock and push a UI update per turn.
func TestSetSessionTitleReportsAnUnchangedLabelUnapplied(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})

	applied, err := svc.SetSessionTitle("s1", "Fixing the auth bug")
	if err != nil {
		t.Fatalf("SetSessionTitle: %v", err)
	}
	if !applied {
		t.Fatal("the first title = false, want true")
	}
	applied, err = svc.SetSessionTitle("s1", "Fixing the auth bug")
	if err != nil {
		t.Fatalf("SetSessionTitle again: %v", err)
	}
	if applied {
		t.Fatal("the same title again = true, want false")
	}
	if got := mustLoadSessions(t, svc)[0].Label; got != "Fixing the auth bug" {
		t.Errorf("label = %q, want the title still on the row", got)
	}
}

func TestDatabasePath(t *testing.T) {
	t.Setenv("LICH_DEV", "")
	path, err := databasePath()
	if err != nil {
		t.Fatalf("databasePath: %v", err)
	}
	if filepath.Base(path) != "lich.db" || filepath.Base(filepath.Dir(path)) != "lich" {
		t.Errorf("path = %q, want .../lich/lich.db", path)
	}
}

func TestDatabasePathDev(t *testing.T) {
	t.Setenv("LICH_DEV", "1")
	path, err := databasePath()
	if err != nil {
		t.Fatalf("databasePath: %v", err)
	}
	if filepath.Base(path) != "lich-dev.db" {
		t.Errorf("path = %q, want .../lich/lich-dev.db", path)
	}
}

func TestNewCreatesDatabaseUnderConfigDir(t *testing.T) {
	tmp := t.TempDir()
	// Redirect the OS config dir to tmp. os.UserConfigDir reads a different
	// variable on each of the three: XDG_CONFIG_HOME on Linux, HOME on macOS
	// ($HOME/Library/Application Support), AppData on Windows. Miss one and this
	// test creates the real user's lich.db on that OS.
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("AppData", tmp)

	// Asserted before New, not after: databasePath is the same call New makes, so
	// the two agree on the real config directory just as well as on the temporary
	// one — which is how a redirect that covers only some platforms stays green
	// while writing outside the test. Checked first so a redirect that slipped
	// fails the test instead of creating the developer's own lich.db.
	want, err := databasePath()
	if err != nil {
		t.Fatalf("databasePath: %v", err)
	}
	if !strings.HasPrefix(want, tmp) {
		t.Fatalf("database path %q is outside the test's temp dir %q", want, tmp)
	}

	svc, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer svc.Close()

	if _, err := os.Stat(want); err != nil {
		t.Errorf("database not created at %q: %v", want, err)
	}
}

func TestOpenFailsWhenParentIsAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The db's parent directory cannot be created under an existing file.
	if _, err := open(filepath.Join(file, "lich.db")); err == nil {
		t.Error("open under a file parent = nil error, want error")
	}
}

// TestAddSessionRollsBackOnDuplicate proves AddSession is atomic: a failing
// insert inside the transaction leaves the project's counters untouched.
func TestAddSessionRollsBackOnDuplicate(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}

	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "dup", NextSeq: 9}); err == nil {
		t.Fatal("duplicate session id = nil error, want error")
	}
	projects, _ := svc.LoadState(t.Context(), api.None{})
	if projects[0].NextSeq != 2 || projects[0].ActiveSessionID != "s1" {
		t.Errorf("counters changed after rollback: next_seq=%d active=%q",
			projects[0].NextSeq, projects[0].ActiveSessionID)
	}
}

// TestOperationsOnClosedStoreReturnErrors proves every persistence call surfaces
// the underlying error instead of swallowing it.
func TestOperationsOnClosedStoreReturnErrors(t *testing.T) {
	svc, err := open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	if err := svc.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	assertErr := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s on closed store = nil error, want error", name)
		}
	}
	_, err = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "b", Path: "/b"})
	assertErr("AddProject", err)
	_, err = svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"})
	assertErr("CloseProject", err)
	_, err = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	assertErr("AddSession", err)
	assertErr("DeleteSession", svc.DeleteSession("p1", "s1", ""))
	_, err = svc.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "s1", Label: "x"})
	assertErr("RenameSession", err)
	assertErr("SetProviderSession", svc.SetProviderSession("s1", "uuid"))
	_, err = svc.SetActiveSession(t.Context(), api.ActiveSessionOptions{ProjectID: "p1", SessionID: "s1"})
	assertErr("SetActiveSession", err)
	if _, err := svc.SetSessionTitle("s1", "x"); err == nil {
		t.Error("SetSessionTitle on closed store = nil error, want error")
	}
	_, err = svc.SetSetting(t.Context(), api.SetSettingOptions{Key: "k", Value: "v"})
	assertErr("SetSetting", err)
	assertErr("SetWorktreePort", svc.SetWorktreePort("/wt/foo", 5173))
	assertErr("SaveCostLedger", svc.SaveCostLedger("s1", "t1", Ledger{Offset: 10, LastMessage: "m1", CostUSD: 0.5}))
	assertErr("HistoryCounted", svc.HistoryCounted("t1"))
	assertErr("RecountPriced", svc.RecountPriced("s1", "t1"))
	if _, err := svc.CountedBeforeTokens("t1"); err == nil {
		t.Error("CountedBeforeTokens on closed store = nil error, want error")
	}
	assertErr("SaveCostResponses", svc.SaveCostResponses("s1", "t1", []string{"m1"}))
	if _, err := svc.CountedElsewhere("s1", "t1", "m1"); err == nil {
		t.Error("CountedElsewhere on closed store = nil error, want error")
	}
	if _, err := svc.CostLedger("s1", "t1"); err == nil {
		t.Error("CostLedger on closed store = nil error, want error")
	}
	// WorktreePorts answers with an empty map rather than an error: a read that
	// fails degrades allocation to the hash instead of failing the spawn.
	if got := svc.WorktreePorts(); len(got) != 0 {
		t.Errorf("WorktreePorts on closed store = %v, want empty", got)
	}

	if _, err := svc.GetSetting(t.Context(), api.GetSettingOptions{Key: "k"}); err == nil {
		t.Error("GetSetting on closed store = nil error, want error")
	}
	if _, err := svc.LoadState(t.Context(), api.None{}); err == nil {
		t.Error("LoadState on closed store = nil error, want error")
	}
	if got := svc.ProviderBin(providers.Claude, "p1"); got != "" {
		t.Errorf("ProviderBin on closed store = %q, want empty", got)
	}
}

func TestDeleteProjectCascadesSessions(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})

	// Direct row delete exercises the ON DELETE CASCADE foreign key (the
	// future "forget project" path); close does not delete, so it is not used
	// here.
	if _, err := svc.db.Exec(`DELETE FROM projects WHERE id = ?`, "p1"); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	var count int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if count != 0 {
		t.Errorf("orphan sessions after cascade = %d, want 0", count)
	}
}

// TestDeleteProjectRemovesItsSettings proves a deleted project cannot hand its
// overrides to whatever is created at the same path later: ids are derived from
// the path, so the settings rows have to go with the project row.
func TestDeleteProjectRemovesItsSettings(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: providerDefaultKey, ProjectID: "p1", Value: providers.Codex}); err != nil {
		t.Fatalf("SetSetting(project): %v", err)
	}
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: providerDefaultKey, ProjectID: globalScope, Value: providers.Claude}); err != nil {
		t.Fatalf("SetSetting(global): %v", err)
	}

	if err := svc.DeleteProject("p1"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}

	if got, err := svc.GetSetting(t.Context(), api.GetSettingOptions{Key: providerDefaultKey, ProjectID: "p1"}); err != nil || got != "" {
		t.Errorf("project setting after delete = %q (err %v), want empty", got, err)
	}
	if got, err := svc.GetSetting(t.Context(), api.GetSettingOptions{Key: providerDefaultKey, ProjectID: globalScope}); err != nil || got != providers.Claude {
		t.Errorf("global setting after delete = %q (err %v), want %q", got, err, providers.Claude)
	}
}

// TestDeleteProjectRefusesTheGlobalScope pins the guard: an empty id addresses
// the settings rows every project shares, so the delete must refuse rather than
// wipe the workspace's global configuration.
func TestDeleteProjectRefusesTheGlobalScope(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: providerDefaultKey, ProjectID: globalScope, Value: providers.Claude}); err != nil {
		t.Fatalf("SetSetting(global): %v", err)
	}

	if err := svc.DeleteProject(""); err == nil {
		t.Fatal("DeleteProject(\"\") = nil, want an error")
	}

	if got, err := svc.GetSetting(t.Context(), api.GetSettingOptions{Key: providerDefaultKey, ProjectID: globalScope}); err != nil || got != providers.Claude {
		t.Errorf("global setting = %q (err %v), want %q", got, err, providers.Claude)
	}
}

// sessionIDs returns a project's session ids in stored order.
func sessionIDs(t *testing.T, svc *Service, projectID string) []string {
	t.Helper()
	sessions, err := svc.sessionsOf(projectID)
	if err != nil {
		t.Fatalf("sessionsOf: %v", err)
	}
	ids := make([]string, len(sessions))
	for i, s := range sessions {
		ids[i] = s.ID
	}
	return ids
}

// openProjectIDs returns the open project ids in stored order.
func openProjectIDs(t *testing.T, svc *Service) []string {
	t.Helper()
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	ids := make([]string, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	return ids
}

func equalIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestReorderSessionsPersistsOrder(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s3", Label: "Session 3", NextSeq: 4})

	if _, err := svc.ReorderSessions(t.Context(), api.ReorderSessionsOptions{ProjectID: "p1", IDs: []string{"s3", "s1", "s2"}}); err != nil {
		t.Fatalf("ReorderSessions: %v", err)
	}
	if got := sessionIDs(t, svc, "p1"); !equalIDs(got, []string{"s3", "s1", "s2"}) {
		t.Errorf("session order = %v, want [s3 s1 s2]", got)
	}
}

// A session opened after a drag must land at the end of the card list, not at
// the top where the default position would put it.
func TestAddSessionAppendsAfterReorder(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})
	_, _ = svc.ReorderSessions(t.Context(), api.ReorderSessionsOptions{ProjectID: "p1", IDs: []string{"s2", "s1"}})

	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s3", Label: "Session 3", NextSeq: 4})

	if got := sessionIDs(t, svc, "p1"); !equalIDs(got, []string{"s2", "s1", "s3"}) {
		t.Errorf("session order = %v, want [s2 s1 s3]", got)
	}
}

// A session id from another project must not take a position in this one.
func TestReorderSessionsIgnoresForeignSession(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "beta", Path: "/tmp/beta"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p2", SessionID: "other", Label: "Session 1", NextSeq: 2})

	if _, err := svc.ReorderSessions(t.Context(), api.ReorderSessionsOptions{ProjectID: "p1", IDs: []string{"other", "s2", "s1"}}); err != nil {
		t.Fatalf("ReorderSessions: %v", err)
	}
	if got := sessionIDs(t, svc, "p2"); !equalIDs(got, []string{"other"}) {
		t.Errorf("p2 sessions = %v, want [other] untouched", got)
	}
	if got := sessionIDs(t, svc, "p1"); !equalIDs(got, []string{"s2", "s1"}) {
		t.Errorf("p1 order = %v, want [s2 s1]", got)
	}
}

// The pin is a flag on the row and nothing more: LoadState keeps handing back
// the drag order, which is the order an unpinned card falls back into. Hoisting
// here as well would erase that slot on every reload.
func TestSetSessionPinnedPersistsWithoutMovingTheRow(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s3", Label: "Session 3", NextSeq: 4})
	_, _ = svc.ReorderSessions(t.Context(), api.ReorderSessionsOptions{ProjectID: "p1", IDs: []string{"s2", "s3", "s1"}})

	if _, err := svc.SetSessionPinned(t.Context(), api.SessionPinnedOptions{SessionID: "s1", Pinned: true}); err != nil {
		t.Fatalf("SetSessionPinned: %v", err)
	}
	if got := sessionIDs(t, svc, "p1"); !equalIDs(got, []string{"s2", "s3", "s1"}) {
		t.Errorf("order after pin = %v, want [s2 s3 s1]", got)
	}
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for _, s := range projects[0].Sessions {
		if want := s.ID == "s1"; s.Pinned != want {
			t.Errorf("session %q pinned = %v, want %v", s.ID, s.Pinned, want)
		}
	}

	if _, err := svc.SetSessionPinned(t.Context(), api.SessionPinnedOptions{SessionID: "s1"}); err != nil {
		t.Fatalf("unpin: %v", err)
	}
	projects, err = svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for _, s := range projects[0].Sessions {
		if s.Pinned {
			t.Errorf("session %q still pinned", s.ID)
		}
	}
}

func TestReorderProjectsPersistsOrder(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "beta", Path: "/tmp/beta"})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p3", Name: "gamma", Path: "/tmp/gamma"})

	if _, err := svc.ReorderProjects(t.Context(), api.ReorderProjectsOptions{IDs: []string{"p3", "p1", "p2"}}); err != nil {
		t.Fatalf("ReorderProjects: %v", err)
	}
	if got := openProjectIDs(t, svc); !equalIDs(got, []string{"p3", "p1", "p2"}) {
		t.Errorf("project order = %v, want [p3 p1 p2]", got)
	}
}

// A project opened after a drag becomes the rightmost tab.
func TestAddProjectAppendsAfterReorder(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "beta", Path: "/tmp/beta"})
	_, _ = svc.ReorderProjects(t.Context(), api.ReorderProjectsOptions{IDs: []string{"p2", "p1"}})

	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p3", Name: "gamma", Path: "/tmp/gamma"})

	if got := openProjectIDs(t, svc); !equalIDs(got, []string{"p2", "p1", "p3"}) {
		t.Errorf("project order = %v, want [p2 p1 p3]", got)
	}
}

// Reopening a closed project restores it to the tab slot it was dragged to,
// rather than moving it to the end.
func TestReopenProjectKeepsDraggedPosition(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "beta", Path: "/tmp/beta"})
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p3", Name: "gamma", Path: "/tmp/gamma"})
	_, _ = svc.ReorderProjects(t.Context(), api.ReorderProjectsOptions{IDs: []string{"p3", "p1", "p2"}})
	_, _ = svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"})

	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})

	if got := openProjectIDs(t, svc); !equalIDs(got, []string{"p3", "p1", "p2"}) {
		t.Errorf("project order = %v, want [p3 p1 p2]", got)
	}
}

// TestOpenMigratesPreMigrationDatabase proves open() applies the ADD COLUMN
// migrations to a database created before those columns existed — the path
// where a migration actually succeeds (err == nil). A current-schema database
// never reaches it: every ALTER there is a duplicate-column no-op, which is why
// only this test kills the mutant that flips migrate's `err != nil` to
// `err == nil` (that inversion dereferences a nil error here and panics).
func TestOpenMigratesPreMigrationDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")

	// The schema as it stood before the migrations: sessions without
	// kind/path/provider_session_id/label_auto/position, projects without
	// position.
	const oldSchema = `
CREATE TABLE projects (
    id                TEXT    PRIMARY KEY,
    name              TEXT    NOT NULL,
    path              TEXT    NOT NULL,
    is_open           INTEGER NOT NULL DEFAULT 1,
    next_seq          INTEGER NOT NULL DEFAULT 1,
    active_session_id TEXT    NOT NULL DEFAULT ''
);
CREATE TABLE sessions (
    id         TEXT NOT NULL PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    label      TEXT NOT NULL
);`

	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open seed db: %v", err)
	}
	if _, err := seed.Exec(oldSchema); err != nil {
		t.Fatalf("seed old schema: %v", err)
	}
	_ = seed.Close()

	svc, err := open(path)
	if err != nil {
		t.Fatalf("open pre-migration db: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	// The columns the migrations added must now be usable end to end.
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "mellow-otter", Kind: "shell", Path: "/data/wt", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	got, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(got) != 1 || len(got[0].Sessions) != 1 {
		t.Fatalf("state after migration = %+v", got)
	}
	if s := got[0].Sessions[0]; s.Kind != "shell" || s.Path != "/data/wt" {
		t.Errorf("migrated session = %+v, want kind=shell path=/data/wt", s)
	}
	// The model column arrived by migration too, and a database that never had it
	// is exactly the one a spawn reads on the next launch.
	if err := svc.SetSessionModel("s1", "opus"); err != nil {
		t.Fatalf("SetSessionModel on a migrated database: %v", err)
	}
	if model := svc.SessionModel("s1"); model != "opus" {
		t.Errorf("migrated session model = %q, want opus", model)
	}
	// So did the origin columns, and a workspace carried over from the previous
	// version keeps its sessions: the ones already there simply have no origin.
	if s := got[0].Sessions[0]; s.OriginSessionID != "" || s.OriginLabel != "" {
		t.Errorf("migrated session origin = %+v, want none", s)
	}
	if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "s2", Label: "worker", Kind: "shell", NextSeq: 3, OriginID: "s1", OriginLabel: "mellow-otter"}); err != nil {
		t.Fatalf("AddSessionFrom on a migrated database: %v", err)
	}
	after, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if s := after[0].Sessions[1]; s.OriginSessionID != "s1" || s.OriginLabel != "mellow-otter" {
		t.Errorf("origin on a migrated database = %+v", s)
	}
}

// TestOpenDropsTheTerminalThemeSetting: one theme colours both the app and the
// terminal now, and the selection the terminal used to keep is read by nothing.
// It is deleted on the way past so that whoever gives the terminal its own
// theme again starts from the default, rather than silently restoring a choice
// its user made when the two were separate. The delete belongs to the one-time
// legacy migration, so the database is put back to the version-0 shape before
// reopening: without the columns later migrations added, since a database at
// version 0 never had them and each of those steps runs exactly once.
func TestOpenDropsTheTerminalThemeSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "themed.db")
	before, err := open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := before.SetSetting(t.Context(), api.SetSettingOptions{Key: "appearance.terminalTheme", Value: "emerald"}); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	// The same leftover under a project scope, and the live selection beside it.
	_, _ = before.SetSetting(t.Context(), api.SetSettingOptions{Key: "appearance.terminalTheme", ProjectID: "p1", Value: "emerald"})
	_, _ = before.SetSetting(t.Context(), api.SetSettingOptions{Key: "appearance.theme", Value: "rose-pine"})
	_ = before.Close()
	seedDB(t, path, `DROP TABLE usage_daily; DROP TABLE usage_fork_pending; DROP TABLE usage_owed; ALTER TABLE session_costs DROP COLUMN input_tokens; ALTER TABLE session_costs DROP COLUMN output_tokens; ALTER TABLE session_costs DROP COLUMN cache_read_tokens; ALTER TABLE session_costs DROP COLUMN cache_write_tokens; ALTER TABLE session_costs DROP COLUMN priced; ALTER TABLE session_costs DROP COLUMN tokens_untracked; ALTER TABLE sessions DROP COLUMN lean; ALTER TABLE sessions DROP COLUMN chat_mode; ALTER TABLE sessions DROP COLUMN view; ALTER TABLE sessions DROP COLUMN files_id; ALTER TABLE sessions DROP COLUMN scheduled_by; ALTER TABLE sessions DROP COLUMN watch_on; ALTER TABLE sessions DROP COLUMN watch_prompt; ALTER TABLE sessions DROP COLUMN watch_by; ALTER TABLE sessions DROP COLUMN watch_runs; ALTER TABLE sessions DROP COLUMN watch_pr; ALTER TABLE sessions DROP COLUMN watch_seen; ALTER TABLE sessions DROP COLUMN effort; ALTER TABLE sessions DROP COLUMN ultracode; ALTER TABLE sessions DROP COLUMN subagent; ALTER TABLE session_costs DROP COLUMN reported; ALTER TABLE sessions DROP COLUMN color; ALTER TABLE sessions DROP COLUMN profile; ALTER TABLE sessions DROP COLUMN forked; DROP TABLE provider_session_tombstones; DROP TRIGGER sessions_tombstone_ad; DROP TRIGGER sessions_tombstone_ai; DROP TRIGGER sessions_tombstone_au; DROP TABLE project_services; DROP TABLE thread_fixes; DROP TABLE session_cost_responses; DROP TABLE viewed_files; DROP TABLE session_pull_requests; ALTER TABLE sessions DROP COLUMN brought; DROP TABLE servers; DROP TABLE channel_messages; DROP TABLE channel_members; DROP TABLE channels; DROP TABLE routine_runs; DROP TABLE routines; DROP TABLE bots; PRAGMA user_version = 0`)

	after, err := open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer after.Close()

	for _, scope := range []string{"", "p1"} {
		got, err := after.GetSetting(t.Context(), api.GetSettingOptions{Key: "appearance.terminalTheme", ProjectID: scope})
		if err != nil {
			t.Fatalf("GetSetting(scope %q): %v", scope, err)
		}
		if got != "" {
			t.Errorf("terminal theme in scope %q = %q, want it gone", scope, got)
		}
	}
	if got, _ := after.GetSetting(t.Context(), api.GetSettingOptions{Key: "appearance.theme"}); got != "rose-pine" {
		t.Errorf("app theme = %q, want it untouched", got)
	}
}

// TestOpenRenamesClaudeSessionColumn proves the multi-provider rename carries
// stored ids over instead of stranding them: a database still on the
// claude_session_id column comes back with its values readable under
// provider_session_id.
func TestOpenRenamesClaudeSessionColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-column.db")

	// The schema as it stood while the column was Claude-specific.
	const claudeSchema = `
CREATE TABLE projects (
    id                TEXT    PRIMARY KEY,
    name              TEXT    NOT NULL,
    path              TEXT    NOT NULL,
    is_open           INTEGER NOT NULL DEFAULT 1,
    next_seq          INTEGER NOT NULL DEFAULT 1,
    active_session_id TEXT    NOT NULL DEFAULT '',
    position          INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE sessions (
    id                TEXT NOT NULL PRIMARY KEY,
    project_id        TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    label             TEXT NOT NULL,
    kind              TEXT NOT NULL DEFAULT 'claude',
    path              TEXT NOT NULL DEFAULT '',
    claude_session_id TEXT NOT NULL DEFAULT '',
    label_auto        INTEGER NOT NULL DEFAULT 1,
    is_open           INTEGER NOT NULL DEFAULT 1,
    position          INTEGER NOT NULL DEFAULT 0
);
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/tmp/alpha');
INSERT INTO sessions (id, project_id, label, claude_session_id)
     VALUES ('s1', 'p1', 'Session 1', 'uuid-kept');`

	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open seed db: %v", err)
	}
	if _, err := seed.Exec(claudeSchema); err != nil {
		t.Fatalf("seed claude schema: %v", err)
	}
	_ = seed.Close()

	svc, err := open(path)
	if err != nil {
		t.Fatalf("open claude-column db: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	got, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(got) != 1 || len(got[0].Sessions) != 1 {
		t.Fatalf("state after rename = %+v", got)
	}
	if id := got[0].Sessions[0].ProviderSessionID; id != "uuid-kept" {
		t.Errorf("provider session id = %q, want uuid-kept", id)
	}
}

// TestCloseSessionParksAndReopenRestores proves a kept worktree session survives
// close as a hidden (parked) row and comes back — under a fresh id, with its
// Claude session id intact — when its worktree is resumed.
func TestCloseSessionParksAndReopenRestores(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession base: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wt", Label: "swift-rabbit", Kind: "claude", Path: "/data/wt/swift-rabbit", NextSeq: 3}); err != nil {
		t.Fatalf("AddSession worktree: %v", err)
	}
	if err := svc.SetProviderSession("wt", "claude-uuid-1"); err != nil {
		t.Fatalf("SetProviderSession: %v", err)
	}

	// Keep-close parks the worktree session: gone from the workspace, base active.
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wt", ActiveID: "base"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState after close: %v", err)
	}
	if len(projects[0].Sessions) != 1 || projects[0].Sessions[0].ID != "base" {
		t.Fatalf("sessions after park = %+v, want only base", projects[0].Sessions)
	}
	if projects[0].ActiveSessionID != "base" {
		t.Errorf("active after park = %q, want base", projects[0].ActiveSessionID)
	}

	// Resuming the worktree brings the session back under a new id, preserving
	// its label and Claude session id so the conversation can be continued.
	restored, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/data/wt/swift-rabbit", NewSessionID: "wt2"})
	if err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}
	if restored == nil {
		t.Fatal("ReopenWorktreeSession = nil, want the parked session")
	}
	if restored.ID != "wt2" || restored.Label != "swift-rabbit" ||
		restored.Path != "/data/wt/swift-rabbit" || restored.ProviderSessionID != "claude-uuid-1" {
		t.Errorf("restored = %+v, want {wt2 swift-rabbit /data/wt/swift-rabbit claude-uuid-1}", restored)
	}

	projects, err = svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState after reopen: %v", err)
	}
	if len(projects[0].Sessions) != 2 {
		t.Fatalf("sessions after reopen = %+v, want base + wt2", projects[0].Sessions)
	}
	// The parked row is consumed, not duplicated: exactly one row for the path.
	got := projects[0].Sessions[1]
	if got.ID != "wt2" || got.ProviderSessionID != "claude-uuid-1" {
		t.Errorf("reopened session = %+v, want id=wt2 claude=claude-uuid-1", got)
	}
	if projects[0].ActiveSessionID != "wt2" {
		t.Errorf("active after reopen = %q, want wt2", projects[0].ActiveSessionID)
	}
}

// TestReopenWorktreeSessionKeepsManualRename proves a user rename survives the
// park/resume cycle: the reinserted row carries label_auto over, so the ai-title
// still cannot stomp the chosen name (SetSessionTitle's contract).
func TestReopenWorktreeSessionKeepsManualRename(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wt1", Label: "auto name", Kind: "claude", Path: "/wt/foo", NextSeq: 3})
	if _, err := svc.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "wt1", Label: "my name"}); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wt1", ActiveID: "base"}); err != nil { // park it
		t.Fatalf("CloseSession: %v", err)
	}

	restored, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/wt/foo", NewSessionID: "wt2"})
	if err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}
	if restored == nil || restored.Label != "my name" {
		t.Fatalf("restored = %+v, want the renamed label", restored)
	}

	changed, err := svc.SetSessionTitle("wt2", "ai title")
	if err != nil {
		t.Fatalf("SetSessionTitle: %v", err)
	}
	if changed {
		t.Fatal("SetSessionTitle overwrote a manual rename after park/resume")
	}
}

// TestReopenWorktreeSessionNoParked proves resume returns nil when the worktree
// has no parked session, so the caller opens a fresh one instead.
func TestReopenWorktreeSessionNoParked(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2})

	restored, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/data/wt/never-parked", NewSessionID: "wt2"})
	if err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}
	if restored != nil {
		t.Errorf("restored = %+v, want nil (nothing parked)", restored)
	}
}

// countSessions returns how many session rows exist for a path, parked or open —
// LoadState hides parked rows, so the purge assertions read the table directly.
func countSessions(t *testing.T, svc *Service, projectID, path string) int {
	t.Helper()
	var n int
	if err := svc.db.QueryRow(
		`SELECT COUNT(*) FROM sessions WHERE project_id = ? AND path = ?`, projectID, path,
	).Scan(&n); err != nil {
		t.Fatalf("count sessions for %q: %v", path, err)
	}
	return n
}

// TestPurgeWorktreeSessions proves removing a worktree drops every row for its
// path (parked leftovers included), leaves other worktrees and the project's own
// sessions alone, and that the empty-path guard never wipes pathless sessions.
func TestPurgeWorktreeSessions(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2})           // project's own, no path
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wtA", Label: "foo", Kind: "claude", Path: "/wt/foo", NextSeq: 3}) // worktree foo
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wtB", Label: "bar", Kind: "claude", Path: "/wt/bar", NextSeq: 4}) // worktree bar
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wtA", ActiveID: "base"}); err != nil {                   // park foo (stale leftover)
		t.Fatalf("CloseSession: %v", err)
	}
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wtA2", Label: "foo", Kind: "claude", Path: "/wt/foo", NextSeq: 5}) // live foo again, same path

	if _, err := svc.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1", Path: "/wt/foo"}); err != nil {
		t.Fatalf("PurgeWorktreeSessions: %v", err)
	}
	if n := countSessions(t, svc, "p1", "/wt/foo"); n != 0 {
		t.Errorf("rows for /wt/foo after purge = %d, want 0 (parked + live both gone)", n)
	}
	if n := countSessions(t, svc, "p1", "/wt/bar"); n != 1 {
		t.Errorf("rows for /wt/bar after purge = %d, want 1 (untouched)", n)
	}
	if n := countSessions(t, svc, "p1", ""); n != 1 {
		t.Errorf("pathless rows after purge = %d, want 1 (base untouched)", n)
	}

	// The empty-path guard must never sweep a project's own (pathless) sessions.
	if _, err := svc.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1"}); err != nil {
		t.Fatalf("PurgeWorktreeSessions(empty): %v", err)
	}
	if n := countSessions(t, svc, "p1", ""); n != 1 {
		t.Errorf("pathless rows after empty-path purge = %d, want 1 (guard held)", n)
	}
}

// TestProjectPathAnswersWithTheMainCheckout proves the lookup the terminal
// makes to tell a worktree session where its project lives.
func TestProjectPathAnswersWithTheMainCheckout(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}

	if got := svc.ProjectPath("p1"); got != "/tmp/alpha" {
		t.Errorf("ProjectPath(p1) = %q, want /tmp/alpha", got)
	}
}

// TestProjectPathOfAnUnknownProjectIsEmpty proves an id nothing answers to
// yields "" rather than an error the caller would have to invent a path for.
func TestProjectPathOfAnUnknownProjectIsEmpty(t *testing.T) {
	svc := newTestStore(t)

	if got := svc.ProjectPath("gone"); got != "" {
		t.Errorf("ProjectPath(gone) = %q, want an empty string", got)
	}
}

// TestProjectAtNamesTheHolderOfADirectory covers what the relocation guard
// asks: a closed project still holds its path (it is reopened, never gone), and
// a directory no project sits on has to answer empty rather than name the last
// row the query happened to read.
func TestProjectAtNamesTheHolderOfADirectory(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"}); err != nil {
		t.Fatalf("CloseProject: %v", err)
	}

	id, name := svc.ProjectAt("/tmp/alpha")
	if id != "p1" || name != "alpha" {
		t.Errorf("ProjectAt(/tmp/alpha) = %q, %q; want p1, alpha", id, name)
	}
	if id, name := svc.ProjectAt("/tmp/free"); id != "" || name != "" {
		t.Errorf("ProjectAt(free path) = %q, %q; want empty", id, name)
	}
}

// TestRecentProjectsListsClosedOnesNewestFirst covers the shape of the list:
// open projects stay out of it and closed ones come back newest first. Well
// under the cap, so nothing here is dropped — the cap has its own test.
func TestRecentProjectsListsClosedOnesNewestFirst(t *testing.T) {
	svc := newTestStore(t)
	for _, id := range []string{"p1", "p2", "p3", "p4", "p5", "p6", "p7"} {
		if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: id, Name: id, Path: "/tmp/" + id}); err != nil {
			t.Fatalf("AddProject(%s): %v", id, err)
		}
	}
	for _, id := range []string{"p1", "p2", "p3", "p4", "p5", "p6"} {
		if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: id}); err != nil {
			t.Fatalf("CloseProject(%s): %v", id, err)
		}
	}

	recents, err := svc.RecentProjects(t.Context(), api.SearchTermOptions{})
	if err != nil {
		t.Fatalf("RecentProjects: %v", err)
	}
	got := make([]string, len(recents))
	for i, r := range recents {
		got[i] = r.ID
	}
	want := []string{"p6", "p5", "p4", "p3", "p2", "p1"} // p7 is open
	if len(got) != len(want) {
		t.Fatalf("recent ids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("recent ids = %v, want %v", got, want)
		}
	}
	if recents[0].Name != "p6" || recents[0].Path != "/tmp/p6" {
		t.Errorf("recent metadata = %+v", recents[0])
	}
}

// TestRecentProjectsStopAtTwentyFive pins the page the store answers with:
// one project past it is closed, and the one that falls off is the oldest close,
// never the newest. The number is written out rather than read from the constant
// so moving the constant has to move this line too.
func TestRecentProjectsStopAtTwentyFive(t *testing.T) {
	svc := newTestStore(t)
	ids := make([]string, 0, 26)
	for i := 1; i <= 26; i++ {
		id := "p" + strconv.Itoa(i)
		ids = append(ids, id)
		if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: id, Name: id, Path: "/tmp/" + id}); err != nil {
			t.Fatalf("AddProject(%s): %v", id, err)
		}
	}
	for _, id := range ids {
		if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: id}); err != nil {
			t.Fatalf("CloseProject(%s): %v", id, err)
		}
	}

	got := recentIDs(t, svc)
	if len(got) != 25 {
		t.Fatalf("recent count = %d, want 25", len(got))
	}
	if got[0] != "p26" {
		t.Errorf("first recent = %q, want p26 — the last project closed", got[0])
	}
	if got[24] != "p2" {
		t.Errorf("last recent = %q, want p2 — p1 is the close that falls off", got[24])
	}
	if slices.Contains(got, "p1") {
		t.Errorf("recent ids = %v, want the oldest close dropped", got)
	}
}

// recentIDs is the reopen menu's list reduced to what its order is asserted on.
func recentIDs(t *testing.T, svc *Service) []string {
	t.Helper()
	recents, err := svc.RecentProjects(t.Context(), api.SearchTermOptions{})
	if err != nil {
		t.Fatalf("RecentProjects: %v", err)
	}
	ids := make([]string, len(recents))
	for i, r := range recents {
		ids[i] = r.ID
	}
	return ids
}

// TestRecentProjectsOrderByWhenTheyWereClosed pins the list to the last close
// rather than to the first open: the oldest project, closed last, leads it, and
// reopening one and closing it again puts it back on top.
func TestRecentProjectsOrderByWhenTheyWereClosed(t *testing.T) {
	svc := newTestStore(t)
	for _, id := range []string{"p1", "p2", "p3"} {
		if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: id, Name: id, Path: "/tmp/" + id}); err != nil {
			t.Fatalf("AddProject(%s): %v", id, err)
		}
	}
	for _, id := range []string{"p3", "p2", "p1"} {
		if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: id}); err != nil {
			t.Fatalf("CloseProject(%s): %v", id, err)
		}
	}
	if got := recentIDs(t, svc); !slices.Equal(got, []string{"p1", "p2", "p3"}) {
		t.Fatalf("recent ids = %v, want [p1 p2 p3]", got)
	}

	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p3", Name: "p3", Path: "/tmp/p3"}); err != nil {
		t.Fatalf("AddProject (reopen): %v", err)
	}
	if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p3"}); err != nil {
		t.Fatalf("CloseProject (reclose): %v", err)
	}
	if got := recentIDs(t, svc); !slices.Equal(got, []string{"p3", "p1", "p2"}) {
		t.Fatalf("recent ids after reopen and close = %v, want [p3 p1 p2]", got)
	}
}

// TestRecentProjectsFallBackToRowidForRowsClosedBeforeTheColumn covers the
// upgrade: projects already closed when closed_seq arrived carry 0, so they hold
// the order they had, and the first project closed afterwards outranks all of
// them.
func TestRecentProjectsFallBackToRowidForRowsClosedBeforeTheColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pre-closed-seq.db")

	// The projects table as it stood before closed_seq, with two rows already
	// closed and one still open.
	const oldSchema = `
CREATE TABLE projects (
    id                TEXT    PRIMARY KEY,
    name              TEXT    NOT NULL,
    path              TEXT    NOT NULL,
    is_open           INTEGER NOT NULL DEFAULT 1,
    next_seq          INTEGER NOT NULL DEFAULT 1,
    active_session_id TEXT    NOT NULL DEFAULT '',
    position          INTEGER NOT NULL DEFAULT 0
);
INSERT INTO projects (id, name, path, is_open) VALUES ('old', 'old', '/tmp/old', 0);
INSERT INTO projects (id, name, path, is_open) VALUES ('newer', 'newer', '/tmp/newer', 0);
INSERT INTO projects (id, name, path, is_open) VALUES ('open', 'open', '/tmp/open', 1);`

	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open seed db: %v", err)
	}
	if _, err := seed.Exec(oldSchema); err != nil {
		t.Fatalf("seed pre-closed_seq schema: %v", err)
	}
	_ = seed.Close()

	svc, err := open(path)
	if err != nil {
		t.Fatalf("open pre-closed_seq db: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	if got := recentIDs(t, svc); !slices.Equal(got, []string{"newer", "old"}) {
		t.Fatalf("migrated recent ids = %v, want [newer old]", got)
	}
	if _, err := svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "open"}); err != nil {
		t.Fatalf("CloseProject: %v", err)
	}
	if got := recentIDs(t, svc); !slices.Equal(got, []string{"open", "newer", "old"}) {
		t.Fatalf("recent ids after first close = %v, want [open newer old]", got)
	}
}

// TestReopeningARecentProjectRestoresItsSessions proves the menu's entry is the
// same reopen path a tab close/reopen takes: the row is kept, so are its
// sessions, and the project leaves the recent list once it is open again.
func TestReopeningARecentProjectRestoresItsSessions(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"})

	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject (reopen): %v", err)
	}
	recents, err := svc.RecentProjects(t.Context(), api.SearchTermOptions{})
	if err != nil {
		t.Fatalf("RecentProjects: %v", err)
	}
	if len(recents) != 0 {
		t.Errorf("recents after reopen = %+v, want none", recents)
	}
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(projects) != 1 || len(projects[0].Sessions) != 1 {
		t.Fatalf("reopened state = %+v, want one project with one session", projects)
	}
}

// TestDeleteProjectRemovesItsSessions covers the missing-directory path: the
// row is dropped for good, and the cascade takes its sessions with it.
func TestDeleteProjectRemovesItsSessions(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2})
	_, _ = svc.CloseProject(t.Context(), api.ProjectIDOptions{ID: "p1"})

	if err := svc.DeleteProject("p1"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	recents, err := svc.RecentProjects(t.Context(), api.SearchTermOptions{})
	if err != nil {
		t.Fatalf("RecentProjects: %v", err)
	}
	if len(recents) != 0 {
		t.Errorf("recents after delete = %+v, want none", recents)
	}
	var sessions int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE project_id = ?`, "p1").
		Scan(&sessions); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if sessions != 0 {
		t.Errorf("sessions after delete = %d, want 0 (cascade)", sessions)
	}
}

// TestSessionGoneReportsDeletedSessions covers the wiring the dropped-file
// copies hang off (internal/drop): the ids reported here are the ones whose
// copies are deleted, and a parked session must not be among them — its row is
// still there, waiting for a resume that would find its copies gone.
func TestSessionGoneReportsDeletedSessions(t *testing.T) {
	svc := newTestStore(t)
	var gone []string
	svc.SetSessionGone(func(id string) { gone = append(gone, id) })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "parked", Label: "Session 2", Kind: "claude", NextSeq: 3})

	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "parked", ActiveID: "base"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	if len(gone) != 0 {
		t.Fatalf("parking a session reported it gone: %v", gone)
	}

	if err := svc.DeleteSession("p1", "base", ""); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if want := []string{"base"}; !slices.Equal(gone, want) {
		t.Fatalf("reported %v, want %v", gone, want)
	}
}

// TestSessionGoneReportsEveryRowOfARemovedWorktree: removing a worktree takes
// the live session and every parked leftover at that path with it, and each one
// leaves copies behind that nothing else would ever delete.
func TestSessionGoneReportsEveryRowOfARemovedWorktree(t *testing.T) {
	svc := newTestStore(t)
	var gone []string
	svc.SetSessionGone(func(id string) { gone = append(gone, id) })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wtA", Label: "foo", Kind: "claude", Path: "/wt/foo", NextSeq: 3})
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wtA", ActiveID: "base"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wtA2", Label: "foo", Kind: "claude", Path: "/wt/foo", NextSeq: 4})

	if _, err := svc.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1", Path: "/wt/foo"}); err != nil {
		t.Fatalf("PurgeWorktreeSessions: %v", err)
	}

	slices.Sort(gone)
	if want := []string{"wtA", "wtA2"}; !slices.Equal(gone, want) {
		t.Fatalf("reported %v, want %v", gone, want)
	}
}

// The mark behind a card's solid ring is workspace state: a finished turn
// nobody has read has to come back unread after a window restart, and a turn the
// user already read has to come back read.
func TestSessionUnreadSurvivesHydration(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}

	unreadOf := func(t *testing.T) bool {
		t.Helper()
		projects, err := svc.LoadState(t.Context(), api.None{})
		if err != nil {
			t.Fatalf("LoadState: %v", err)
		}
		if len(projects) != 1 || len(projects[0].Sessions) != 1 {
			t.Fatalf("LoadState = %+v, want one project with one session", projects)
		}
		return projects[0].Sessions[0].Unread
	}

	if unreadOf(t) {
		t.Error("a session that has never finished a turn hydrated unread")
	}
	if _, err := svc.SetSessionUnread(t.Context(), api.SessionUnreadOptions{SessionID: "s1", Unread: true}); err != nil {
		t.Fatalf("SetSessionUnread(true): %v", err)
	}
	if !unreadOf(t) {
		t.Error("a finished turn nobody read hydrated read")
	}
	if _, err := svc.SetSessionUnread(t.Context(), api.SessionUnreadOptions{SessionID: "s1"}); err != nil {
		t.Fatalf("SetSessionUnread(false): %v", err)
	}
	if unreadOf(t) {
		t.Error("a turn the user read hydrated unread")
	}
}

// A card closed between its turn ending and the write has no mark left to
// carry, and the writer must not turn that into an error the caller logs.
func TestSetSessionUnreadIgnoresAMissingSession(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.SetSessionUnread(t.Context(), api.SessionUnreadOptions{SessionID: "ghost", Unread: true}); err != nil {
		t.Fatalf("SetSessionUnread on a missing session: %v", err)
	}
}

func TestUnreadSessionsListsOnlyTheMarked(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "demo", Path: "/tmp/demo"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	for _, id := range []string{"s1", "s2"} {
		if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, NextSeq: 2}); err != nil {
			t.Fatalf("AddSession(%s): %v", id, err)
		}
	}
	if _, err := svc.SetSessionUnread(t.Context(), api.SessionUnreadOptions{SessionID: "s2", Unread: true}); err != nil {
		t.Fatalf("SetSessionUnread: %v", err)
	}
	unread, err := svc.UnreadSessions()
	if err != nil {
		t.Fatalf("UnreadSessions: %v", err)
	}
	if len(unread) != 1 || !unread["s2"] {
		t.Errorf("UnreadSessions = %v, want only s2", unread)
	}
}

// TestChatPreferenceByProfileThenProject pins the order a new chat's model and
// effort resolve in: the project's own value, then the value of the profile
// the session is born in, and never another profile's. A provider with no
// profiles reads the project's value, then the global one.
func TestChatPreferenceByProfileThenProject(t *testing.T) {
	for _, tc := range []struct{ kind, profileKey string }{
		{providers.Claude, claudeProfileKey},
		{providers.Codex, codexProfileKey},
		{providers.OMP, ompProfileKey},
		{providers.OpenCode, xdgProfileKeys[providers.OpenCode]},
		{providers.Antigravity, ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			svc := newTestStore(t)
			svc.SetChatKinds(func(_, _ string) bool { return true })
			for _, p := range []string{"p1", "p2"} {
				_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: p, Name: p, Path: "/tmp/" + p})
			}
			set := func(key, project, value string) {
				t.Helper()
				if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: key, ProjectID: project, Value: value}); err != nil {
					t.Fatalf("SetSetting(%s): %v", key, err)
				}
			}
			seq := 1
			born := func(project, wantModel, wantEffort string) {
				t.Helper()
				seq++
				id := "s" + strconv.Itoa(seq)
				if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: project, SessionID: id, Label: id, Kind: tc.kind, NextSeq: seq}); err != nil {
					t.Fatalf("AddSession: %v", err)
				}
				if got := svc.SessionModel(id); got != wantModel {
					t.Errorf("%s model = %q, want %q", project, got, wantModel)
				}
				if got := svc.SessionEffort(id); got != wantEffort {
					t.Errorf("%s effort = %q, want %q", project, got, wantEffort)
				}
			}
			model, effort := "provider."+tc.kind+".model", "provider."+tc.kind+".effort"
			set(model, "", "opus")
			set(effort, "", "high")
			born("p1", "opus", "high")

			set(model, "p1", "haiku")
			born("p1", "haiku", "high")
			born("p2", "opus", "high")
			if tc.profileKey == "" {
				return
			}

			set(tc.profileKey, "p2", "small")
			born("p2", "", "")
			set(model+"@small", "", "sonnet")
			set(effort+"@small", "", "medium")
			born("p2", "sonnet", "medium")
			set(tc.profileKey, "p1", "small")
			born("p1", "haiku", "medium")
		})
	}
}
