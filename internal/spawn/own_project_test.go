package spawn

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

// ownProjectRig is a caller in project "own", with "other" open beside it,
// "shut" in the history and a folder lich never opened.
type ownProjectRig struct {
	svc                     *Service
	sessions                *fakeSessions
	worktrees               *fakeWorktrees
	term                    *fakeTerminal
	events                  *fakeEvents
	own, other, shut, plain string
}

func newOwnProjectRig(t *testing.T, kind string) ownProjectRig {
	t.Helper()
	r := ownProjectRig{own: t.TempDir(), other: t.TempDir(), shut: t.TempDir(), plain: t.TempDir()}
	r.svc, r.sessions, r.worktrees, r.term, r.events = newService(t)
	r.sessions.projects = []store.Project{
		{ID: "p2", Name: "other", Path: r.other, NextSeq: 1},
		{ID: "p1", Name: "own", Path: r.own, NextSeq: 2, Sessions: []store.Session{
			{ID: "s1", Label: "Session 1", Kind: kind, ProviderSessionID: "conv-1"},
		}},
	}
	r.sessions.closed = []store.Project{{ID: "p3", Name: "shut", Path: r.shut, NextSeq: 1}}
	r.worktrees.checkouts = []project.Worktree{{Name: "kept", Path: "/wt/kept"}}
	return r
}

func (r ownProjectRig) wantUntouched(t *testing.T) {
	t.Helper()
	if len(r.sessions.projects) != 2 || len(r.sessions.closed) != 1 {
		t.Errorf("projects %+v, closed %+v: the refusal opened one", r.sessions.projects, r.sessions.closed)
	}
	if len(r.sessions.rows) != 0 || len(r.worktrees.created) != 0 || len(r.term.spawns) != 0 || len(r.events.events) != 0 {
		t.Errorf("the refusal left rows %+v, worktrees %+v, spawns %+v, events %+v",
			r.sessions.rows, r.worktrees.created, r.term.spawns, r.events.events)
	}
}

func TestAConfinedSessionOpensNoOtherProject(t *testing.T) {
	for _, p := range providers.Registry {
		for name, target := range map[string]func(r ownProjectRig) string{
			"a folder":                func(r ownProjectRig) string { return r.plain },
			"a folder that is absent": func(r ownProjectRig) string { return filepath.Join(r.plain, "absent") },
			"a file": func(r ownProjectRig) string {
				file := filepath.Join(r.plain, "file")
				if err := os.WriteFile(file, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				return file
			},
			"a folder in its own":     func(r ownProjectRig) string { return filepath.Join(r.own, "sub") },
			"the home":                func(ownProjectRig) string { return "~" },
			"a relative path":         func(ownProjectRig) string { return "../other" },
			"an open project by name": func(ownProjectRig) string { return "other" },
			"an open project by path": func(r ownProjectRig) string { return r.other },
			"a closed one by name":    func(ownProjectRig) string { return "shut" },
			"a closed one by path":    func(r ownProjectRig) string { return r.shut },
			"a name nothing has":      func(ownProjectRig) string { return "nothing" },
		} {
			for _, worktree := range []string{"", "new"} {
				t.Run(p.ID+"/"+name+"/worktree="+worktree, func(t *testing.T) {
					r := newOwnProjectRig(t, p.ID)
					named := target(r)
					_, err := r.svc.Open(scope.With(t.Context(), "s1"), OpenOptions{From: "s1", Project: named, Worktree: worktree})
					// The one answer for every target: a different one would
					// say whether the folder exists.
					if want := scope.Project(scope.With(t.Context(), "s1"), named, false); err == nil || err.Error() != want.Error() {
						t.Errorf("err = %v, want %v", err, want)
					}
					r.wantUntouched(t)
				})
			}
		}
	}
}

func TestAConfinedSessionOpensInItsOwnProject(t *testing.T) {
	for _, p := range providers.Registry {
		for name, target := range map[string]func(r ownProjectRig) string{
			"omitted":           func(ownProjectRig) string { return "" },
			"by name":           func(ownProjectRig) string { return "own" },
			"by name, any case": func(ownProjectRig) string { return "OWN" },
			"by path":           func(r ownProjectRig) string { return r.own },
			"by path, unclean":  func(r ownProjectRig) string { return r.own + string(filepath.Separator) },
		} {
			for worktree, cwd := range map[string]string{"": "", "new": "/wt/new", "kept": "/wt/kept"} {
				t.Run(p.ID+"/"+name+"/worktree="+worktree, func(t *testing.T) {
					r := newOwnProjectRig(t, p.ID)
					opened, err := r.svc.Open(scope.With(t.Context(), "s1"), OpenOptions{From: "s1", Project: target(r), Worktree: worktree})
					if err != nil {
						t.Fatalf("Open: %v", err)
					}
					if cwd == "" {
						cwd = r.own
					}
					if opened.ProjectID != "p1" || !opened.Confined || len(r.term.spawns) != 1 || r.term.spawns[0].cwd != cwd {
						t.Errorf("opened %+v with spawns %+v, want a confined session in %s", opened, r.term.spawns, cwd)
					}
					if created := len(r.worktrees.created); created != 0 && worktree != "new" {
						t.Errorf("created %d worktrees", created)
					}
				})
			}
		}
	}
}

// Every way in reads the caller's project off the token's session, so one in
// no open project, or naming another caller, is not placed by what it says.
func TestAConfinedOpenTakesTheProjectOfItsToken(t *testing.T) {
	for _, p := range providers.Registry {
		for way, open := range map[string]func(r ownProjectRig, session string) (Session, error){
			"open": func(r ownProjectRig, session string) (Session, error) {
				return r.svc.Open(scope.With(t.Context(), session), OpenOptions{From: "s1"})
			},
			"subagent": func(r ownProjectRig, session string) (Session, error) {
				return r.svc.OpenSubagent(scope.With(t.Context(), session), OpenSubagentOptions{From: "s1"})
			},
			"handoff": func(r ownProjectRig, session string) (Session, error) {
				return r.svc.Handoff(scope.With(t.Context(), session), HandoffOptions{From: "s1"})
			},
			"bot": func(r ownProjectRig, session string) (Session, error) {
				return r.svc.OpenBot(scope.With(t.Context(), session), SeatOptions{Member: "s1"})
			},
		} {
			t.Run(p.ID+"/"+way, func(t *testing.T) {
				r := newOwnProjectRig(t, p.ID)
				if _, err := open(r, "gone"); err == nil || !strings.Contains(err.Error(), "own project") {
					t.Errorf("err = %v, want a caller in no project refused", err)
				}
				r.wantUntouched(t)

				opened, err := open(r, "s1")
				if err != nil {
					t.Fatalf("its own project was refused: %v", err)
				}
				if opened.ProjectID != "p1" || !opened.Confined || r.term.spawns[0].cwd != r.own {
					t.Errorf("opened %+v in %s, want a confined session in %s", opened, r.term.spawns[0].cwd, r.own)
				}
			})
		}
	}
}

func TestAConfinedForkStaysInItsOwnProject(t *testing.T) {
	for _, p := range providers.Registry {
		if !providers.SupportsFork(p.ID) {
			continue
		}
		t.Run(p.ID, func(t *testing.T) {
			r := newOwnProjectRig(t, p.ID)
			ctx := scope.With(t.Context(), "s1")
			for _, named := range []string{r.plain, r.other, "other", r.shut} {
				if _, err := r.svc.Open(ctx, OpenOptions{From: "s1", Fork: true, Project: named}); err == nil {
					t.Errorf("a fork opened in %q", named)
				}
			}
			r.wantUntouched(t)
			opened, err := r.svc.Open(ctx, OpenOptions{From: "s1", Fork: true})
			if err != nil || opened.ProjectID != "p1" {
				t.Errorf("fork = %+v, %v, want one in its own project", opened, err)
			}
		})
	}
}

func TestAnUnconfinedSessionStillOpensOtherProjects(t *testing.T) {
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			r := newOwnProjectRig(t, p.ID)
			for _, named := range []string{r.plain, "other", r.shut} {
				if _, err := r.svc.Open(t.Context(), OpenOptions{From: "s1", Project: named}); err != nil {
					t.Errorf("Open in %q: %v", named, err)
				}
			}
			var cwds []string
			for _, s := range r.term.spawns {
				cwds = append(cwds, s.cwd)
			}
			if want := []string{r.plain, r.other, r.shut}; !slices.Equal(cwds, want) {
				t.Errorf("started in %v, want %v", cwds, want)
			}
		})
	}
}

// Every call that only narrows by project answers a confined session about a
// folder nobody has open in one way, whether or not it exists, and names no
// project it did not ask about.
func TestAConfinedSessionLearnsNoFolderByNarrowing(t *testing.T) {
	calls := map[string]func(r ownProjectRig, ctx context.Context, named string) error{
		"project": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.Project(ctx, api.ProjectRefOptions{From: "s1", Project: named})
			return err
		},
		"worktrees": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.Worktrees(ctx, WorktreesOptions{From: "s1", Project: named})
			return err
		},
		"folders": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.Folders(ctx, FoldersOptions{From: "s1", Project: named})
			return err
		},
		"rename folder": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.RenameFolder(ctx, RenameFolderOptions{From: "s1", Project: named, Folder: "a", To: "b"})
			return err
		},
		"color folder": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.ColorFolder(ctx, ColorFolderOptions{From: "s1", Project: named, Folder: "a", Color: "red"})
			return err
		},
		"close project": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.CloseProject(ctx, CloseProjectOptions{From: "s1", Project: named})
			return err
		},
		"close": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.Close(ctx, CloseOptions{From: "s1", Target: "Session 1", Project: named})
			return err
		},
		"control": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.Control(ctx, ControlOptions{From: "s1", Target: "Session 1", Project: named, Action: "prompt", Value: "x"})
			return err
		},
		"file": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.File(ctx, FileOptions{From: "s1", Target: "Session 1", Project: named, Folder: "a"})
			return err
		},
		"rename": func(r ownProjectRig, ctx context.Context, named string) error {
			_, err := r.svc.Rename(ctx, RenameOptions{From: "s1", Target: "Session 1", Project: named, Label: "x"})
			return err
		},
	}
	for _, p := range providers.Registry {
		for name, call := range calls {
			t.Run(p.ID+"/"+name, func(t *testing.T) {
				r := newOwnProjectRig(t, p.ID)
				file := filepath.Join(r.plain, "file")
				if err := os.WriteFile(file, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				answers := map[string]bool{}
				for _, named := range []string{r.plain, filepath.Join(r.plain, "absent"), file, r.shut} {
					err := call(r, scope.With(t.Context(), "s1"), named)
					if err == nil {
						t.Fatalf("%q was taken for an open project", named)
					}
					if strings.Contains(err.Error(), "own, ") || strings.Contains(err.Error(), "other") {
						t.Errorf("the answer lists the open projects: %v", err)
					}
					answers[strings.ReplaceAll(err.Error(), strconv.Quote(named), "PATH")] = true
				}
				if len(answers) != 1 {
					t.Errorf("the answers tell the folders apart: %v", slices.Collect(maps.Keys(answers)))
				}
				r.wantUntouched(t)
			})
		}
	}
}
