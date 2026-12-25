package main

import (
	"strconv"
	"strings"
	"unicode"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// refSigil opens the list of the repository's issues and pull requests at the
// start of a word.
const refSigil = '#'

// refPickLimit is how many rows the # list shows.
const refPickLimit = 20

// chatRefPick is the composer's list of the issues and pull requests touched
// last, open while the word at the caret is a # and a number or words of a
// title being typed. A pick writes #number: the agent reads the rest itself.
type chatRefPick struct {
	shown     []api.Ref
	from, to  int
	query     string
	cursor    int
	dismissed string
	rows      []ui.Clickable
	list      widget.List
	moved     bool
	motion    panelMotion
	blocked   bool
	// taking is an Enter taken before the editor read the keys of its frame,
	// done once the text holds them, as the @ list does.
	taking bool
}

// refQuery is what is typed after the # the caret stands after, at the start
// of the text or after a space. from is where the # is and to where the word
// ends, past the caret if it runs on.
func refQuery(text string, caret int) (query string, from, to int, ok bool) {
	runes := []rune(text)
	caret = min(max(caret, 0), len(runes))
	from = caret - 1
	for from >= 0 && runes[from] != refSigil {
		if !refQueryRune(runes[from]) {
			return "", 0, 0, false
		}
		from--
	}
	if from < 0 || from > 0 && !mentionBoundary(runes[from-1]) {
		return "", 0, 0, false
	}
	to = caret
	for to < len(runes) && refQueryRune(runes[to]) {
		to++
	}
	return string(runes[from+1 : to]), from, to, true
}

func refQueryRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '-'
}

// refMatches is refs a query picks, in their order: by the start of the
// number when it is digits, else by a word of the title.
func refMatches(refs []api.Ref, query string) []api.Ref {
	digits := query != "" && strings.IndexFunc(query, func(r rune) bool { return r < '0' || r > '9' }) < 0
	low := strings.ToLower(query)
	var out []api.Ref
	for _, r := range refs {
		hit := strings.Contains(strings.ToLower(r.Title), low)
		if digits {
			hit = strings.HasPrefix(strconv.Itoa(r.Number), query)
		}
		if hit {
			out = append(out, r)
		}
		if len(out) == refPickLimit {
			break
		}
	}
	return out
}

func (m *chatRefPick) act(gtx C, ed *widget.Editor, overlays *ui.OverlayCount) {
	for i := range m.shown {
		if m.rows[i].Clicked(gtx) {
			m.pick(ed, i)
			return
		}
	}
	if len(m.shown) > 0 {
		m.keys(gtx, ed, overlays)
	}
}

// refresh opens, filters or shuts the list on what the editor holds once it
// has been laid out; refs is the repository's latest, nil while unread.
func (m *chatRefPick) refresh(gtx C, ed *widget.Editor, refs func() []api.Ref, overlays *ui.OverlayCount) {
	was := len(m.shown) > 0
	m.shown = nil
	_, caret := ed.Selection()
	query, from, to, ok := refQuery(ed.Text(), caret)
	if !ok {
		m.dismissed = ""
	}
	if !ok || m.blocked || string(refSigil)+query == m.dismissed {
		m.taking = false
		return
	}
	shown := refMatches(refs(), query)
	if len(shown) == 0 {
		m.taking = false
		return
	}
	if query != m.query || !was {
		m.query, m.cursor, m.moved = query, 0, true
	}
	m.shown, m.from, m.to = shown, from, to
	m.cursor = min(m.cursor, len(shown)-1)
	if len(m.rows) < len(shown) {
		m.rows = make([]ui.Clickable, len(shown))
	}
	m.flush(ed)
	m.keys(gtx, ed, overlays)
	m.flush(ed)
}

func (m *chatRefPick) flush(ed *widget.Editor) {
	if m.taking && len(m.shown) > 0 {
		m.pick(ed, m.cursor)
	}
	m.taking = false
}

func (m *chatRefPick) keys(gtx C, ed *widget.Editor, overlays *ui.OverlayCount) {
	var filters []event.Filter
	for _, name := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameTab, key.NameEscape} {
		filters = append(filters, key.Filter{Focus: ed, Name: name})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press || len(m.shown) == 0 {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			m.cursor, m.moved = (m.cursor+1)%len(m.shown), true
		case key.NameUpArrow:
			m.cursor, m.moved = (m.cursor+len(m.shown)-1)%len(m.shown), true
		case key.NameEscape:
			overlays.Took(gtx, ev)
			m.dismissed, m.shown = string(refSigil)+m.query, nil
		default:
			m.taking = true
		}
	}
}

// pick puts #number of row i in place of the # and what was typed after it,
// with a space after, and shuts the list.
func (m *chatRefPick) pick(ed *widget.Editor, i int) {
	ed.SetCaret(m.from, m.to)
	ed.Insert(string(refSigil) + strconv.Itoa(m.shown[i].Number) + " ")
	m.shown = nil
}

// layout draws the open list where the @ list stands.
func (m *chatRefPick) layout(gtx C, th *ui.Theme, room int) {
	shown := m.shown
	m.motion.track(gtx.Now, len(shown) > 0, "")
	if len(shown) == 0 {
		return
	}
	m.list.Axis = layout.Vertical
	if m.moved {
		m.list.ScrollTo(max(m.cursor-2, 0))
		m.moved = false
	}
	surfaceOverBox(gtx, th, &m.motion, max(min(gtx.Dp(slashMaxH), room), 0), func(gtx C, th *ui.Theme) D {
		return th.ThinScrollArea(&m.list).Layout(gtx, len(shown), func(gtx C, i int) D {
			return toolsPick(gtx, th, &m.rows[i], i == m.cursor, func(gtx C, th *ui.Theme) D {
				return refRow(gtx, th, shown[i])
			})
		})
	})
}

// refRow is one issue or pull request: its state's glyph, its number, its
// title on the rest of the line and its state muted at the end.
func refRow(gtx C, th *ui.Theme, ref api.Ref) D {
	mark := refMark(th, ref)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return mark.Icon.Layout(gtx, ui.Space(3.5), mark.Color) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, "#"+strconv.Itoa(ref.Number)).Mono().Muted().Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextSM, ref.Title).Weight(font.Medium).Truncated().Layout),
		ui.Gap(3),
		layout.Rigid(th.Text(ui.TextXS, refStateLabel(ref)).Muted().Layout),
	)
}
