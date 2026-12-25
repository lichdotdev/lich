package main

import (
	"fmt"
	"image"
	"log"
	"strconv"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/glyphs"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/diffview"
)

// chatDiffShown is the rows an open edit shows before its "Show N more lines",
// so one long write does not push the conversation out of the viewport.
const chatDiffShown = 20

// chatEditDiff is an open edit's diff drawn as the Review panel draws one: a
// view per file the call changed, built again when the diff or the code font
// changes.
type chatEditDiff struct {
	key   string
	files []chatDiffFile
	fail  bool
	more  ui.Clickable
	whole bool
	// conversation draws it under a chat's edit: one column of numbers and no
	// separator over the first hunk. unplaced there hides the column, cellW
	// wide a character: the numbers are not the file's.
	conversation, unplaced bool
	cellW                  int
	// scroll, bar and offset move a folded diff's rows.
	scroll gesture.Scroll
	bar    widget.Scrollbar
	offset int
}

type chatDiffFile struct {
	rows int
	// lead is the separator row over a first hunk that starts past the file's
	// top.
	lead int
	// digits is how wide the widest line number is.
	digits int
	patch  godemirror.FilePatch
	view   *diffview.View
	blocks diffview.Blocks
}

// chatDiffText is a chat's open diff's size, a command's and its output's.
const chatDiffText = ui.TextXS

// chatDiffCells measures the code font's rows, which a diff view is as tall
// as; family names the font it was built for.
type chatDiffCells struct {
	family string
	cells  *glyphs.Rasterizer
}

func (c *chatDiffCells) height(gtx C, family string, size unit.Sp) (int, error) {
	if c.cells == nil || c.family != family {
		cells, err := glyphs.New(family)
		if err != nil {
			return 0, err
		}
		c.cells, c.family = cells, family
	}
	if _, err := c.cells.SetSize(float64(gtx.Sp(size))); err != nil {
		return 0, err
	}
	return c.cells.CellH(), nil
}

func (d *chatEditDiff) build(diff, family string, size unit.Sp) {
	key := fmt.Sprintf("%s\x00%v\x00%s", family, size, diff)
	if d.key == key {
		return
	}
	d.key, d.files, d.fail = key, nil, false
	files, err := parsePatchFiles(gitPatch(diff))
	if err != nil {
		d.fail = true
		log.Printf("chat diff: %v", err)
		return
	}
	for _, f := range files {
		patch, err := f.filePatch()
		if err != nil {
			d.fail = true
			log.Printf("chat diff %s: %v", f.path, err)
			return
		}
		view, err := diffview.New(family, size, diffview.Options{Buttons: diffview.NewButtons(reviewDiffLabels), Gutter: d.gutter()})
		if err != nil {
			d.fail = true
			log.Printf("chat diff %s: %v", f.path, err)
			return
		}
		lead := 0
		if len(f.hunks) > 0 {
			if _, _, gap := gapBefore(nil, f.hunks[0]); gap {
				lead = 1
			}
		}
		d.files = append(d.files, chatDiffFile{
			rows: diffRows(f, false, nil), lead: lead, digits: labelDigits(f.hunks), patch: patch, view: view,
		})
	}
}

func (d *chatEditDiff) gutter() godemirror.UnifiedGutter {
	if d.conversation {
		return godemirror.OneColumnGutter
	}
	return godemirror.TwoColumnGutter
}

// labelDigits is how many digits the widest number of a one-column gutter has:
// a removed line's in the old file, any other's in the new.
func labelDigits(hunks []patchHunk) int {
	widest := 0
	for _, h := range hunks {
		oldAt, newAt := h.oldStart, h.newStart
		for _, line := range h.lines {
			switch {
			case strings.HasPrefix(line, "-"):
				widest = max(widest, oldAt)
				oldAt++
			case strings.HasPrefix(line, "+"):
				widest = max(widest, newAt)
				newAt++
			case !strings.HasPrefix(line, `\`):
				widest = max(widest, newAt)
				oldAt, newAt = oldAt+1, newAt+1
			}
		}
	}
	return len(strconv.Itoa(widest))
}

// layout draws the files' diffs one under the other, chatDiffShown rows of
// them, the rest a scroll away, until the way to the rest under them is
// clicked.
func (d *chatEditDiff) layout(gtx C, th *ui.Theme, code godemirror.Theme, cell int) D {
	if d.more.Clicked(gtx) {
		d.whole = true
	}
	total := 0
	files := make([]layout.FlexChild, 0, len(d.files))
	for i := range d.files {
		f := &d.files[i]
		rows, lead := f.rows, 0
		if d.conversation {
			rows, lead = f.rows-f.lead, f.lead
		}
		total += rows
		if rows > 0 {
			files = append(files, layout.Rigid(func(gtx C) D {
				cut := image.Pt(0, lead*cell)
				if d.unplaced {
					cut.X = (f.digits + gutterCellsCut) * d.cellW
				}
				return f.layoutCut(gtx, th, code, rows*cell, cut)
			}))
		}
	}
	body := func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, files...) }
	children := []layout.FlexChild{layout.Rigid(body)}
	if hidden := total - chatDiffShown; !d.whole && hidden > 0 {
		children = []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return d.layoutFolded(gtx, th, body, total*cell, chatDiffShown*cell) }),
			layout.Rigid(func(gtx C) D { return chatDiffMore(gtx, th, &d.more, hidden) }),
		}
	}
	// The code view is drawn on th.Surface; the room around it takes the same
	// color.
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			r := gtx.Dp(ui.RadiusLG)
			paint.FillShape(gtx.Ops, th.Surface, clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, r).Op(gtx.Ops))
			return D{Size: gtx.Constraints.Min}
		},
		func(gtx C) D {
			return layout.Inset{Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
}

// layoutFolded draws body, total px tall, behind a window of shown px that
// the wheel or the bar over its right edge moves. The wheel only takes what
// the window can still scroll, so the rest of a turn of it scrolls the
// conversation.
func (d *chatEditDiff) layoutFolded(gtx C, th *ui.Theme, body layout.Widget, total, shown int) D {
	d.offset += d.scroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
		pointer.ScrollRange{}, pointer.ScrollRange{Min: -d.offset, Max: total - shown - d.offset})
	d.offset = min(max(d.offset, 0), total-shown)
	size := image.Pt(gtx.Constraints.Max.X, shown)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	d.scroll.Add(gtx.Ops)
	shift := op.Offset(image.Pt(0, -d.offset)).Push(gtx.Ops)
	body(gtx)
	shift.Pop()
	area.Pop()
	bar := th.ThinScrollbar(&d.bar)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(gtx.Dp(bar.Width()), shown))
	defer op.Offset(image.Pt(size.X-g.Constraints.Max.X, 0)).Push(gtx.Ops).Pop()
	start := float32(d.offset) / float32(total)
	bar.Layout(g, layout.Vertical, start, start+float32(shown)/float32(total))
	d.offset += int(bar.ScrollDistance() * float32(total))
	return D{Size: size}
}

// gutterCellsCut is what goes with the widest number of godemirror's gutter,
// which keeps two cells beside it: one stays, between the well and the code.
const gutterCellsCut = 1

// layoutCut draws the file's rows, height tall, with cut of them out of view
// at the left and over the top: godemirror has no option to leave out its
// numbers or the separator over a first hunk.
func (f *chatDiffFile) layoutCut(gtx C, th *ui.Theme, code godemirror.Theme, height int, cut image.Point) D {
	width := gtx.Constraints.Max.X
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(-cut.X, -cut.Y)).Push(gtx.Ops).Pop()
	gtx.Constraints.Max.X = width + cut.X
	f.layout(gtx, th, code, height+cut.Y)
	return D{Size: image.Pt(width, height)}
}

func (f *chatDiffFile) layout(gtx C, th *ui.Theme, code godemirror.Theme, height int) D {
	defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, height)}.Push(gtx.Ops).Pop()
	dims, _, err := f.view.Layout(gtx, diffview.Frame{Theme: th, Code: code, Patch: f.patch, Height: height, Blocks: &f.blocks})
	if err != nil {
		log.Printf("chat diff %s: %v", f.patch.Path, err)
	}
	return D{Size: image.Pt(dims.Size.X, height)}
}

func chatDiffMore(gtx C, th *ui.Theme, c *ui.Clickable, hidden int) D {
	return c.Layout(gtx, func(gtx C) D {
		fg := th.MutedForeground
		if c.Hovered() {
			fg = th.Foreground
		}
		return layout.Inset{Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx,
			th.Text(ui.TextXS, i18n.T("chat.view.moreLines", i18n.Args{"count": hidden})).In(fg).Layout)
	})
}

// gitPatch is diff with git's "diff --git" line over each file, which the
// Review panel's reader splits files by: a provider's diff has none, the
// one git printed for a shell command's files has them already.
func gitPatch(diff string) string {
	if strings.HasPrefix(diff, "diff --git ") {
		return diff
	}
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	var b strings.Builder
	oldLeft, newLeft := 0, 0
	for i, line := range lines {
		switch {
		case oldLeft > 0 || newLeft > 0:
			oldLeft, newLeft = hunkLeft(line, oldLeft, newLeft)
		case strings.HasPrefix(line, "@@"):
			if h, err := parseHunkHead(line); err == nil {
				oldLeft, newLeft = h.oldCount, h.newCount
			}
		case strings.HasPrefix(line, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ "):
			p := pickDiffSide(strings.TrimSpace(line[4:]), strings.TrimSpace(lines[i+1][4:]))
			b.WriteString("diff --git a/" + p + " b/" + p + "\n")
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// hunkLeft is the lines a hunk still has on each side once line is read.
func hunkLeft(line string, oldLeft, newLeft int) (int, int) {
	switch {
	case strings.HasPrefix(line, "+"):
		return oldLeft, newLeft - 1
	case strings.HasPrefix(line, "-"):
		return oldLeft - 1, newLeft
	case strings.HasPrefix(line, `\`):
		return oldLeft, newLeft
	}
	return oldLeft - 1, newLeft - 1
}
