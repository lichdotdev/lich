package main

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The native subagents of a chat (api.ChatSubagents), the ones its agent runs
// inside its own process rather than as a lich session, are counted by a pill
// in the activity strip while one runs, apart from the sessions' pill since
// none of them opens. Its panel lists each one's type, the call's words for
// it and its running time; a row does nothing.

// chatSubagentsPanel is the panel's kind in chatTools.
const chatSubagentsPanel = "subagents"

// runningSubagents counts the subagents that run.
func runningSubagents(subagents []backend.ChatSubagent) int {
	n := 0
	for _, a := range subagents {
		if a.State == api.SubagentRunning {
			n++
		}
	}
	return n
}

// subagentsOrdered is the subagents as the panel lists them: those running
// first, each group newest first.
func subagentsOrdered(subagents []backend.ChatSubagent) []backend.ChatSubagent {
	out := slices.Clone(subagents)
	slices.Reverse(out)
	slices.SortStableFunc(out, func(a, b backend.ChatSubagent) int {
		return boolRank(b.State == api.SubagentRunning) - boolRank(a.State == api.SubagentRunning)
	})
	return out
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// subagentsChipActs opens or shuts the panel on a click of the chip.
func (u *window) subagentsChipActs(gtx C, p *chatPane) {
	if !p.subagentsChip.click.Clicked(gtx) {
		return
	}
	if p.tools.kind == chatSubagentsPanel {
		p.tools.shut()
		return
	}
	p.openPanel(chatSubagentsPanel)
}

// subagentsChip counts the subagents running, lit while their panel is open;
// none while none runs.
func (u *window) subagentsChip(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	n := runningSubagents(u.model.chat.subagentsOf(sv.ID))
	if n == 0 {
		return D{}
	}
	p.subagentsChip.pressed = p.tools.kind == chatSubagentsPanel
	label := i18n.T("chat.subagents.count", i18n.Args{"count": n})
	return footerButton(gtx, th, &u.root, &p.subagentsChip, i18n.T("chat.subagents.title"), true, false, glyphText(icToolAgent, label))
}

// subagentState is a subagent's glyph and how it ended in words where the
// glyph alone does not say it: "" while it runs and once it completed.
func subagentState(th *ui.Theme, a backend.ChatSubagent) (*icons.Icon, color.NRGBA, string) {
	switch a.State {
	case api.SubagentRunning:
		return icToolsPending, th.ToneWait, ""
	case api.SubagentCompleted:
		return icCheck, th.TonePass, ""
	case api.SubagentFailed:
		return icToolsFailed, th.Destructive, i18n.T("chat.subagents.state.failed")
	}
	return icToolsOff, th.MutedForeground, i18n.T("chat.subagents.state.stopped")
}

// subagentNames is the row's name and the muted words after it: the call's
// words and the type, or the type alone where the call gave no words.
func subagentNames(a backend.ChatSubagent) (name, desc string) {
	if a.Description == "" {
		return a.Type, ""
	}
	return a.Description, a.Type
}

func (u *window) subagentsView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	subagents := subagentsOrdered(u.model.chat.subagentsOf(sv.ID))
	if len(subagents) == 0 {
		return toolsNote(gtx, th, i18n.T("chat.subagents.none"))
	}
	running := slices.IndexFunc(subagents, func(a backend.ChatSubagent) bool { return a.State != api.SubagentRunning })
	if running < 0 {
		running = len(subagents)
	}
	var lines []layout.Widget
	for i, a := range subagents {
		if i == 0 && running > 0 {
			lines = append(lines, toolsGroupLine(th, i18n.T("chat.tools.group.running"), ""))
		}
		if i == running {
			lines = append(lines, toolsGroupLine(th, i18n.T("chat.tools.group.ended"), ""))
		}
		lines = append(lines, func(gtx C) D {
			return subagentRow(gtx, th, a)
		})
	}
	count := ""
	if running > 0 {
		count = i18n.T("chat.tools.running", i18n.Args{"count": running})
	}
	head := func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.subagents.title"), count, nil) }
	return t.scrolled(gtx, th, head, lines, nil)
}

// subagentRow is a subagent's line, on a picker row's height and inset with
// no hover, since it opens nothing.
func subagentRow(gtx C, th *ui.Theme, a backend.ChatSubagent) D {
	ic, ink, state := subagentState(th, a)
	name, desc := subagentNames(a)
	meta := took(gtx, a.Started, a.Ended)
	if state != "" {
		meta = state + " · " + meta
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(pickerRowH))
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(pickerRowH)
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return toolsRow(gtx, th, ic, ink, th.Text(ui.TextSM, cleanLine(name)), th.Text(ui.TextXS, cleanLine(desc)).Muted(), meta)
		})
	})
}
