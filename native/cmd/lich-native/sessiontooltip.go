package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// namedConflicts is how many conflicting files the tooltip names before
// counting the rest.
const namedConflicts = 3

var (
	icSandboxed = icons.Lucide("shield")
	icConflict  = icons.Lucide("triangle-alert")
	icBranch    = icons.Lucide("git-branch")
)

// tipSaidLines is how much of the agent's closing words the tooltip previews.
const tipSaidLines = 2

// tipWidth is the tooltip's content, the same for every session, so moving
// down the list never resizes it.
var tipWidth = ui.Space(64)

// sessionTooltip is what the card's one line has no room for: the whole name
// with what the session is doing and for how long, then where it works (its
// branch and changes, its worktree's folder, its pull request and its standing
// against the base), what is out of the ordinary, and last its model. A
// finished turn's closing words stand under the name.
func sessionTooltip(th *ui.Theme, sv *sessionView) layout.Widget {
	th = th.On(th.Popover)
	head := []layout.Widget{tipTitle(th, sv)}
	if rung, ok := statusRung(th, sv); ok {
		head = append(head, rung)
	}
	groups := []layout.Widget{ui.Stack(1, head...)}
	add := func(widgets ...layout.Widget) {
		if len(widgets) > 0 {
			groups = append(groups, ui.Stack(1, widgets...))
		}
	}
	add(placeSections(th, sv)...)
	add(conflictSections(th, sv.base)...)
	var notes []layout.Widget
	if len(sv.sandbox.SkippedLinks) > 0 {
		notes = append(notes, sandboxSection(th, sv.sandbox))
	}
	if len(sv.Brought) > 0 {
		notes = append(notes, para(th.Text(ui.TextXS, broughtLine(sv.Brought)).Muted()).Layout)
	}
	add(append(notes, scheduleTipSections(th, sv, time.Now())...)...)
	if sv.running != "" {
		add(modelSection(th, sv.Model, sv.running))
	}
	return func(gtx C) D {
		width := min(gtx.Dp(tipWidth), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
		shown := groups
		if words := saidSection(th, sv); words != nil {
			shown = slices.Insert(slices.Clone(groups), 1, words)
		}
		return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, ui.Stack(2, shown...))
	}
}

// saidSection previews the finished turn's closing words, nil for none.
func saidSection(th *ui.Theme, sv *sessionView) layout.Widget {
	if sv.said == nil {
		return nil
	}
	line := sv.said()
	if line == "" {
		return nil
	}
	words := th.Text(ui.TextXS, line).In(th.Soft())
	words.MaxLines = tipSaidLines
	return words.Layout
}

// tipTitle is the tooltip's first line: the name, wrapped rather than cut, and
// the status in the corner. The tooltip is redrawn when its age changes.
func tipTitle(th *ui.Theme, sv *sessionView) layout.Widget {
	return func(gtx C) D {
		children := []layout.FlexChild{layout.Flexed(1, para(th.Text(ui.TextSM, sv.Label).Weight(font.Medium)).Layout)}
		word, ink, age, aged := statusWord(th, sv)
		if word != "" {
			children = append(children, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, word).In(ink).Layout))
		}
		if word != "" && aged {
			children = append(children, ui.Gap(1.5), layout.Rigid(th.Text(ui.TextXS, formatAge(age)).Muted().Mono().Layout))
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(nextAgeChange(age))})
		}
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
	}
}

// placeSections are the lines of where the session works.
func placeSections(th *ui.Theme, sv *sessionView) []layout.Widget {
	var out []layout.Widget
	if sv.git.Branch != "" {
		out = append(out, branchSection(th, sv))
	}
	if folder := tipFolder(sv); folder != "" {
		line := para(th.Text(ui.TextXS, folder).Muted().Mono())
		out = append(out, func(gtx C) D {
			return ui.IconLine(gtx, icGroupFolder, th.MutedForeground, layout.Flexed(1, line.Layout))
		})
	}
	if line, ok := prBaseSection(th, sv); ok {
		out = append(out, line)
	}
	return out
}

// tipFolder is the folder to name: the worktree's own, the subfolder the
// session went into, or the whole path once it left its checkout. "" for a
// session at the root of the project, which the tab already names.
func tipFolder(sv *sessionView) string {
	root := ""
	if sv.Path != "" {
		root = baseName(sv.path)
	}
	switch {
	case sv.host != "":
		return unknownCwd(sv.host)
	case sv.shown == "" || sv.shown == sv.path:
		return root
	}
	sub, inside := strings.CutPrefix(sv.shown, sv.path)
	if !inside || sv.path == "" || !strings.ContainsAny(sub[:1], `/\`) {
		return backend.IDOf(sv.shown)
	}
	return strings.TrimLeft(root+sub, `/\`)
}

// broughtLine names what a subagent card brought of the user's setup, by
// the names Settings › Subagents shows them under.
func broughtLine(ids []string) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		kind, name, ok := strings.Cut(id, ":")
		switch {
		case !ok:
			names[i] = subagentItemName(api.SubagentCardItem{ID: id, Kind: api.SubagentBringAlso})
		case kind == api.SubagentBringPlugin:
			names[i], _, _ = strings.Cut(name, "@")
		default:
			names[i] = name
		}
	}
	return i18n.T("sidebar.sessionTooltip.brought", i18n.Args{"items": strings.Join(names, ", ")})
}

// para lets a label wrap instead of truncating.
func para(l ui.LabelStyle) ui.LabelStyle {
	l.MaxLines = 0
	return l
}

// sandboxSection names what a confined session's sandbox left out of its home
// for being a symlink.
func sandboxSection(th *ui.Theme, s sandboxEvent) layout.Widget {
	line := th.Text(ui.TextXS, i18n.T("sidebar.sessionTooltip.notMounted", i18n.Args{"paths": strings.Join(s.SkippedLinks, ", ")})).Muted()
	return func(gtx C) D { return ui.IconLine(gtx, icSandboxed, line.Color, layout.Flexed(1, para(line).Layout)) }
}

// branchSection is the branch, wrapped rather than cut, and the checkout's
// changes at its line's end.
func branchSection(th *ui.Theme, sv *sessionView) layout.Widget {
	children := []layout.FlexChild{layout.Flexed(1, para(th.Text(ui.TextXS, sv.git.Branch).Mono()).Layout)}
	if sv.git.Files > 0 {
		children = append(children, ui.Gap(2), layout.Rigid(th.DiffStat(sv.git.Added, sv.git.Deleted).Layout))
	}
	return func(gtx C) D { return ui.IconLine(gtx, icBranch, th.MutedForeground, children...) }
}

// prBaseSection is the session's pull request, then how far its branch is
// behind the base. ok is false when there is neither.
func prBaseSection(th *ui.Theme, sv *sessionView) (layout.Widget, bool) {
	var children []layout.FlexChild
	if sv.git.Branch != "" && sv.pr != nil && sv.prForge() != "" {
		l := prLookOf(th, sv.pr, sv.prForge())
		children = append(children, layout.Rigid(func(gtx C) D { return l.glyph.Layout(gtx, 12, l.tone) }), ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextXS, l.number).In(l.tone).Layout))
	}
	if b := sv.base; b != nil && b.Behind > 0 {
		if len(children) > 0 {
			children = append(children, ui.Gap(2))
		}
		behind := para(th.Text(ui.TextXS, i18n.T("git.baseStatus.behind", i18n.Args{"count": b.Behind, "base": b.Base})).Muted())
		children = append(children, layout.Flexed(1, behind.Layout))
	}
	if len(children) == 0 {
		return nil, false
	}
	return func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...) }, true
}

// conflictSections are the files a merge of the base would collide on now: how
// many, then the first of them.
func conflictSections(th *ui.Theme, b *backend.BaseStatus) []layout.Widget {
	if b == nil || len(b.Conflicts) == 0 {
		return nil
	}
	line := th.Text(ui.TextXS, i18n.T("git.baseStatus.conflict", i18n.Args{"count": len(b.Conflicts)})).In(th.ToneWait)
	return []layout.Widget{
		func(gtx C) D { return ui.IconLine(gtx, icConflict, line.Color, layout.Flexed(1, line.Layout)) },
		conflictPaths(th, b.Conflicts),
	}
}

// modelRun is a stretch of the model line; name marks a model name set inside
// the sentence, drawn in mono to stand apart from its words.
type modelRun struct {
	text string
	name bool
}

// modelRuns is the model line: the model running, and the one the session
// opened on when the two differ. requested is "" for a session opened on the
// provider's default, which nothing can differ from.
func modelRuns(requested, running string) []modelRun {
	if requested == "" || sameModel(requested, running) {
		return []modelRun{{text: formatModel(running)}}
	}
	names := map[string]string{"requested": formatModel(requested), "running": formatModel(running)}
	var runs []modelRun
	for i, part := range strings.Split(i18n.T("sidebar.sessionTooltip.modelChanged", i18n.Args{
		"requested": valueMarker + "requested" + valueMarker,
		"running":   valueMarker + "running" + valueMarker,
	}), valueMarker) {
		if i%2 == 1 {
			runs = append(runs, modelRun{text: names[part], name: true})
		} else if part != "" {
			runs = append(runs, modelRun{text: part})
		}
	}
	return runs
}

func modelSection(th *ui.Theme, requested, running string) layout.Widget {
	return func(gtx C) D {
		var children []layout.FlexChild
		for _, r := range modelRuns(requested, running) {
			l := th.Text(ui.TextXS, r.text).Muted()
			if r.name {
				l = l.Mono()
			}
			children = append(children, layout.Rigid(l.Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

// sameModel is whether running is the model requested asked for: equal once
// both are shortened, or requested is the family alias ("opus") of a full id
// ("claude-opus-5-5", snapshot suffix or not). A context suffix on the alias
// ("opus[1m]") names the same model.
func sameModel(requested, running string) bool {
	requested, _, _ = strings.Cut(requested, "[")
	short := formatModel(running)
	if formatModel(requested) == short {
		return true
	}
	family, _, _ := strings.Cut(short, " ")
	return requested == family
}

func conflictPaths(th *ui.Theme, paths []string) layout.Widget {
	var rows []layout.Widget
	for _, p := range paths[:min(len(paths), namedConflicts)] {
		rows = append(rows, para(th.Text(ui.TextXS, p).Muted().Mono()).Layout)
	}
	if more := len(paths) - namedConflicts; more > 0 {
		rows = append(rows, th.Text(ui.TextXS, i18n.T("sidebar.sessionTooltip.morePaths", i18n.Args{"count": more})).Muted().Layout)
	}
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(4.5)}.Layout(gtx, ui.Stack(0.5, rows...))
	}
}

func plural(n int, one, other string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + other
}
