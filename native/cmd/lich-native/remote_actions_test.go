package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// A file dropped on a session on a server goes to the server's /drop, even
// when the session is not sandboxed: the path on this computer means nothing
// there. A folder cannot go, and says where it could not.
func TestADropOnAServerSessionGoesToTheServer(t *testing.T) {
	u, local, box := twoBackends(t)
	box.answer["/drop"] = backend.Attachment{Path: "/srv/drops/s1/a.txt", Notice: "copy of a.txt"}
	dir := t.TempDir()
	file := writeFile(t, filepath.Join(dir, "a.txt"), "hello")
	folder := filepath.Join(dir, "folder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	session := backend.Key("box", "s1")

	r := resolveDrop(t.Context(), u.client, dropTarget{sessionID: session, checkout: backend.Key("box", "/repo"), host: "devbox"}, []string{file, folder})

	if got := box.await(t, "/drop"); got != "hello" {
		t.Errorf("the server got %q, want the file's bytes", got)
	}
	noCall(t, local.gateBackend, "/drop")
	if want := []string{backend.Key("box", "/srv/drops/s1/a.txt")}; !slices.Equal(r.paths, want) {
		t.Errorf("paths %q, want the server's copy %q", r.paths, want)
	}
	if len(r.skipped) != 1 || !strings.Contains(r.skipped[0], "devbox") {
		t.Errorf("skipped %q, want the folder refused naming devbox", r.skipped)
	}
}

// The drop's paths reach the server's terminal as that server's own paths.
func TestADropOnAServerTerminalPastesTheServersPath(t *testing.T) {
	u, _, box := twoBackends(t)
	box.answer["/drop"] = backend.Attachment{Path: "/srv/drops/s1/a.txt"}
	file := writeFile(t, filepath.Join(t.TempDir(), "a.txt"), "hello")

	u.dropFiles(dropTarget{sessionID: backend.Key("box", "s1"), host: "devbox"}, []string{file})

	got := box.await(t, api.TerminalWrite.Name)
	if !strings.Contains(got, `"data":"\u001b[200~/srv/drops/s1/a.txt `) || !strings.Contains(got, `"id":"s1"`) {
		t.Errorf("the server's terminal got %s, want its own copy's path", got)
	}
}

// The agent's image key in a terminal on a server reads this computer's
// clipboard, which the agent there cannot: the image goes to the server's
// /drop and its path is pasted. With no image the key goes on as typed.
func TestTheImageKeyOnAServerPastesTheClipboardsImageThere(t *testing.T) {
	u, local, box := twoBackends(t)
	u.terms.toaster = &u.toaster
	box.answer["/drop"] = backend.Attachment{Path: "/srv/drops/s1/pasted-image.png"}
	u.chats.readImage = func(context.Context) (clipImage, error) { return clipImage{data: []byte("\x89PNG"), ext: ".png"}, nil }
	session := backend.Key("box", "s1")
	typed := false

	u.serverImageKey(session, func() { typed = true })

	if got := box.await(t, "/drop"); got != "\x89PNG" {
		t.Errorf("the server got %q, want the image", got)
	}
	if got := box.await(t, api.TerminalWrite.Name); !strings.Contains(got, "/srv/drops/s1/pasted-image.png") {
		t.Errorf("the server's terminal got %s, want the image's path", got)
	}
	noCall(t, local.gateBackend, "/drop")
	if typed {
		t.Error("the key went on to the agent as well")
	}

	u.chats.readImage = func(context.Context) (clipImage, error) { return clipImage{}, nil }
	u.serverImageKey(session, func() { typed = true })
	if !typed {
		t.Error("with no image the key did not reach the agent")
	}
}

// The footer's attach picks the file on this computer for a session on a
// server, whose own picker would open on a machine with no display, and
// uploads it there.
func TestAttachOnAServerPicksHereAndUploadsThere(t *testing.T) {
	u, local, box := twoBackends(t)
	file := writeFile(t, filepath.Join(t.TempDir(), "notes.md"), "# notes")
	local.answer[api.ProjectPickFile.Name] = file
	box.answer["/drop"] = backend.Attachment{Path: "/srv/drops/s1/notes.md"}
	var put backend.Attachment

	err := attachFile(t.Context(), u.client, func(_ context.Context, _ string, a backend.Attachment) error { put = a; return nil }, backend.Key("box", "s1"), backend.Key("box", "/repo"), false)

	if err != nil {
		t.Fatal(err)
	}
	if got := box.await(t, "/drop"); got != "# notes" {
		t.Errorf("the server got %q", got)
	}
	noCall(t, box.gateBackend, api.DropAttach.Name)
	if put.Path != backend.Key("box", "/srv/drops/s1/notes.md") {
		t.Errorf("put %q at the prompt, want the server's copy", put.Path)
	}
}

// A relocate on a server goes through the folder the Open folder dialog
// names, never the server's picker.
func TestRelocatingAServerProjectUsesTheDialogsFolder(t *testing.T) {
	u, local, box := twoBackends(t)
	box.answer[api.ProjectFolders.Name] = backend.Folders{Project: api.OpenedProject{ID: "derived", Name: "moved", Path: "/srv/moved"}}
	box.answer[api.ProjectRelocateTo.Name] = api.OpenedProject{ID: "p", Name: "moved", Path: "/srv/moved"}

	key, err := u.relocateOn("box", backend.Key("box", "p"), "~/moved")

	if err != nil {
		t.Fatal(err)
	}
	if got := box.await(t, api.ProjectRelocateTo.Name); got != `[{"id":"p","path":"/srv/moved"}]` {
		t.Errorf("relocated %s, want the server's own id and the folder's path", got)
	}
	if got := box.await(t, api.StoreAddProject.Name); got != `[{"id":"p","name":"moved","path":"/srv/moved"}]` {
		t.Errorf("stored %s", got)
	}
	noCall(t, box.gateBackend, api.ProjectRelocate.Name)
	noCall(t, local.gateBackend, api.ProjectRelocate.Name)
	if key != backend.Key("box", "p") {
		t.Errorf("opened %q", key)
	}
}

// Reopening a server's project whose folder is gone opens Open folder on
// that server to say where it went.
func TestReopeningAMissingServerProjectAsksTheServerDialog(t *testing.T) {
	u, local, box := twoBackends(t)
	box.answer[api.ProjectExists.Name] = false

	u.reopenProject(backend.RecentProject{ID: backend.Key("box", "p"), Name: "repo", Path: backend.Key("box", "/repo")})
	u.takeRelocate() // the frame

	if !u.servers.open.open || u.servers.open.id != "box" || u.servers.open.relocating.project != backend.Key("box", "p") || u.servers.open.relocating.name != "repo" {
		t.Errorf("open folder dialog: open %v on %q relocating %q", u.servers.open.open, u.servers.open.id, u.servers.open.relocating.project)
	}
	noCall(t, box.gateBackend, api.ProjectRelocate.Name)
	noCall(t, local.gateBackend, api.ProjectRelocate.Name)
}

// What opens on this computer is offered dead on a server's session, saying
// why; the terminal there still opens.
func TestOpenInOnAServerSessionKeepsOnlyWhatWorksThere(t *testing.T) {
	var act sidebarAction
	for _, tc := range []struct {
		path      string
		enabled   []bool
		statement string
	}{
		{"/repo", []bool{true, true, true}, "local"},
		{backend.Key("box", "/repo"), []bool{true, false, false}, "server"},
	} {
		sv := &sessionView{shown: tc.path}
		sv.ID = backend.Key(backend.ServerOf(tc.path), "s1")
		entries := openInMenu(sv, &act)
		for i, e := range entries {
			if e.Disabled == tc.enabled[i] {
				t.Errorf("%s: %q disabled = %v", tc.statement, e.Label, e.Disabled)
			}
			if e.Disabled && e.Shortcut == "" {
				t.Errorf("%s: %q is dead without saying why", tc.statement, e.Label)
			}
		}
	}
	if menu := artifactMenu(true, artifactActions{path: backend.Key("box", "/srv/a.html")}); !menu[len(menu)-1].Disabled {
		t.Error("Show in file manager is offered for a server's artifact")
	}
}

// A path:line Ctrl+clicked in a server's terminal, printed whole, names a
// file of that server's checkout.
func TestAnAbsolutePathInAServersTerminalIsInItsCheckout(t *testing.T) {
	rel, ok := codeRefRel(backend.Key("box", "/srv/repo"), "/srv/repo/cmd/main.go")
	if !ok || rel != "cmd/main.go" {
		t.Errorf("codeRefRel = %q, %v", rel, ok)
	}
}

// A page of a server's session downloads to the server: the toast names the
// folder there and offers no button to open it here.
func TestAServersDownloadToastOpensNothingHere(t *testing.T) {
	toast := downloadToast(api.BrowserDownload{Owner: backend.Key("box", "s1"), Path: backend.Key("box", "/srv/dl/a.zip")}, func(string) { t.Error("opened a folder of the server here") })
	if toast.Action != nil {
		t.Error("the toast offers to open the server's folder")
	}
	if toast.Lines[0].Text != "/srv/dl" {
		t.Errorf("the toast names %q", toast.Lines[0].Text)
	}
}
