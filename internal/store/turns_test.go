package store

import (
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func turnStore(t *testing.T) *Service {
	t.Helper()
	svc, err := open(filepath.Join(t.TempDir(), "lich.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	return svc
}

func addTurnSession(t *testing.T, svc *Service, id, kind, conversation string) {
	t.Helper()
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: kind, NextSeq: 2}); err != nil {
		t.Fatalf("AddSession(%s): %v", id, err)
	}
	if conversation != "" {
		if err := svc.SetProviderSession(id, conversation); err != nil {
			t.Fatalf("SetProviderSession(%s): %v", id, err)
		}
	}
}

func rowOf(t *testing.T, svc *Service, id string) Session {
	t.Helper()
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for _, p := range projects {
		for _, s := range p.Sessions {
			if s.ID == id {
				return s
			}
		}
	}
	t.Fatalf("no open session %s", id)
	return Session{}
}

// What the next start reads: a turn left open is cut where the person can
// continue it, and is never a finished one.
func TestCutOpenTurnsMarksOnlyWhatThePersonCanContinue(t *testing.T) {
	for name, tc := range map[string]struct {
		kind, conversation string
		lean, ended        bool
		want               bool
	}{
		"a turn running":                     {kind: "claude", conversation: "c1", want: true},
		"a turn that ended":                  {kind: "claude", conversation: "c1", ended: true},
		"no conversation on record":          {kind: "claude"},
		"an agent in a shell session":        {kind: "shell", conversation: "c1"},
		"a channel seat or a routine's chat": {kind: "claude", conversation: "c1", lean: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc := turnStore(t)
			addTurnSession(t, svc, "s1", tc.kind, tc.conversation)
			if tc.lean {
				if err := svc.SetSessionLean("s1"); err != nil {
					t.Fatal(err)
				}
			}
			_, _ = svc.MarkTurn("s1", true)
			if tc.ended {
				_, _ = svc.MarkTurn("s1", false)
			}
			_, _ = svc.SetSessionUnread(t.Context(), api.SessionUnreadOptions{SessionID: "s1", Unread: true})

			if rowOf(t, svc, "s1").Cut {
				t.Fatal("a turn reads cut with lich running")
			}
			if err := svc.CutOpenTurns(); err != nil {
				t.Fatal(err)
			}
			row := rowOf(t, svc, "s1")
			if row.Cut != tc.want {
				t.Errorf("cut = %v, want %v", row.Cut, tc.want)
			}
			if row.Unread != tc.ended {
				t.Errorf("unread = %v, want %v: only a turn that ended is unread", row.Unread, tc.ended)
			}
		})
	}
}

// The lich a restart replaces reports its chats' ends late, after its
// successor marked them.
func TestACutTurnTakesNoUnreadMark(t *testing.T) {
	svc := turnStore(t)
	addTurnSession(t, svc, "s1", "claude", "c1")
	_, _ = svc.MarkTurn("s1", true)
	_ = svc.CutOpenTurns()
	_, _ = svc.SetSessionUnread(t.Context(), api.SessionUnreadOptions{SessionID: "s1", Unread: true})
	if row := rowOf(t, svc, "s1"); row.Unread || !row.Cut {
		t.Errorf("unread = %v cut = %v, want a cut turn left as it was", row.Unread, row.Cut)
	}
}

// The mark outlives starts until a turn opens or somebody takes it, and goes
// to one taker.
func TestACutMarkComesDownOnce(t *testing.T) {
	svc := turnStore(t)
	addTurnSession(t, svc, "s1", "codex", "c1")
	cutAgain := func() {
		_, _ = svc.MarkTurn("s1", true)
		_ = svc.CutOpenTurns()
		_ = svc.CutOpenTurns()
		if !rowOf(t, svc, "s1").Cut {
			t.Fatal("the mark did not outlive a second start")
		}
	}
	cutAgain()
	if cut, err := svc.MarkTurn("s1", true); err != nil || !cut {
		t.Errorf("MarkTurn over a cut turn = %v %v, want it said", cut, err)
	}
	if cut, _ := svc.MarkTurn("s1", true); cut {
		t.Error("MarkTurn over an open turn said one was cut")
	}

	cutAgain()
	if taken, err := svc.TakeCut("s1"); err != nil || !taken {
		t.Fatalf("TakeCut = %v %v, want the mark", taken, err)
	}
	if taken, _ := svc.TakeCut("s1"); taken {
		t.Error("a second TakeCut got the mark too")
	}
	if put, err := svc.PutCut("s1"); err != nil || !put || !rowOf(t, svc, "s1").Cut {
		t.Errorf("PutCut = %v %v, want the mark back", put, err)
	}
	_, _ = svc.MarkTurn("s1", true)
	if put, _ := svc.PutCut("s1"); put || rowOf(t, svc, "s1").Cut {
		t.Error("PutCut marked, or said it marked, a session whose turn is running")
	}
}

// A workspace from before the turn column keeps its rows and starts with no
// turn cut.
func TestOpenAddsTheTurnColumnKeepingTheRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v31.db")
	saved := migrations
	t.Cleanup(func() { migrations = saved })
	migrations = saved[:31]
	old, err := open(path)
	if err != nil {
		t.Fatalf("open at version 31: %v", err)
	}
	if _, err := old.db.Exec(`
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, unread, provider_session_id, folder)
VALUES ('s1', 'p1', 'Session 1', 1, 'c1', 'Design')`); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()
	migrations = saved

	svc, err := open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer svc.Close()
	if err := svc.CutOpenTurns(); err != nil {
		t.Fatal(err)
	}
	row := rowOf(t, svc, "s1")
	if row.Cut || !row.Unread || row.Label != "Session 1" || row.ProviderSessionID != "c1" || row.Folder != "Design" {
		t.Errorf("row = %+v, want it as it was, with nothing cut", row)
	}
}
