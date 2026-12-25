package main

import (
	"image"
	"slices"
	"strings"
	"unicode"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// slashMaxH is the tallest the list grows over the composer: past it the
	// commands scroll.
	slashMaxH = unit.Dp(360)
	// slashNameW is the column a command's name and arguments take, and
	// listHeadH the line of a part's head.
	slashNameW = ui.Space(52)
	listHeadH  = ui.Space(6)
)

// slashSigil opens the list at the start of a line, as it does in the
// providers' TUIs.
const slashSigil = "/"

// chatSlash is the composer's list of what its provider takes typed at its
// prompt, open while the line at the caret is the start of a command.
type chatSlash struct {
	// shown is what the list shows this frame, nil while it is shut; from and
	// to are the runes the command being typed takes, which a pick replaces.
	shown    []backend.ChatCommand
	from, to int
	query    string
	cursor   int
	// dismissed is the command start Escape shut the list on, which keeps it
	// shut until the start changes.
	dismissed string
	rows      []ui.Clickable
	list      widget.List
	moved     bool
	motion    panelMotion
	// blocked keeps the list shut while the keys belong to something else.
	blocked bool
	// picking is an Enter or Tab taken before the editor read the keys of
	// its frame: refresh picks once the text holds them ("/m" picked out of
	// "/mcp" typed fast left "cp" behind).
	picking bool
}

// slashQuery is the command being typed at the caret of text: what runs from
// the start of the caret's line to the caret, when that is the sigil and a
// word with no space nor slash after it. from is where it starts, in runes.
// A path typed at the start of a line has a second slash, and is not one.
func slashQuery(text string, caret int) (query string, from int, ok bool) {
	runes := []rune(text)
	caret = min(max(caret, 0), len(runes))
	from = caret
	for from > 0 && runes[from-1] != '\n' {
		from--
	}
	line := string(runes[from:caret])
	word, ok := strings.CutPrefix(line, slashSigil)
	if !ok || strings.ContainsFunc(word, func(r rune) bool { return unicode.IsSpace(r) || r == '/' }) {
		return "", 0, false
	}
	return word, from, true
}

// chatNewCommand is lich's own command in the list: the chat starts an empty
// conversation (api.ChatNew) instead of sending the text.
const chatNewCommand = "/new"

// chatNewAliases are typed for the same: Claude Code's /clear, with its
// aliases (/reset; 2.1.330), starts a new conversation the chat cannot follow,
// so lich starts its own, for every provider alike.
var chatNewAliases = []string{"/clear", "/reset"}

// chatResumeCommand alone opens the palette's History, where every
// provider's conversations are resumed: a provider's own /resume is a picker
// of its TUI, which none of the chat's structured modes draws. With an id it
// opens the chat on that conversation (resumeTarget).
const chatResumeCommand = "/resume"

// resumeTarget is the conversation id text names after /resume, if it is
// that command with one.
func resumeTarget(text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, chatResumeCommand+" ")
	rest = strings.TrimSpace(rest)
	return rest, ok && rest != "" && !strings.ContainsFunc(rest, unicode.IsSpace)
}

// isNewCommand is whether text asks for an empty conversation.
func isNewCommand(text string) bool {
	return text == chatNewCommand || slices.Contains(chatNewAliases, text)
}

// slashCommands is what the list offers: lich's own commands first, /new and
// /resume always, /mcp,
// /skills, /plugin, /permissions, /hooks, /memory and /agents where provider
// kind reports what they open, then the provider's, less those they would shadow.
func slashCommands(provider []backend.ChatCommand, kind string) []backend.ChatCommand {
	own := []backend.ChatCommand{
		{Text: chatNewCommand, Description: i18n.T("chat.slash.new")},
		{Text: chatResumeCommand, Description: i18n.T("chat.slash.resume")},
	}
	if slices.Contains(chatToolKinds, kind) {
		own = append(own,
			backend.ChatCommand{Text: chatMCPCommand, Description: i18n.T("chat.slash.mcp")},
			backend.ChatCommand{Text: chatSkillsCommand, Description: i18n.T("chat.slash.skills")},
			backend.ChatCommand{Text: chatPluginCommand, Description: i18n.T("chat.slash.plugin")},
			backend.ChatCommand{Text: chatPermissionsCommand, Description: i18n.T("chat.slash.permissions")},
			backend.ChatCommand{Text: chatHooksCommand, Description: i18n.T("chat.slash.hooks")})
	}
	if slices.Contains(chatMemoryKinds, kind) {
		own = append(own,
			backend.ChatCommand{Text: chatMemoryCommand, Description: i18n.T("chat.slash.memory")},
			backend.ChatCommand{Text: chatAgentsCommand, Description: i18n.T("chat.slash.agents")})
	}
	shadowed := func(c backend.ChatCommand) bool {
		return slices.ContainsFunc(own, func(o backend.ChatCommand) bool { return o.Text == c.Text })
	}
	return append(own, slices.DeleteFunc(slices.Clone(provider), shadowed)...)
}

// slashName is a command's name without the sigil it is typed with.
func slashName(c backend.ChatCommand) string { return strings.TrimLeft(c.Text, "/$") }

// slashMatches is the commands whose name holds query, those it starts first,
// each group in the provider's order.
func slashMatches(cmds []backend.ChatCommand, query string) []backend.ChatCommand {
	query = strings.ToLower(query)
	var starts, holds []backend.ChatCommand
	for _, c := range cmds {
		name := strings.ToLower(slashName(c))
		switch {
		case strings.HasPrefix(name, query):
			starts = append(starts, c)
		case strings.Contains(name, query):
			holds = append(holds, c)
		}
	}
	return append(starts, holds...)
}

// act runs the clicks and keys the open list takes, before the editor reads
// its own: while it is open, Enter and Tab complete the command under the
// cursor instead of sending, the arrows walk it and Escape shuts it.
func (s *chatSlash) act(gtx C, ed *widget.Editor, overlays *ui.OverlayCount) {
	for i := range s.shown {
		if s.rows[i].Clicked(gtx) {
			s.pick(ed, i)
			return
		}
	}
	if len(s.shown) > 0 {
		s.keys(gtx, ed, overlays)
	}
}

// refresh opens, filters or shuts the list on what the editor holds once it
// has been laid out, which is where it takes typed text, so the frame that
// took a keystroke draws the list it leaves. A list open asks for its keys in
// that frame too: the next key is routed by the filters of this one.
func (s *chatSlash) refresh(gtx C, ed *widget.Editor, cmds []backend.ChatCommand, overlays *ui.OverlayCount) {
	was := len(s.shown) > 0
	s.shown = nil
	_, caret := ed.Selection()
	query, from, ok := slashQuery(ed.Text(), caret)
	if !ok {
		s.dismissed = ""
	}
	if !ok || s.blocked || len(cmds) == 0 || slashSigil+query == s.dismissed {
		s.picking = false
		return
	}
	shown := slashMatchesApart(cmds, query)
	if len(shown) == 0 {
		s.picking = false
		return
	}
	if query != s.query || !was {
		s.query, s.cursor, s.moved = query, 0, true
	}
	s.shown, s.from, s.to = shown, from, caret
	s.cursor = min(s.cursor, len(shown)-1)
	if len(s.rows) < len(shown) {
		s.rows = make([]ui.Clickable, len(shown))
	}
	s.flush(ed)
	s.keys(gtx, ed, overlays)
	s.flush(ed)
}

// flush picks the command under the cursor for an Enter or Tab taken earlier.
func (s *chatSlash) flush(ed *widget.Editor) {
	if s.picking && len(s.shown) > 0 {
		s.pick(ed, s.cursor)
	}
	s.picking = false
}

func (s *chatSlash) keys(gtx C, ed *widget.Editor, overlays *ui.OverlayCount) {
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
		if !isKey || e.State != key.Press || len(s.shown) == 0 {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			s.cursor, s.moved = (s.cursor+1)%len(s.shown), true
		case key.NameUpArrow:
			s.cursor, s.moved = (s.cursor+len(s.shown)-1)%len(s.shown), true
		case key.NameEscape:
			overlays.Took(gtx, ev)
			s.dismissed, s.shown = slashSigil+s.query, nil
		default:
			s.picking = true
		}
	}
}

// pick puts command i in place of what was typed of it, with a space for
// its arguments, and shuts the list. It is not sent: Enter sends it, as at
// the provider's own prompt.
func (s *chatSlash) pick(ed *widget.Editor, i int) {
	c := s.shown[i]
	ed.SetCaret(s.from, s.to)
	ed.Insert(c.Text + " ")
	s.shown = nil
}

// layout draws the open list over the composer's box, as wide as it and a gap
// above it, deferred so it stands over the conversation, no taller than room.
func (s *chatSlash) layout(gtx C, th *ui.Theme, room int) {
	shown := s.shown
	s.motion.track(gtx.Now, len(shown) > 0, "")
	if len(shown) == 0 {
		return
	}
	var rows []layout.Widget
	at := 0
	// where the provider tells its skills from its commands, each has a head
	apart := shown[0].Skill != shown[len(shown)-1].Skill
	for i, c := range shown {
		if apart && (i == 0 || c.Skill != shown[i-1].Skill) {
			title := i18n.T("chat.slash.commands")
			if c.Skill {
				title = i18n.T("chat.slash.skillsHead")
			}
			rows = append(rows, listHead(th.On(th.Popover), title))
		}
		if i == s.cursor {
			at = len(rows)
		}
		rows = append(rows, func(gtx C) D {
			return toolsPick(gtx, th.On(th.Popover), &s.rows[i], i == s.cursor, func(gtx C, th *ui.Theme) D { return slashRow(gtx, th, c) })
		})
	}
	s.list.Axis = layout.Vertical
	if s.moved {
		s.list.ScrollTo(max(at-2, 0))
		s.moved = false
	}
	surfaceOverBox(gtx, th, &s.motion, max(min(gtx.Dp(slashMaxH), room), 0), func(gtx C, th *ui.Theme) D {
		return th.ThinScrollArea(&s.list).Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
	})
}

// listHead is the head of a part of a list over the composer.
func listHead(th *ui.Theme, title string) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(listHeadH))
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(listHeadH)
			return layout.W.Layout(gtx, th.Text(ui.TextXS, title).Muted().Weight(font.SemiBold).Layout)
		})
	}
}

// slashRow is one command on two columns: its name in medium with its
// arguments muted, and its description muted.
func slashRow(gtx C, th *ui.Theme, c backend.ChatCommand) D {
	column := gtx.Dp(slashNameW)
	name := func(gtx C) D {
		full := gtx.Constraints.Max.X
		gtx.Constraints.Min = image.Point{}
		row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextSM, c.Text).Weight(font.Medium).Layout)}
		if c.Hint != "" {
			row = append(row, ui.Gap(1.5), layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = max(column-(full-gtx.Constraints.Max.X), 0)
				return th.Text(ui.TextXS, c.Hint).Muted().Truncated().Layout(gtx)
			}))
		}
		d := layout.Flex{Alignment: layout.Baseline}.Layout(gtx, row...)
		d.Size.X = max(d.Size.X, column)
		return d
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(name),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, cleanLine(c.Description)).Muted().Truncated().Layout),
	)
}

// slashMatchesApart is slashMatches with the commands ahead of the skills, the
// list's order under their heads.
func slashMatchesApart(cmds []backend.ChatCommand, query string) []backend.ChatCommand {
	shown := slashMatches(cmds, query)
	slices.SortStableFunc(shown, func(a, b backend.ChatCommand) int { return boolRank(a.Skill) - boolRank(b.Skill) })
	return shown
}
