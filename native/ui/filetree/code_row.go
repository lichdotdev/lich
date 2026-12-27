package filetree

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// The Code tab's row: tighter than a list's, its name cut before what stands
// at its right, so the tree never scrolls sideways.
var (
	codeRowHeight = ui.Space(6)
	codeIndent    = ui.Space(4)
	codeGap       = ui.Space(2)
	codePad       = ui.Space(2)
)

// codeRow is a folder, with a dot while a change is inside, or a file, with the
// lines a change added and deleted. The state is the name's color; only a
// conflict keeps git's mark.
func (t *Rows) codeRow(gtx C, th *ui.Theme, r Row, selected string) D {
	click := t.click(r.Node)
	return click.Layout(gtx, func(gtx C) D {
		// Read inside Layout, which takes the pointer events first: read
		// before it, the hover lags one event behind.
		lit := click.Hovered() || (!r.Node.Dir && r.Node.Path == selected)
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(codeRowHeight))
		gtx.Constraints = layout.Exact(size)
		on := th
		if lit {
			ui.Fill(gtx, th.Accent, ui.RadiusLG)
			on = th.On(th.Accent)
		}
		indent := codePad + codeIndent*unit.Dp(r.Depth)
		layout.Inset{Left: indent, Right: codePad}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, t.codeParts(on, r, lit)...)
		})
		return D{Size: size}
	})
}

func (t *Rows) codeParts(th *ui.Theme, r Row, lit bool) []layout.FlexChild {
	state := t.States[r.Node.Path]
	name := th.Text(ui.TextXS, r.Node.Name).Truncated()
	chevron := layout.Spacer{Width: Glyph, Height: Glyph}.Layout
	glyph := th.FileIcon(r.Node.Path, Glyph).Layout
	switch {
	case r.Node.Dir:
		arrow, folder := icTreeClosed, icTreeFolder
		if r.Open {
			arrow, folder = icTreeOpen, icTreeFolderOpen
		}
		chevron = func(gtx C) D { return arrow.Layout(gtx, Glyph, th.Dim()) }
		glyph = func(gtx C) D { return folder.Layout(gtx, Glyph, th.MutedForeground) }
		name = name.Weight(font.Medium).In(th.Soft())
	case !lit:
		name = name.Muted()
	}
	if state != Clean {
		name = name.In(stateColor(th, state))
	}
	parts := []layout.FlexChild{
		layout.Rigid(chevron), layout.Rigid(layout.Spacer{Width: codeGap}.Layout),
		layout.Rigid(glyph), layout.Rigid(layout.Spacer{Width: codeGap}.Layout),
		layout.Flexed(1, func(gtx C) D { return t.cutName(gtx, th, r.Node, name) }),
	}
	after := func(w layout.Widget) {
		parts = append(parts, layout.Rigid(layout.Spacer{Width: codeGap}.Layout), layout.Rigid(w))
	}
	if d := t.Stats[r.Node.Path]; !r.Node.Dir && d != (Delta{}) {
		stat := th.DiffStat(d.Added, d.Deleted)
		stat.NonZero = true
		after(stat.Layout)
	}
	switch {
	case r.Node.Dir && state != Clean, state == Conflict:
		after(stateMark(th, state, r.Node.Dir))
	}
	return parts
}

// cutName is a row's name, with its whole path on a tooltip once the column
// cuts it.
func (t *Rows) cutName(gtx C, th *ui.Theme, node *Node, name ui.LabelStyle) D {
	if t.Root == nil {
		return name.Layout(gtx)
	}
	whole := gtx
	whole.Constraints = layout.Constraints{Max: image.Pt(treeUnbounded, gtx.Constraints.Max.Y)}
	macro := op.Record(gtx.Ops)
	width := name.Layout(whole).Size.X
	macro.Stop()
	if width <= gtx.Constraints.Max.X {
		return name.Layout(gtx)
	}
	// The trigger is the name's own box, not the column the flex gave it.
	gtx.Constraints.Min = image.Point{}
	return th.Tooltip(t.Root, &t.clicks[node.Path].tip, node.Path).Layout(gtx, name.Layout)
}
