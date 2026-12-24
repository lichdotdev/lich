package main

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// keys carries out the screen's keys: on the list, j/k or the arrows move the
// cursor, Enter opens its pull request and / goes to the field; on a pull
// request, Alt with an arrow steps along the list. Escape closes the log in
// view, then goes back to the list where it is out of sight, else leaves the
// screen. They are read only while nothing holds the keyboard and no dialog or
// menu is up, so a field, a menu or a dialog keeps its own keys.
func (p *pullsScreen) keys(gtx C, th *ui.Theme, rows []backend.PRSummary, act *pullsAction) {
	if p.view.dialogUp() || th.Overlays.Open() {
		return
	}
	if gtx.Focused(&p.query) {
		p.filterEscape(gtx, th)
	}
	if !gtx.Source.Focused(nil) {
		return
	}
	var filters []event.Filter
	// The tour's Escape ends the tour, and it asks after the screen.
	if !p.tour.Active() {
		filters = append(filters, key.Filter{Name: key.NameEscape})
	}
	if p.selected != 0 {
		filters = append(filters,
			key.Filter{Name: key.NameUpArrow, Required: key.ModAlt},
			key.Filter{Name: key.NameDownArrow, Required: key.ModAlt})
	}
	if !p.single || p.selected == 0 {
		filters = append(filters,
			key.Filter{Name: "J"}, key.Filter{Name: "K"},
			key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter},
			key.Filter{Name: "/"})
	}
	for len(filters) > 0 {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		// The repeats of a held Escape are taken, or they would leave the screen
		// next and reach the chat under it.
		th.Overlays.Took(gtx, ev)
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			p.key(gtx, e, p.visible(rows), act)
		}
	}
}

// filterEscape empties the filter, then lets its keyboard go.
func (p *pullsScreen) filterEscape(gtx C, th *ui.Theme) {
	for !p.tour.Active() {
		ev, ok := gtx.Event(key.Filter{Focus: &p.query, Name: key.NameEscape})
		if !ok {
			return
		}
		th.Overlays.Took(gtx, ev)
		if e, ok := ev.(key.Event); !ok || e.State != key.Press {
			continue
		}
		if p.query.Text() != "" {
			p.query.SetText("")
		} else {
			gtx.Execute(key.FocusCmd{})
		}
	}
}

func (p *pullsScreen) key(gtx C, e key.Event, rows []backend.PRSummary, act *pullsAction) {
	alt := e.Modifiers.Contain(key.ModAlt)
	switch e.Name {
	case key.NameEscape:
		p.escape(act)
	case "J":
		p.moveCursor(rows, 1)
	case "K":
		p.moveCursor(rows, -1)
	case key.NameDownArrow:
		if alt {
			p.stepPR(rows, 1)
		} else {
			p.moveCursor(rows, 1)
		}
	case key.NameUpArrow:
		if alt {
			p.stepPR(rows, -1)
		} else {
			p.moveCursor(rows, -1)
		}
	case key.NameReturn, key.NameEnter:
		if p.cursorAt(rows) >= 0 {
			p.picked, p.chose = true, true
			p.openPR(p.cursor)
		}
	case "/":
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
}

func (p *pullsScreen) escape(act *pullsAction) {
	switch {
	case p.selected != 0 && p.view.log.url != "":
		p.view.log.close()
	case p.selected != 0 && p.single:
		p.backToIndex()
	default:
		act.close = true
	}
}

// moveCursor moves the list's cursor delta rows and keeps its row in view.
func (p *pullsScreen) moveCursor(rows []backend.PRSummary, delta int) {
	p.cursor, p.keyed = stepAlong(rows, p.cursor, delta), true
	p.reveal(rows, delta)
}

// reveal scrolls the list to the cursor's row, delta the way it moved.
func (p *pullsScreen) reveal(rows []backend.PRSummary, delta int) {
	at := p.cursorAt(rows)
	i := slices.IndexFunc(indexItems(rows, p.state), func(it indexItem) bool { return it.count == 0 && it.row == at })
	if pos := p.rows.Position; i >= 0 && (i <= pos.First || i >= pos.First+pos.Count-1) {
		p.rows.ScrollTo(max(i-delta, 0))
	}
}

// stepPR opens the pull request delta rows from the one in view, along the
// list's filter; one the list does not show has nowhere to step from.
func (p *pullsScreen) stepPR(rows []backend.PRSummary, delta int) {
	if position(rows, p.selected) < 0 {
		return
	}
	if n := stepAlong(rows, p.selected, delta); n != p.selected {
		p.chose = true
		p.openPR(n)
		p.reveal(rows, delta)
	}
}

// position is pull request n's place in rows, -1 when it is not there.
func position(rows []backend.PRSummary, n int) int {
	return slices.IndexFunc(rows, func(r backend.PRSummary) bool { return r.Number == n })
}

// stepAlong is the number of the row delta rows from n, held at the ends; the
// first row when n is not among them, 0 when there are none.
func stepAlong(rows []backend.PRSummary, n, delta int) int {
	if len(rows) == 0 {
		return 0
	}
	i := position(rows, n)
	if i < 0 {
		return rows[0].Number
	}
	return rows[min(max(i+delta, 0), len(rows)-1)].Number
}

// dialogUp is whether one of the screen's dialogs is open, which takes
// Escape for itself.
func (v *pullView) dialogUp() bool {
	return v.submit.verdict != "" || v.mergeEdit.open || v.talk.deleting != nil
}
