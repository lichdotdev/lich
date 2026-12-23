package relay

import (
	"context"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

// twoProjects is a confined caller of kind beside a confined session in its own
// project and another one in the project open next to it.
func twoProjects(kind string) fakeSessions {
	return fakeSessions{projects: []store.Project{
		{ID: "p1", Name: "own", Path: "/src/own", Sessions: []store.Session{
			{ID: "s1", Label: "caller", Kind: "claude", Sandbox: store.SessionConfined},
			{ID: "s2", Label: "mine", Kind: kind, Sandbox: store.SessionConfined},
		}},
		{ID: "p2", Name: "other", Path: "/src/other", Sessions: []store.Session{
			{ID: "s3", Label: "theirs", Kind: kind, Sandbox: store.SessionConfined},
		}},
	}}
}

// rawText is every call that puts text at a prompt with nothing of lich's
// around it, by the session's id.
var rawText = map[string]func(svc *Service, ctx context.Context, id string) error{
	"submit": func(svc *Service, ctx context.Context, id string) error {
		_, err := svc.Submit(ctx, api.SubmitOptions{SessionID: id, Message: "/clear"})
		return err
	},
	"insert": func(svc *Service, ctx context.Context, id string) error {
		_, err := svc.Insert(ctx, InsertOptions{From: "s1", Target: id, Text: "/clear "})
		return err
	},
}

func TestAConfinedSessionTypesRawTextInItsOwnProjectOnly(t *testing.T) {
	t.Parallel()
	for _, p := range providers.Registry {
		for name, put := range rawText {
			t.Run(p.ID+"/"+name, func(t *testing.T) {
				t.Parallel()
				term := newFakeTerminal("s1", "s2", "s3")
				svc := newRelay(twoProjects(p.ID), term, nil)
				confined := scope.With(t.Context(), "s1")

				there, missing := put(svc, confined, "s3"), put(svc, confined, "absent")
				if there == nil || missing == nil || strings.ReplaceAll(there.Error(), `"s3"`, `"absent"`) != missing.Error() {
					t.Errorf("another project's session: err = %v, want the answer a missing one gets, %v", there, missing)
				}
				if typed := term.written("s3"); typed != "" {
					t.Errorf("typed %q in another project", typed)
				}
				if err := put(svc, confined, "s2"); err != nil || !strings.Contains(term.written("s2"), "/clear") {
					t.Errorf("its own project: err = %v, typed %q", err, term.written("s2"))
				}
				if err := put(svc, t.Context(), "s3"); err != nil || !strings.Contains(term.written("s3"), "/clear") {
					t.Errorf("from outside the sandbox: err = %v, typed %q", err, term.written("s3"))
				}
			})
		}
	}
}

func TestAConfinedInsertFindsNoSessionInAnotherProject(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2", "s3")
	svc := newRelay(twoProjects("claude"), term, nil)
	confined := scope.With(t.Context(), "s1")

	for there, missing := range map[string]string{"other": "absent", "/src/other": "/src/absent"} {
		_, err := svc.Insert(confined, InsertOptions{From: "s1", Project: there, Text: "x"})
		_, want := svc.Insert(confined, InsertOptions{From: "s1", Project: missing, Text: "x"})
		if err == nil || want == nil || strings.ReplaceAll(err.Error(), there, missing) != want.Error() {
			t.Errorf("project %q: err = %v, want the answer a missing one gets, %v", there, err, want)
		}
	}
	if typed := term.written("s3"); typed != "" {
		t.Errorf("typed %q in another project", typed)
	}
	if _, err := svc.Insert(confined, InsertOptions{From: "s1", Project: "own", Text: "x"}); err != nil {
		t.Errorf("its own project: %v", err)
	}
}

// Only the session that opened a worker ends it with its errand: for anyone
// else the worker is somebody's session, open for its own reasons.
func TestOnlyTheSessionThatOpenedAWorkerFinishesIt(t *testing.T) {
	t.Parallel()
	for _, p := range providers.Registry {
		for asker, closes := range map[string]bool{"s1": false, "s2": true} {
			t.Run(p.ID+"/"+asker, func(t *testing.T) {
				t.Parallel()
				sessions := twoProjects(p.ID)
				sessions.projects[1].Sessions[0].OriginSessionID = "s2"
				svc := newRelay(sessions, newFakeTerminal("s1", "s2", "s3"), nil)
				finished := make(chan string, 1)
				svc.SetWorkerFinished(func(id string) error {
					finished <- id
					return nil
				})

				sent, err := svc.HandSubagent(t.Context(), SendOptions{From: asker, Target: "theirs", Prompt: "report"})
				if err != nil {
					t.Fatalf("HandSubagent: %v", err)
				}
				svc.Observe("s3", stateBusy)
				if _, err := svc.Reply(t.Context(), ReplyOptions{From: "s3", Ticket: sent.Ticket, Answer: "done"}); err != nil {
					t.Fatalf("Reply: %v", err)
				}
				svc.Observe("s3", stateDone)
				if closes {
					expectFinished(t, finished, "s3")
				} else {
					expectNoneFinished(t, finished)
				}
			})
		}
	}
}
