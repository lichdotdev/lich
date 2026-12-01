package main

import (
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/native/ui"

	"github.com/lichdotdev/lich/native/backend"
)

func TestApplyTextEditsMakesEveryEditInTheTextAsItWas(t *testing.T) {
	text := "one\ntwo\nthree\n"
	got := applyTextEdits(text, []godemirror.TextEdit{
		{Start: godemirror.LineColumn{Line: 0, Column: 0}, End: godemirror.LineColumn{Line: 0, Column: 3}, Text: "ONE"},
		{Start: godemirror.LineColumn{Line: 2, Column: 0}, End: godemirror.LineColumn{Line: 2, Column: 5}, Text: "3"},
		{Start: godemirror.LineColumn{Line: 1, Column: 9}, End: godemirror.LineColumn{Line: 1, Column: 9}, Text: "!"},
	})
	if want := "ONE\ntwo!\n3\n"; got != want {
		t.Fatalf("edited text %q, want %q", got, want)
	}
}

func TestLspRootIsTheNearestFolderWithAMarker(t *testing.T) {
	checkout := t.TempDir()
	for _, p := range []string{"go.mod", "native/go.mod", "native/cmd/x/main.go"} {
		path := filepath.Join(checkout, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	markers := [][]string{{"go.work"}, {"go.mod"}}
	if got := lspRoot(checkout, "native/cmd/x/main.go", markers); got != filepath.Join(checkout, "native") {
		t.Fatalf("root %q, want the nested module's", got)
	}
	if got := lspRoot(checkout, "cmd/y/main.go", markers); got != checkout {
		t.Fatalf("root %q, want the checkout's", got)
	}
}

func TestTheEditorShowsItsLanguageServersDiagnostics(t *testing.T) {
	gopls, err := exec.LookPath("gopls")
	dir := t.TempDir()
	if err == nil {
		version := exec.Command(gopls, "version")
		version.Dir = dir
		err = version.Run()
	}
	if err != nil {
		t.Skip("no gopls that runs here on the PATH")
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text := "package main\n\nfunc main() { undefinedThing() }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, d := diskBackend(t)
	f := loadedEditor(t, srv, d, text)
	f.checkout, f.rel = dir, "main.go"
	f.env.lsp = newLspHost(func() {})
	// Windows cannot remove the checkout while the server runs in it.
	t.Cleanup(func() { closeServers(t, f.env.lsp) })
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		f.syncLSP()
		layOut(t, f)
		if errs, _ := f.lspCounts(); errs > 0 {
			if text, _, _ := f.lspText(); text != "gopls" {
				t.Fatalf("header names %q, want gopls", text)
			}
			return
		}
	}
	t.Fatalf("gopls never reported the undefined call; header says %q", func() string { s, _, _ := f.lspText(); return s }())
}

func TestASaveTellsTheLanguageServer(t *testing.T) {
	bin, err := os.MkdirTemp("", "fakelsp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeBuiltExe(t, bin) })
	dir := t.TempDir()
	logPath := filepath.Join(bin, "methods")
	gopls := filepath.Join(bin, "gopls")
	if runtime.GOOS == "windows" {
		gopls += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", gopls, "./testdata/fakelsp").CombinedOutput(); err != nil {
		t.Fatalf("build the fake server: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	srv, d := diskBackend(t)
	f := loadedEditor(t, srv, d, "package main\n")
	f.checkout, f.rel = dir, "main.go"
	f.env.lsp = newLspHost(func() {})
	t.Cleanup(func() { closeServers(t, f.env.lsp) })
	for deadline := time.Now().Add(10 * time.Second); f.lsp.doc == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the fake server never attached")
		}
		f.syncLSP()
	}
	typeAt(t, f, 0, "// x\n")
	f.startSave(nil, false)
	waitSave(t, f)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if b, _ := os.ReadFile(logPath); strings.Contains(string(b), "textDocument/didSave") {
			return
		}
	}
	b, _ := os.ReadFile(logPath)
	t.Fatalf("the server never heard of the save; it was sent:\n%s", b)
}

func closeServers(t *testing.T, h *lspHost) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for key, srv := range h.running {
		c, err, reason := srv.state()
		if c == nil {
			t.Logf("server %v not running at cleanup: %v %q", key, err, reason)
			continue
		}
		// lsp.Client.Close reports the pipes cmd.Wait already closed once the
		// server exits on exit, as it should (godemirror v0.13.0).
		if err := c.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	}
}

// exeReleaseWait bounds how long Windows may keep denying the removal of an
// executable that just exited, which it does for a moment on windows-latest
// (CI, 2026-11-29).
const exeReleaseWait = 10 * time.Second

func removeBuiltExe(t *testing.T, dir string) {
	err := os.RemoveAll(dir)
	for deadline := time.Now().Add(exeReleaseWait); err != nil && time.Now().Before(deadline); err = os.RemoveAll(dir) {
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Error(err)
	}
}

// A file on a server gets no language server: one would run on this
// computer, where the server's checkout is not.
func TestAServersFileStartsNoLanguageServerHere(t *testing.T) {
	text := "package main\n"
	srv, d := diskBackend(t)
	f := loadedEditor(t, srv, d, text)
	f.checkout, f.rel = backend.Key("box", "/srv/repo"), "main.go"
	f.env.lsp = newLspHost(func() {})
	t.Cleanup(func() { closeServers(t, f.env.lsp) })
	f.syncLSP()
	if f.lsp.name != "" || f.lsp.srv != nil {
		t.Errorf("chose %q for a server's file", f.lsp.name)
	}
}

func TestF12GoesToADefinitionInAnotherFile(t *testing.T) {
	gopls, err := exec.LookPath("gopls")
	dir := t.TempDir()
	if err == nil {
		version := exec.Command(gopls, "version")
		version.Dir = dir
		err = version.Run()
	}
	if err != nil {
		t.Skip("no gopls that runs here on the PATH")
	}
	files := map[string]string{
		"go.mod":  "module example.com/m\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() { helper() }\n",
		"b.go":    "package main\n\n// helper is in b.go.\nfunc helper() {}\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv, d := diskBackend(t)
	f := loadedEditor(t, srv, d, files["main.go"])
	f.checkout, f.rel = dir, "main.go"
	f.env.lsp = newLspHost(func() {})
	opened := goToInto(f)
	for deadline := time.Now().Add(20 * time.Second); f.lsp.doc == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("gopls never attached")
		}
		f.syncLSP()
	}
	focused := false
	r := newFrameRig(image.Pt(400, 300), func(gtx C, _ *ui.Theme) {
		if !focused {
			f.ed.Focus(gtx)
			focused = true
		}
		_, _ = f.ed.Layout(gtx)
	})
	r.frame()
	at := strings.Index(files["main.go"], "helper") + 2
	if err := f.ed.Dispatch(godemirror.TransactionSpec{Selection: godemirror.SingleSelection(at, at)}); err != nil {
		t.Fatal(err)
	}
	r.frame()
	typeAt(t, f, 0, "// edited\n")
	r.router.Queue(key.Event{Name: key.NameF12, State: key.Press})
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		r.frame()
		f.takeSave()
		if to := *opened; to != nil && to.rel == "b.go" {
			if to.line != 4 {
				t.Fatalf("opened b.go on line %d, want 4, helper's", to.line)
			}
			select {
			case w := <-d.writes:
				if w.Rel != "main.go" || !strings.HasPrefix(w.Content, "// edited\n") {
					t.Fatalf("wrote %+v before leaving main.go, want its edit", w)
				}
			default:
				t.Fatal("left main.go for b.go without saving its edit")
			}
			return
		}
	}
	t.Fatalf("F12 on helper never opened b.go; main.go's editor shows %q", f.rel)
}

// goToInto has f open the file it goes to in an editor of its own, as the
// window does, and is where that editor lands.
func goToInto(f *fileEditor) **fileEditor {
	opened := new(*fileEditor)
	f.goTo = func(_, _ string, open func(*fileEditor)) {
		e := newFileEditor(f.client, func() {}, f.family, f.size, f.checkout)
		open(e)
		*opened = e
	}
	return opened
}
