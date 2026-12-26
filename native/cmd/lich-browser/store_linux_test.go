package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lichdotdev/lich/browserwire"
)

// loginSite signs a visitor of /login in with a cookie that ends with the
// session, one that outlives it, and what its page writes; /cookies answers
// the cookies a request carries.
func loginSite(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<title>Site</title>"))
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "1", Path: "/", HttpOnly: true})
		http.SetCookie(w, &http.Cookie{Name: "lasting", Value: "2", Path: "/", MaxAge: 3600})
		w.Write([]byte("<title>In</title><script>localStorage.setItem('stored', '3')</script>"))
	})
	mux.HandleFunc("/cookies", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte(r.Header.Get("Cookie")))
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL
}

const (
	cookiesScript = "fetch('/cookies').then(r => r.text()).then(t => t.split('; ').filter(Boolean).map(c => c.split('=')[0]).sort().join())"
	storedScript  = "localStorage.getItem('stored')"
)

// openOn opens a page on store and answers whether the store keeps it.
func (c *client) openOn(id, url, store string) bool {
	c.t.Helper()
	var r browserwire.KeptResult
	c.must(browserwire.Open, browserwire.OpenParams{Page: id, URL: "about:blank", Scale: 1, W: 400, H: 300, Downloads: c.t.TempDir(), Store: store}, &r)
	c.goTo(id, url)
	return r.Kept
}

func (c *client) goTo(page, url string) {
	c.t.Helper()
	c.must(browserwire.Navigate, browserwire.NavigateParams{Page: page, URL: url}, nil)
	c.showing(page, url)
}

// showing waits until page's document is url's, loaded.
func (c *client) showing(page, url string) {
	c.t.Helper()
	for deadline := time.Now().Add(waitFor); time.Now().Before(deadline); {
		var r browserwire.EvalResult
		if err := c.call(browserwire.Eval, browserwire.EvalParams{Page: page, Script: "document.readyState + ' ' + location.href"}, &r); err == nil && r.JSON == `"complete `+url+`"` {
			return
		}
	}
	c.t.Fatalf("page %s never showed %s", page, url)
}

func TestAStoreKeepsALoginPastTheProcess(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	t.Run("sign in", func(t *testing.T) {
		c := start(t)
		if !c.openOn("a", site+"/login", store) {
			t.Fatal("the page is not kept")
		}
		c.eval("a", cookiesScript)
		c.must(browserwire.Close, browserwire.PageParams{Page: "a"}, nil)
	})
	t.Run("come back", func(t *testing.T) {
		c := start(t)
		c.openOn("a", site+"/", store)
		if got := c.eval("a", cookiesScript); got != `"lasting,session"` {
			t.Errorf("the site gets the cookies %s", got)
		}
		if got := c.eval("a", storedScript); got != `"3"` {
			t.Errorf("localStorage holds %s", got)
		}
		if got := c.eval("a", "document.cookie"); strings.Contains(got, "session") {
			t.Error("the session cookie came back readable by scripts")
		}
	})
	for _, name := range []string{"", "session-cookies"} {
		info, err := os.Stat(filepath.Join(store, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%q is %v, open to others", name, info.Mode().Perm())
		}
	}
}

// The Cache API shares WebKit's base cache directory with the HTTP cache,
// which a store does without.
func TestAStoreKeepsWhatASitePutsInItsCaches(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	for _, step := range []struct{ name, script, want string }{
		{"put", "caches.open('v1').then(c => c.put('/kept', new Response('offline'))).then(() => 'put')", `"put"`},
		{"come back", "caches.match('/kept').then(r => r ? r.text() : 'nothing')", `"offline"`},
	} {
		t.Run(step.name, func(t *testing.T) {
			c := start(t)
			c.openOn("a", site+"/", store)
			if got := c.eval("a", step.script); got != step.want {
				t.Errorf("the page's cache answers %s, want %s", got, step.want)
			}
		})
	}
}

func TestTheSessionCookieComesBackAsTheSiteSetIt(t *testing.T) {
	var cookies []string
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Add("Set-Cookie", `odd="a\b=é"; Path=/; HttpOnly`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/in" {
			cookies = append(cookies, r.Header.Get("Cookie"))
		}
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	store := filepath.Join(t.TempDir(), "project")
	for _, path := range []string{"/login", "/"} {
		t.Run(path, func(t *testing.T) {
			c := start(t)
			c.openOn("a", s.URL+path, store)
			c.goTo("a", s.URL+"/in")
		})
	}
	if len(cookies) != 2 || cookies[0] == "" || cookies[1] != cookies[0] {
		t.Fatalf("the site got %q, then %q after the restart", cookies[0], cookies[len(cookies)-1])
	}
}

func TestPagesOfOneStoreShareTheirLoginAndOthersDoNot(t *testing.T) {
	site, dir := loginSite(t), t.TempDir()
	c := start(t)
	c.openOn("a", site+"/", filepath.Join(dir, "one"))
	c.openOn("b", site+"/", filepath.Join(dir, "one"))
	c.openOn("other", site+"/", filepath.Join(dir, "two"))
	if c.openOn("none", site+"/", "") {
		t.Error("a page with no store says it is kept")
	}
	c.goTo("a", site+"/login")
	for page, want := range map[string]string{"b": `"lasting,session"`, "other": `""`, "none": `""`} {
		if got := c.eval(page, cookiesScript); got != want {
			t.Errorf("page %s sends the cookies %s, want %s", page, got, want)
		}
	}
}

func TestASecondProcessLeavesAStoreInUseAlone(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	first, second := start(t), start(t)
	first.openOn("a", site+"/login", store)
	if second.openOn("a", site+"/", store) {
		t.Error("two processes are on one store, which loses their writes")
	}
	if got := second.eval("a", cookiesScript); got != `""` {
		t.Errorf("the second process sends the cookies %s", got)
	}
}

func TestABlankedPageLetsGoOfItsStoreAndComesBackWithout(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/login", store)
	// Coming back, /login would sign in again.
	c.goTo("a", site+"/first")
	c.must(browserwire.NewTab, browserwire.PageParams{Page: "a"}, nil)
	c.goTo("a", site+"/second")
	c.openOn("b", site+"/", store)
	from := c.mark()
	c.blank(store, "a", "b")
	c.tabsWhere(from, func(tabs []browserwire.Tab) bool {
		return len(tabs) == 2 && tabs[0].URL == "about:blank" && tabs[1].URL == "about:blank"
	})
	gone(t, store)
	var kept browserwire.KeptResult
	c.must(browserwire.Restore, browserwire.RestoreParams{Page: "a", Store: store}, &kept)
	if !kept.Kept {
		t.Error("the page came back off the store")
	}
	c.must(browserwire.Restore, browserwire.RestoreParams{Page: "b"}, &kept)
	if kept.Kept {
		t.Error("a page restored on no store says it is kept")
	}
	c.showing("a", site+"/second")
	c.showing("b", site+"/")
	for _, page := range []string{"a", "b"} {
		if got := c.eval(page, cookiesScript); got != `""` {
			t.Errorf("page %s still sends the cookies %s", page, got)
		}
	}
	if got := c.eval("a", storedScript); got != "null" {
		t.Errorf("localStorage still holds %s", got)
	}
	if err := c.call(browserwire.Restore, browserwire.RestoreParams{Page: "a"}, nil); err == nil {
		t.Error("restoring a page that is not blank answered")
	}
}

func (c *client) blank(store string, pages ...string) {
	c.t.Helper()
	c.must(browserwire.Blank, browserwire.BlankParams{Store: store, Pages: pages}, nil)
}

// What the backend does not name is a page whose open or close it gave up
// on: left there, it writes its login back into the store.
func TestBlankingAStoreClosesThePagesNobodyNames(t *testing.T) {
	site, dir := loginSite(t), t.TempDir()
	store := filepath.Join(dir, "project")
	c, other := start(t), start(t)
	c.openOn("named", site+"/", store)
	c.openOn("lost", site+"/login", store)
	c.openOn("elsewhere", site+"/login", filepath.Join(dir, "another"))
	c.openOn("none", site+"/login", "")
	c.blank(store, "named")
	if err := c.call(browserwire.Eval, browserwire.EvalParams{Page: "lost", Script: "1"}, nil); err == nil {
		t.Error("the page nobody named is still open")
	}
	for _, page := range []string{"elsewhere", "none"} {
		if got := c.eval(page, cookiesScript); got != `"lasting,session"` {
			t.Errorf("page %s, on no store blanked, sends the cookies %s", page, got)
		}
	}
	for deadline := time.Now().Add(waitFor); !other.openOn("probe", site+"/", store); {
		other.must(browserwire.Close, browserwire.PageParams{Page: "probe"}, nil)
		if time.Now().After(deadline) {
			t.Fatal("the process still holds the store")
		}
	}
}

// Answered on the blank tabs, these would be lost as the page comes back.
func TestABlankedPageRefusesWhatActsOnIt(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/first", store)
	c.blank(store, "a")
	to := browserwire.NavigateParams{Page: "a", URL: site + "/second"}
	for method, params := range map[string]any{
		browserwire.Navigate: to,
		browserwire.Eval:     browserwire.EvalParams{Page: "a", Script: "1"},
		browserwire.Snapshot: browserwire.SnapshotParams{Page: "a"},
		browserwire.NewTab:   browserwire.PageParams{Page: "a"},
		browserwire.Key:      browserwire.KeyParams{Page: "a", Kind: browserwire.KeyDown, Key: "a"},
	} {
		if err := c.call(method, params, nil); err == nil {
			t.Errorf("%s on a blanked page answered success", method)
		}
	}
	c.must(browserwire.Size, browserwire.SizeParams{Page: "a", W: 500, H: 400}, nil)
	c.must(browserwire.Restore, browserwire.RestoreParams{Page: "a", Store: store}, nil)
	c.must(browserwire.Navigate, to, nil)
	c.showing("a", to.URL)
}

func TestANavigationUnderWayAsThePageIsBlankedIsWhereItComesBack(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/first", store)
	c.must(browserwire.Navigate, browserwire.NavigateParams{Page: "a", URL: site + "/second"}, nil)
	c.blank(store, "a")
	c.must(browserwire.Restore, browserwire.RestoreParams{Page: "a", Store: store}, nil)
	c.showing("a", site+"/second")
}

// A deletion run again can reach a page still on its way back from the last.
func TestAPageBlankedAgainStillKnowsWhatItShowed(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/login", store)
	c.goTo("a", site+"/first")
	c.blank(store, "a")
	from, restored := c.mark(), make(chan error, 1)
	go func() {
		restored <- c.call(browserwire.Restore, browserwire.RestoreParams{Page: "a", Store: store}, nil)
	}()
	c.tabsWhere(from, func(tabs []browserwire.Tab) bool { return len(tabs) == 1 })
	c.blank(store, "a")
	<-restored
	c.must(browserwire.Restore, browserwire.RestoreParams{Page: "a", Store: store}, nil)
	c.showing("a", site+"/first")
}

// WebKit's network process writes a store on its own time, last view gone or
// not: answered before it caught up, a blank has the backend delete a store
// that then grows back.
func TestABlankAnswersOnceTheStoreIsDoneWriting(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/login", store)
	stallNetworkProcess(t, time.Second)
	c.blank(store, "a")
	staysDeleted(t, store)
}

// The clear changes the cookies, and lich-browser saves the ones left: a blank
// answered with that save under way had session-cookies written back into the
// store the backend was deleting.
func TestABlankAnswersOnceTheStoreIsLetGoOf(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/login", store)
	lock, err := os.Open(filepath.Join(store, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	c.blank(store, "a")
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Errorf("the blank answered with the store still in use: %v", err)
	}
}

// WebKit's clear answers with HTTP cache records still waiting to be written:
// with the network process behind, one landed after the backend had deleted
// the store and checked it.
func TestNoPageIsWrittenToAStoreOnceABlankAnswered(t *testing.T) {
	site, store := loginSite(t), filepath.Join(t.TempDir(), "project")
	c := start(t)
	c.openOn("a", site+"/login", store)
	c.blank(store, "a")
	stallNetworkProcess(t, time.Second)
	staysDeleted(t, store)
}

// staysDeleted deletes the store at dir and fails on any file that comes back.
func staysDeleted(t *testing.T, dir string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	// Longer than the network process takes to write what it held.
	time.Sleep(3 * time.Second)
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			t.Errorf("written after the blank answered: %s", strings.TrimPrefix(path, dir))
		}
		return nil
	})
}

// stallNetworkProcess stops this test's WebKit network process for d, as a
// loaded machine leaves it behind.
func stallNetworkProcess(t *testing.T, d time.Duration) {
	t.Helper()
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	parents, network := map[int]int{}, []int{}
	for _, path := range stats {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// "pid (name) state ppid ..."
		head, tail, _ := strings.Cut(string(raw), ") ")
		id, name, _ := strings.Cut(head, " (")
		pid, _ := strconv.Atoi(id)
		parents[pid], _ = strconv.Atoi(strings.Fields(tail)[1])
		if strings.HasPrefix(name, "WebKitNetwork") {
			network = append(network, pid)
		}
	}
	// The person's own lich runs network processes too.
	network = slices.DeleteFunc(network, func(pid int) bool {
		for pid > 1 && pid != os.Getpid() {
			pid = parents[pid]
		}
		return pid != os.Getpid()
	})
	if len(network) != 1 {
		t.Fatalf("this test runs %d network processes, want 1", len(network))
	}
	if err := syscall.Kill(network[0], syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	resume := time.AfterFunc(d, func() { syscall.Kill(network[0], syscall.SIGCONT) })
	t.Cleanup(func() {
		if resume.Stop() {
			syscall.Kill(network[0], syscall.SIGCONT)
		}
	})
}

// gone removes dir until nothing comes back to it.
func gone(t *testing.T, dir string) {
	t.Helper()
	for range 2 {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
}
