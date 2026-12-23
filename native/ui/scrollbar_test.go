package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
)

// barRig is a list or a textarea scrolling lines of text in a box 300 wide.
type barRig struct {
	motionRig
	theme  *Theme
	height int
	lines  int
	list   *widget.List
	editor *widget.Editor
	bar    *widget.Scrollbar
}

func barList(height, lines int) *barRig {
	list := &widget.List{Axis: layout.Vertical}
	return &barRig{theme: testTheme(), height: height, lines: lines, list: list, bar: &list.Scrollbar}
}

func barText(height, lines int) *barRig {
	r := &barRig{theme: testTheme(), height: height, lines: lines, editor: new(widget.Editor), bar: new(widget.Scrollbar)}
	r.editor.SetText(strings.TrimSuffix(strings.Repeat("line\n", lines), "\n"))
	return r
}

const barRigLine = 16

func (r *barRig) frame() {
	r.motionRig.frame(func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(300, r.height))
		if r.editor != nil {
			ta := r.theme.Textarea(r.editor, "")
			ta.Scrollbar = r.bar
			return ta.Layout(gtx)
		}
		return r.theme.ThinScrollArea(r.list).Layout(gtx, 1, func(gtx C, _ int) D {
			return D{Size: image.Pt(gtx.Constraints.Max.X, r.lines*barRigLine)}
		})
	})
}

func (r *barRig) offset() int {
	if r.editor != nil {
		return r.editor.ScrollOff().Y
	}
	return r.list.Position.Offset
}

func (r *barRig) end() int {
	if r.editor != nil {
		return r.editor.ScrollBounds().Max.Y
	}
	return r.lines*barRigLine - r.height
}

const barX = 295

func (r *barRig) mouse(kind pointer.Kind, y int) {
	e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: pt(image.Pt(barX, y))}
	if kind != pointer.Release && kind != pointer.Move {
		e.Buttons = pointer.ButtonPrimary
	}
	r.router.Queue(e)
	r.frame()
}

// thumb is where the thumb answers the pointer, top and bottom.
func (r *barRig) thumb() (top, bottom int) {
	top = -1
	for y := range r.height {
		r.mouse(pointer.Move, y)
		r.frame()
		if !r.bar.IndicatorHovered() {
			continue
		}
		if top < 0 {
			top = y
		}
		bottom = y + 1
	}
	return top, bottom
}

func (r *barRig) drag(from, to int) {
	r.mouse(pointer.Move, from)
	r.mouse(pointer.Press, from)
	step := 1
	if to < from {
		step = -1
	}
	for y := from; y != to; y += step {
		e := pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pt(image.Pt(barX, y+step))}
		r.router.Queue(e)
		r.frame()
	}
	r.mouse(pointer.Release, to)
	r.frame()
}

var barRigs = map[string]struct {
	rig func() *barRig
	min int
}{
	"a list one line tall":        {func() *barRig { return barList(16, 5) }, 8},
	"a long list":                 {func() *barRig { return barList(200, 5000) }, 24},
	"a long text in a low window": {func() *barRig { return barText(64, 400) }, 24},
}

func TestTheScrollThumbReadsAsABarAtBothEnds(t *testing.T) {
	for name, c := range barRigs {
		t.Run(name, func(t *testing.T) {
			r := c.rig()
			r.frame()
			r.frame()
			top, bottom := r.thumb()
			if top != 2 || bottom-top < c.min || bottom > r.height-4 {
				t.Errorf("at the start the thumb is %d to %d of %d, want it from 2, at least %d long and short of the end", top, bottom, r.height, c.min)
			}
			r.drag(top+1, r.height)
			if got, want := r.offset(), r.end(); got < want-1 {
				t.Errorf("dragged to the foot it is %d down, want %d", got, want)
			}
			if low, foot := r.thumb(); foot != r.height-2 || foot-low != bottom-top {
				t.Errorf("at the end the thumb is %d to %d, want it as long as before, %d, and ending at %d", low, foot, bottom-top, r.height-2)
			}
			r.drag(r.height-3, 0)
			if got := r.offset(); got != 0 {
				t.Errorf("dragged back to the top it is %d down", got)
			}
		})
	}
}

func TestPressingTheScrollThumbScrollsNothing(t *testing.T) {
	for name, c := range barRigs {
		t.Run(name, func(t *testing.T) {
			r := c.rig()
			r.frame()
			r.frame()
			_, bottom := r.thumb()
			r.mouse(pointer.Move, bottom-1)
			r.mouse(pointer.Press, bottom-1)
			r.mouse(pointer.Release, bottom-1)
			r.frame()
			if got := r.offset(); got != 0 {
				t.Errorf("a press on the thumb's foot scrolled %d", got)
			}
		})
	}
}

func TestAListThatFitsHasNoScrollThumb(t *testing.T) {
	for _, height := range []int{16, 48, 160} {
		r := barList(height, height/barRigLine)
		r.frame()
		r.frame()
		if top, _ := r.thumb(); top >= 0 {
			t.Errorf("%d tall: a thumb over a list that fits", height)
		}
	}
}
