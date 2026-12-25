package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// mentionSigil opens the list of the checkout's paths at the start of a word,
// as Claude Code's prompt does.
const mentionSigil = "@"

// chatMention is the composer's list of the checkout's folders and files,
// open while the word at the caret is an @ and a path being typed. The text
// goes to the agent as typed: the agent reads the path. A channel's composer
// lists its members over the paths.
type chatMention struct {
	// people and shown are the members and paths the list shows this frame,
	// in that order, nil while it is shut; from and to are the runes the @ and
	// its path take, which a pick replaces.
	people   []mentionMember
	shown    []string
	from, to int
	query    string
	cursor   int
	// dismissed is the word Escape shut the list on, which keeps it shut
	// until the word changes.
	dismissed string
	rows      []ui.Clickable
	list      widget.List
	moved     bool
	motion    panelMotion
	// blocked keeps the list shut while the keys belong to something else.
	blocked bool
	// taking is an Enter (mentionPick) or Tab (mentionComplete) taken before
	// the editor read the keys of its frame: refresh does it once the text
	// holds them, as the slash list does.
	taking int
	// index is files' ranking, and found what foundFor found in it last.
	files    *chatFiles
	index    *mentionIndex
	found    []string
	foundFor string
}

// mentionMember is a channel member the @ list offers: picked, its label
// goes in after the @, the word the channel wakes it on.
type mentionMember struct {
	label, role string
	face        func(gtx C, th *ui.Theme) D
}

// mentionMembers is the members whose label holds query, whatever the case.
func mentionMembers(members []mentionMember, query string) []mentionMember {
	low := strings.ToLower(query)
	var out []mentionMember
	for _, m := range members {
		if strings.Contains(strings.ToLower(m.label), low) {
			out = append(out, m)
		}
	}
	return out
}

// size is how many rows the list shows.
func (m *chatMention) size() int { return len(m.people) + len(m.shown) }

// What an Enter or a Tab taken early does once the text is current.
const (
	mentionPick = iota + 1
	mentionComplete
)

// mentionQuery is the path being typed at the caret of text: the @ the caret
// stands after, at the start of the text or after a space as Claude Code
// takes it, with only path characters between. from is where the @ is and to
// where the path ends, past the caret if it runs on.
func mentionQuery(text string, caret int) (query string, from, to int, ok bool) {
	runes := []rune(text)
	caret = min(max(caret, 0), len(runes))
	from = caret - 1
	for from >= 0 && runes[from] != '@' {
		if !mentionPathRune(runes[from]) {
			return "", 0, 0, false
		}
		from--
	}
	if from < 0 || from > 0 && !mentionBoundary(runes[from-1]) {
		return "", 0, 0, false
	}
	to = caret
	for to < len(runes) && mentionPathRune(runes[to]) {
		to++
	}
	return string(runes[from+1 : to]), from, to, true
}

// mentionMemberQuery is what is typed at the caret of text after the last @
// that starts a word, spaces included, while some member's label holds it.
func mentionMemberQuery(text string, caret int, members []mentionMember) (query string, from, to int, ok bool) {
	if len(members) == 0 {
		return "", 0, 0, false
	}
	runes := []rune(text)
	caret = min(max(caret, 0), len(runes))
	from = caret - 1
	for from >= 0 && runes[from] != '@' {
		from--
	}
	if from < 0 || from > 0 && !mentionBoundary(runes[from-1]) {
		return "", 0, 0, false
	}
	query = string(runes[from+1 : caret])
	if len(mentionMembers(members, query)) == 0 {
		return "", 0, 0, false
	}
	return query, from, caret, true
}

// mentionPathRune is what Claude Code reads as part of an @ path.
func mentionPathRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || strings.ContainsRune(`_-./\()[]~:`, r)
}

// mentionBoundary is what may stand before an @: a space, or the CJK full
// stop, comma, question and exclamation marks Claude Code also takes.
func mentionBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("。、？！", r)
}

// mentionText is p as a pick puts it in the text, quoted when it holds a
// space, and the space after it.
func mentionText(p string) string {
	if strings.Contains(p, " ") {
		return mentionSigil + `"` + p + `" `
	}
	return mentionSigil + p + " "
}

// act runs the clicks and keys the open list takes, before the editor reads
// its own, as the slash list does.
func (m *chatMention) act(gtx C, ed *widget.Editor, overlays *ui.OverlayCount) {
	for i := range m.size() {
		if m.rows[i].Clicked(gtx) {
			m.pick(ed, i)
			return
		}
	}
	if m.size() > 0 {
		m.keys(gtx, ed, overlays)
	}
}

// refresh opens, filters or shuts the list on what the editor holds once it
// has been laid out, the slash list's way. members is nil but in a channel.
func (m *chatMention) refresh(gtx C, ed *widget.Editor, files *chatFiles, members []mentionMember, overlays *ui.OverlayCount) {
	was := m.size() > 0
	m.people, m.shown = nil, nil
	_, caret := ed.Selection()
	query, from, to, ok := mentionQuery(ed.Text(), caret)
	if !ok {
		// A space ends a path but not a member's label, so the list keeps
		// filtering members past it; paths no longer apply.
		query, from, to, ok = mentionMemberQuery(ed.Text(), caret, members)
		files = nil
	}
	if !ok {
		m.dismissed = ""
	}
	if !ok || m.blocked || mentionSigil+query == m.dismissed {
		m.taking = 0
		return
	}
	people := mentionMembers(members, query)
	var shown []string
	if files != nil {
		shown = m.matches(files, query)
	}
	n := len(people) + len(shown)
	if n == 0 {
		m.taking = 0
		return
	}
	if query != m.query || !was {
		m.query, m.cursor, m.moved = query, 0, true
	}
	m.people, m.shown, m.from, m.to = people, shown, from, to
	m.cursor = min(m.cursor, n-1)
	if len(m.rows) < n {
		m.rows = make([]ui.Clickable, n)
	}
	m.flush(ed)
	m.keys(gtx, ed, overlays)
	m.flush(ed)
}

// flush does the Enter or Tab taken earlier, on the list the text now holds.
func (m *chatMention) flush(ed *widget.Editor) {
	switch {
	case m.size() == 0:
	case m.taking == mentionPick:
		m.pick(ed, m.cursor)
	case m.taking == mentionComplete:
		m.complete(ed)
	}
	m.taking = 0
}

// matches is query's paths in files, searched again only when either changes:
// refresh runs every frame.
func (m *chatMention) matches(files *chatFiles, query string) []string {
	if files != m.files {
		m.files, m.index, m.found = files, newMentionIndex(files.files, files.dirs), nil
	}
	if m.found == nil || query != m.foundFor {
		m.found, m.foundFor = m.index.search(query, mentionLimit), query
	}
	return m.found
}

func (m *chatMention) keys(gtx C, ed *widget.Editor, overlays *ui.OverlayCount) {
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
		n := m.size()
		if !isKey || e.State != key.Press || n == 0 {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			m.cursor, m.moved = (m.cursor+1)%n, true
		case key.NameUpArrow:
			m.cursor, m.moved = (m.cursor+n-1)%n, true
		case key.NameEscape:
			overlays.Took(gtx, ev)
			m.dismissed, m.people, m.shown = mentionSigil+m.query, nil, nil
		case key.NameTab:
			m.taking = mentionComplete
		default:
			m.taking = mentionPick
		}
	}
}

// complete is Tab, as in Claude Code: what every path shown starts with, when
// it is longer than what was typed, goes in with the list left open on it;
// otherwise the row under the cursor is picked, and always while members are
// shown.
func (m *chatMention) complete(ed *widget.Editor) {
	if len(m.people) > 0 {
		m.pick(ed, m.cursor)
		return
	}
	common := m.shown[0]
	for _, p := range m.shown[1:] {
		n := 0
		for n < len(common) && n < len(p) && common[n] == p[n] {
			n++
		}
		common = common[:n]
	}
	for !utf8.ValidString(common) {
		common = common[:len(common)-1]
	}
	if len([]rune(common)) <= len([]rune(m.query)) {
		m.pick(ed, m.cursor)
		return
	}
	ed.SetCaret(m.from, m.to)
	ed.Insert(mentionSigil + common)
	m.shown = nil
}

// pick puts row i, a member's label or a path, in place of the @ and what was
// typed of it, with a space after, and shuts the list. A folder is put in the
// same way, as Claude Code puts it.
func (m *chatMention) pick(ed *widget.Editor, i int) {
	var text string
	if i < len(m.people) {
		text = mentionSigil + m.people[i].label + " "
	} else {
		text = mentionText(m.shown[i-len(m.people)])
	}
	ed.SetCaret(m.from, m.to)
	ed.Insert(text)
	m.people, m.shown = nil, nil
}

// layout draws the open list where the slash list stands.
func (m *chatMention) layout(gtx C, th *ui.Theme, room int) {
	people, shown := m.people, m.shown
	n := len(people) + len(shown)
	m.motion.track(gtx.Now, n > 0, "")
	if n == 0 {
		return
	}
	var rows []layout.Widget
	at := 0
	for i := range n {
		// a channel's files stand under a head of their own, past its members
		if i == len(people) && i > 0 {
			head := listHead(th.On(th.Popover), i18n.T("chat.mention.files"))
			rows = append(rows, func(gtx C) D { return layout.Inset{Top: ui.Space(2)}.Layout(gtx, head) })
		}
		if i == m.cursor {
			at = len(rows)
		}
		rows = append(rows, func(gtx C) D {
			return toolsPick(gtx, th.On(th.Popover), &m.rows[i], i == m.cursor, func(gtx C, th *ui.Theme) D {
				if i < len(people) {
					return memberMentionRow(gtx, th, people[i])
				}
				return mentionRow(gtx, th, shown[i-len(people)])
			})
		})
	}
	m.list.Axis = layout.Vertical
	if m.moved {
		m.list.ScrollTo(max(at-2, 0))
		m.moved = false
	}
	surfaceOverBox(gtx, th, &m.motion, max(min(gtx.Dp(slashMaxH), room), 0), &m.list, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
}

// mentionRow is one path: a folder's glyph or the file's icon, its name in
// medium and the folder it sits in muted on the rest of the line, so a deep
// path cuts its folder and never its name.
func mentionRow(gtx C, th *ui.Theme, p string) D {
	dir, name := mentionParts(p)
	glyph := th.FileIcon(p, ui.Space(3.5)).Layout
	if strings.HasSuffix(p, "/") {
		glyph = func(gtx C) D { return icFolder.Layout(gtx, ui.Space(3.5), th.MutedForeground) }
	}
	row := []layout.FlexChild{
		layout.Rigid(glyph),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, name).Weight(font.Medium).Layout),
	}
	if dir != "" {
		row = append(row, ui.Gap(3), layout.Flexed(1, th.Text(ui.TextXS, dir).Muted().Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// memberMentionRow is a member: its face, its label in medium and its role
// muted on the rest of the line.
func memberMentionRow(gtx C, th *ui.Theme, m mentionMember) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return m.face(gtx, th) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, m.label).Weight(font.Medium).Layout),
		ui.Gap(3),
		layout.Flexed(1, th.Text(ui.TextXS, m.role).Muted().Truncated().Layout),
	)
}
