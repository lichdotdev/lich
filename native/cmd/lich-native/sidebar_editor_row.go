package main

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A file open in the stage editor is a row of the tree, under the session of
// its checkout for as long as it is open: a click puts it on the stage, a
// middle click or its menu closes it. It is no session, so it files nowhere
// and a drag leaves it where it was.

// editorDirtyDot is the unsaved mark beside the file's name, the size the
// editor's header draws it.
const editorDirtyDot = unit.Dp(6)

// editorMenu is the row's menu.
func editorMenu(ref editorRef, act *sidebarAction) []ui.MenuEntry {
	return []ui.MenuEntry{
		{Label: i18n.T("sidebar.editorRow.close"), OnClick: func() { act.editorClose = ref }},
		{Label: i18n.T("sidebar.editorRow.closeOthers"), OnClick: func() { act.editorCloseOthers = ref }},
		{Label: i18n.T("sidebar.editorRow.copyPath"), Icon: icMenuCopy, OnClick: func() { act.copyText = ref.path }},
	}
}

// editorTooltip is what the row's line cuts: the file's path in the
// checkout, and that it holds changes not saved.
func editorTooltip(th *ui.Theme, n editorNode) layout.Widget {
	th = th.On(th.Popover)
	sections := []layout.Widget{para(th.Text(ui.TextXS, n.rel).Mono()).Layout}
	if n.dirty {
		sections = append(sections, th.Text(ui.TextXS, i18n.T("sidebar.editorRow.unsaved")).Muted().Layout)
	}
	return func(gtx C) D { return ui.Stack(1.5, sections...)(gtx) }
}

// editorRow is an open file in the tree: the file's icon and its name in
// mono, lit while it is on the stage, with the unsaved dot after the name.
func (s *sidebar) editorRow(gtx C, th *ui.Theme, r sessionRow, b blockView, act *sidebarAction, tree, dragEnded bool) D {
	n := r.editor
	tip, ok := s.tips[r.key]
	if !ok {
		tip = new(ui.Tooltip)
		s.tips[r.key] = tip
	}
	tooltip := th.TooltipCard(s.root, tip, editorTooltip(th, n))
	tooltip.Side = ui.SideRight
	ref := editorRef{r.path, n.path}
	entries := func() []ui.MenuEntry { return editorMenu(ref, act) }
	menu := s.menuState(s.menus, r.key)
	hover := clickable(s.checkoutRows, r.key)
	if hover.Clicked(gtx) && !dragEnded {
		act.editor = ref
	}
	if middlePressed(gtx, hover) {
		act.editorClose = ref
	}
	hovered := hover.Hovered()
	p := r.place(tree)
	p.ground = nodeGround(th, b)
	line := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		row := []layout.FlexChild{
			childLead(p),
			layout.Rigid(func(gtx C) D {
				return childMark(gtx, p, func(gtx C) D { return editorFileNode(gtx, onGround(th, p.ground), n.rel, childIcon, p.entry) })
			}),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						l := th.Text(ui.TextXS, n.name()).Muted()
						if n.shown {
							l = l.In(th.Foreground)
						}
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						if !n.dirty {
							return D{}
						}
						return layout.Inset{Left: ui.Space(1.5)}.Layout(gtx, func(gtx C) D { return ui.Dot(gtx, th.ToneWait, editorDirtyDot) })
					}),
				)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				size := gtx.Dp(cardSlotSize)
				return D{Size: image.Pt(size, 0)}
			}),
		}
		return treeRowInset.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(childRow)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
	d := th.ContextMenuLazy(s.root, menu, entries).Layout(gtx, func(gtx C) D {
		return tooltip.Layout(gtx, func(gtx C) D {
			return middleArea(gtx, hover, func(gtx C) D {
				return hover.Layout(gtx, func(gtx C) D {
					return layout.Background{}.Layout(gtx,
						func(gtx C) D { return treeRowFill(gtx, cardLayer(th, "", n.shown, hovered), p) },
						line,
					)
				})
			})
		})
	})
	if act.copyText != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(act.copyText))})
	}
	return d
}

// middlePressed is whether a middle press landed on the area middleArea
// laid out for tag last frame.
func middlePressed(gtx C, tag event.Tag) bool {
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: middleTag{tag}, Kinds: pointer.Press})
		if !ok {
			return pressed
		}
		if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonTertiary) {
			pressed = true
		}
	}
}

// middleTag is tag's middle-press area, apart from the presses tag itself
// reads.
type middleTag struct{ tag event.Tag }

// middleArea lays w out over an area that hears middlePressed for tag.
func middleArea(gtx C, tag event.Tag, w layout.Widget) D {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, middleTag{tag})
	call.Add(gtx.Ops)
	return d
}
