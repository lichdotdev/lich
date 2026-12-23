package main

import (
	"image"
	"slices"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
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
	return footerButton(gtx, th, &u.root, &p.subagentsChip, i18n.T("chat.subagents.title"), true, false, glyphText(providerIcon(sv.Kind), label))
}

// subagentWords is a subagent's state in words with how long it ran: "running
// · 31s", "failed · 8s", "stopped · 8s", or the time alone once it completed.
func subagentWords(gtx C, a backend.ChatSubagent) string {
	took := took(gtx, a.Started, a.Ended)
	switch a.State {
	case api.SubagentRunning:
		return i18n.T("chat.subagents.state.running") + " · " + took
	case api.SubagentCompleted:
		return took
	case api.SubagentFailed:
		return i18n.T("chat.subagents.state.failed") + " · " + took
	}
	return i18n.T("chat.subagents.state.stopped") + " · " + took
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
		return toolsEmpty(gtx, th, i18n.T("chat.subagents.title"), i18n.T("chat.subagents.none"))
	}
	running := slices.IndexFunc(subagents, func(a backend.ChatSubagent) bool { return a.State != api.SubagentRunning })
	if running < 0 {
		running = len(subagents)
	}
	var lines []layout.Widget
	for _, a := range subagents {
		lines = append(lines, func(gtx C) D {
			return subagentRow(gtx, th, sv.Kind, a)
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
func subagentRow(gtx C, th *ui.Theme, kind string, a backend.ChatSubagent) D {
	name, desc := subagentNames(a)
	words := agentWords(th, subagentWords(gtx, a), a.State == api.SubagentRunning, a.State == api.SubagentFailed)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(pickerRowH))
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(pickerRowH)
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return agentLine(gtx, th, kind, a.State == api.SubagentFailed, th.Text(ui.TextSM, cleanLine(name)), th.Text(ui.TextXS, cleanLine(desc)).Muted(), words)
		})
	})
}

// agentWords is an agent's state in words as its line ends them: shimmering
// while it runs, Destructive once it failed, muted otherwise.
func agentWords(th *ui.Theme, words string, running, failed bool) ui.LabelStyle {
	l := th.Text(ui.TextXS, words).Muted()
	switch {
	case running:
		return l.Shimmer()
	case failed:
		return l.In(th.Destructive)
	}
	return l
}

// agentLine is an agent's line in a panel: the mark of the provider that runs
// it, Destructive once it failed, its name and the muted words after it, and
// its state in words.
func agentLine(gtx C, th *ui.Theme, kind string, failed bool, name, desc, words ui.LabelStyle) D {
	ink := th.MutedForeground
	if failed {
		ink = th.Destructive
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return providerIcon(kind).Layout(gtx, toolsGlyph, ink) }),
		ui.Gap(2),
		layout.Rigid(toolsName(name.Truncated().Layout)),
		ui.Gap(2),
		layout.Flexed(1, desc.Truncated().Layout),
		ui.Gap(toolsMetaGap),
		layout.Rigid(words.Layout),
	)
}
