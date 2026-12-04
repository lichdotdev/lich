package main

// The branches, opened from the branch in the Git panel's header: the one HEAD
// is on first, the other local ones, then the remote ones and the tags, each
// behind a row that unfolds them.

import (
	"context"
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icGitTag = icons.Lucide("tag")

	gitPickerWidth  = unit.Dp(340)
	gitPickerHeight = unit.Dp(440)
	gitPickerSlot   = ui.Space(4) // a row's end: its check, its ⋯ or its chevron
)

const shortHashLen = 8

// The groups a row of the branches unfolds.
const (
	gitGroupRemote = "remote"
	gitGroupTags   = "tags"
)

// gitRefRow is one line of the branches: a ref, or the group that unfolds
// more of them. ref is the full name the log is narrowed by, so a tag and a
// branch of one name are two rows; branch is the local branch a session could
// be on. name is git's short name for the ref, origin/x for a remote branch,
// and worktree where a local branch is checked out. On a group, count is the
// refs it holds.
type gitRefRow struct {
	ref, branch, name, worktree string
	group                       string
	count                       int
	tag, head, remote           bool
}

// gitRefRows are the rows holding filter, with the refs of the groups open
// says are unfolded. A group nothing matched is left out.
func gitRefRows(refs []backend.GitRef, filter string, open func(group string) bool) []gitRefRow {
	filter = strings.ToLower(filter)
	var local, remotes, tags []gitRefRow
	for _, r := range refs {
		if !strings.Contains(strings.ToLower(r.Name), filter) {
			continue
		}
		switch r.Kind {
		case backend.GitRefLocal:
			row := gitRefRow{ref: "refs/heads/" + r.Name, branch: r.Name, name: r.Name, head: r.Head, worktree: r.Worktree}
			if r.Head {
				local = slices.Insert(local, 0, row)
				continue
			}
			local = append(local, row)
		case backend.GitRefTag:
			tags = append(tags, gitRefRow{ref: "refs/tags/" + r.Name, name: r.Name, tag: true})
		default:
			remotes = append(remotes, gitRefRow{ref: "refs/remotes/" + r.Name, name: r.Name, remote: true})
		}
	}
	rows := local
	add := func(group string, items []gitRefRow) {
		if len(items) == 0 {
			return
		}
		rows = append(rows, gitRefRow{group: group, count: len(items)})
		if open(group) {
			rows = append(rows, items...)
		}
	}
	add(gitGroupRemote, remotes)
	add(gitGroupTags, tags)
	return rows
}

// gitPicker is the branches' panel and what is typed in it.
type gitPicker struct {
	button ui.Clickable
	panel  ui.DropdownPanelState
	field  widget.Editor
	list   widget.List
	rows   map[string]*gitRowState
	groups map[string]bool
	create ui.Clickable
	// opened is whether the panel was up last frame: it opens with nothing
	// typed in it.
	opened bool
}

func (k *gitPicker) init() {
	k.list.Axis = layout.Vertical
	k.field.SingleLine, k.field.Submit = true, true
	k.rows, k.groups = map[string]*gitRowState{}, map[string]bool{}
}

// gitHeadName is the branch HEAD is on, or its short hash on a detached one.
func gitHeadName(view gitLogView, cur backend.DiffStats) string {
	if cur.Branch != "" {
		return cur.Branch
	}
	if i := slices.IndexFunc(view.refs.Refs, func(r backend.GitRef) bool { return r.Head }); i >= 0 {
		return view.refs.Refs[i].Name
	}
	return view.refs.Head[:min(len(view.refs.Head), shortHashLen)]
}

// branchButton is the branch in the header; a press opens the branches.
func (g *gitPanel) branchButton(gtx C, th *ui.Theme, view gitLogView, in gitPanelInput) D {
	k := &g.picker
	if k.panel.Opened() != k.opened {
		k.opened = k.panel.Opened()
		k.field.SetText("")
		g.editing = nil
	}
	if !k.opened {
		g.menuOpen = false
	}
	name := gitHeadName(view, in.cur)
	if name == "" {
		return D{}
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(gitBranchMax))
	b := th.Button(&k.button, gitCleanLine(name))
	b.Variant, b.Icon = ui.VariantGhost, icBranch
	pop := th.DropdownPanel(g.root, &k.panel, gitPickerWidth, func(gtx C, th *ui.Theme) D { return g.branchList(gtx, th, view, in) })
	pop.AlignEnd, pop.MaxHeight = true, gitPickerHeight
	return pop.Layout(gtx, b.Layout)
}

// branchList is the field that finds or names a branch, over the rows.
func (g *gitPanel) branchList(gtx C, th *ui.Theme, view gitLogView, in gitPanelInput) D {
	k := &g.picker
	typing := g.editing == nil && !g.menuOpen
	g.menuOpen = false
	submit := k.fieldEvents(gtx)
	typed := strings.TrimSpace(k.field.Text())
	rows := gitRefRows(view.refs.Refs, typed, func(group string) bool { return typed != "" || k.groups[group] })
	create := typed != "" && !slices.ContainsFunc(view.refs.Refs, func(r backend.GitRef) bool {
		return r.Kind == backend.GitRefLocal && r.Name == typed
	})
	// Enter takes the first ref the text finds, else makes the branch it names.
	first := slices.IndexFunc(rows, func(r gitRefRow) bool { return r.group == "" })
	if submit && typed != "" {
		if first >= 0 {
			g.pickRef(rows[first], in)
		} else if create {
			g.createHere(typed, in)
		}
	}
	for k.create.Clicked(gtx) {
		g.createHere(typed, in)
	}
	if typing && !gtx.Focused(&k.field) {
		gtx.Execute(key.FocusCmd{Tag: &k.field})
	}
	count := len(rows)
	if create {
		count++
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			field := th.Input(&k.field, i18n.T("git.panel.branchPlaceholder"))
			field.Bare, field.Height, field.Leading, field.LeadingSize = true, ui.Space(8), icPullSearch, ui.Space(3.5)
			return field.Layout(gtx)
		}),
		ui.VGap(1),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			return gitScroll(th, &k.list).Layout(gtx, count, func(gtx C, i int) D {
				if i == len(rows) {
					return th.PopoverRow(&k.create, func(gtx C, on *ui.Theme) D {
						return on.Text(ui.TextSM, i18n.T("git.branch.create", i18n.Args{"name": typed})).Truncated().Layout(gtx)
					}).Layout(gtx)
				}
				return g.pickerRow(gtx, th, rows[i], typed != "" && i == first, in)
			})
		}),
	)
}

// fieldEvents closes the panel on Escape and reports Enter.
func (k *gitPicker) fieldEvents(gtx C) (submit bool) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &k.field, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			k.panel.Close()
		}
	}
	for {
		ev, ok := k.field.Update(gtx)
		if !ok {
			return submit
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submit = true
		}
	}
}

// pickRef goes to a ref: its checkout here, the session on it, or a tag's
// history. A branch another worktree holds with no session on it has nowhere
// to go.
func (g *gitPanel) pickRef(row gitRefRow, in gitPanelInput) {
	sv, hasSession := in.sessions[row.branch]
	hasSession = hasSession && row.branch != ""
	switch act := gitBranchMenu(row, hasSession)[0].act; {
	case act == gitActCheckout, act == gitActCheckoutRemote, act == gitActOpenSession, act == gitActHistory:
		g.doBranch(act, row, sv, in)
	case row.head:
		g.picker.panel.Close()
	}
}

// createHere starts a branch at HEAD and goes to it, asking first when a
// session works in the checkout.
func (g *gitPanel) createHere(name string, in gitPanelInput) {
	g.picker.panel.Close()
	row := gitRefRow{ref: "refs/heads/" + name, branch: name, name: name}
	g.runBranchOp(i18n.T("git.branch.createFailed", i18n.Args{"name": name}), func(ctx context.Context, c *backend.Client, path string) error {
		return c.For(path).GitCreateBranch(ctx, path, name, "HEAD", api.GitUpstream{})
	}, func() {
		if in.here == nil {
			g.checkout(row)
			return
		}
		g.mu.Lock()
		g.asked = &gitConfirm{row: row, session: in.here.Label}
		g.mu.Unlock()
		g.invalidate()
	})
}

// pickerRow is a ref, or the group that unfolds more of them; lit is the one
// Enter takes.
func (g *gitPanel) pickerRow(gtx C, th *ui.Theme, row gitRefRow, lit bool, in gitPanelInput) D {
	if row.group != "" {
		return g.groupRow(gtx, th, row)
	}
	r := gitRow(g.picker.rows, row.ref)
	entries := func() []ui.MenuEntry { return g.branchEntries(row, in) }
	menu := r.menu.Opened() || r.context.Opened()
	g.menuOpen = g.menuOpen || menu
	renaming := g.editing != nil && !g.editing.create && g.editing.from.ref == row.ref
	for r.click.Clicked(gtx) {
		// The ⋯ sits inside the row, so its click reaches the row too.
		if !renaming && !r.more.Hovered() {
			g.pickRef(row, in)
		}
	}
	pr := th.PopoverRow(&r.click, func(gtx C, on *ui.Theme) D {
		return g.refLine(gtx, on, r, row, renaming, in, func(gtx C) D {
			return on.DropdownMenu(g.root, &r.menu, entries()).Layout(gtx, func(gtx C) D {
				return on.Tooltip(g.root, &r.moreTip, i18n.T("git.branch.options", i18n.Args{"name": row.name})).Layout(gtx, func(gtx C) D {
					return on.CornerButton(&r.more, icGroupMore, r.menu.Opened()).Layout(gtx)
				})
			})
		})
	})
	pr.Lit = lit || menu
	line := func(gtx C) D { return th.ContextMenuLazy(g.root, &r.context, entries).Layout(gtx, pr.Layout) }
	if e := g.editing; e == nil || !e.create || e.from.ref != row.ref {
		return line(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line),
		layout.Rigid(func(gtx C) D { return g.newBranchRow(gtx, th) }),
	)
}

// refLine is a row's name, or the field renaming it, what holds the branch
// elsewhere, and the check of the one HEAD is on, which gives way to more
// under the pointer.
func (g *gitPanel) refLine(gtx C, th *ui.Theme, r *gitRowState, row gitRefRow, renaming bool, in gitPanelInput, more layout.Widget) D {
	note := ""
	if sv, ok := in.sessions[row.branch]; ok && row.branch != "" && !row.head {
		note = sv.Label
	} else if row.worktree != "" && !row.head {
		note = i18n.T("git.branch.inWorktree")
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			if renaming {
				return g.renameField(gtx, th)
			}
			return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextSM, gitCleanLine(row.name)).Truncated().Layout),
				layout.Rigid(func(gtx C) D {
					if note == "" {
						return D{}
					}
					return layout.Inset{Left: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, gitCleanLine(note)).Muted().Truncated().Layout)
				}),
			)
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			side := gtx.Dp(gitPickerSlot)
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			switch {
			case r.click.Hovered() || r.menu.Opened() || r.context.Opened():
				return more(gtx)
			case row.head:
				return icCheck.Layout(gtx, gitPickerSlot, th.Foreground)
			}
			return D{Size: image.Pt(side, side)}
		}),
	)
}

func (g *gitPanel) groupRow(gtx C, th *ui.Theme, row gitRefRow) D {
	k := &g.picker
	r := gitRow(k.rows, "group:"+row.group)
	for r.click.Clicked(gtx) {
		k.groups[row.group] = !k.groups[row.group]
		gtx.Execute(op.InvalidateCmd{})
	}
	label, ic := i18n.T("git.panel.remoteBranches"), icChevronRight
	if row.group == gitGroupTags {
		label = i18n.T("git.panel.tags")
	}
	if k.groups[row.group] || k.field.Len() > 0 {
		ic = icChevronDown
	}
	return layout.Inset{Top: ui.Space(2)}.Layout(gtx, th.PopoverRow(&r.click, func(gtx C, on *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(on.Text(ui.TextSM, label).Muted().Layout),
			ui.Gap(1.5),
			layout.Flexed(1, on.Text(ui.TextXS, strconv.Itoa(row.count)).Muted().Layout),
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, gitPickerSlot, on.MutedForeground) }),
		)
	}).Layout)
}
