package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

type tabCloseRig struct {
	*frameRig
	p     *browserPaneUI
	st    api.BrowserState
	calls []string
}

// newTabCloseRig is a pane's bar width wide over a backend that records what
// closes and selects, its tabs the ones st holds.
func newTabCloseRig(t *testing.T, width int, tabs ...api.BrowserTab) *tabCloseRig {
	t.Helper()
	f := &tabCloseRig{st: api.BrowserState{Open: true, Tabs: tabs}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var args []api.BrowserTabOptions
		_ = json.Unmarshal(body, &args)
		switch strings.TrimPrefix(r.URL.Path, "/rpc/") {
		case api.BrowserTabNav.Name:
			f.calls = append(f.calls, args[0].Action+" "+args[0].Tab)
		case api.BrowserClose.Name:
			f.calls = append(f.calls, "close browser")
		}
		_, _ = w.Write([]byte("null"))
	}))
	t.Cleanup(srv.Close)
	at, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(at.Port())
	u := &window{browserZoom: defaultZoom, model: newModel(nil, func() {}), client: backend.New(backend.Runtime{Port: port, Token: "tok"})}
	f.p = &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	u.browserPanes = map[string]*browserPaneUI{"s": f.p}
	f.frameRig = newFrameRig(image.Pt(narrowAt+width, 700), func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			head := gtx
			head.Constraints = layout.Exact(image.Pt(width, 44))
			defer op.Offset(image.Pt(narrowAt, 0)).Push(gtx.Ops).Pop()
			u.browserBar(head, f.p, "s", f.st, true)
			return D{Size: gtx.Constraints.Max}
		})
	})
	f.settle(t)
	return f
}

// sent is what the pane asked of the backend since the last read.
func (f *tabCloseRig) sent(t *testing.T) []string {
	t.Helper()
	f.calls = nil
	for c, ok := f.p.queue.next(); ok; c, ok = f.p.queue.next() {
		if err := c.send(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return f.calls
}

func (f *tabCloseRig) wantSent(t *testing.T, want ...string) {
	t.Helper()
	if got := f.sent(t); !slices.Equal(got, want) {
		t.Fatalf("sent %q, want %q", got, want)
	}
}

func (f *tabCloseRig) middleClick(at f32.Point) {
	f.hover(at)
	f.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonTertiary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	f.frames(2)
}

// tab is the middle of tab id on the bar, away from the capsule's ×.
func (f *tabCloseRig) tab(id string) f32.Point { return inPane(middle(f.p.tabs.at[id])) }

func (f *tabCloseRig) menuOn(t *testing.T, at f32.Point) {
	t.Helper()
	f.rightClick(at)
	f.play(30)
	if !f.shows("Close tab") {
		t.Fatalf("a right click opened no menu:\n%s", f.drawn())
	}
}

func (f *tabCloseRig) wantNoAddress(t *testing.T) {
	t.Helper()
	if f.router.Source().Focused(&f.p.url) {
		t.Fatal("the address took the keys")
	}
}

func page(id string, front bool) api.BrowserTab {
	return api.BrowserTab{ID: id, Title: "Page " + id, URL: "https://example.com/" + id, Front: front}
}

func TestARightClickOnATabClosesIt(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		f := newTabCloseRig(t, 700, page("a", true), page("b", false))
		f.menuOn(t, f.tab(id))
		if !f.shows("Close others") {
			t.Fatalf("two tabs, no Close others:\n%s", f.drawn())
		}
		f.wantNoAddress(t)
		f.wantSent(t)
		f.clickMenu(t, "Close tab")
		f.frames(2)
		f.wantSent(t, "close "+id)
		f.wantNoAddress(t)
	}
}

func TestTheOnlyTabsMenuHoldsCloseAloneAndClosesTheBrowser(t *testing.T) {
	f := newTabCloseRig(t, 700, page("a", true))
	f.menuOn(t, f.tab("a"))
	if f.shows("Close others") {
		t.Fatalf("one tab offers Close others:\n%s", f.drawn())
	}
	f.clickMenu(t, "Close tab")
	f.frames(2)
	f.wantSent(t, "close browser")
}

func TestAMiddleClickClosesATab(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		f := newTabCloseRig(t, 700, page("a", true), page("b", false))
		f.middleClick(f.tab(id))
		f.wantSent(t, "close "+id)
		f.wantNoAddress(t)
	}
}

func TestClosingTheLastTabClosesTheBrowser(t *testing.T) {
	f := newTabCloseRig(t, 700, page("a", true))
	f.middleClick(f.tab("a"))
	f.wantSent(t, "close browser")
	f.click(t, inPane(middle(f.p.tabs.closeAt["a"])))
	f.wantSent(t, "close browser")
}

func TestCloseOthersKeepsTheClickedTabAndFrontsIt(t *testing.T) {
	tabs := []api.BrowserTab{page("a", true), page("b", false), page("c", false)}
	f := newTabCloseRig(t, 700, tabs...)
	f.menuOn(t, f.tab("c"))
	f.clickMenu(t, "Close others")
	f.frames(2)
	f.wantSent(t, "select c", "close b", "close a")

	f = newTabCloseRig(t, 700, tabs...)
	f.menuOn(t, f.tab("a"))
	f.clickMenu(t, "Close others")
	f.frames(2)
	f.wantSent(t, "close c", "close b")
}

// devtools is the inspector of the page listed before it, as the engine
// sends it.
func devtools(id string, front bool) api.BrowserTab {
	return api.BrowserTab{ID: id, DevTools: true, Front: front}
}

func TestClosingTheLastPageWithItsDevToolsClosesTheBrowser(t *testing.T) {
	f := newTabCloseRig(t, 700, page("a", false), devtools("d", true))
	f.middleClick(f.tab("a"))
	f.wantSent(t, "close browser")
	f.middleClick(f.tab("d"))
	f.wantSent(t, "close d")
}

func TestCloseOthersNeverClosesTheInspectedPageAlone(t *testing.T) {
	tabs := []api.BrowserTab{page("a", true), devtools("d", false), page("b", false)}
	f := newTabCloseRig(t, 700, tabs...)
	f.menuOn(t, f.tab("d"))
	f.clickMenu(t, "Close others")
	f.frames(2)
	// The inspector cannot outlive its page, so the page stays with it.
	f.wantSent(t, "select d", "close b")

	f = newTabCloseRig(t, 700, tabs...)
	f.menuOn(t, f.tab("a"))
	f.clickMenu(t, "Close others")
	f.frames(2)
	// The inspector goes before its page, which takes it along.
	f.wantSent(t, "close b", "close d")
}

func TestTwoQuickClosesNeverCloseTheBrowser(t *testing.T) {
	f := newTabCloseRig(t, 700, page("a", true), page("b", false))
	a, b := f.tab("a"), f.tab("b")
	f.middleClick(b)
	f.middleClick(a)
	f.wantSent(t, "close b", "close a")
}

func TestTheTabsMenuGoesWithItsTab(t *testing.T) {
	f := newTabCloseRig(t, 700, page("a", true), page("b", false))
	f.menuOn(t, f.tab("b"))
	f.st.Tabs = f.st.Tabs[:1]
	f.frames(2)
	if f.shows("Close tab") {
		t.Fatalf("the menu outlived its tab:\n%s", f.drawn())
	}
}

func TestAMiddleClickClosesATabListedWithNoTile(t *testing.T) {
	for _, c := range []struct {
		width int
		open  func(*tabCloseRig) f32.Point
	}{
		{342, func(f *tabCloseRig) f32.Point { return f.at(t, "6") }},
		{150, func(*tabCloseRig) f32.Point { return dots(150) }},
	} {
		tabs := []api.BrowserTab{page("a", true)}
		for _, id := range []string{"b", "c", "d", "e", "f", "g"} {
			tabs = append(tabs, page(id, false))
		}
		f := newTabCloseRig(t, c.width, tabs...)
		f.click(t, c.open(f))
		f.play(30)
		f.middleClick(f.at(t, "Page g"))
		f.wantSent(t, "close g")
		if !f.shows("Page g") {
			t.Fatalf("%d wide: the list shut on a middle click:\n%s", c.width, f.drawn())
		}
	}
}
