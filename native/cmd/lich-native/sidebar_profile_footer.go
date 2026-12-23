package main

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icProfileFooter = icons.Lucide("chevrons-up-down")

// profileFooter is the panel's last line: the account new sessions of the
// provider in focus spend in the shown project, with its five-hour usage,
// opening a panel with the rest of its usage over the menu that changes it.
type profileFooter struct {
	panel ui.DropdownPanelState
	hover ui.Clickable // the row's hover; the panel takes the press
	rows  map[string]*ui.Clickable
	reset resetUse
	// watching is the reading the row keeps fresh, unwatch the call that lets
	// it go; nil while it follows none.
	watching string
	unwatch  func()
}

// profileFocus is one provider's line: its book, the project and the profile
// that project's new sessions of it are born in.
type profileFocus struct {
	kind    string
	book    *profileBook
	project backend.Project
	choice  projectProfile
}

// profilePick is a footer menu choice: the project's profile setting for one
// provider, "" to follow Global again.
type profilePick struct{ key, projectID, value string }

// focusedProfile is the footer's line: the active card's provider, the
// default one for a terminal or no card. False when there is no project or
// that provider has fewer than two logins to pick between.
func (m *model) focusedProfile() (profileFocus, bool) {
	p, ok := m.project()
	if !ok {
		return profileFocus{}, false
	}
	return m.profileFocusOf(m.focusedKind(), p)
}

// focusedKind is the provider the account row follows: the active card's,
// the default one for a terminal or no card.
func (m *model) focusedKind() string {
	if sv, ok := m.activeSession(); ok && sv.Kind != "shell" {
		return sv.Kind
	}
	return m.newSessionKind()
}

func (m *model) profileFocusOf(kind string, p backend.Project) (profileFocus, bool) {
	book := m.profileBook(kind)
	if book == nil || len(book.loggedIn()) < 2 {
		return profileFocus{}, false
	}
	return profileFocus{kind: kind, book: book, project: p, choice: m.providers.projectProfile(kind, p.ID)}, true
}

// otherProfileFoci are the lines of every other enabled provider with
// profiles, for the menu's Other providers.
func (m *model) otherProfileFoci(f profileFocus) []profileFocus {
	var out []profileFocus
	for _, lp := range m.launchProviders() {
		if lp.id == f.kind {
			continue
		}
		if o, ok := m.profileFocusOf(lp.id, f.project); ok {
			out = append(out, o)
		}
	}
	return out
}

// profileEntries are the logins of f's provider, its profile checked, each
// with its five-hour usage, then Use Global while the project sets its own.
func (m *model) profileEntries(th *ui.Theme, f profileFocus, act *sidebarAction) []ui.MenuEntry {
	key := f.book.provider.key
	var out []ui.MenuEntry
	for _, p := range f.book.loggedIn() {
		plan, ok := planFor(m.quota.plans(profileQuotaKey(f.book.provider, p.Slug)), f.kind)
		usage, limited := profileUsage(plan, ok)
		out = append(out, ui.MenuEntry{
			Kind: ui.MenuRadioItem, Label: p.Name, Checked: p.Slug == f.choice.shown,
			Shortcut: usage, ShortcutDestructive: limited,
			Lead: func(gtx C, size unit.Dp) D { return profileAvatar(gtx, th, f.book.look(p.Slug), size) },
			OnClick: func() {
				act.profilePick = profilePick{key: key, projectID: f.project.ID, value: profileChoiceValue(p.Slug, f.project.ID)}
			},
		})
	}
	if f.choice.own {
		out = append(out, ui.MenuEntry{Kind: ui.MenuSeparator}, ui.MenuEntry{
			Label:   i18n.T("sidebar.sidebarProfile.useGlobal", i18n.Args{"profile": f.book.nameOf(f.choice.global)}),
			OnClick: func() { act.profilePick = profilePick{key: key, projectID: f.project.ID} },
		})
	}
	return out
}

// profileUsageRows are the blocks at the top of the panel: the usage of the
// account new sessions are born in, the same blocks the plan quota's tooltip
// draws, with a way to spend a limit reset on Claude Code. Only Claude Code and
// Codex are read per profile: any other provider says so in a line rather
// than draw the machine's reading under a profile that may be another account,
// unless the profile is Personal, the machine's own login, and it has a plan.
// Nil while the first reading is in flight, so nothing is drawn over an empty
// answer.
func profileUsageRows(th *ui.Theme, f profileFocus, plan backend.QuotaPlan, loaded bool, now time.Time, use *resetUse) []layout.Widget {
	note := func(text string) []layout.Widget {
		return []layout.Widget{para(th.Text(ui.TextXS, text).Muted()).Layout}
	}
	switch {
	case f.book != nil && f.book.provider.quotaPrefix == "" && !(loaded && effectiveProfile(f.choice.shown) == personalProfile):
		return note(i18n.T("shell.planQuota.noUsage", i18n.Args{"provider": f.book.provider.label}))
	case !loaded:
		return nil
	case plan.Status == "signed-out":
		return note(i18n.T("settings.planUsageSetting.signedOut"))
	case plan.Status != "ok":
		return note(i18n.T("shell.planQuota.unreadable"))
	}
	if f.kind != claudeKind {
		use = nil
	}
	head := []layout.Widget{tipHead(th, planTitle(plan), "")}
	if account := accountLine(plan); account != "" {
		head = append(head, para(th.Text(accountSize, account).Leading(accountLeading).Muted().Mono()).Layout)
	}
	return append(head, usageBlocks(th, plan, now, use)...)
}

// footerEntries is the footer's menu: the focused provider's logins, then a
// submenu per other provider with profiles.
func (m *model) footerEntries(th *ui.Theme, f profileFocus, act *sidebarAction) []ui.MenuEntry {
	title := i18n.T("sidebar.sidebarProfile.footerTitle", i18n.Args{"provider": f.book.provider.label, "project": f.project.Name})
	out := append([]ui.MenuEntry{{Kind: ui.MenuLabel, Label: title}}, m.profileEntries(th, f, act)...)
	others := m.otherProfileFoci(f)
	if len(others) == 0 {
		return out
	}
	var sub []ui.MenuEntry
	for _, o := range others {
		sub = append(sub, ui.MenuEntry{Kind: ui.MenuSubTrigger, Label: o.book.provider.label, Icon: providerIcon(o.kind), Sub: m.profileEntries(th, o, act)})
	}
	return append(out, ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Kind: ui.MenuSubTrigger, Label: i18n.T("sidebar.sidebarProfile.otherProviders"), Sub: sub})
}

// layout is the account card: the provider's mark in the rows' node column,
// the profile's name (the provider's with no profiles), its plan and the
// chevrons of the panel, over its five-hour usage, width wide.
func (pf *profileFooter) layout(gtx C, th *ui.Theme, root *ui.Root, m *model, a sidebarAccount, act *sidebarAction, width unit.Dp) D {
	card := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return pf.hover.Layout(gtx, func(gtx C) D { return pf.card(gtx, th, a) })
	}
	return pf.dropdown(th, root, m, a, act, width).Above().Layout(gtx, card)
}

func (pf *profileFooter) card(gtx C, th *ui.Theme, a sidebarAccount) D {
	f := a.profile
	name := a.plan.Name
	if f.book != nil {
		name = f.book.nameOf(f.choice.shown)
	}
	bg := th.Raised()
	if pf.panel.Opened() || pf.hover.Hovered() {
		bg = th.Lifted()
	}
	on := th.On(bg)
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		row := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, on, a.kind, 2*sessionTreeRingR, markPixel) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D { return accountName(gtx, on, name, a.plan.Plan) }),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D { return icProfileFooter.Layout(gtx, ui.Space(3.5), on.MutedForeground) }),
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})}
	if w, ok := footerWindow(a.plan); a.loaded && ok {
		rows = append(rows, ui.VGap(2), layout.Rigid(func(gtx C) D { return accountUsage(gtx, on, w) }))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
		func(gtx C) D {
			return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		},
	)
}

// accountName is the profile's name and its plan: the plan is measured first,
// so a long name truncates instead of squeezing it out.
func accountName(gtx C, th *ui.Theme, name, plan string) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return th.Text(ui.TextSM, name).Weight(font.SemiBold).Truncated().Layout(gtx)
		}),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, plan).Muted().Truncated().Layout),
	)
}

// accountUsage is the card's second line: the window's length, its bar and
// what is spent of it, or that it is locked.
func accountUsage(gtx C, th *ui.Theme, w backend.QuotaWindow) D {
	tone := toneOf(float64(w.Percent))
	reading := fmt.Sprintf("%d%%", w.Percent)
	if w.LockedReason != "" {
		tone, reading = toneDestructive, i18n.T("shell.planQuota.locked")
	}
	ink, bar := th.Foreground, th.Foreground
	if c := toneColor(th, tone); c != th.MutedForeground {
		ink, bar = c, c
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.Text2XS, strings.ToUpper(shortWindow(w.Seconds))).In(th.Faint()).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D { return th.GaugeBar(gtx, w.Percent, bar) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.Text2XS, reading).In(ink).Mono().Layout),
	)
}

// dropdown is the account's panel, width wide: the row's, or the rail's
// profile button's, which open the same one.
func (pf *profileFooter) dropdown(th *ui.Theme, root *ui.Root, m *model, a sidebarAccount, act *sidebarAction, width unit.Dp) ui.DropdownPanelStyle {
	if !pf.panel.Opened() {
		pf.reset.pending = ""
	}
	pf.reset.act, pf.reset.profile, pf.reset.key = act, effectiveProfile(a.profile.choice.shown), a.key
	return th.DropdownPanel(root, &pf.panel, width, func(gtx C, th *ui.Theme) D { return pf.panelBody(gtx, th, m, a, act) })
}
