package browser

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/browserwire"
)

// loginsService is a service whose sessions a and b are of project p1, whose
// other is of p2, and whose confined gets no logins; p1 keeps them.
func loginsService(t *testing.T) (*Service, *fakeLichBrowser, *emitted, string) {
	t.Helper()
	f := newFakeLichBrowser(t)
	s, out := wkService(t, f)
	s.regrow = 0
	root := t.TempDir()
	projects := map[string]string{"a": "p1", "b": "p1", "other": "p2"}
	keeps := map[string]bool{"p1": true}
	s.SetLogins(Logins{
		Dir:     root,
		Project: func(owner string) (string, bool) { p, ok := projects[owner]; return p, ok },
		Keeps:   func(project string) bool { return keeps[project] },
		SetKeep: func(project string, keep bool) error { keeps[project] = keep; return nil },
	})
	return s, f, out, filepath.Join(root, "p1")
}

func openAt(t *testing.T, s *Service, owner string) {
	t.Helper()
	if _, err := s.Open(owner, "https://example.com"); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func keepsOf(s *Service) map[string]bool {
	out := map[string]bool{}
	for _, st := range s.Running() {
		out[st.Owner] = st.KeepsLogins
	}
	return out
}

func p1() api.ProjectIDOptions { return api.ProjectIDOptions{ID: "p1"} }

func TestOnlyTheProjectsUnconfinedSessionsOpenOnItsStore(t *testing.T) {
	s, f, _, dir := loginsService(t)
	for _, owner := range []string{"a", "b", "other", "confined"} {
		openAt(t, s, owner)
	}
	if got := f.storesOpen(); !slices.Equal(got, []string{dir, dir}) {
		t.Fatalf("stores = %v, want %s for a and b alone", got, dir)
	}
	got := keepsOf(s)
	if !got["a"] || !got["b"] || got["other"] || got["confined"] {
		t.Fatalf("the window hears %v", got)
	}
}

func TestKeepingLoginsStartsWithTheNextPage(t *testing.T) {
	s, _, out, _ := loginsService(t)
	openAt(t, s, "other")
	if _, err := s.KeepLogins(t.Context(), api.ProjectIDOptions{ID: "p2"}); err != nil {
		t.Fatal(err)
	}
	if keepsOf(s)["other"] {
		t.Fatal("the page open before keeps logins")
	}
	if err := s.Close("other"); err != nil {
		t.Fatal(err)
	}
	openAt(t, s, "other")
	if !keepsOf(s)["other"] {
		t.Fatal("the page opened after keeps none")
	}
	if got := out.logins(); len(got) != 1 || got[0] != (api.BrowserLogins{ID: "p2", Supported: true, Keep: true}) {
		t.Fatalf("the window heard %+v", got)
	}
}

func TestDeletingLoginsLeavesNoFileAndPutsThePagesBack(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(s *Service) error
		keep bool
	}{
		{"delete", func(s *Service) error { _, err := s.DeleteLogins(t.Context(), p1()); return err }, true},
		{"turn off", func(s *Service) error { _, err := s.ForgetLogins(t.Context(), p1()); return err }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f, _, dir := loginsService(t)
			openAt(t, s, "a")
			openAt(t, s, "b")
			write(t, filepath.Join(dir, "session-cookies"))
			write(t, filepath.Join(dir, "data", "localstorage", "site.localstorage"))
			write(t, filepath.Join(dir, "cache", "WebKitCache", "Version 17", "Records", "r"))
			if err := tc.run(s); err != nil {
				t.Fatal(err)
			}
			if err := leftIn(dir); err != nil {
				t.Fatal(err)
			}
			got, _ := s.LoginsOf(t.Context(), p1())
			if want := (api.BrowserLogins{ID: "p1", Supported: true, Keep: tc.keep}); got != want {
				t.Fatalf("logins = %+v, want %+v", got, want)
			}
			if n := len(f.storesOpen()); (n == 2) != tc.keep || (n == 0) == tc.keep {
				t.Fatalf("%d pages came back on the store", n)
			}
			if k := keepsOf(s); k["a"] != tc.keep || k["b"] != tc.keep {
				t.Fatalf("the window hears %v", k)
			}
		})
	}
}

// A page whose open or close went unanswered is lich-browser's alone, and
// would write its login back.
func TestDeletingLoginsTakesAPageTheBackendLostOffTheStore(t *testing.T) {
	for _, open := range []string{"a", ""} {
		t.Run("open="+open, func(t *testing.T) {
			s, f, _, dir := loginsService(t)
			openAt(t, s, "other")
			if open != "" {
				openAt(t, s, open)
			}
			f.mu.Lock()
			f.pages["lost"] = &fakeWirePage{store: dir}
			f.mu.Unlock()
			if _, err := s.ForgetLogins(t.Context(), p1()); err != nil {
				t.Fatal(err)
			}
			if got := f.storesOpen(); len(got) != 0 {
				t.Fatalf("pages are still on %v", got)
			}
		})
	}
}

// The lock is what says another lich-browser has pages on the store: one
// that hung as its lich ended, or another lich's on the same data.
func TestAStoreAnotherProcessHoldsIsNotDeleted(t *testing.T) {
	s, _, _, dir := loginsService(t)
	s.swap = 100 * time.Millisecond
	login := filepath.Join(dir, "session-cookies")
	write(t, login)
	unlock, err := lockStore(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(filepath.Join(dir, lockFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForgetLogins(t.Context(), p1()); err == nil {
		t.Fatal("deleted the logins under a process that holds them")
	}
	if _, err := os.Stat(login); err != nil {
		t.Fatalf("the login the other process has: %v", err)
	}
	want := api.BrowserLogins{ID: "p1", Supported: true, Keep: true, Saved: true}
	if got, _ := s.LoginsOf(t.Context(), p1()); got != want {
		t.Fatalf("logins = %+v, want %+v", got, want)
	}
	unlock()
	if _, err := s.ForgetLogins(t.Context(), p1()); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(filepath.Join(dir, lockFile))
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("the lock file was replaced: %v", err)
	}
}

// LoginsOf may have told the window of a login no event did.
func TestTheWindowHearsOfADeletionItReadTheLoginsOf(t *testing.T) {
	s, _, out, dir := loginsService(t)
	for range 2 {
		write(t, filepath.Join(dir, "session-cookies"))
		if got, _ := s.LoginsOf(t.Context(), p1()); !got.Saved {
			t.Fatal("no login to delete")
		}
		if _, err := s.DeleteLogins(t.Context(), p1()); err != nil {
			t.Fatal(err)
		}
	}
	want := api.BrowserLogins{ID: "p1", Supported: true, Keep: true}
	if got := out.logins(); !slices.Equal(got, []api.BrowserLogins{want, want}) {
		t.Fatalf("the window heard %+v, want each deletion", got)
	}
}

// What WebKit writes after the first removal is what the second is for.
func TestAFileWrittenAfterTheFirstRemovalIsDeletedToo(t *testing.T) {
	s, _, _, dir := loginsService(t)
	s.regrow = 200 * time.Millisecond
	late := filepath.Join(dir, "cache", "late")
	write(t, filepath.Join(dir, "session-cookies"))
	time.AfterFunc(50*time.Millisecond, func() { write(t, late) })
	if _, err := s.DeleteLogins(t.Context(), p1()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Fatalf("the late file: %v", err)
	}
}

// A deletion that cannot show that nothing is left is a failure, whatever
// stopped it: the project goes on as it was, and reads as saved until one
// succeeds.
func TestAFailedDeletionChangesNothingAndCanBeRunAgain(t *testing.T) {
	const site = "bank.example"
	for _, tc := range []struct {
		name string
		// breaks makes the deletion fail, and mend undoes it.
		breaks, mend func(t *testing.T, s *Service, f *fakeLichBrowser, dir string)
	}{
		{"data left", func(t *testing.T, _ *Service, _ *fakeLichBrowser, dir string) {
			chmod(t, filepath.Join(dir, "data", "localstorage"), 0o500)
		}, func(t *testing.T, _ *Service, _ *fakeLichBrowser, dir string) {
			chmod(t, filepath.Join(dir, "data", "localstorage"), 0o700)
		}},
		{"the disk cannot be checked", func(t *testing.T, _ *Service, _ *fakeLichBrowser, dir string) {
			chmod(t, filepath.Join(dir, "cache"), 0o000)
		}, func(t *testing.T, _ *Service, _ *fakeLichBrowser, dir string) {
			chmod(t, filepath.Join(dir, "cache"), 0o700)
		}},
		{"the browser does not answer", func(_ *testing.T, s *Service, f *fakeLichBrowser, _ string) {
			s.swap = 100 * time.Millisecond
			f.setUnanswered(browserwire.Blank)
		}, func(_ *testing.T, s *Service, f *fakeLichBrowser, _ string) {
			s.swap = swapWait
			f.setUnanswered("")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root reads and deletes whatever the mode says")
			}
			s, f, out, dir := loginsService(t)
			openAt(t, s, "a")
			openAt(t, s, "b")
			write(t, filepath.Join(dir, "session-cookies"))
			write(t, filepath.Join(dir, "cache", "entry"))
			write(t, filepath.Join(dir, "data", "localstorage", site+".localstorage"))
			tc.breaks(t, s, f, dir)
			logged := captureLog(t)

			if _, err := s.ForgetLogins(t.Context(), p1()); err == nil || strings.Contains(err.Error(), dir) {
				t.Fatalf("err = %v, want one naming no path", err)
			}
			if text := logged(); !strings.Contains(text, "delete a project's saved logins") || strings.Contains(text, site) {
				t.Fatalf("the log says %q, want the reason without the site", text)
			}
			want := api.BrowserLogins{ID: "p1", Supported: true, Keep: true, Saved: true}
			if got, _ := s.LoginsOf(t.Context(), p1()); got != want {
				t.Fatalf("logins = %+v, want %+v", got, want)
			}
			if got := f.storesOpen(); !slices.Equal(got, []string{dir, dir}) {
				t.Fatalf("the pages came back on %v", got)
			}
			if k := keepsOf(s); !k["a"] || !k["b"] {
				t.Fatalf("the window hears %v", k)
			}

			tc.mend(t, s, f, dir)
			if _, err := s.ForgetLogins(t.Context(), p1()); err != nil {
				t.Fatal(err)
			}
			if got := out.logins(); got[len(got)-1] != (api.BrowserLogins{ID: "p1", Supported: true}) {
				t.Fatalf("the window heard %+v", got)
			}
		})
	}
}

func TestNoPageOpensOnAStoreBeingDeleted(t *testing.T) {
	s, f, _, dir := loginsService(t)
	s.regrow = 200 * time.Millisecond
	write(t, filepath.Join(dir, "session-cookies"))
	deleted := make(chan error, 1)
	go func() { _, err := s.ForgetLogins(t.Context(), p1()); deleted <- err }()
	for {
		if _, err := os.Stat(dir + deletingSuffix); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	openAt(t, s, "a")
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if got := f.storesOpen(); len(got) != 0 {
		t.Fatalf("a page opened on %v", got)
	}
}

// The id comes off the RPC, and what it names is deleted.
func TestNoProjectIDNamesADirectoryOutsideTheStores(t *testing.T) {
	s, _, _, dir := loginsService(t)
	beside := filepath.Join(filepath.Dir(filepath.Dir(dir)), "lich.db")
	write(t, beside)
	for _, id := range []string{"", ".", "..", "../" + filepath.Base(filepath.Dir(dir)), "p1/data", "/"} {
		if _, err := s.DeleteLogins(t.Context(), api.ProjectIDOptions{ID: id}); err == nil {
			t.Errorf("deleted the logins of project %q", id)
		}
	}
	if _, err := os.Stat(beside); err != nil {
		t.Fatal(err)
	}
}

func TestWithoutABrowserThereAreNoLoginsToKeep(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	s.SetLogins(Logins{Dir: t.TempDir()})
	if got, _ := s.LoginsOf(t.Context(), p1()); got.Supported {
		t.Fatalf("logins = %+v", got)
	}
	if _, err := s.KeepLogins(t.Context(), p1()); err == nil {
		t.Fatal("kept logins with no browser to keep them")
	}
}

func TestSavedIsWhatASiteLeft(t *testing.T) {
	cookies := func(rows ...string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			db, err := sql.Open("sqlite", filepath.Join(dir, "cookies.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = db.Close() }()
			for _, q := range append([]string{`CREATE TABLE moz_cookies (name TEXT)`}, rows...) {
				if _, err := db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	file := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { write(t, filepath.Join(dir, name)) }
	}
	for _, tc := range []struct {
		name string
		make func(t *testing.T, dir string)
		want bool
	}{
		{"no store", func(t *testing.T, dir string) { _ = os.Remove(dir) }, false},
		{"only WebKit's own files", file("cache/WebKitCache/Version 17/Records/r"), false},
		{"no cookie", cookies(), false},
		{"a cookie", cookies(`INSERT INTO moz_cookies VALUES ('visit')`), true},
		{"a cookie file that is no database", file("cookies.sqlite"), true},
		{"its lock", file("lock"), false},
		{"a session cookie", file("session-cookies"), true},
		{"localStorage", file("data/localstorage/x.localstorage"), true},
		{"IndexedDB", file("data/databases/indexeddb/v1/x/IndexedDB.sqlite3"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			tc.make(t, dir)
			if got := saved(dir); got != tc.want {
				t.Fatalf("saved = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTheWindowHearsThatASiteSavedSomething(t *testing.T) {
	s, _, out, dir := loginsService(t)
	openAt(t, s, "a")
	write(t, filepath.Join(dir, "session-cookies"))
	if err := s.Nav("a", "go", "https://example.com/in"); err != nil {
		t.Fatal(err)
	}
	want := api.BrowserLogins{ID: "p1", Supported: true, Keep: true, Saved: true}
	for deadline := time.Now().Add(10 * time.Second); !slices.Contains(out.logins(), want); {
		if time.Now().After(deadline) {
			t.Fatalf("the window heard %+v", out.logins())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	// The suite deletes its directory.
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}

// captureLog answers with what was logged since.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var buf bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	return buf.String
}

func (e *emitted) logins() []api.BrowserLogins {
	var out []api.BrowserLogins
	for _, d := range e.named(api.BrowserLoginsEvent.Name) {
		out = append(out, d.(api.BrowserLogins))
	}
	return out
}

func (f *fakeLichBrowser) setUnanswered(method string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unanswered = method
}

// The browser hears which store a page opens on, and nothing of one when it
// keeps none, as the engines without stores expect.
func TestOpenNamesNoStoreForAPageThatKeepsNothing(t *testing.T) {
	s, f, _, _ := loginsService(t)
	openAt(t, s, "confined")
	var params map[string]json.RawMessage
	if err := json.Unmarshal(f.called(browserwire.Open)[0], &params); err != nil {
		t.Fatal(err)
	}
	if _, ok := params["store"]; ok {
		t.Fatalf("open = %v", params)
	}
}
