package markdown

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// copyRig lays a body out, as a window does each frame, on a router the
// pointer is fed to.
type copyRig struct {
	t      *testing.T
	cache  Cache
	src    string
	router input.Router
	ops    op.Ops
	now    time.Time
}

func (r *copyRig) frame() {
	r.ops.Reset()
	gtx := layout.Context{Ops: &r.ops, Now: r.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(400, 300)}, Source: r.router.Source()}
	r.cache.Layout(gtx, markdownTheme(), "k", r.src, nil)
	r.router.Frame(&r.ops)
}

func (r *copyRig) pointer(kind pointer.Kind, at f32.Point) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: at}
	if kind == pointer.Press {
		ev.Buttons = pointer.ButtonPrimary
	}
	r.router.Queue(ev)
	r.frame()
}

func (r *copyRig) button() *codePanel {
	var found *codePanel
	eachPanel(r.cache["k"].blocks, func(b *markdownBlock) { found = b.copy })
	return found
}

// buttonAt is the middle of the copy button of a panel 400px wide.
func buttonAt() f32.Point {
	side, pad := float32(codeCopySide), float32(codePanelPad)
	return f32.Pt(400-pad-side/2, pad+side/2)
}

func TestACodeBlocksCopyButtonCopiesItsCodeAsWrittenAndShowsACheckForASecondAndAHalf(t *testing.T) {
	r := &copyRig{t: t, cache: Cache{}, src: "```go\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```\n", now: time.Unix(1, 0)}
	r.frame()
	r.pointer(pointer.Move, buttonAt())
	if !r.button().hovered {
		t.Fatal("the pointer over the code block does not show its copy button")
	}
	r.pointer(pointer.Press, buttonAt())
	r.pointer(pointer.Release, buttonAt())
	_, data, ok := r.router.WriteClipboard()
	if !ok {
		t.Fatal("nothing was put on the clipboard")
	}
	if got, want := string(data), "func main() {\n\tfmt.Println(\"hi\")\n}"; got != want {
		t.Errorf("copied %q, want the block's code as written, %q", got, want)
	}
	c := r.button()
	if !c.done(r.now) {
		t.Fatal("no check right after copying")
	}
	r.now = r.now.Add(time.Second)
	r.frame()
	if !c.done(r.now) {
		t.Error("the check is gone before a second and a half")
	}
	r.now = r.now.Add(time.Second)
	r.frame()
	if c.done(r.now) {
		t.Error("the check stayed past a second and a half")
	}
}

func TestACodeBlocksCopyStateSurvivesTheBodyGrowing(t *testing.T) {
	r := &copyRig{t: t, cache: Cache{}, src: "```go\nx := 1\n```\n\nstreaming", now: time.Unix(1, 0)}
	r.frame()
	r.pointer(pointer.Move, buttonAt())
	before := r.button()
	r.src += " more text"
	r.frame()
	if after := r.button(); after != before || !after.hovered {
		t.Error("a new render of the body lost the code block's hover")
	}
}

func TestTheCopyButtonsRoomHoldsNoTextOfALongFirstLine(t *testing.T) {
	th := markdownTheme()
	img, gtx := nestedPixels(t, "```\n"+strings.Repeat("abcdefghij ", 40)+"\n```")
	side, pad := gtx.Dp(codeCopySide), gtx.Dp(codePanelPad)
	room := image.Rect(img.Bounds().Dx()-pad-side, pad, img.Bounds().Dx()-pad, pad+side)
	fill := codeFill(th)
	for y := room.Min.Y; y < room.Max.Y; y++ {
		for x := room.Min.X; x < room.Max.X; x++ {
			if p := img.RGBAAt(x, y); p.R != fill.R || p.G != fill.G || p.B != fill.B {
				t.Fatalf("pixel (%d,%d) in the copy button's room is %v, want the panel's fill %v: text runs under the button", x, y, p, fill)
			}
		}
	}
}

func (r *copyRig) drag(from, to f32.Point) {
	r.pointer(pointer.Press, from)
	for _, at := range []f32.Point{from.Add(to.Sub(from).Mul(0.1)), to} {
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		r.frame()
	}
	r.pointer(pointer.Release, to)
	r.frame()
}

func TestDraggingAFoldedBlocksBarReachesItsLastLine(t *testing.T) {
	r := &copyRig{t: t, cache: Cache{}, src: numberedCode(codeShown + 400)}
	r.frame()
	r.frame()
	code := r.button()
	r.drag(f32.Pt(394, 20), f32.Pt(394, 299))
	r.drag(f32.Pt(394, 290), f32.Pt(394, 2000))
	end := code.offset
	code.offset = 1 << 30
	r.frame()
	if end == 0 || end < code.offset-1 {
		t.Errorf("dragged past the foot it is %d down, want %d", end, code.offset)
	}
}

func TestDraggingATablesBarReachesItsLastColumn(t *testing.T) {
	word := strings.Repeat("w", 60)
	th := markdownTheme()
	table := renderBlocks(th, "| "+word+" | "+word+" |\n|---|---|\n| a | b |")[0].table
	var router input.Router
	var ops op.Ops
	frame := func() (height int) {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(400, 300)}, Source: router.Source()}
		height = table.layout(gtx, th, Links{}).Size.Y
		router.Frame(&ops)
		return height
	}
	y := float32(frame() - 4)
	for _, x := range []float32{20, 40, 399} {
		kind := pointer.Move
		if x == 20 {
			kind = pointer.Press
		}
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
		frame()
	}
	end := table.offset
	table.offset = 1 << 30
	frame()
	if end == 0 || end < table.offset-1 {
		t.Errorf("dragged past the end it is %d along, want %d", end, table.offset)
	}
}
