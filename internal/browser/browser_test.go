package browser

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func testService(t *testing.T, launch *fakeLauncher) *Service {
	t.Helper()
	now := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	s := newService(launch.launch, func(string, string) (string, error) {
		return t.TempDir(), nil
	}, func() time.Time { return now }, 5*time.Minute)
	s.now = func() time.Time { return now }
	t.Cleanup(func() { _ = s.Cleanup() })
	return s
}

func TestOpenCreatesOneHeadlessPerOwner(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)

	a, err := s.Open("sess-a", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if a.Headed || a.Owner != "sess-a" || a.URL != "https://example.com" {
		t.Fatalf("handle = %+v", a)
	}
	b, err := s.Open("sess-a", "https://example.com/next")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID {
		t.Fatalf("second Open minted a new browser: %s then %s", a.ID, b.ID)
	}
	if len(launch.pages) != 1 {
		t.Fatalf("launched %d, want 1", len(launch.pages))
	}
	if got := launch.pages[0].navigations; len(got) != 2 {
		t.Fatalf("navigations = %v", got)
	}
	c, err := s.Open("sess-b", "https://other.example")
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == a.ID {
		t.Fatal("a second lich session shared the first's browser")
	}
	if len(launch.pages) != 2 {
		t.Fatalf("launched %d, want 2", len(launch.pages))
	}
}

func TestOpenRejectsBlockedURL(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("s", "file:///etc/passwd"); err == nil {
		t.Fatal("file: URL was allowed")
	}
	list, err := s.List("s")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("a rejected Open still left a browser: %v", list)
	}
}

func TestOpenVisibleReusesHeadedAndPopsOutHeadless(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)

	first, err := s.OpenVisible("s")
	if err != nil {
		t.Fatal(err)
	}
	if !first.Headed {
		t.Fatal("OpenVisible launched headless")
	}
	second, err := s.OpenVisible("s")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatal("second OpenVisible replaced a headed window")
	}
	if launch.pages[0].focused == 0 {
		t.Fatal("reuse did not focus the existing window")
	}

	h, err := s.Open("other", "https://example.com/page")
	if err != nil {
		t.Fatal(err)
	}
	if h.Headed {
		t.Fatal("Open without a window should be headless")
	}
	vis, err := s.OpenVisible("other")
	if err != nil {
		t.Fatal(err)
	}
	if vis.ID != h.ID || !vis.Headed || vis.URL != "https://example.com/page" {
		t.Fatalf("popped out handle = %+v, want %+v headed", vis, h)
	}
	if p := launch.pages[1]; p.poppedOut != 1 || p.closed || len(launch.pages) != 2 || len(p.navigations) != 1 {
		t.Fatalf("pop-out: poppedOut %d, closed %v, %d launches, navigations %v; want the same page moved, not reloaded",
			p.poppedOut, p.closed, len(launch.pages), p.navigations)
	}
}

func TestCloseOwnedByAndCleanup(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("a", "https://a.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open("b", "https://b.example"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseOwnedBy("a"); err != nil {
		t.Fatal(err)
	}
	if !launch.pages[0].closed {
		t.Fatal("CloseOwnedBy left the page open")
	}
	list, _ := s.List("a")
	if len(list) != 0 {
		t.Fatal("owner a still has a browser")
	}
	if err := s.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if !launch.pages[1].closed {
		t.Fatal("Cleanup left a page open")
	}
}

func TestActionsNeedABrowserAndRecordOnThePage(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Info("missing", ""); !errors.Is(err, errNoBrowser) {
		t.Fatalf("Info with none: %v", err)
	}

	h, err := s.Open("s", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	idx := 3
	if err := s.Click(h.ID, Target{Index: &idx}); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("s", "hello", true, Target{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Press("s", "Enter", Target{}); err != nil {
		t.Fatal(err)
	}
	dest, err := s.Screenshot("s", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if filepath.Base(dest) != "screenshot.png" {
		t.Fatalf("screenshot path = %s", dest)
	}
	if err := s.Reload("s"); err != nil {
		t.Fatal(err)
	}
	if err := s.Back("s"); err != nil {
		t.Fatal(err)
	}
	if err := s.Forward("s"); err != nil {
		t.Fatal(err)
	}
	if err := s.Scroll("s", 400); err != nil {
		t.Fatal(err)
	}
	p := launch.pages[0]
	if len(p.clicks) != 1 || p.clicks[0].Index == nil || *p.clicks[0].Index != 3 {
		t.Fatalf("clicks = %+v", p.clicks)
	}
	if len(p.typed) != 1 || p.typed[0].text != "hello" || !p.typed[0].clear {
		t.Fatalf("typed = %+v", p.typed)
	}
	if len(p.pressed) != 1 || p.pressed[0].key != "Enter" {
		t.Fatalf("pressed = %+v", p.pressed)
	}
	if p.reloads != 1 || p.backs != 1 || p.forwards != 1 {
		t.Fatalf("nav = reload %d back %d forward %d", p.reloads, p.backs, p.forwards)
	}
	if len(p.scrolled) != 1 || p.scrolled[0] != 400 {
		t.Fatalf("scrolled = %v", p.scrolled)
	}
}

func TestClickRequiresATarget(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("s", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("s", Target{}); err == nil {
		t.Fatal("click with no target succeeded")
	}
}

func TestPressRejectsUnknownKey(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("s", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Press("s", "Ctrl+A", Target{}); err == nil {
		t.Fatal("unknown key was allowed")
	}
	if err := s.Press("s", "", Target{}); err == nil {
		t.Fatal("empty key was allowed")
	}
}

func TestNavigateRejectsBlockedURL(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("s", "https://ok.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Navigate("s", "javascript:alert(1)"); err == nil {
		t.Fatal("navigate allowed javascript:")
	}
}

func TestIdleReaperAsksInsteadOfClosing(t *testing.T) {
	launch := &fakeLauncher{}
	now := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	s := newService(launch.launch, func(string, string) (string, error) {
		return t.TempDir(), nil
	}, func() time.Time { return now }, time.Minute)
	out := &emitted{}
	s.emit = out.emit
	t.Cleanup(func() { _ = s.Cleanup() })

	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	s.Reap()
	if idle := idleStates(out); idle != 0 {
		t.Fatalf("reaper asked about a browser that was just used (%d asks)", idle)
	}
	now = now.Add(time.Minute + time.Second)
	s.Reap()
	if launch.pages[0].closed {
		t.Fatal("reaper closed an idle browser nobody agreed to close")
	}
	if idle := idleStates(out); idle != 1 {
		t.Fatalf("idle asks = %d, want 1", idle)
	}
	if running := s.Running(); len(running) != 1 || !running[0].Idle {
		t.Fatalf("Running = %+v, want the question for a window catching up", running)
	}
	now = now.Add(time.Hour)
	s.Reap()
	if idle := idleStates(out); idle != 1 {
		t.Fatalf("idle asks = %d after an hour unanswered, want still 1", idle)
	}
}

func TestKeepAnswersAndAsksAgainAfterAnotherIdleWindow(t *testing.T) {
	launch := &fakeLauncher{}
	now := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	s := newService(launch.launch, func(string, string) (string, error) {
		return t.TempDir(), nil
	}, func() time.Time { return now }, time.Minute)
	out := &emitted{}
	s.emit = out.emit
	t.Cleanup(func() { _ = s.Cleanup() })

	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	s.Reap()
	if err := s.Keep("s"); err != nil {
		t.Fatal(err)
	}
	states := out.states()
	if last := states[len(states)-1]; last.Idle || !last.Open {
		t.Fatalf("after keep the window got %+v, want the question withdrawn", last)
	}
	s.Reap()
	if idle := idleStates(out); idle != 1 {
		t.Fatalf("idle asks = %d right after keep, want 1", idle)
	}
	now = now.Add(2 * time.Minute)
	s.Reap()
	if idle := idleStates(out); idle != 2 {
		t.Fatalf("idle asks = %d after another idle window, want 2", idle)
	}
	if launch.pages[0].closed {
		t.Fatal("keep closed the browser")
	}
}

func TestUseWithdrawsTheIdleQuestion(t *testing.T) {
	launch := &fakeLauncher{}
	now := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	s := newService(launch.launch, func(string, string) (string, error) {
		return t.TempDir(), nil
	}, func() time.Time { return now }, time.Minute)
	out := &emitted{}
	s.emit = out.emit
	t.Cleanup(func() { _ = s.Cleanup() })

	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	s.Reap()
	if _, err := s.Info("s", ""); err != nil {
		t.Fatalf("the agent lost an idle browser it went back to: %v", err)
	}
	if running := s.Running(); len(running) != 1 || running[0].Idle {
		t.Fatalf("Running = %+v, want the question withdrawn by the agent's use", running)
	}
}

func TestKeepWithoutBrowserFails(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if err := s.Keep("s"); err != errNoBrowser {
		t.Fatalf("Keep = %v, want errNoBrowser", err)
	}
}

// idleStates counts the times the window was asked about an idle browser.
func idleStates(out *emitted) int {
	n := 0
	for _, st := range out.states() {
		if st.Idle {
			n++
		}
	}
	return n
}

func TestOpenRequiresOwner(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("", "https://example.com"); !errors.Is(err, errNoOwner) {
		t.Fatalf("Open with no owner: %v", err)
	}
	if _, err := s.OpenVisible(""); !errors.Is(err, errNoOwner) {
		t.Fatalf("OpenVisible with no owner: %v", err)
	}
}

func TestNavigateUpdatesHandle(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("s", "https://a.example"); err != nil {
		t.Fatal(err)
	}
	h, err := s.Navigate("s", "https://b.example")
	if err != nil {
		t.Fatal(err)
	}
	if h.URL != "https://b.example" {
		t.Fatalf("handle url = %q", h.URL)
	}
}

func TestShotScaleCapsTheLongSideAt1280(t *testing.T) {
	cases := []struct {
		w, h int
		want float64
	}{{800, 600, 1}, {1280, 720, 1}, {2560, 1000, 0.5}, {1000, 2560, 0.5}, {0, 0, 1}}
	for _, c := range cases {
		if got := shotScale(c.w, c.h); got != c.want {
			t.Errorf("shotScale(%d, %d) = %g, want %g", c.w, c.h, got, c.want)
		}
	}
}

func TestScreenshotWritesTheAskedPath(t *testing.T) {
	s := testService(t, &fakeLauncher{})
	if _, err := s.Open("s", ""); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "shot.png")
	got, err := s.Screenshot("s", dest)
	if err != nil {
		t.Fatal(err)
	}
	if got != dest {
		t.Fatalf("path = %q, want %q", got, dest)
	}
}

func TestFailedInfoDropsTheBrowser(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	launch.pages[0].infoErr = errors.New("chrome gone")
	launch.pages[0].dead = true
	if _, err := s.Info("s", ""); err == nil {
		t.Fatal("Info succeeded on a dead page")
	}
	list, _ := s.List("s")
	if len(list) != 0 {
		t.Fatal("dead page was not dropped")
	}
}

func TestOpenKeepsALiveBrowserWhenReuseNavigateFails(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", "https://a.example"); err != nil {
		t.Fatal(err)
	}
	launch.pages[0].navErr = errors.New("net::ERR_NAME_NOT_RESOLVED")
	if _, err := s.Open("s", "https://b.example"); err == nil {
		t.Fatal("Open reported success for a navigation that failed")
	}
	if launch.pages[0].closed {
		t.Fatal("a failed navigation closed a browser whose page is alive")
	}
}

func TestOpenReplacesABrowserWhosePageDied(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", "https://a.example"); err != nil {
		t.Fatal(err)
	}
	launch.pages[0].dead = true
	if _, err := s.Open("s", "https://b.example"); err != nil {
		t.Fatal(err)
	}
	if len(launch.pages) != 2 || launch.pages[1].url != "https://b.example" {
		t.Fatalf("pages %d: a dead page should be replaced by a fresh one at the new URL", len(launch.pages))
	}
}

func TestLaunchFailureLeavesNoBrowser(t *testing.T) {
	s := newService(func(bool, float64, string) (Page, error) {
		return nil, errors.New("no lich-browser")
	}, func(string, string) (string, error) {
		return t.TempDir(), nil
	}, time.Now, time.Minute)
	t.Cleanup(func() { _ = s.Cleanup() })
	if _, err := s.Open("s", "https://example.com"); err == nil {
		t.Fatal("Open succeeded without a launcher")
	}
	list, _ := s.List("s")
	if len(list) != 0 {
		t.Fatal("a failed launch left a handle")
	}
}

func TestCloseByHandleID(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	h, err := s.Open("s", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(h.ID); err != nil {
		t.Fatal(err)
	}
	if !launch.pages[0].closed {
		t.Fatal("Close(id) left the page open")
	}
}

func TestInfoReturnsPageInfoWithoutDroppingTheBrowser(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	launch.pages[0].title = "Example"
	launch.pages[0].info = PageInfo{Title: "Example", Text: "hello", Interactive: []Interactive{{Tag: "a", Text: "Home"}}}
	info, err := s.Info("s", "")
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "Example" || info.Text != "hello" {
		t.Fatalf("info = %+v", info)
	}
	list, _ := s.List("s")
	if len(list) != 1 {
		t.Fatal("Info dropped the browser")
	}
}

func TestIdleReaperKeepsHeadedWindow(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)

	if _, err := s.OpenVisible("s"); err != nil {
		t.Fatal(err)
	}
	later := time.Date(2026, 8, 16, 13, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return later }
	s.Reap()
	if launch.pages[0].closed {
		t.Fatal("reaper closed a window a person may be using; only the card closes it")
	}
}

func TestLaunchDoesNotHoldOtherSessions(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{})
	var once sync.Once
	launch := &fakeLauncher{}
	launch.gate = func() {
		first := false
		once.Do(func() { first = true })
		if first {
			close(entered)
			<-release
		}
	}
	s := testService(t, launch)

	slow := make(chan error, 1)
	go func() {
		_, err := s.Open("slow", "https://example.com")
		slow <- err
	}()
	<-entered

	done := make(chan error, 1)
	go func() {
		_, err := s.List("other")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("one session's launch held every other session's browser call")
	}
	close(release)
	if err := <-slow; err != nil {
		t.Fatal(err)
	}
}

func TestAFailedAgentActionKeepsALiveBrowser(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	launch.pages[0].clickErr = errors.New("no element matches that target")
	idx := 9
	if err := s.Click("s", Target{Index: &idx}); err == nil {
		t.Fatal("a click that missed its target reported success")
	}
	if launch.pages[0].closed {
		t.Fatal("a click that missed its target closed the browser")
	}
	if list, _ := s.List("s"); len(list) != 1 {
		t.Fatal("the browser left the list after a missed click")
	}
}

func TestPointActionsCarryTheLastScreenshotsViewport(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", ""); err != nil {
		t.Fatal(err)
	}
	p := launch.pages[0]
	p.shotSize = [2]int{800, 600}
	if _, err := s.Screenshot("s", ""); err != nil {
		t.Fatal(err)
	}
	x, y := 10.0, 20.0
	at := Target{X: &x, Y: &y}
	if err := s.Click("s", at); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("s", "hi", false, at); err != nil {
		t.Fatal(err)
	}
	if err := s.Press("s", "Enter", at); err != nil {
		t.Fatal(err)
	}
	if len(p.clicks) != 3 {
		t.Fatalf("clicks = %d, want 3", len(p.clicks))
	}
	for i, c := range p.clicks {
		if c.shotW != 800 || c.shotH != 600 {
			t.Fatalf("click %d read off %dx%d, want the screenshot's 800x600", i, c.shotW, c.shotH)
		}
	}
}

// Where lich-browser does not run there is no browser: the agent's tools and
// the pane fail with why, and nothing is left behind.
func TestWithNoLichBrowserEveryPageFailsWithWhy(t *testing.T) {
	why := errors.New("no browser: lich-browser draws its pages on a display")
	s := newService(noBrowser(why), func(string, string) (string, error) {
		return t.TempDir(), nil
	}, time.Now, time.Minute)
	t.Cleanup(func() { _ = s.Cleanup() })
	for name, open := range map[string]func() (Handle, error){
		"open":         func() (Handle, error) { return s.Open("s", "https://example.com") },
		"open visible": func() (Handle, error) { return s.OpenVisible("s") },
		"attach":       func() (Handle, error) { return s.Attach("s", Viewport{W: 800, H: 600, Scale: 1}) },
	} {
		if _, err := open(); !errors.Is(err, why) {
			t.Errorf("%s: %v, want %v", name, err, why)
		}
	}
	if list, _ := s.List("s"); len(list) != 0 {
		t.Fatalf("no browser left %v", list)
	}
}
