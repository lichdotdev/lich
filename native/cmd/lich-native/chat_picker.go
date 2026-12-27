package main

import (
	"image"
	"runtime"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	pickerRowH    = ui.RowHeight
	pickerModelW  = ui.Space(75)
	pickerEffortW = ui.Space(45)
	// pickerChrome is what the panel adds to its columns: the hairline between
	// them and the popover's p-1 either side.
	pickerChrome = unit.Dp(9)
	// pickerMaxH is the tallest the panel grows: past it the models scroll.
	pickerMaxH = unit.Dp(420)
)

const (
	// pickerRows is how many models show before the rest go behind Show more.
	pickerRows = 6
	// pickerKeys is how many models answer to Ctrl+1, Ctrl+2...
	pickerKeys = 4
)

// modelPicker is one chat's model and effort panel, kept across frames.
type modelPicker struct {
	panel    ui.DropdownPanelState
	query    widget.Editor
	lastTerm string
	expanded bool
	fresh    bool
	cursor   int
	rows     []ui.Clickable
	efforts  []ui.Clickable
	more     ui.Clickable
	// list scrolls the models; moved says the keyboard just moved the cursor,
	// which is to be kept in view.
	list  widget.List
	moved bool
	// lead is drawn left of the search: a bot's picker's way back to its
	// agents, nil in the composer.
	lead layout.Widget
}

// pickerVisible is the models the panel lists, as positions in choices: those
// whose name holds the search, or with none the first pickerRows while the
// list is folded, which it says it is.
func pickerVisible(choices []backend.ChatChoice, term string, expanded bool) (rows []int, folded bool) {
	term = strings.ToLower(strings.TrimSpace(term))
	for i, c := range choices {
		if term == "" || strings.Contains(strings.ToLower(choiceLabel(c)), term) {
			rows = append(rows, i)
		}
	}
	if term == "" && !expanded && len(rows) > pickerRows {
		return rows[:pickerRows], true
	}
	return rows, false
}

// pickerDefault is whether to mark a model "Default": the one the provider
// names default by id, when its name does not say so already.
func pickerDefault(c backend.ChatChoice) bool {
	return strings.EqualFold(c.ID, "default") && !strings.Contains(strings.ToLower(choiceLabel(c)), "default")
}

// keys carries out the keys the search takes while the panel is open: the
// arrows walk the models, Enter takes the one under the cursor, Ctrl+1..4 the
// n-th shown, Escape closes. It answers the position taken, -1 for none.
func (pk *modelPicker) keys(gtx C, shown int, overlays *ui.OverlayCount) (take int) {
	take = -1
	var filters []event.Filter
	for _, name := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameEscape} {
		filters = append(filters, key.Filter{Focus: &pk.query, Name: name})
	}
	for n := 1; n <= pickerKeys; n++ {
		filters = append(filters, key.Filter{Focus: &pk.query, Required: key.ModShortcut, Name: key.Name(string(rune('0' + n)))})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return take
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		switch {
		case e.Name == key.NameDownArrow:
			pk.cursor, pk.moved = min(pk.cursor+1, max(shown-1, 0)), true
		case e.Name == key.NameUpArrow:
			pk.cursor, pk.moved = max(pk.cursor-1, 0), true
		case e.Name == key.NameReturn || e.Name == key.NameEnter:
			take = pk.cursor
		case e.Name == key.NameEscape:
			overlays.Took(gtx, ev)
			pk.panel.Close()
		case e.Modifiers.Contain(key.ModShortcut):
			if n := int(e.Name[0] - '1'); n < shown {
				take = n
			}
		}
	}
}

// modelPanel is what the model chip opens: the models in a column with a
// search over them, and the effort in another, a hairline between. Choosing a
// model leaves the panel open for the effort; choosing an effort closes it.
func (u *window) modelPanel(gtx C, th *ui.Theme, p *chatPane, kind string, picks chatPicks, set func(optionID, value string)) D {
	pk := &p.picker
	var model, effort backend.ChatOption
	hasModel, hasEffort := picks.model != nil, picks.effort != nil
	if hasModel {
		model = *picks.model
	}
	if hasEffort {
		effort = *picks.effort
	}
	if pk.fresh {
		pk.fresh, pk.expanded, pk.lastTerm, pk.cursor = false, false, "", 0
		pk.query.SetText("")
		if i := positionOf(model, model.Current); hasModel && i >= 0 {
			pk.cursor = i
		}
	}
	if hasModel && !gtx.Focused(&pk.query) {
		gtx.Execute(key.FocusCmd{Tag: &pk.query})
	}
	var columns []pickerColumn
	if hasModel {
		pick := func(id string) { set(model.ID, id) }
		name := u.model.providers.snapshot().nameOf(kind)
		columns = append(columns, pickerColumn{pickerModelW, func(gtx C) D { return modelColumn(gtx, th, pk, name, model, pick) }})
	}
	if hasEffort {
		pick := func(id string) { set(effort.ID, id) }
		columns = append(columns, pickerColumn{pickerEffortW, func(gtx C) D { return effortColumn(gtx, th, pk, effort, pick) }})
	}
	return pickerColumns(gtx, columns)
}

// pickerColumn is one column of the panel at its width.
type pickerColumn struct {
	width unit.Dp
	draw  layout.Widget
}

// pickerColumns lays the columns side by side, each at its width, set apart
// by space and as tall as the tallest.
func pickerColumns(gtx C, columns []pickerColumn) D {
	type placed struct {
		call op.CallOp
		size image.Point
	}
	var cols []placed
	h := 0
	for _, col := range columns {
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(gtx.Dp(col.width), 0))
		cg.Constraints.Max.Y = gtx.Constraints.Max.Y
		m := op.Record(gtx.Ops)
		d := col.draw(cg)
		cols = append(cols, placed{m.Stop(), d.Size})
		h = max(h, d.Size.Y)
	}
	x := 0
	for i, c := range cols {
		if i > 0 {
			// the columns are set apart by space, as a panel's parts are
			x += gtx.Dp(ui.Space(1))
		}
		t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		c.call.Add(gtx.Ops)
		t.Pop()
		x += c.size.X
	}
	return D{Size: image.Pt(x, h)}
}

func positionOf(o backend.ChatOption, id string) int {
	for i, c := range o.Choices {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// modelColumn is the search and the models of the provider named name; pick
// takes the one chosen.
func modelColumn(gtx C, th *ui.Theme, pk *modelPicker, name string, model backend.ChatOption, pick func(id string)) D {
	// Clicks and keys come before the rows are laid out, so a frame that
	// takes one draws what it changed.
	if pk.more.Clicked(gtx) {
		pk.expanded = true
	}
	term := pk.query.Text()
	if term != pk.lastTerm {
		pk.lastTerm, pk.cursor = term, 0
	}
	shown, folded := pickerVisible(model.Choices, term, pk.expanded)
	pk.cursor = min(pk.cursor, max(len(shown)-1, 0))
	for len(pk.rows) < len(model.Choices) {
		pk.rows = append(pk.rows, ui.Clickable{})
	}
	for pos, i := range shown {
		if pk.rows[pos].Clicked(gtx) {
			pk.cursor = pos
			pick(model.Choices[i].ID)
		}
	}
	if take := pk.keys(gtx, len(shown), th.Overlays); take >= 0 && take < len(shown) {
		pk.cursor = take
		pick(model.Choices[shown[take]].ID)
	}
	isMac := runtime.GOOS == "darwin"
	var items []layout.Widget
	for pos, i := range shown {
		c := model.Choices[i]
		click := &pk.rows[pos]
		current := c.ID == model.Current
		items = append(items, func(gtx C) D {
			return toolsPick(gtx, th, click, pos == pk.cursor, func(gtx C, th *ui.Theme) D {
				row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextSM, choiceLabel(c)).Layout)}
				if pickerDefault(c) {
					row = append(row, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, i18n.T("chat.model.default")).Muted().Layout))
				}
				row = append(row, layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }))
				// a row past the keys keeps the cap's room, so the checks line up
				cap := th.KeyCap(formatCombo(combo{Mod: true, Key: string(rune('1' + min(pos, pickerKeys-1)))}, isMac))
				row = append(row, layout.Rigid(pickerCheck(th, current)), ui.Gap(2),
					layout.Rigid(func(gtx C) D { return revealed(gtx, pos < pickerKeys, cap.Layout) }))
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
			})
		})
	}
	if folded {
		items = append(items, func(gtx C) D {
			return pickerRow(gtx, th, &pk.more, false, func(gtx C, th *ui.Theme) D {
				return th.Text(ui.TextSM, i18n.T("chat.model.showMore")).Muted().Layout(gtx)
			})
		})
	}
	// A cursor the keyboard moved is kept in view.
	pk.list.Axis = layout.Vertical
	if pos := pk.list.Position; pk.moved && pos.Count > 0 {
		switch {
		case pk.cursor < pos.First:
			pk.list.ScrollTo(pk.cursor)
		case pk.cursor >= pos.First+pos.Count-1:
			pk.list.ScrollTo(pk.cursor - pos.Count + 2)
		}
	}
	pk.moved = false
	// The search stays where it is and the models scroll under it, in what the
	// panel's height leaves.
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			// a row of the panel, as tall as the effort's title beside it
			in := th.Input(&pk.query, i18n.T("chat.model.search", i18n.Args{"provider": name}))
			in.Bare, in.Height = true, pickerRowH
			if pk.lead == nil {
				return in.Layout(gtx)
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(pk.lead), layout.Flexed(1, in.Layout))
		}),
		ui.VGap(1),
		layout.Rigid(func(gtx C) D {
			return th.ThinScrollArea(&pk.list).Layout(gtx, len(items), func(gtx C, i int) D { return items[i](gtx) })
		}),
	)
}

// effortColumn is the effort's title and a row per level; pick takes the one
// chosen, which closes the panel.
func effortColumn(gtx C, th *ui.Theme, pk *modelPicker, effort backend.ChatOption, pick func(id string)) D {
	for len(pk.efforts) < len(effort.Choices) {
		pk.efforts = append(pk.efforts, ui.Clickable{})
	}
	for i, c := range effort.Choices {
		if pk.efforts[i].Clicked(gtx) {
			pick(c.ID)
			pk.panel.Close()
		}
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx C) D { return pickerHead(gtx, th, optionTitle(effort)) }), ui.VGap(1)}
	for i, c := range effort.Choices {
		click := &pk.efforts[i]
		now := c.ID == effort.Current
		children = append(children, layout.Rigid(func(gtx C) D {
			return pickerRow(gtx, th, click, false, func(gtx C, th *ui.Theme) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextSM, choiceLabel(c)).Layout),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(pickerCheck(th, now)),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// pickerHead is a column's title as a group label.
func pickerHead(gtx C, th *ui.Theme, title string) D {
	gtx.Constraints.Min.Y = gtx.Dp(pickerRowH)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.W.Layout(gtx, th.Text(ui.TextXS, title).Muted().Weight(font.SemiBold).Layout)
	})
}

// pickerRow is a row of the panel: pickerRowH tall, Accent under the pointer
// or the keyboard's cursor.
func pickerRow(gtx C, th *ui.Theme, click *ui.Clickable, cursor bool, content func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Surface
		if click.Hovered() || cursor {
			bg = th.Accent
		}
		gtx.Constraints.Min.Y = gtx.Dp(pickerRowH)
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
			func(gtx C) D {
				return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(pickerRowH)
					return layout.W.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return content(gtx, th.On(bg))
					})
				})
			},
		)
	})
}

// pickerCheck is the mark of the choice in force, or the room it takes.
func pickerCheck(th *ui.Theme, on bool) layout.Widget {
	return func(gtx C) D {
		if !on {
			return D{Size: image.Pt(gtx.Dp(footerGlyph), gtx.Dp(footerGlyph))}
		}
		return icCheck.Layout(gtx, footerGlyph, th.Foreground)
	}
}
