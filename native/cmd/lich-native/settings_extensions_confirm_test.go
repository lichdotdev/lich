package main

import (
	"encoding/json"
	"image"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	gitToken    = "git"
	updateToken = "update"
	racedRepo   = "https://github.com/a/b"
)

// pickRace is an Extensions page whose folder picker answers when the test
// does, and whose previews carry a token naming what they staged.
type pickRace struct {
	s *settingsScreen
	b *extensionBackend
	r *frameRig
	// picks answers one open folder picker each.
	picks chan string
	// done gets one value per prepare, pick or commit that finished.
	done chan struct{}
}

func newPickRace(t *testing.T) *pickRace {
	t.Helper()
	race := &pickRace{b: new(extensionBackend), picks: make(chan string), done: make(chan struct{}, 16)}
	stub := race.b.stub()
	answer := stub.answer
	stub.answer = func(method string, args []json.RawMessage) (any, int) {
		out, status := answer(method, args)
		switch method {
		case api.ProjectPickDirectory.Name:
			return <-race.picks, status
		case api.ExtensionsPrepareFromGit.Name:
			return backend.ExtensionInstallPreview{Token: gitToken}, status
		case api.ExtensionsPrepareUpdate.Name:
			return backend.ExtensionInstallPreview{Token: updateToken}, status
		case api.ExtensionsPrepareFromDir.Name:
			var opts api.ExtensionDirInstallOptions
			if err := json.Unmarshal(args[0], &opts); err != nil {
				t.Error(err)
			}
			return backend.ExtensionInstallPreview{Token: opts.Dir}, status
		}
		return out, status
	}
	client := stub.client(t)
	t.Cleanup(func() { close(race.picks) })
	race.s = newSettingsScreen(t.Context(), client, new(ui.Root), func() { race.done <- struct{}{} })
	// An update answers in a toast.
	race.s.theme = &themePicker{toaster: new(ui.Toaster)}
	race.s.extensions.store = new(extensionStore)
	race.r = newFrameRig(image.Pt(1200, 900), nil)
	race.r.draw = func(gtx C, th *ui.Theme) {
		race.s.root.Layout(gtx, func(gtx C) D {
			race.s.layoutExtensionDialogs(gtx, th)
			return D{Size: gtx.Constraints.Max}
		})
	}
	return race
}

func (race *pickRace) finished(t *testing.T) {
	t.Helper()
	select {
	case <-race.done:
	case <-time.After(5 * time.Second):
		t.Fatal("nothing finished")
	}
}

func (race *pickRace) press(t *testing.T, button *ui.Clickable) {
	t.Helper()
	race.r.settle(t)
	button.Click()
	race.r.frame()
}

func (race *pickRace) installs(t *testing.T, token string) {
	t.Helper()
	race.press(t, &race.s.extensions.confirm[0])
	race.finished(t)
	want := `{"token":"` + token + `"}`
	if method, args := race.b.last(); method != api.ExtensionsCommitInstall.Name || args != want {
		t.Errorf("Install called %s %s, want the confirmation's own token %s", method, args, want)
	}
}

func TestALateFolderPickNeverReplacesTheOpenConfirmation(t *testing.T) {
	cases := []struct {
		name, token string
		open        func(t *testing.T, race *pickRace)
	}{
		{"a Git install", gitToken, func(_ *testing.T, race *pickRace) {
			race.s.prepareInstall(installFromGit, racedRepo)
		}},
		{"another folder's install", "/tmp/first", func(_ *testing.T, race *pickRace) {
			race.s.pickExtensionDir()
			race.picks <- "/tmp/first"
			// The pick ends before the prepare it starts.
			<-race.done
		}},
		{"an update", updateToken, func(_ *testing.T, race *pickRace) {
			race.s.updateExtension(backend.Extension{ID: "x"})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			race := newPickRace(t)
			race.s.pickExtensionDir()
			c.open(t, race)
			race.finished(t)
			race.r.settle(t)
			race.picks <- "/tmp/late"
			race.finished(t)
			if got := race.s.extensions.snapshot(); got.installing != "" || got.preview.Token != c.token {
				t.Errorf("%+v after the late pick, want the confirmation untouched", got)
			}
			race.installs(t, c.token)
		})
	}
}

func TestAFolderPickAnsweredDuringAGitPrepareIsDropped(t *testing.T) {
	race := newPickRace(t)
	p := &race.s.extensions
	p.with(func(t *extensionTasks) { t.installing = installFromGit })
	race.s.pickExtensionDir()
	race.picks <- "/tmp/late"
	race.finished(t)
	if got := p.snapshot(); got.installing != installFromGit || got.asking {
		t.Errorf("%+v, want the Git prepare left alone", got)
	}
	if calls := race.b.called(); len(calls) != 1 {
		t.Errorf("called %v, want the folder never staged", calls)
	}
}

func TestAFolderPickAnsweredAfterCancelAsksOnItsOwnPreview(t *testing.T) {
	race := newPickRace(t)
	race.s.pickExtensionDir()
	race.s.prepareInstall(installFromGit, racedRepo)
	race.finished(t)
	race.press(t, &race.s.extensions.cancel[0])
	eventually(t, "the cancelled preview discarded", func() bool {
		method, args := race.b.last()
		return method == api.ExtensionsDiscardInstall.Name && args == `{"token":"git"}`
	})
	race.picks <- "/tmp/late"
	race.finished(t)
	race.finished(t)
	race.installs(t, "/tmp/late")
}
