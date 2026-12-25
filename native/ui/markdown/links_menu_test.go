package markdown

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// menuAsk lays a narrow body with one long link, so its name wraps, and notes
// where its menu was asked for.
type menuAsk struct {
	router input.Router
	ops    op.Ops
	cache  Cache
	theme  *ui.Theme
	src    string
	asked  image.Rectangle
	open   bool
}

var menuAskSize = image.Pt(200, 200)

func newMenuAsk() *menuAsk {
	return &menuAsk{cache: Cache{}, theme: markdownTheme(), src: "[alpha beta gamma delta epsilon zeta eta theta iota](https://x.dev/)"}
}

func (m *menuAsk) frame() {
	m.ops.Reset()
	gtx := layout.Context{Ops: &m.ops, Now: time.Unix(1, 0), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: menuAskSize}, Source: m.router.Source()}
	paint.Fill(&m.ops, m.theme.Background)
	m.cache.LayoutLinks(gtx, m.theme, "k", m.src, Links{Open: func(string) {}, Menu: func(_ string, at image.Rectangle) func() bool {
		m.asked, m.open = at, true
		return func() bool { return m.open }
	}})
	m.router.Frame(&m.ops)
}

func (m *menuAsk) rightClick(at image.Point) {
	m.frame()
	p := f32.Pt(float32(at.X), float32(at.Y))
	m.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
	m.frame()
	m.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: p},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
	m.frame()
}

// The menu is asked for under the line of the name that was pressed, not under
// the pointer nor under another line of it.
func TestAWrappedNamesMenuIsAskedAtTheLinePressed(t *testing.T) {
	line := 0
	for _, at := range []image.Point{{40, 8}, {40, 30}} {
		m := newMenuAsk()
		m.rightClick(at)
		if !at.In(m.asked) || m.asked.Dy() > 30 {
			t.Fatalf("pressed %v, asked at %v", at, m.asked)
		}
		if m.asked.Min.Y < line {
			t.Errorf("the second line's menu was asked at %v", m.asked)
		}
		line = m.asked.Max.Y - 2
	}
}

// The name stays lit while its menu is open, the pointer gone and the body
// still being written, and goes dark when it closes.
func TestANameStaysLitWhileItsMenuIsOpen(t *testing.T) {
	win, err := headless.NewWindow(menuAskSize.X, menuAskSize.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	m := newMenuAsk()
	lit := func() bool {
		m.frame()
		if err := win.Frame(&m.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: menuAskSize})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		// just inside the first line's top, over its letters, where only a
		// fill paints
		got, want := img.RGBAAt(40, 1), codeFill(m.theme)
		return got.R == want.R && got.G == want.G && got.B == want.B
	}
	if lit() {
		t.Fatal("lit before any pointer")
	}
	m.rightClick(image.Pt(40, 8))
	m.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(190, 190)})
	if !lit() {
		t.Error("dark with its menu open")
	}
	m.src += " and more"
	if !lit() {
		t.Error("dark once the body grew")
	}
	m.open = false
	if lit() {
		t.Error("still lit with the menu closed")
	}
}
