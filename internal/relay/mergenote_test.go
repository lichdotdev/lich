package relay

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

func announceLanding(t *testing.T, svc *Service) {
	t.Helper()
	opts := api.AnnounceMergeOptions{Checkout: "/wt/feat", Number: 42, Title: "Add merge notice", Branch: "feat/merge", Base: "main"}
	if _, err := svc.AnnounceMerge(t.Context(), opts); err != nil {
		t.Fatalf("AnnounceMerge: %v", err)
	}
}

// awaitNote touches until a note comes back: the merge is read behind the first touch,
// whose own answer carries the note when the read wins the race.
func awaitNote(svc *Service, req api.TouchedRequest) string {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if note := svc.Touched(req); note != "" {
			return note
		}
		time.Sleep(time.Millisecond)
	}
	return ""
}

// Every provider's session hears it through its touched hook, at once or, where
// the hook cannot show text, at the next collect; none is typed at.
func TestAMergeThatConflictsIsToldOnTheNextTouchOfEveryProvider(t *testing.T) {
	t.Parallel()
	for _, provider := range providers.Registry {
		for mode, hold := range map[string]bool{"answered": false, "held": true} {
			t.Run(provider.ID+"/"+mode, func(t *testing.T) {
				t.Parallel()
				sessions := fakeSessions{projects: []store.Project{{Path: "/src/lich", Sessions: []store.Session{
					{ID: "b", Kind: "claude", Path: "/wt/feat"},
					{ID: "a", Kind: provider.ID, Path: "/wt/fix"},
				}}}}
				term := newFakeTerminal("a", "b")
				svc := newRelay(sessions, term, nil)
				svc.SetMergeCollisions(func(string) string { return "c0ffee" }, func(checkout, commit, base string) []string {
					if checkout != "/wt/fix" || commit != "c0ffee" || base != "main" {
						t.Errorf("read %s against %s on %s", checkout, commit, base)
					}
					return []string{"foo.go"}
				})
				announceLanding(t, svc)
				if hold {
					if note := svc.Touched(api.TouchedRequest{SessionID: "a", Hold: true}); note != "" {
						t.Fatalf("a held touch answered %q", note)
					}
				}
				note := awaitNote(svc, api.TouchedRequest{SessionID: "a", Collect: hold})
				for _, want := range []string{`topic="merge-conflict"`, `pr="42"`, "#42", "foo.go", "origin/main"} {
					if !strings.Contains(note, want) {
						t.Errorf("note %q is missing %q", note, want)
					}
				}
				if again := svc.Touched(api.TouchedRequest{SessionID: "a"}); again != "" {
					t.Errorf("told twice: %q", again)
				}
				if got := term.written("a"); got != "" {
					t.Errorf("typed at the session: %q", got)
				}
			})
		}
	}
}

// The merged checkout's own agents, shells and parked cards are left no merge,
// and one that conflicts with nothing is read once and never told.
func TestAMergeIsReadOnlyForLiveAgentsElsewhere(t *testing.T) {
	t.Parallel()
	svc := newRelay(merging(), newFakeTerminal("root", "agent", "shell", "other"), nil)
	read := make(chan string, 8)
	svc.SetMergeCollisions(func(string) string { return "c0ffee" }, func(checkout, _, _ string) []string {
		read <- checkout
		return nil
	})
	announceLanding(t, svc)
	if len(svc.merges.landed) != 2 || len(svc.merges.landed["root"]) != 1 || len(svc.merges.landed["other"]) != 1 {
		t.Fatalf("landed = %v, want root and other", svc.merges.landed)
	}
	svc.Touched(api.TouchedRequest{SessionID: "other"})
	if got := <-read; got != "/wt/fix" {
		t.Fatalf("read %s, want /wt/fix", got)
	}
	if note := svc.Touched(api.TouchedRequest{SessionID: "other"}); note != "" || len(svc.merges.landed["other"]) != 0 {
		t.Fatalf("note = %q, landed = %v; want nothing left", note, svc.merges.landed["other"])
	}
}

func TestAMergedCheckoutWithNoCommitLeavesNothingToRead(t *testing.T) {
	t.Parallel()
	svc := newRelay(merging(), newFakeTerminal("other"), nil)
	svc.SetMergeCollisions(func(string) string { return "" }, func(string, string, string) []string { return []string{"foo.go"} })
	announceLanding(t, svc)
	if len(svc.merges.landed) != 0 {
		t.Fatalf("landed = %v, want none", svc.merges.landed)
	}
}

func TestAGitLabMergeConflictNamesTheMergeRequest(t *testing.T) {
	t.Parallel()
	for _, lang := range prompt.Langs {
		opts := api.AnnounceMergeOptions{Number: 42, Title: "Title \x1b[201~", Branch: "b", Base: "main", Forge: api.ForgeGitLab}
		note := mergeConflictEnvelope(lang, opts, []string{"a.go", "b.go"}).String()
		if !strings.Contains(note, "!42") || !strings.Contains(note, "a.go, b.go") || strings.Contains(note, "\x1b") {
			t.Errorf("%s: note = %q", lang, note)
		}
	}
}
