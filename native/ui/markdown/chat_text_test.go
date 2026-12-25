package markdown

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// chatCell is the n-th cell of src, laid out width px wide at scale.
func chatCell(t *testing.T, th *ui.Theme, src string, l Links, n, width int, scale float32) (*markdownCell, []runeBox) {
	t.Helper()
	cache := Cache{}
	gtx, _ := markdownFrame(4000)
	gtx.Constraints.Max.X, gtx.Metric = width, unit.Metric{PxPerDp: scale, PxPerSp: scale}
	cache.LayoutLinks(gtx, th, "k", src, l)
	c := cache["k"].cells[n]
	return c, c.geometry(c.laidContext(gtx), th.Shaper).boxes
}

// runesBefore is the runes of the cell's spans before span i.
func runesBefore(c *markdownCell, i int) (at int) {
	for _, s := range c.spans[:i] {
		at += utf8.RuneCountInString(s.Content)
	}
	return at
}

func TestInlineCodeHasFourOfGroundEachSideInAnyFontAtThirteen(t *testing.T) {
	for _, mono := range []font.Typeface{"Go Mono", "Go"} {
		for _, scale := range []float32{1, 1.5, 2} {
			th := markdownTheme()
			th.Mono = mono
			c, boxes := chatCell(t, th, "a `word` b", Links{}, 0, 600, scale)
			code := -1
			for i, s := range c.spans {
				if s.Content == "word" {
					code = i
				}
			}
			if code < 0 || c.spans[code].Size != 13 {
				t.Fatalf("code span %d of %v: want it at 13", code, c.spans)
			}
			from := runesBefore(c, code)
			ground := c.codeGrounds(boxes)
			if len(ground) != 1 {
				t.Fatalf("%d grounds", len(ground))
			}
			want := 4 * float64(scale)
			left, right := float64(boxes[from].x0-ground[0].Min.X), float64(ground[0].Max.X-boxes[from+3].x1)
			if math.Abs(left-want) > 1 || math.Abs(right-want) > 1 {
				t.Errorf("%s at %gx: %g left and %g right of the code, want %g", mono, scale, left, right, want)
			}
			if got := c.visibleText(0, len([]rune(c.cellText()))); got != "a word b" {
				t.Errorf("a copy gives %q", got)
			}
		}
	}
}

func TestAnotherRepositorysAddressReadsAsItsNumber(t *testing.T) {
	const url = "https://github.com/gioui/gio/pull/1489"
	root := new(ui.Root)
	home := func(repo string, known bool) *Refs {
		return &Refs{Look: func(int) (RefMark, bool) { return RefMark{}, false }, Home: func() (string, bool) { return repo, known }}
	}
	for name, tc := range map[string]struct {
		src, want string
		l         Links
	}{
		"other repository":   {url, "gioui/gio #1489", Links{Root: root, Refs: home("lichdotdev/lich", true)}},
		"an issue":           {"https://www.github.com/a/b/issues/7/", "a/b #7", Links{Root: root}},
		"its own":            {url, "github.com/gioui/gio/pull/1489", Links{Root: root, Refs: home("Gioui/Gio", true)}},
		"not yet read":       {url, "github.com/gioui/gio/pull/1489", Links{Root: root, Refs: home("", false)}},
		"no tooltip":         {url, "github.com/gioui/gio/pull/1489", Links{}},
		"a comment on it":    {url + "#issuecomment-1", "github.com/gioui/gio/pull/1489#issuecomment-1", Links{Root: root}},
		"with its own words": {"[the fix](" + url + ")", "the fix", Links{Root: root}},
		"written in code":    {"[`" + url + "`](" + url + ")", "gioui/gio #1489", Links{Root: root}},
	} {
		c := Cache{}.text(markdownTheme(), "k", tc.src, tc.l, inlineLook).cells[0]
		var drawn strings.Builder
		for i, s := range c.spans {
			drawn.WriteString(drawnText(s, c.decor[i]))
		}
		if drawn.String() != tc.want {
			t.Errorf("%s: reads %q, want %q", name, drawn.String(), tc.want)
		}
		if tc.want == "gioui/gio #1489" && name == "other repository" {
			if got := c.visibleText(0, len([]rune(c.cellText()))); got != url {
				t.Errorf("a copy gives %q, want the address", got)
			}
			if got := c.wholeAddress(c.decor[0], tc.l); got != url {
				t.Errorf("the tooltip says %q", got)
			}
		}
	}
}

func TestHeadingsAndListItemsKeepTheirRoom(t *testing.T) {
	blocks := renderBlocks(markdownTheme(), "text\n\n## Head\n\ntext")
	if above, below := inlineLook.gapBefore(blocks, 1), inlineLook.gapBefore(blocks, 2); ui.Space(above) != 24 || ui.Space(below) != 8 {
		t.Errorf("%v over and %v under a heading, want 24 and 8", ui.Space(above), ui.Space(below))
	}
	height := func(src string) int {
		gtx, _ := markdownFrame(4000)
		return Cache{}.LayoutLinks(gtx, markdownTheme(), "k", src, Links{}).Size.Y
	}
	line := height("- one")
	for name, src := range map[string]string{"siblings": "- one\n- two", "nested": "- one\n  - two"} {
		if got := height(src) - 2*line; got != 4 {
			t.Errorf("%s items are %d apart, want 4", name, got)
		}
	}
}

func TestATableHasNoBoxAMutedHeaderAndItsColumnsAligned(t *testing.T) {
	th := markdownTheme()
	const src = "| Name | Room | Mid |\n|:--|--:|:-:|\n| a long name | 1 | 2 |"
	cache := Cache{}
	gtx, _ := markdownFrame(400)
	dims := cache.LayoutLinks(gtx, th, "k", src, Links{})
	cells := cache["k"].cells
	table := cells[0].table
	// two rows of 32 and the hairline between them: no border over or under
	if dims.Size.Y != 65 {
		t.Errorf("table is %d tall, want 65", dims.Size.Y)
	}
	if head := cells[0].spans[0]; head.Size != 13 || head.Color != th.MutedForeground {
		t.Errorf("header at %v in %v, want 13 and muted", head.Size, head.Color)
	}
	for i, cell := range cells[3:] {
		boxes := cell.geometry(cell.laidContext(gtx), th.Shaper).boxes
		width := cell.laid.constraints.Max.X
		left, right := boxes[0].x0, width-boxes[len(boxes)-1].x1
		switch i {
		case 0:
			if left != 0 {
				t.Errorf("a left column starts at %d", left)
			}
		case 1:
			if right > 1 || left == 0 {
				t.Errorf("a right column has %d left and %d right", left, right)
			}
		case 2:
			if abs(left-right) > 1 {
				t.Errorf("a centred column has %d left and %d right", left, right)
			}
		}
	}
	if table.natural[0] <= table.natural[2] {
		t.Errorf("natural widths %v", table.natural)
	}
}

func TestCodeOfANamedLanguageScrollsAndOtherCodeWraps(t *testing.T) {
	long := strings.Repeat("word ", 60)
	height := func(src string) int {
		gtx, _ := markdownFrame(4000)
		return Cache{}.LayoutLinks(gtx, markdownTheme(), "k", src, Links{}).Size.Y
	}
	one := height("```go\nshort\n```")
	// the bar's gap, the bar and the room under it, less the padding they replace
	if got := height("```go\n" + long + "\n```"); got-one <= 0 || got-one > 12 {
		t.Errorf("a long line of go is %d over one line's %d, want only the bar's room", got-one, one)
	}
	if got := height("```\n" + long + "\n```"); got-one < 3*18 {
		t.Errorf("a long line with no language is %d tall, want it wrapped", got)
	}
}

// The wheel turned down over a block that scrolls sideways goes to the
// conversation; turned sideways, it moves the code.
func TestTheWheelOverScrollingCodeScrollsTheConversation(t *testing.T) {
	r := newSelectRig(t, "```go\n"+strings.Repeat("word ", 60)+"\n```")
	var outer gesture.Scroll
	got := 0
	frame := func() {
		ops := new(op.Ops)
		gtx := r.gtx(ops)
		got += outer.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical, pointer.ScrollRange{}, pointer.ScrollRange{Min: -1000, Max: 1000})
		area := clip.Rect{Max: image.Pt(selectWidth, 400)}.Push(ops)
		outer.Add(ops)
		r.cache.LayoutLinks(gtx, r.th(), "k", r.src, Links{})
		area.Pop()
		r.router.Frame(ops)
	}
	var panel *codePanel
	wheel := func(x, y float32) {
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(40, 20), Scroll: f32.Pt(x, y), Time: time.Second})
		frame()
		frame()
	}
	frame()
	frame()
	panel = r.cache["k"].blocks[0].copy
	wheel(0, 30)
	if got == 0 || panel.x != 0 {
		t.Errorf("a wheel down gave the conversation %d and the code %d", got, panel.x)
	}
	wheel(50, 0)
	if panel.x != 50 {
		t.Errorf("a wheel across moved the code %d, want 50", panel.x)
	}
	// a drag over the scrolled line selects what is under the pointer
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(20, 20), Time: 2 * time.Second})
	frame()
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(120, 20), Time: 3 * time.Second})
	frame()
	frame()
	c := r.cache["k"].cells[0]
	from, to := c.sel.span()
	if from < 5 || to <= from {
		t.Errorf("runes %d to %d selected, want ones past the start", from, to)
	}
}

func TestStruckTextIsDrawnStruck(t *testing.T) {
	th := markdownTheme()
	c := Cache{}.text(th, "k", "`x` ~~five spaces~~ are gone.", Links{}, inlineLook).cells[0]
	struck := ""
	for i, s := range c.spans {
		if c.decor[i].struck {
			struck += s.Content
			if s.Color != th.MutedForeground {
				t.Errorf("struck text in %v, want muted", s.Color)
			}
		}
	}
	if struck != "five spaces" || c.visibleText(0, len([]rune(c.cellText()))) != "x five spaces are gone." {
		t.Errorf("struck %q in %q", struck, c.cellText())
	}
	// the line is paint of its own: without it the decoration draws nothing
	ink := func(struck bool) int {
		cell := *c
		cell.decor = append([]decoration(nil), c.decor...)
		for i := range cell.decor {
			cell.decor[i].struck = cell.decor[i].struck && struck
		}
		metric := unit.Metric{PxPerDp: 1, PxPerSp: 1}
		return inkRight(t, metric, func(gtx C) {
			gtx.Constraints = layout.Constraints{Max: image.Pt(800, 120)}
			cell.decorate(gtx, th, Links{})
		})
	}
	if ink(true) <= ink(false) {
		t.Error("no line through the struck text")
	}
}

func TestACommentOverANarrowCellKeepsItsOwnWidth(t *testing.T) {
	r := newSelectRig(t, "| a | b |\n|---|---|\n| c | d |")
	room := 0
	frame := func() {
		ops := new(op.Ops)
		r.cache.LayoutLinks(r.gtx(ops), r.th(), "k", r.src, Links{Comment: func(gtx C, _ Passage) D {
			room = gtx.Constraints.Max.X
			return D{Size: image.Pt(80, 20)}
		}})
		r.router.Frame(ops)
	}
	frame()
	c := r.cache["k"].cells[0]
	c.sel.anchor, c.sel.caret = 0, 1
	frame()
	if room < selectWidth {
		t.Errorf("the control was given %d px", room)
	}
}
