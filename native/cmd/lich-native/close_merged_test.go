package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	mergedWt     = "/wt/lsp-hover"
	mergedAction = "Close and remove worktree"
	mergedYes    = "Close and remove"
	mergedAsks   = "Close and remove worktree?"
	mergedLost   = "This conversation is deleted with the lsp-hover folder and cannot be resumed. The branch fix/lsp stays."
)

// mergedFrames is session s1 of kind in worktree mergedWt, whose pull request
// merged, with the question and the toasts drawn over its chat.
func mergedFrames(t *testing.T, kind string) (*window, *frameRig, *chatBackend, *chatPane) {
	t.Helper()
	u, r, f, p := kindFrames(t, kind, false)
	f.mu.Lock()
	f.answers = map[string]any{
		api.ProjectWorktreeAdopted.Name:  false,
		api.ProjectNestedWorktree.Name:   "",
		api.ProjectDiff.Name:             backend.DiffStats{Branch: "fix/lsp"},
		api.ProjectUncommittedFiles.Name: []string{},
		api.StoreClosedSessions.Name:     backend.ClosedHistory{},
	}
	f.fails = map[string]bool{}
	f.mu.Unlock()
	m := u.model
	m.mu.Lock()
	m.projects[0].Path = "/repo"
	m.projects[0].Sessions[0].Path = mergedWt
	m.git[mergedWt] = backend.DiffStats{Branch: "fix/lsp"}
	m.prs[mergedWt] = prLookup{branch: "fix/lsp", pr: mergedPR(1274)}
	m.mu.Unlock()
	u.pulls = newPullsScreen(newPullsStore(t.Context(), u.client, newForgeStore(u.client, func() {}), func() {}), &u.root)
	u.toaster.Invalidate = r.invalidate
	under := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		u.layoutCloseWorktreeConfirm(gtx, th)
		if _, open := u.model.sessionViewOf("s1"); open {
			under(gtx, th)
		}
		th.Toaster(&u.toaster).Layout(gtx)
	}
	return u, r, f, p
}

func mergedPR(n int) *backend.PullRequest {
	return &backend.PullRequest{Number: n, State: prStateMerged, BaseRefName: "develop", URL: fmt.Sprintf("https://github.com/o/r/pull/%d", n)}
}

func (b *chatBackend) answerWith(method string, v any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.answers[method] = v
}

func (b *chatBackend) failing(method string, fails bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fails[method] = fails
}

// pressOn is pressLabel on a chat whose turn keeps the screen moving.
func pressOn(t *testing.T, r *frameRig, label string) {
	t.Helper()
	r.frame()
	r.queueClick(r.at(t, label))
	r.frame()
}

// asksMerged clicks the line's button and waits for the question to be read.
func asksMerged(t *testing.T, r *frameRig) {
	t.Helper()
	r.until(t, "the line", func() bool { return r.shows(mergedAction) })
	pressOn(t, r, mergedAction)
	r.until(t, "the question", func() bool { return r.shows(mergedAsks) })
	r.playOut()
}

func offered(u *window) bool {
	sv, _ := u.model.sessionViewOf("s1")
	return sv.closesMerged
}

func removedNothing(t *testing.T, u *window, f *chatBackend, open int) {
	t.Helper()
	time.Sleep(20 * time.Millisecond)
	if got := f.called(api.ProjectRemoveWorktree.Name); len(got) != 0 {
		t.Errorf("removed: %v", got)
	}
	if got := f.called(api.StorePurgeWorktreeSessions.Name); len(got) != 0 {
		t.Errorf("deleted the conversations: %v", got)
	}
	if ids, _, _ := u.model.sessionsAt("p", mergedWt); len(ids) != open {
		t.Errorf("sessions open = %v, want %d", ids, open)
	}
}

func TestAMergedSessionClosesWithItsWorktreeInEveryChat(t *testing.T) {
	for _, kind := range chatKinds {
		t.Run(kind, func(t *testing.T) {
			u, r, f, _ := mergedFrames(t, kind)
			r.until(t, "the line", func() bool { return r.showsAll("#1274", "merged into develop", mergedAction) })
			asksMerged(t, r)
			if !r.shows(mergedLost) {
				t.Fatalf("the question does not say what is lost:\n%s", r.drawn())
			}
			pressOn(t, r, mergedYes)
			body := f.waitCall(t, api.ProjectRemoveWorktree.Name)
			if !strings.Contains(body, `"force":false`) || !strings.Contains(body, `"adoptedAck":false`) || !strings.Contains(body, mergedWt) {
				t.Errorf("asked to remove %s", body)
			}
			f.waitCall(t, api.StorePurgeWorktreeSessions.Name)
			r.until(t, "the toast", func() bool { return r.shows("Closed and removed lsp-hover") })
			if ids, _, _ := u.model.sessionsAt("p", mergedWt); len(ids) != 0 {
				t.Errorf("still open: %v", ids)
			}
		})
	}
}

func TestTheMenuLeadsToTheLinesQuestion(t *testing.T) {
	u, r, _, _ := mergedFrames(t, claudeKind)
	r.until(t, "the offer", func() bool { return offered(u) })
	sv, _ := u.model.sessionViewOf("s1")
	var act sidebarAction
	menu := cardMenu(&sv, nil, &act, func() {}, func() {})
	if got := labels(menu[len(menu)-2:]); !slices.Equal(got, []string{"Close session", "Close and remove worktree…"}) {
		t.Fatalf("the menu ends in %v", got)
	}
	menu[len(menu)-1].OnClick()
	u.askCloseMerged(act.closeMerged)
	r.until(t, "the question", func() bool { return r.showsAll(mergedAsks, mergedLost) })
}

func TestWhatKeepsAMergedSessionsWorktreeHidesTheOffer(t *testing.T) {
	cases := map[string]func(m *model){
		"the pull request is open": func(m *model) { m.prs[mergedWt] = prLookup{pr: &backend.PullRequest{Number: 1, State: "OPEN"}} },
		"closed, not merged":       func(m *model) { m.prs[mergedWt] = prLookup{pr: &backend.PullRequest{Number: 1, State: prStateClosed}} },
		"none":                     func(m *model) { m.prs[mergedWt] = prLookup{} },
		"a merged one linked by hand, a new one open on the branch": func(m *model) {
			m.prs[mergedWt] = prLookup{pr: &backend.PullRequest{Number: 9, State: "OPEN", URL: "u9"}}
			m.prLinks = map[string][]backend.SessionPullRequest{"s1": {{Session: "s1", URL: "u8", Linked: true, PR: mergedPR(8)}}}
		},
		"pinned": func(m *model) { m.projects[0].Sessions[0].Pinned = true },
		"another session of the folder pinned": func(m *model) {
			m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "s2", Path: mergedWt, Pinned: true})
		},
		"the project's own folder": func(m *model) { m.projects[0].Path = mergedWt },
		"the project's own folder, unnamed": func(m *model) {
			m.projects[0].Sessions[0].Path = ""
			m.git["/repo"], m.prs["/repo"] = m.git[mergedWt], m.prs[mergedWt]
		},
		"another project open in it": func(m *model) {
			m.projects = append(m.projects, backend.Project{ID: "q", Path: mergedWt + "/sub"})
		},
		"another project's session in it": func(m *model) {
			m.projects = append(m.projects, backend.Project{ID: "q", Path: "/other", Sessions: []backend.Session{{ID: "s2", Path: mergedWt}}})
		},
		"a session of the project below it": func(m *model) {
			m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "s2", Path: mergedWt + "/sub"})
		},
		"a shell that moved into it": func(m *model) {
			m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "s2"})
			m.cwd["s2"] = sessionCwd{Cwd: mergedWt}
		},
		"its own shell elsewhere": func(m *model) {
			m.cwd["s1"] = sessionCwd{Cwd: "/elsewhere"}
			m.git["/elsewhere"], m.prs["/elsewhere"] = m.git[mergedWt], m.prs[mergedWt]
		},
		"on no branch": func(m *model) { m.git[mergedWt] = backend.DiffStats{} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			u, r, _, _ := mergedFrames(t, claudeKind)
			r.until(t, "the offer", func() bool { return offered(u) })
			u.model.mu.Lock()
			change(u.model)
			u.model.mu.Unlock()
			r.frames(2)
			sv, _ := u.model.sessionViewOf("s1")
			if r.shows(mergedAction) || slices.Contains(labels(closeItems(&sv, &sidebarAction{})), "Close and remove worktree…") {
				t.Errorf("still offered:\n%s", r.drawn())
			}
			u.askCloseMerged("s1")
			time.Sleep(10 * time.Millisecond)
			r.frame()
			if r.shows(mergedAsks) {
				t.Error("a click made before still asked")
			}
		})
	}
}

func TestAWorktreeLichDidNotCreateIsNotOffered(t *testing.T) {
	for name, set := range map[string]func(f *chatBackend){
		"not lich's":     func(f *chatBackend) { f.answerWith(api.ProjectWorktreeAdopted.Name, true) },
		"nobody can say": func(f *chatBackend) { f.failing(api.ProjectWorktreeAdopted.Name, true) },
	} {
		t.Run(name, func(t *testing.T) {
			u, r, f, _ := mergedFrames(t, claudeKind)
			set(f)
			r.frame()
			f.waitCall(t, api.ProjectWorktreeAdopted.Name)
			time.Sleep(10 * time.Millisecond)
			r.frames(2)
			if offered(u) || r.shows(mergedAction) {
				t.Errorf("offered:\n%s", r.drawn())
			}
		})
	}
}

// theRest is everything the question can add, together.
func theRest(u *window, f *chatBackend) {
	u.model.mu.Lock()
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "s2", Kind: "codex", Label: "Review the hover", Path: mergedWt})
	u.model.mu.Unlock()
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	f.answerWith(api.ProjectUncommittedFiles.Name, []string{"editor_hover.go", "notes.md"})
	closedHere(f, 3)
}

// closedHere is n conversations closed earlier in the worktree.
func closedHere(f *chatBackend, n int) {
	f.answerWith(api.StoreClosedSessions.Name, backend.ClosedHistory{Total: n})
}

func TestTheQuestionAddsWhatElseGoes(t *testing.T) {
	const (
		working  = "The agent is still working. Closing stops it."
		sessions = "Another session is open in this folder and closes too:"
		files    = "Uncommitted changes in 2 files are lost too:"
		closed   = "3 closed conversations from this folder leave the history too."
		oneGone  = "1 closed conversation from this folder leaves the history too."
		anyGone  = "closed conversation"
	)
	cases := map[string]struct {
		set    func(u *window, f *chatBackend)
		says   []string
		silent []string
	}{
		"nothing":     {func(*window, *chatBackend) {}, nil, []string{working, sessions, files}},
		"one closed":  {func(_ *window, f *chatBackend) { closedHere(f, 1) }, []string{oneGone}, []string{working, sessions, files}},
		"many closed": {func(_ *window, f *chatBackend) { closedHere(f, 3) }, []string{closed}, []string{working, sessions, files}},
		"at work": {func(u *window, _ *chatBackend) { u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true}) },
			[]string{working}, []string{sessions, files}},
		"another session, at work": {func(u *window, _ *chatBackend) {
			u.model.mu.Lock()
			u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "s2", Label: "Review the hover", Path: mergedWt})
			u.model.mu.Unlock()
			u.model.chat.turn(api.ChatTurn{SessionID: "s2", Running: true})
		}, []string{"1 agent in this folder is still working. Closing stops it.", sessions, "Review the hover"}, []string{working, files}},
		"files": {func(_ *window, f *chatBackend) {
			f.answerWith(api.ProjectUncommittedFiles.Name, []string{"editor_hover.go", "notes.md"})
		}, []string{files, "editor_hover.go", "notes.md"}, []string{working, sessions}},
		"all": {theRest, []string{working, sessions, "Review the hover", files, "editor_hover.go", "notes.md", closed}, nil},
		"more than it lists": {func(u *window, f *chatBackend) {
			names := make([]string, closeMergedListed+3)
			for i := range names {
				names[i] = fmt.Sprintf("f%d.go", i)
			}
			f.answerWith(api.ProjectUncommittedFiles.Name, names)
		}, []string{"Uncommitted changes in 8 files are lost too:", "f4.go", "and 3 more"}, []string{"f5.go"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			u, r, f, _ := mergedFrames(t, claudeKind)
			c.set(u, f)
			asksMerged(t, r)
			if !r.showsAll(append(c.says, mergedLost)...) {
				t.Errorf("want %q in:\n%s", c.says, r.drawn())
			}
			for _, s := range c.silent {
				if r.shows(s) {
					t.Errorf("says %q", s)
				}
			}
			if !slices.ContainsFunc(c.says, func(s string) bool { return strings.Contains(s, anyGone) }) && strings.Contains(r.drawn(), anyGone) {
				t.Errorf("counts closed conversations:\n%s", r.drawn())
			}
		})
	}
}

func TestTheClosedConversationsComeLast(t *testing.T) {
	u, r, f, _ := mergedFrames(t, claudeKind)
	theRest(u, f)
	asksMerged(t, r)
	if body := f.waitCall(t, api.StoreClosedSessions.Name); !strings.Contains(body, `"projectId":"p"`) || !strings.Contains(body, `"path":"`+mergedWt+`"`) {
		t.Errorf("counted %s, want this project's folder alone", body)
	}
	drawn := r.drawn()
	if strings.Index(drawn, "3 closed conversations") < strings.Index(drawn, "notes.md") {
		t.Errorf("want them after the files:\n%s", drawn)
	}
}

func TestAYesForcesOnlyTheFilesItNamed(t *testing.T) {
	u, r, f, _ := mergedFrames(t, claudeKind)
	theRest(u, f)
	asksMerged(t, r)
	pressOn(t, r, mergedYes)
	body := f.waitCall(t, api.ProjectRemoveWorktree.Name)
	if !strings.Contains(body, `"force":true`) || !strings.Contains(body, `"listed":["editor_hover.go","notes.md"]`) {
		t.Errorf("asked to remove %s", body)
	}
	if got := f.called(api.StoreCloseSession.Name); len(got) != 2 {
		t.Errorf("closed %v, want both sessions", got)
	}
}

// What the question did not name is never removed on its yes: it comes up again
// naming it.
func TestWhatChangedSinceTheQuestionIsAskedAbout(t *testing.T) {
	cases := map[string]struct {
		change func(u *window, f *chatBackend)
		says   string
		open   int
	}{
		"a file": {func(_ *window, f *chatBackend) {
			f.answerWith(api.ProjectUncommittedFiles.Name, []string{"late.go"})
		}, "late.go", 1},
		"a session": {func(u *window, _ *chatBackend) {
			u.model.mu.Lock()
			u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "s2", Label: "Came late", Path: mergedWt})
			u.model.mu.Unlock()
		}, "Came late", 2},
		"a turn": {func(u *window, _ *chatBackend) { u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true}) },
			"The agent is still working. Closing stops it.", 1},
		"a closed conversation": {func(_ *window, f *chatBackend) { closedHere(f, 1) },
			"1 closed conversation from this folder leaves the history too.", 1},
		"the branch": {func(_ *window, f *chatBackend) {
			f.answerWith(api.ProjectDiff.Name, backend.DiffStats{Branch: "feat/next"})
		}, "This conversation is deleted with the lsp-hover folder and cannot be resumed. The branch feat/next stays.", 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			u, r, f, _ := mergedFrames(t, claudeKind)
			asksMerged(t, r)
			c.change(u, f)
			pressOn(t, r, mergedYes)
			r.until(t, "the question again", func() bool { r.now = r.now.Add(50 * time.Millisecond); return r.showsAll(mergedAsks, c.says) })
			removedNothing(t, u, f, c.open)
			r.playOut()
			pressOn(t, r, mergedYes)
			f.waitCall(t, api.ProjectRemoveWorktree.Name)
		})
	}
}

func TestAFailedCheckSaysSoAndRemovesNothing(t *testing.T) {
	const failed = "Failed to remove worktree"
	checks := map[string]func(u *window, f *chatBackend){
		"files unread":   func(_ *window, f *chatBackend) { f.failing(api.ProjectUncommittedFiles.Name, true) },
		"branch unread":  func(_ *window, f *chatBackend) { f.answerWith(api.ProjectDiff.Name, backend.DiffStats{}) },
		"git unread":     func(_ *window, f *chatBackend) { f.failing(api.ProjectDiff.Name, true) },
		"history unread": func(_ *window, f *chatBackend) { f.failing(api.StoreClosedSessions.Name, true) },
		"another inside": func(_ *window, f *chatBackend) {
			f.answerWith(api.ProjectNestedWorktree.Name, mergedWt+"/.claude/worktrees/inner")
		},
		"nested unread": func(_ *window, f *chatBackend) { f.failing(api.ProjectNestedWorktree.Name, true) },
	}
	toastUp := func(r *frameRig) func() bool { return func() bool { return strings.Contains(r.drawn(), failed) } }
	for name, set := range checks {
		t.Run(name+", on the click", func(t *testing.T) {
			u, r, f, _ := mergedFrames(t, claudeKind)
			r.until(t, "the line", func() bool { return r.shows(mergedAction) })
			set(u, f)
			pressOn(t, r, mergedAction)
			r.until(t, "the toast", toastUp(r))
			if r.shows(mergedAsks) {
				t.Error("asked all the same")
			}
			removedNothing(t, u, f, 1)
		})
		t.Run(name+", on the yes", func(t *testing.T) {
			u, r, f, _ := mergedFrames(t, claudeKind)
			asksMerged(t, r)
			set(u, f)
			pressOn(t, r, mergedYes)
			r.until(t, "the toast", toastUp(r))
			removedNothing(t, u, f, 1)
		})
	}
	t.Run("pinned while it asked", func(t *testing.T) {
		u, r, f, _ := mergedFrames(t, claudeKind)
		asksMerged(t, r)
		u.model.setPinned("s1", true)
		pressOn(t, r, mergedYes)
		r.until(t, "the toast", func() bool { return strings.Contains(r.drawn(), "pinned session") })
		removedNothing(t, u, f, 1)
	})
	t.Run("in use by another project while it asked", func(t *testing.T) {
		u, r, f, _ := mergedFrames(t, claudeKind)
		asksMerged(t, r)
		u.model.mu.Lock()
		u.model.projects = append(u.model.projects, backend.Project{ID: "q", Path: mergedWt})
		u.model.mu.Unlock()
		pressOn(t, r, mergedYes)
		r.until(t, "the toast", func() bool { return strings.Contains(r.drawn(), "something else is open") })
		removedNothing(t, u, f, 1)
	})
}

func TestAMergedRemovalGitRefusesKeepsTheConversations(t *testing.T) {
	_, r, f, _ := mergedFrames(t, claudeKind)
	f.failing(api.ProjectRemoveWorktree.Name, true)
	asksMerged(t, r)
	pressOn(t, r, mergedYes)
	f.waitCall(t, api.ProjectRemoveWorktree.Name)
	r.until(t, "the toast", func() bool { return strings.Contains(r.drawn(), "Failed to remove worktree") })
	if got := f.called(api.StorePurgeWorktreeSessions.Name); len(got) != 0 {
		t.Errorf("deleted the conversations of a worktree still there: %v", got)
	}
}

func TestCancelAndAHastyAnswerChangeNothing(t *testing.T) {
	u, r, f, _ := mergedFrames(t, claudeKind)
	r.until(t, "the line", func() bool { return r.shows(mergedAction) })
	pressOn(t, r, mergedAction)
	r.until(t, "the question", func() bool { return r.shows(mergedYes) })
	pressOn(t, r, mergedYes) // before it could be read
	r.frames(2)
	if !r.shows(mergedAsks) {
		t.Fatal("a click nobody could mean answered the question")
	}
	r.playOut()
	pressOn(t, r, i18n.T("common.action.cancel"))
	r.playOut()
	if r.shows(mergedAsks) || !r.shows(mergedAction) {
		t.Errorf("after Cancel:\n%s", r.drawn())
	}
	removedNothing(t, u, f, 1)
}

func TestASecondClickAsksOnce(t *testing.T) {
	u, r, _, _ := mergedFrames(t, claudeKind)
	asksMerged(t, r)
	u.askCloseMerged("s1")
	waitFor(t, "the read", func() bool { return !u.closeWorktree.reading.Load() })
	u.closeWorktree.mu.Lock()
	defer u.closeWorktree.mu.Unlock()
	if n := len(u.closeWorktree.waiting); n != 0 {
		t.Errorf("%d more questions wait", n)
	}
}

// Writing on takes the line, for that pull request alone, and leaves the menu.
func TestAMessageTakesTheMergedLine(t *testing.T) {
	sends := map[string]func(u *window, r *frameRig, p *chatPane){
		"sent": func(_ *window, r *frameRig, _ *chatPane) { r.press(key.NameReturn) },
		"queued in a turn": func(u *window, r *frameRig, _ *chatPane) {
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
			r.frames(2)
			r.press(key.NameReturn)
		},
	}
	for _, kind := range chatKinds {
		for name, send := range sends {
			t.Run(kind+"/"+name, func(t *testing.T) {
				u, r, _, p := mergedFrames(t, kind)
				r.until(t, "the line", func() bool { return r.shows(mergedAction) })
				r.typeText(p, "one more thing")
				if !r.shows(mergedAction) {
					t.Fatal("typing alone took the line")
				}
				send(u, r, p)
				r.frames(2)
				if r.shows(mergedAction) {
					t.Errorf("the line stayed:\n%s", r.drawn())
				}
				if !offered(u) {
					t.Error("the menu lost it too")
				}
			})
		}
	}
	t.Run("the next pull request", func(t *testing.T) {
		u, r, _, _ := mergedFrames(t, claudeKind)
		r.until(t, "the line", func() bool { return r.shows(mergedAction) })
		u.model.passMerge("s1")
		r.frame()
		if r.shows(mergedAction) {
			t.Fatal("the line stayed")
		}
		u.model.setBranchPR(backend.BranchPullRequest{Path: mergedWt, PR: mergedPR(1301)})
		r.frames(2)
		if !r.showsAll("#1301", mergedAction) {
			t.Errorf("no line for the next one:\n%s", r.drawn())
		}
	})
}

func TestTheMergedLineSpeaksGitLab(t *testing.T) {
	u, r, _, _ := mergedFrames(t, claudeKind)
	u.model.forges.set(mergedWt, api.ForgeGitLab)
	r.until(t, "the line", func() bool { return r.showsAll("!1274", "merged into develop") })
}

// Russian counts one, a few and many apart, 21 with the one.
func TestWhatTheQuestionCountsInRussian(t *testing.T) {
	cases := map[int][2]string{
		1:  {"в 1 файле", "1 закрытый разговор из этой папки тоже пропадёт"},
		2:  {"в 2 файлах", "2 закрытых разговора из этой папки тоже пропадут"},
		5:  {"в 5 файлах", "5 закрытых разговоров из этой папки тоже пропадут"},
		21: {"в 21 файле", "21 закрытый разговор из этой папки тоже пропадёт"},
	}
	for n, want := range cases {
		for i, key := range []string{"sidebar.closeMerged.files", "sidebar.closeMerged.closed"} {
			if got := i18n.In(i18n.RU, key, i18n.Args{"count": n}); !strings.Contains(got, want[i]) {
				t.Errorf("%s of %d = %q, want %q", key, n, got, want[i])
			}
		}
	}
}

// A line without room for what it merged into keeps the number whole and
// says nothing of the base, rather than a piece of it.
func TestANarrowMergedLineLeavesItsBaseOutWhole(t *testing.T) {
	_, r, _, _ := mergedFrames(t, "claude")
	r.until(t, "the line", func() bool { return r.showsAll("#1274", "merged into develop", mergedAction) })
	r.size.X = 260
	r.frames(2)
	if !r.showsAll("#1274", mergedAction) || r.shows("merged into develop") {
		t.Errorf("at %dpx:\n%s", r.size.X, r.drawn())
	}
}
