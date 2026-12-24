package main

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	providerRowPadX = ui.Space(2)
	providerRowPadY = ui.Space(2) // a row 36 tall
	// The same 36 around a row that may hold a button: the box is its height.
	providerRowFit = ui.Space(1)
	// The box holds the largest book mark, Cursor's 15 cells at the
	// sidebar's 1dp, so every name starts on one line.
	providerMarkBox    = ui.Space(4)
	providerTriggerW   = ui.Space(64) // ProviderSelect's w-64
	providerChevron    = ui.Space(3.5)
	providerChevronGap = ui.Space(3)
	// Under the switches, not the chevrons.
	providerAddInsetR = providerRowPadX + providerChevron + providerChevronGap
	providerTitleGap  = ui.Space(4)
	icProviderOpen    = icons.Lucide("chevron-right")
	icProviderBack    = icons.Lucide("chevron-left")
	icProviderAdd     = icons.Lucide("plus")
	icProviderDocs    = icons.Lucide("external-link")
	icProviderCheck   = icons.Lucide("refresh-cw")
)

// providerPaneRows are ProvidersPane's rows under the pane's header, base of
// them already drawn: the list, or one provider's screen when its row was
// opened and the provider is still on.
func (s *settingsScreen) providerPaneRows(th *ui.Theme, values scopedValues, base int) []layout.Widget {
	m := s.providers.snapshot()
	if !m.loaded {
		return []layout.Widget{mutedLine(th, i18n.T("settings.providersPane.detecting"))}
	}
	if p, ok := s.providerScreen(); ok {
		return s.providerScreenRows(th, values, m, p, base)
	}
	return s.providerListRows(th, values, m, base)
}

// providerScreen is the provider whose screen is open. One turned off while
// its screen was open resolves back to the list, as the nav resolves an id it
// can no longer place.
func (s *settingsScreen) providerScreen() (providerInfo, bool) {
	p, ok := s.providers.snapshot().find(s.providers.open)
	return p, ok && p.enabled
}

// providerRow is rowFor plus what drawRow does to a row it draws: Use Global,
// and the light the search leaves on the row it chose.
func (s *settingsScreen) providerRow(gtx C, e settingEntry, values scopedValues) settingRow {
	r := s.rowFor(e, values)
	if r.reset != nil && r.reset.Clicked(gtx) {
		s.useGlobal(e.key, s.scope)
		s.refresh()
	}
	if s.lit == e.titleText() && gtx.Now.Before(s.litUntil) {
		r.lit = min(1, float32(s.litUntil.Sub(gtx.Now))/float32(settingsLitFadingFor))
		gtx.Execute(op.InvalidateCmd{})
	}
	return r
}

// scrollToBlock scrolls to the block titled title, at the pane's row index
// at, when the search chose it.
func (s *settingsScreen) scrollToBlock(title string, at int) {
	rows := sectionByID(sectionProviders).rows
	if s.scrollTo >= 0 && s.scrollTo < len(rows) && rows[s.scrollTo].titleText() == title {
		s.pane.ScrollTo(at)
		s.scrollTo = -1
	}
}

// providerPaneClicks carries out the clicks that change what the Providers
// pane lists, a provider's row, the way back and the fold, before its rows
// are built.
func (s *settingsScreen) providerPaneClicks(gtx C) {
	pr := &s.providers
	if pr.back.Clicked(gtx) {
		pr.open = ""
	}
	if pr.addToggle.Clicked(gtx) {
		pr.adding = !pr.adding
	}
	for id, st := range pr.rows {
		if st.open.Clicked(gtx) {
			pr.open = id
			// What its chats offered is written by them, after the book was read.
			s.providersChanged()
		}
	}
}

// providerListRows are the list: the default provider, the view new sessions
// open in, the enabled providers each a row that opens its screen, and the
// fold of the ones that are off.
func (s *settingsScreen) providerListRows(th *ui.Theme, values scopedValues, m providersMachine, base int) []layout.Widget {
	pr := &s.providers
	enabled := m.enabled()
	var off []providerInfo
	for _, p := range m.list {
		if !p.enabled {
			off = append(off, p)
		}
	}
	// Opened by hand, except on a machine with nothing on: there the list of
	// what could be turned on is all this pane has to say.
	if !pr.addingSet {
		pr.adding, pr.addingSet = len(enabled) == 0, true
	}
	var rows []layout.Widget
	if len(enabled) > 0 {
		s.scrollToBlock(i18n.T("settings.providersPane.defaultTitle"), base+len(rows))
		rows = append(rows, func(gtx C) D { return s.providerDefaultRow(gtx, th, values, m, true) })
		if !s.inProject() {
			s.scrollToBlock(sessionViewEntry.titleText(), base+len(rows))
			rows = append(rows, func(gtx C) D { return s.sessionViewRow(gtx, th, values, false) })
		}
		rows = append(rows, func(gtx C) D { return layout.Spacer{Height: ui.Space(6)}.Layout(gtx) })
	}
	for _, p := range enabled {
		rows = append(rows, func(gtx C) D { return s.providerListRow(gtx, th, values, m, p) })
	}
	if len(off) > 0 {
		rows = append(rows, func(gtx C) D { return s.providerAddToggle(gtx, th, len(off)) })
		if pr.adding {
			rows = append(rows, func(gtx C) D { return s.providerAddList(gtx, th, off) })
		}
	}
	if s.inProject() && len(enabled) > 0 {
		rows = append(rows, s.globalElsewhere(th, false))
	}
	return rows
}

// providerDefaultRow is DefaultProviders: one row, in the scope system. A
// project's own default is a change from Global like any other overridable
// row, and Use Global is what clears it.
func (s *settingsScreen) providerDefaultRow(gtx C, th *ui.Theme, values scopedValues, m providersMachine, first bool) D {
	e := settingEntry{titleKey: "settings.providersPane.defaultTitle", key: providerDefaultKey, scope: scopeOverridable}
	r := s.providerRow(gtx, e, values)
	list := m.launchList()
	global := resolveProjectDefaultProvider(list, m.globals[providerDefaultKey], "")
	shown := global
	if s.inProject() {
		stored, _ := values.set(providerDefaultKey, s.scope)
		shown = resolveProjectDefaultProvider(list, m.globals[providerDefaultKey], stored)
	}
	r.description, r.globalValue = i18n.T("settings.providersPane.defaultDescription"), m.nameOf(global)
	return r.layout(gtx, th, first, func(gtx C, th *ui.Theme) D { return s.providerPicker(gtx, th, m, shown) })
}

// providerPicker is ProviderSelect: the name of the chosen provider in an
// outline trigger, the enabled ones with their marks in the list under it.
func (s *settingsScreen) providerPicker(gtx C, th *ui.Theme, m providersMachine, shown string) D {
	pr := &s.providers
	pop := th.DropdownPanel(s.root, &pr.picker, providerTriggerW, func(gtx C, th *ui.Theme) D {
		var rows []layout.FlexChild
		for _, p := range m.enabled() {
			rows = append(rows, layout.Rigid(func(gtx C) D { return s.providerOption(gtx, th, p, p.id == shown) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	trigger := th.SelectTrigger(m.nameOf(shown), providerTriggerW)
	if shown != "" {
		trigger.Lead = func(gtx C) D { return providerGlyph(gtx, th, shown, providerMarkBox, markPixel) }
	}
	return pop.Layout(gtx, trigger.Layout)
}

// providerOption is one SelectItem: the mark and the name, checked when
// chosen; picking it stores it and closes the list.
func (s *settingsScreen) providerOption(gtx C, th *ui.Theme, p providerInfo, chosen bool) D {
	pr := &s.providers
	if pr.options == nil {
		pr.options = map[string]*ui.Clickable{}
	}
	click := clickableOf(pr.options, p.id)
	if click.Clicked(gtx) {
		s.setProviderDefault(p.id)
		pr.picker.Close()
	}
	return click.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(fontRowHeight)))
		bg := th.Surface
		if click.Hovered() {
			bg = th.Accent
			ui.Fill(gtx, bg, ui.RadiusLG)
		}
		on := th.On(bg)
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return providerGlyph(gtx, on, p.id, providerMarkBox, markPixel) }),
				ui.Gap(2),
				layout.Flexed(1, on.Text(ui.TextSM, p.name).Layout),
				layout.Rigid(func(gtx C) D {
					if !chosen {
						return D{Size: image.Pt(gtx.Dp(ui.Space(4)), 0)}
					}
					return icCheck.Layout(gtx, ui.Space(4), on.Foreground)
				}),
			)
		})
	})
}

// providerListRow is ProviderRow: the whole row opens the provider's screen,
// and the switch is drawn over the opening area rather than inside it, so a
// click that turns the provider off does not also walk into it.
func (s *settingsScreen) providerListRow(gtx C, th *ui.Theme, values scopedValues, m providersMachine, p providerInfo) D {
	st := s.providers.state(p.id)
	if st.toggle.Update(gtx) {
		s.setProviderEnabled(p.id, st.toggle.Value)
	}
	st.toggle.Value = p.enabled
	var versions binVersions
	var spawned backend.BinaryCheck
	if p.installed {
		project, global := s.binLayers(values, m, p.id)
		_, _, asked := spawnedBin(project, global, p.binary)
		versions, _ = s.providers.versionsOf(s, p.id, asked)
		spawned, _ = s.providers.check(s, asked)
	}
	plan, hasPlan := s.planOf(p.id)
	summary, mono := planSummary(plan, hasPlan), false
	if summary == "" {
		summary, mono = strings.TrimSpace(p.binary+" "+versions.version), true
	}
	projectDefault := ""
	if s.inProject() {
		projectDefault, _ = values.set(providerDefaultKey, s.scope)
	}
	tags := append(providerTags(p.id, projectDefault, m.skipLevel(p.id)), s.profileTags(p.id, values, m)...)
	notice := ""
	if len(versions.others(spawned.Path)) > 0 {
		notice = i18n.T("settings.settingsProviders.otherVersionsOnPath")
	}

	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx C) D {
			return st.open.Layout(gtx, func(gtx C) D {
				if st.open.Hovered() {
					ui.Fill(gtx, th.Over(ui.Alpha(th.Accent, ghostHoverFill)), ui.RadiusLG)
				}
				return D{Size: gtx.Constraints.Min}
			})
		}),
		layout.Stacked(func(gtx C) D {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.id, providerMarkBox, markPixel) }),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextSM, p.name).Weight(font.Medium).Layout),
				ui.Gap(3),
			}
			sum := th.Text(ui.TextXS, summary).Muted()
			if mono {
				sum = sum.Mono()
			} else {
				// A sign-in state or a plan's reading is never cut.
				sum = sum.Wrapped()
			}
			line, install, missing := s.providerInstall(gtx, th, p)
			if !missing {
				line = sum.Layout
			}
			children = append(children, layout.Flexed(1, func(gtx C) D { return providerFacts(gtx, th, line, tags, notice) }))
			if missing {
				children = append(children, ui.Gap(2), layout.Rigid(install))
			}
			children = append(children,
				ui.Gap(2),
				layout.Rigid(th.Switch(&st.toggle).Layout),
				layout.Rigid(layout.Spacer{Width: providerChevronGap}.Layout),
				layout.Rigid(func(gtx C) D { return icProviderOpen.Layout(gtx, providerChevron, th.Faint()) }),
			)
			return layout.Inset{Left: providerRowPadX, Right: providerRowPadX, Top: providerRowFit, Bottom: providerRowFit}.Layout(gtx,
				func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
				})
		}),
	)
}

// providerFacts is a row's summary with its tags at its end, then notice, the
// warning of other versions on $PATH, only where the summary stays whole.
func providerFacts(gtx C, th *ui.Theme, summary layout.Widget, tags []string, notice string) D {
	tag := func(text string) layout.Widget { return th.Text(ui.TextXS, text).Muted().Layout }
	if notice != "" {
		loose := gtx
		loose.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
		need := record(loose, summary).size.X
		all := append(slices.Clip(tags), notice)
		for _, t := range all {
			need += gtx.Dp(ui.Space(2)) + record(loose, tag(t)).size.X
		}
		if need <= gtx.Constraints.Max.X {
			tags = all
		}
	}
	children := []layout.FlexChild{layout.Flexed(1, summary)}
	for _, t := range tags {
		children = append(children, ui.Gap(2), layout.Rigid(tag(t)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// providerAddToggle is the fold that holds the providers that are off.
func (s *settingsScreen) providerAddToggle(gtx C, th *ui.Theme, count int) D {
	pr := &s.providers
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return pr.addToggle.Layout(gtx, func(gtx C) D {
		bg := th.Surface
		ink := th.MutedForeground
		if pr.addToggle.Hovered() {
			bg, ink = th.Over(ui.Alpha(th.Accent, ghostHoverFill)), th.Foreground
		}
		lead := icProviderAdd
		if pr.adding {
			lead = icChevronDown
		}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
			func(gtx C) D {
				return layout.Inset{Left: providerRowPadX, Right: providerRowPadX, Top: providerRowPadY, Bottom: providerRowPadY}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						// in the column of the rows' marks, so the names line up
						layout.Rigid(func(gtx C) D {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(providerMarkBox), gtx.Dp(ui.Space(4))))
							return layout.Center.Layout(gtx, func(gtx C) D { return lead.Layout(gtx, ui.Space(4), ink) })
						}),
						ui.Gap(2),
						layout.Rigid(th.Text(ui.TextSM, i18n.T("settings.providersPane.addProvider")).In(ink).Layout),
						ui.Gap(2),
						layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.providersPane.moreDetected", i18n.Args{"count": count})).Muted().Layout),
					)
				})
			},
		)
	})
}

// providerAddList is what the fold opens on: Check again over a row per
// provider that is off.
func (s *settingsScreen) providerAddList(gtx C, th *ui.Theme, off []providerInfo) D {
	pr := &s.providers
	if pr.recheck.Clicked(gtx) {
		pr.recheckPath(s)
	}
	pr.mu.Lock()
	checking, failure := pr.rechecking, pr.recheckErr
	pr.mu.Unlock()
	check := th.Button(&pr.recheck, i18n.T("common.checkAgainButton.check"))
	check.Variant, check.Size, check.Icon, check.Disabled = ui.VariantGhost, ui.SizeSM, icProviderCheck, checking
	if checking {
		check.Text = i18n.T("common.checkAgainButton.checking")
	}
	head := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} })}
	if failure != "" {
		head = append(head, layout.Rigid(th.Text(ui.TextXS, failure).In(th.Destructive).Layout), ui.Gap(2))
	}
	head = append(head, layout.Rigid(check.Layout))
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, head...) })}
	for i, p := range off {
		rows = append(rows, layout.Rigid(func(gtx C) D { return s.providerToggleRow(gtx, th, p, i == 0) }))
	}
	return layout.Inset{Left: providerRowPadX, Right: providerAddInsetR}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// providerToggleRow is ProviderToggleRow: what the provider is, whether the
// machine has it, and the switch, or the Install that puts it there. One that
// is not installed cannot be turned on, but one already on stays togglable, so
// it is never trapped on by a binary that moved.
func (s *settingsScreen) providerToggleRow(gtx C, th *ui.Theme, p providerInfo, first bool) D {
	st := s.providers.state(p.id)
	if st.toggle.Update(gtx) {
		s.setProviderEnabled(p.id, st.toggle.Value)
	}
	st.toggle.Value = p.enabled
	if st.docs.Clicked(gtx) {
		s.openExternal(p.docs)
	}
	sw := th.Switch(&st.toggle)
	sw.Disabled = !p.installed && !p.enabled
	var sub []layout.FlexChild
	if p.source == "setting" {
		sub = []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, installSummary(p)).Muted().Layout)}
	}
	if !p.installed {
		sub = []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.providerToggleRow.notFound")).Muted().Layout)}
		if p.docs != "" {
			sub = append(sub, ui.Gap(1.5), layout.Rigid(th.Text(ui.TextXS, "·").Muted().Layout), ui.Gap(1.5),
				layout.Rigid(func(gtx C) D {
					return th.TrailingIconLink(gtx, &st.docs, i18n.T("settings.providerDocsLink.howToInstall"), icProviderDocs)
				}))
		}
	}
	trailing := sw.Layout
	if line, install, ok := s.providerInstall(gtx, th, p); ok {
		sub, trailing = []layout.FlexChild{layout.Flexed(1, line)}, install
	}
	row := func(gtx C) D {
		return layout.Inset{Top: providerRowFit, Bottom: providerRowFit}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.id, providerMarkBox, markPixel) }),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextSM, p.name).Weight(font.Medium).Layout),
				ui.Gap(3),
				layout.Flexed(1, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, sub...) }),
				ui.Gap(4),
				layout.Rigid(trailing),
			)
		})
	}
	return row(gtx)
}

// providerHeader is ProviderDetail's head: the way back, then the provider's
// mark, name and documentation link, and the switch that turns it off.
func (s *settingsScreen) providerHeader(th *ui.Theme, p providerInfo) []layout.Widget {
	back := func(gtx C) D {
		pr := &s.providers
		return bodyInset(ui.Space(1)).Layout(gtx, func(gtx C) D {
			return pr.back.Layout(gtx, func(gtx C) D {
				ink := th.MutedForeground
				if pr.back.Hovered() {
					ink = th.Foreground
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return icProviderBack.Layout(gtx, ui.Space(3.5), ink) }),
					ui.Gap(1),
					layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.providerDetail.back")).In(ink).Layout),
				)
			})
		})
	}
	title := func(gtx C) D {
		pr := &s.providers
		if pr.header.Update(gtx) {
			s.setProviderEnabled(p.id, pr.header.Value)
		}
		pr.header.Value = p.enabled
		if pr.docs.Clicked(gtx) {
			s.openExternal(p.docs)
		}
		return bodyInset(ui.Space(3)).Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			loose := gtx
			loose.Constraints.Min = image.Point{}
			name := record(loose, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.id, providerMarkBox, markPixel) }),
					ui.Gap(2),
					layout.Rigid(th.Text(ui.TextSM, p.name).Weight(font.SemiBold).Layout),
				)
			})
			var docs *recorded
			if p.docs != "" {
				d := record(loose, func(gtx C) D {
					return th.TrailingIconLink(gtx, &pr.docs, i18n.T("settings.providerDetail.documentation"), icProviderDocs)
				})
				docs = &d
			}
			toggle := record(loose, func(gtx C) D {
				// the switch says whether it is on; its name is its tooltip
				return th.Tooltip(s.root, &pr.headerTip, i18n.T("settings.providerDetail.enabled")).Layout(gtx, th.Switch(&pr.header).Layout)
			})
			return providerTitleRow(gtx, name, docs, toggle)
		})
	}
	return []layout.Widget{back, title}
}

// providerTitleRow puts the documentation link beside the name, or on its
// own line under it when the window is too narrow for it, the name and the
// switch on one line.
func providerTitleRow(gtx C, name recorded, docs *recorded, toggle recorded) D {
	gap := gtx.Dp(providerTitleGap)
	used := name.size.X + gap + toggle.size.X
	beside := docs != nil && used+gap+docs.size.X <= gtx.Constraints.Max.X
	line := []layout.FlexChild{layout.Rigid(name.layout)}
	if beside {
		line = append(line, layout.Rigid(layout.Spacer{Width: providerTitleGap}.Layout), layout.Rigid(docs.layout))
	}
	line = append(line,
		layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
		layout.Rigid(toggle.layout),
	)
	row := func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, line...) }
	if docs == nil || beside {
		return row(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(row), layout.Rigid(docs.layout))
}

// The groups a provider's screen sorts its blocks under.
const (
	groupAccounts = "settings.providerGroups.accounts"
	groupNewChats = "settings.providerGroups.newChats"
	groupSessions = "settings.providerGroups.sessions"
	groupAdvanced = "settings.providerGroups.advanced"
)

// providerScreenRows are one provider's blocks under their groups, each
// present only where the provider has the setting. A project's scope leaves
// out what only Global sets, and says so at the foot.
func (s *settingsScreen) providerScreenRows(th *ui.Theme, values scopedValues, m providersMachine, p providerInfo, base int) []layout.Widget {
	b := providerBlocks{s: s, base: base}
	global := !s.inProject()
	profiles := s.providers.profiles(p.id)
	if profiles != nil {
		s.ensureProfiles(profiles)
		b.heading(th, groupAccounts)
		b.add(i18n.T("settings.settingsProfiles.title"), func(gtx C, first bool) D { return s.profilePickerRow(gtx, th, profiles, values, m, p, first) })
		b.only(global, i18n.T("settings.settingsProfiles.profilesTitle"), func(gtx C, first bool) D { return s.profilesBlock(gtx, th, profiles, values, m, first) })
		slug := s.scopeProfile(profiles, values, m)
		if plan, ok := s.profilePlan(profiles, slug); ok {
			b.add(i18n.T("settings.planUsageSetting.title"), func(gtx C, first bool) D { return s.profilePlanBlock(gtx, th, profiles, values, slug, plan, first) })
		}
	} else if plan, ok := s.planOf(p.id); ok {
		b.heading(th, groupAccounts)
		b.add(i18n.T("settings.planUsageSetting.title"), func(gtx C, first bool) D { return s.planBlock(gtx, th, values, plan, first, "") })
	}
	if hasChatPrefs(p.id) && !(global && profiles != nil) {
		s.chatPrefRows(th, &b, values, m, p)
	}
	s.sessionBlocks(th, &b, values, m, p)
	b.heading(th, groupAdvanced)
	b.add(i18n.T("settings.providerBinary.title"), func(gtx C, first bool) D { return s.binBlock(gtx, th, values, m, p, first) })
	if b.elsewhere {
		b.rows = append(b.rows, s.globalElsewhere(th, false))
	}
	return b.rows
}

// providerBlocks gathers a provider's screen: each heading opens a group
// whose first block draws no divider above it.
type providerBlocks struct {
	s         *settingsScreen
	base      int
	rows      []layout.Widget
	first     bool
	elsewhere bool
}

func (b *providerBlocks) heading(th *ui.Theme, key string) {
	b.rows = append(b.rows, groupHeading(th, i18n.T(key), len(b.rows) == 0))
	b.first = true
}

func (b *providerBlocks) add(title string, draw func(gtx C, first bool) D) {
	b.s.scrollToBlock(title, b.base+len(b.rows))
	first := b.first
	b.first = false
	b.rows = append(b.rows, func(gtx C) D { return draw(gtx, first) })
}

// only adds a block only Global sets: in a project's scope it is left out
// and the foot says so.
func (b *providerBlocks) only(global bool, title string, draw func(gtx C, first bool) D) {
	if !global {
		b.elsewhere = true
		return
	}
	b.add(title, draw)
}

// chatPrefRows are New chats: the model and the effort a new chat starts on,
// as rows a project can change.
func (s *settingsScreen) chatPrefRows(th *ui.Theme, b *providerBlocks, values scopedValues, m providersMachine, p providerInfo) {
	headed := false
	for _, pref := range []struct {
		category, titleKey string
		picker             *chatPrefPicker
	}{
		{api.OptionModel, "settings.chatPrefSetting.modelTitle", &s.providers.model},
		{api.OptionEffort, "settings.chatPrefSetting.effortTitle", &s.providers.effort},
	} {
		if !chatPrefShown(pref.category, chatPrefChoices(m.globals[providerChoicesKey(p.id, pref.category)]), m.globals[providerPrefKey(p.id, pref.category)]) {
			continue
		}
		if !headed {
			b.heading(th, groupNewChats)
			headed = true
		}
		b.add(i18n.T(pref.titleKey), func(gtx C, first bool) D {
			return s.chatPrefRow(gtx, th, values, m, p, pref.category, pref.picker, first)
		})
	}
}

// sessionBlocks are Sessions: how a session runs, set for every project.
func (s *settingsScreen) sessionBlocks(th *ui.Theme, b *providerBlocks, values scopedValues, m providersMachine, p providerInfo) {
	var blocks []func()
	global := !s.inProject()
	if hasSkipFlag(p.id) {
		blocks = append(blocks, func() {
			b.only(global, i18n.T("settings.providerBinSettings.skipTitle"), func(gtx C, first bool) D { return s.skipBlock(gtx, th, values, m, p, first) })
		})
	}
	if canResume(p.id) {
		blocks = append(blocks, func() {
			b.only(global, i18n.T("settings.restoreSetting.title"), func(gtx C, first bool) D { return s.restoreBlock(gtx, th, values, p, first) })
		})
	}
	if supportsUltracode(p.id) {
		blocks = append(blocks, func() {
			b.only(global, i18n.T("settings.ultracodeSetting.title"), func(gtx C, first bool) D { return s.ultracodeRow(gtx, th, values, p, first) })
		})
	}
	if hasPasteUnfold(p.id) {
		blocks = append(blocks, func() {
			b.only(global, i18n.T("settings.pasteUnfoldSetting.title"), func(gtx C, first bool) D { return s.pasteRow(gtx, th, values, p, first) })
		})
	}
	if len(blocks) > 0 && global {
		b.heading(th, groupSessions)
	}
	for _, add := range blocks {
		add()
	}
}

// switchRow is a global-only switch under a provider's screen. on reads the
// switch's value after its click is written, so it draws where it went.
func (s *settingsScreen) switchRow(gtx C, th *ui.Theme, values scopedValues, first bool, titleKey, key, desc string, sw *ui.SwitchState, on func(providersMachine) bool) D {
	r := s.providerRow(gtx, settingEntry{titleKey: titleKey, key: key}, values)
	r.description = desc
	if sw.Update(gtx) {
		s.writeProviderKey(key, "", strconv.FormatBool(sw.Value), nil)
	}
	sw.Value = on(s.providers.snapshot())
	return r.layout(gtx, th, first, func(gtx C, th *ui.Theme) D { return th.Switch(sw).Layout(gtx) })
}

func (s *settingsScreen) ultracodeRow(gtx C, th *ui.Theme, values scopedValues, p providerInfo, first bool) D {
	key := providerUltracodeKey(p.id)
	return s.switchRow(gtx, th, values, first, "settings.ultracodeSetting.title", key, i18n.T("settings.ultracodeSetting.description", i18n.Args{"provider": p.name}), &s.providers.ultra, func(m providersMachine) bool { return m.globals[key] == "true" })
}

func (s *settingsScreen) pasteRow(gtx C, th *ui.Theme, values scopedValues, p providerInfo, first bool) D {
	key := providerPasteKey(p.id)
	desc := i18n.T("settings.pasteUnfoldSetting.descriptionNextSession", i18n.Args{"provider": p.name})
	if pasteUnfoldTiming(p.id) == pasteNextPaste {
		desc = i18n.T("settings.pasteUnfoldSetting.descriptionNextPaste", i18n.Args{"provider": p.name})
	}
	return s.switchRow(gtx, th, values, first, "settings.pasteUnfoldSetting.title", key, desc, &s.providers.unfold, func(m providersMachine) bool { return m.globals[key] == "true" })
}

// skipBlock is the skip ladder. The pair of keys is the storage and the rung
// is the choice, so one rung writes both.
func (s *settingsScreen) skipBlock(gtx C, th *ui.Theme, values scopedValues, m providersMachine, p providerInfo, first bool) D {
	e := settingEntry{titleKey: "settings.providerBinSettings.skipTitle", key: providerSkipKey(p.id, false)}
	r := s.providerRow(gtx, e, values)
	r.description = i18n.T("settings.providerBinSettings.skipDescription", i18n.Args{"provider": p.name, "flag": skipFlags[p.id]})
	level := m.skipLevel(p.id)
	return s.ladderBlock(gtx, th, r, first, &s.providers.skip, skipRungs, func(m providersMachine) string { return m.skipLevel(p.id) },
		func(next string) { s.chooseSkip(p, level, next) })
}

// restoreBlock answers the resume prompt ahead of time. It stores the key the
// spawn gate reads (restoreKey), which is the same one the prompt's "always"
// writes, so the gate's next decision is this block's choice.
func (s *settingsScreen) restoreBlock(gtx C, th *ui.Theme, values scopedValues, p providerInfo, first bool) D {
	key := restoreKey(p.id)
	r := s.providerRow(gtx, settingEntry{titleKey: "settings.restoreSetting.title", key: key}, values)
	r.description = i18n.T("settings.restoreSetting.description", i18n.Args{"provider": p.name})
	return s.ladderBlock(gtx, th, r, first, &s.providers.restore, restoreRungs, func(m providersMachine) string { return restoreChoice(m.globals[key]) },
		func(next string) { s.writeProviderKey(key, "", next, nil) })
}

// ladderBlock is a global-only choice of one rung: the segmented control at
// the row's right, and what the chosen rung means under the description. read answers the chosen rung after the
// click is chosen, so a rung written straight through draws where it went.
func (s *settingsScreen) ladderBlock(gtx C, th *ui.Theme, r settingRow, first bool, enum *ui.Enum,
	rungs []ladderRung, read func(providersMachine) string, choose func(next string)) D {
	if enum.Update(gtx) {
		choose(enum.Value)
	}
	current := read(s.providers.snapshot())
	enum.Value = current
	items := make([]ui.ToggleItem, len(rungs))
	consequence := ""
	for i, rung := range rungs {
		items[i] = ui.ToggleItem{Value: rung.value, Text: i18n.T(rung.labelKey)}
		if rung.value == current {
			consequence = i18n.T(rung.consequenceKey)
		}
	}
	r.detail = consequence
	return r.layout(gtx, th, first, func(gtx C, th *ui.Theme) D {
		g := th.ToggleGroup(enum, items...)
		return g.Layout(gtx)
	})
}

// chooseSkip writes a descent straight through and asks before a climb:
// taking the automation away is never the harder direction.
func (s *settingsScreen) chooseSkip(p providerInfo, current, next string) {
	if skipClimbs(current, next) {
		s.providers.change, s.providers.asking = skipChange{provider: p, level: next}, true
		s.invalidate() // the dialog is laid out before the pane, a frame behind the click
		return
	}
	s.writeSkip(p.id, next)
}

func (s *settingsScreen) writeSkip(kind, level string) {
	here, worktrees := skipLevelPair(level)
	s.writeProviderKey(providerSkipKey(kind, false), "", strconv.FormatBool(here), nil)
	s.writeProviderKey(providerSkipKey(kind, true), "", strconv.FormatBool(worktrees), nil)
}

// layoutProviderDialog is the climb's ConfirmDialog. The window lays it out
// with its own constraints, as every dialog.
func (s *settingsScreen) layoutProviderDialog(gtx C, th *ui.Theme) {
	pr := &s.providers
	if !(pr.asking && s.open) && !pr.dialog.Animating(gtx) {
		return
	}
	if s.open && !s.reachable(s.shownServer) {
		s.providers.asking = false
		return
	}
	if pr.confirm.Clicked(gtx) && pr.asking {
		s.writeSkip(pr.change.provider.id, pr.change.level)
		pr.asking = false
	}
	if pr.cancel.Clicked(gtx) {
		pr.asking = false
	}
	c := pr.change
	label, consequence := skipRung(c.level)
	on := th.On(th.Popover)
	cancel := on.Button(&pr.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	confirm := on.Button(&pr.confirm, i18n.T("settings.providerBinSettings.confirm"))
	confirm.Variant = ui.VariantDestructive
	dlg := th.Dialog(&pr.dialog, pr.asking && s.open, i18n.T("settings.providerBinSettings.confirmTitle", i18n.Args{"level": strings.ToLower(label)}),
		i18n.T("settings.providerBinSettings.confirmDescription", i18n.Args{"provider": c.provider.name, "flag": skipFlags[c.provider.id], "consequence": consequence}))
	dlg.MaxWidth = ui.DialogWidthXL
	dlg.Actions = []layout.Widget{cancel.Layout, confirm.Layout}
	if dlg.Layout(gtx) {
		pr.asking = false
	}
}
