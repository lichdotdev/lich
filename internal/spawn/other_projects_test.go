package spawn

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

// otherProjectsRig is the own project's rig with a confined session, filed
// under a folder, in the caller's project and in the one open beside it.
func otherProjectsRig(t *testing.T, kind string) (ownProjectRig, *fakeChat) {
	t.Helper()
	r := newOwnProjectRig(t, kind)
	r.sessions.projects[0].Sessions = []store.Session{
		{ID: "o1", Label: "theirs", Kind: providers.Claude, Folder: "their folder", Sandbox: store.SessionConfined},
	}
	r.sessions.projects[1].Sessions = append(r.sessions.projects[1].Sessions,
		store.Session{ID: "s2", Label: "mine", Kind: providers.Claude, Folder: "my folder", Sandbox: store.SessionConfined})
	chat := &fakeChat{drawn: true}
	r.svc.SetChat(chat)
	return r, chat
}

// changes is every call that changes a session or a folder of a project.
var changes = map[string]func(svc *Service, ctx context.Context, session, folder, project string) error{
	"rename": func(svc *Service, ctx context.Context, session, _, project string) error {
		_, err := svc.Rename(ctx, RenameOptions{From: "s1", Target: session, Project: project, Label: "new"})
		return err
	},
	"file": func(svc *Service, ctx context.Context, session, _, project string) error {
		_, err := svc.File(ctx, FileOptions{From: "s1", Target: session, Project: project, Folder: "new"})
		return err
	},
	"close": func(svc *Service, ctx context.Context, session, _, project string) error {
		_, err := svc.Close(ctx, CloseOptions{From: "s1", Target: session, Project: project})
		return err
	},
	"control": func(svc *Service, ctx context.Context, session, _, project string) error {
		_, err := svc.Control(ctx, ControlOptions{From: "s1", Target: session, Project: project, Action: "prompt", Value: "x"})
		return err
	},
	"rename folder": func(svc *Service, ctx context.Context, _, folder, project string) error {
		_, err := svc.RenameFolder(ctx, RenameFolderOptions{From: "s1", Project: project, Folder: folder, To: "new"})
		return err
	},
	"color folder": func(svc *Service, ctx context.Context, _, folder, project string) error {
		_, err := svc.ColorFolder(ctx, ColorFolderOptions{From: "s1", Project: project, Folder: folder, Color: "red"})
		return err
	},
	"close project": func(svc *Service, ctx context.Context, _, _, project string) error {
		_, err := svc.CloseProject(ctx, CloseProjectOptions{From: "s1", Project: project})
		return err
	},
}

func TestAConfinedSessionChangesNoOtherProject(t *testing.T) {
	for _, p := range providers.Registry {
		for name, change := range changes {
			t.Run(p.ID+"/"+name, func(t *testing.T) {
				r, chat := otherProjectsRig(t, p.ID)
				untouched, _ := otherProjectsRig(t, p.ID)
				untouched.sessions.projects, untouched.sessions.closed = slices.Clone(r.sessions.projects), slices.Clone(r.sessions.closed)
				ctx := scope.With(t.Context(), "s1")
				for _, project := range []string{"other", r.other, "shut", r.shut, r.plain, filepath.Join(r.plain, "absent"), "nothing"} {
					err := change(r.svc, ctx, "theirs", "their folder", project)
					if want := scope.Project(ctx, project, false); err == nil || err.Error() != want.Error() {
						t.Errorf("in %q: err = %v, want %v", project, err, want)
					}
				}
				if name != "close project" && !strings.Contains(name, "folder") {
					there, missing := map[string]error{}, map[string]error{}
					for _, target := range []string{"theirs", "o1"} {
						there[target] = change(r.svc, ctx, target, "", "")
						missing[target] = change(r.svc, ctx, "absent", "", "")
					}
					for target, err := range there {
						if err == nil || !strings.Contains(err.Error(), "own project") ||
							strings.ReplaceAll(err.Error(), strconv.Quote(target), "X") != strings.ReplaceAll(missing[target].Error(), `"absent"`, "X") {
							t.Errorf("session %q with no project: err = %v, want the answer a missing one gets, %v", target, err, missing[target])
						}
					}
				}
				if !reflect.DeepEqual(r.sessions, untouched.sessions) {
					t.Errorf("a refused call wrote: %+v", r.sessions)
				}
				if len(r.events.events) != 0 || len(r.term.closed) != 0 || len(chat.calls) != 0 {
					t.Errorf("a refused call left events %+v, closed %v, chat %v", r.events.events, r.term.closed, chat.calls)
				}
			})
		}
	}
}

func TestAConfinedSessionStillChangesItsOwnProject(t *testing.T) {
	for _, p := range providers.Registry {
		for name, change := range changes {
			for _, named := range []func(ownProjectRig) string{
				func(ownProjectRig) string { return "" },
				func(ownProjectRig) string { return "own" },
				func(r ownProjectRig) string { return r.own },
			} {
				r, _ := otherProjectsRig(t, p.ID)
				project := named(r)
				err := change(r.svc, scope.With(t.Context(), "s1"), "mine", "my folder", project)
				if name == "close project" {
					// Refused as before: it would take down the agent asking.
					if project != "" && (err == nil || !strings.Contains(err.Error(), "take down the agent")) {
						t.Errorf("%s/%s in %q: err = %v", p.ID, name, project, err)
					}
					continue
				}
				if err != nil {
					t.Errorf("%s/%s in %q: %v", p.ID, name, project, err)
				}
			}
		}
	}
}

func TestAnUnconfinedSessionStillChangesOtherProjects(t *testing.T) {
	for _, p := range providers.Registry {
		for name, change := range changes {
			for _, project := range []string{"", "other"} {
				if project == "" && (name == "close project" || strings.Contains(name, "folder")) {
					continue
				}
				r, _ := otherProjectsRig(t, p.ID)
				if err := change(r.svc, t.Context(), "theirs", "their folder", project); err != nil {
					t.Errorf("%s/%s in %q: %v", p.ID, name, project, err)
				}
			}
		}
	}
}
