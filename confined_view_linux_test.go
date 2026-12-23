//go:build linux

package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/terminal"
)

// The services as main builds them: a page opened before a confined session
// starts loses what the sandbox hides, and does not get it back when it ends.
func TestPagesAndShownCodeLeaveOutWhatTheSandboxHides(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "sh")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	db, err := store.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const rel = ".config/lich/note.txt"
	note := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.WriteFile(note, []byte("invented"), 0o600); err != nil {
		t.Fatal(err)
	}
	term := terminal.New(db, os.Environ(), events.New())
	previews, proj := newPreviews(term), newProjects(term)
	t.Cleanup(func() { _ = previews.Close() })
	proj.SetSessionCheckout(func(string) string { return home })
	page, err := previews.URL(home, 24000, note)
	if err != nil {
		t.Fatal(err)
	}
	served := func() bool {
		t.Helper()
		resp, err := http.Get(page)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(string(body), "invented")
	}
	if !served() {
		t.Fatal("with no session confined, the page is not served")
	}

	if _, err := db.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "home", Path: home}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "s1", Kind: terminal.KindShell, NextSeq: 2, Sandbox: store.SessionConfined}); err != nil {
		t.Fatal(err)
	}
	if _, err := term.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: home, Kind: terminal.KindShell, Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	closeSession := func() { _, _ = term.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) }
	t.Cleanup(closeSession)
	if served() {
		t.Error("the page is served while a confined session runs")
	}
	_, err = proj.ShowCode(scope.With(t.Context(), "s1"), api.ShowCodeOptions{ID: "s1", Path: rel, Line: 1})
	if want := "no such file in this checkout: " + rel; err == nil || err.Error() != want {
		t.Errorf("ShowCode: err = %v, want %q", err, want)
	}
	closeSession()
	if served() {
		t.Error("the page is served again once the session ended")
	}
}
