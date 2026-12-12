package terminal

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A cut turn belongs to the conversation it ran in. Every provider names a
// conversation it resumes by the id it was given (docs/hooks/session-start.md;
// each chat driver's open), so Continue, which starts the session before it
// asks for the mark, still finds it; another conversation takes it down.
func TestTheCutMarkFollowsItsConversation(t *testing.T) {
	for _, p := range providers.Registry {
		for by, report := range map[string]func(*Service, string) error{
			"its hook": func(s *Service, id string) error { return s.onSessionStart("s1", id, p.ID) },
			"its chat": func(s *Service, id string) error { return s.BindConversation("s1", id) },
		} {
			t.Run(p.ID+"/"+by, func(t *testing.T) {
				rows := openUsageStore(t, t.TempDir())
				t.Cleanup(func() { _ = rows.Close() })
				if _, err := rows.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "p", Path: t.TempDir()}); err != nil {
					t.Fatal(err)
				}
				if _, err := rows.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "S", Kind: p.ID, NextSeq: 2}); err != nil {
					t.Fatal(err)
				}
				if err := rows.SetProviderSession("s1", "cut-here"); err != nil {
					t.Fatal(err)
				}
				mark := func() {
					if put, err := rows.PutCut("s1"); err != nil || !put {
						t.Fatalf("PutCut = %v %v", put, err)
					}
				}
				hub, _ := newProbeHub(t)
				svc := New(rows, nil, hub)

				mark()
				if err := report(svc, "cut-here"); err != nil {
					t.Fatal(err)
				}
				if cut, err := rows.TakeCut("s1"); err != nil || !cut {
					t.Errorf("resumed: cut = %v (%v), want the mark Continue takes", cut, err)
				}

				mark()
				if err := report(svc, "another"); err != nil {
					t.Fatal(err)
				}
				if cut, err := rows.TakeCut("s1"); err != nil || cut {
					t.Errorf("another conversation: cut = %v (%v), want none", cut, err)
				}
			})
		}
	}
}
