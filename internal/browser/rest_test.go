package browser

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/browserwire"
)

func (p *fakePage) restCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rests
}

func TestOnlyAPageNobodySeesOrUsesRests(t *testing.T) {
	pane := Viewport{W: 800, H: 600, Scale: 1}
	for _, tc := range []struct {
		name  string
		start func(s *Service) error
		// use runs once the page sat unused for longer than restAfter.
		use  func(s *Service) error
		want int
	}{
		{"unused", func(s *Service) error { _, err := s.Open("s", "https://example.com"); return err }, nil, 1},
		{"used by the agent", func(s *Service) error { _, err := s.Open("s", "https://example.com"); return err },
			func(s *Service) error { _, err := s.Info("s", ""); return err }, 0},
		{"shown by a pane", func(s *Service) error { _, err := s.AttachDrawn("s", pane); return err }, nil, 0},
		{"minimized just now", func(s *Service) error { _, err := s.AttachDrawn("s", pane); return err },
			func(s *Service) error { return s.Detach("s") }, 0},
		{"in a window of its own", func(s *Service) error { _, err := s.OpenVisible("s"); return err }, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			launch := &fakeLauncher{}
			s := testService(t, launch)
			if err := tc.start(s); err != nil {
				t.Fatal(err)
			}
			s.restUnseen()
			if got := launch.pages[0].restCount(); got != 0 {
				t.Fatalf("a page just opened was put to rest %d times", got)
			}
			later := s.now().Add(restAfter + time.Second)
			s.now = func() time.Time { return later }
			if tc.use != nil {
				if err := tc.use(s); err != nil {
					t.Fatal(err)
				}
			}
			s.restUnseen()
			if got := launch.pages[0].restCount(); got != tc.want {
				t.Fatalf("put to rest %d times, want %d", got, tc.want)
			}
		})
	}
}

// TestAPageDoesNotRestUnderACallStillRunning proves a call counts as a use
// from its start: one that waits on the page would wait on a page at rest.
func TestAPageDoesNotRestUnderACallStillRunning(t *testing.T) {
	launch := &fakeLauncher{}
	s := testService(t, launch)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	later := s.now().Add(restAfter + time.Second)
	s.now = func() time.Time { return later }
	p := launch.pages[0]
	p.onClick = s.restUnseen
	if err := s.Click("s", Target{Selector: "a"}); err != nil {
		t.Fatal(err)
	}
	if got := p.restCount(); got != 0 {
		t.Fatalf("put to rest %d times during a click", got)
	}
}

func TestRestGoesOnlyToALichBrowserThatRests(t *testing.T) {
	for _, rests := range []bool{true, false} {
		f := newFakeLichBrowser(t)
		f.rests = rests
		s, _ := wkService(t, f)
		if _, err := s.Open("s", "https://example.com"); err != nil {
			t.Fatal(err)
		}
		later := s.now().Add(restAfter + time.Second)
		s.now = func() time.Time { return later }
		s.restUnseen()
		if got := len(f.called(browserwire.Rest)) == 1; got != rests {
			t.Errorf("rests %v: the page was told to rest: %v", rests, got)
		}
	}
}
