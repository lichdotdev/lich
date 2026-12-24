package main

import (
	"cmp"
	"image/color"
	"slices"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A menu row's height, the drawing's.
var scopeRowHeight = ui.Space(6.5)

// scopeLine is the top of the nav: the scope being edited, which opens the menu
// of Global, each server the window holds and each open project, and the search
// beside it.
func (s *settingsScreen) scopeLine(gtx C, th *ui.Theme, values scopedValues) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return s.scopeSelector(gtx, th, values) }),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D { return s.searchButton(gtx, th) }),
	)
}

func (s *settingsScreen) scopeSelector(gtx C, th *ui.Theme, values scopedValues) D {
	n := &s.nav
	for _, p := range s.scopeEntries() {
		if clickableOf(n.scopeRows, p.id).Clicked(gtx) {
			s.scope = p.id
			n.scopeMenu.Close()
			s.leaveHiddenPage()
		}
	}
	// A shut menu is held at the current scope, so it opens with it in view.
	if !n.scopeMenu.Opened() {
		n.scopeList.ScrollTo(slices.IndexFunc(s.scopeRowsOf(), func(p *settingsProject) bool { return p != nil && p.id == s.scope }))
	}
	pop := th.DropdownPanel(s.root, &n.scopeMenu, navScopeMenuW, func(gtx C, th *ui.Theme) D {
		return s.scopeMenu(gtx, th, values)
	}).Rounded(ui.RadiusMenu)
	// The room under the line. Without it the panel measures the menu twice,
	// at two heights over one scroll position, and the last rows are never
	// reached.
	pop.MaxHeight = gtx.Metric.PxToDp(gtx.Constraints.Max.Y) - navRowHeight - ui.Space(1)
	return pop.Layout(gtx, func(gtx C) D { return s.scopeButton(gtx, th) })
}

// scopeEntries are the menu's rows in order: Global, the servers, the
// projects. A server is a settingsProject whose path is its ssh destination.
func (s *settingsScreen) scopeEntries() []settingsProject {
	entries := []settingsProject{{}}
	for _, srv := range s.scopeServers() {
		entries = append(entries, settingsProject{id: serverScope(srv.id), name: srv.name, path: srv.destination})
	}
	return append(entries, s.projects...)
}

// scopeOf is the entry of the open scope.
func (s *settingsScreen) scopeOf() settingsProject {
	for _, p := range s.scopeEntries() {
		if p.id == s.scope {
			return p
		}
	}
	return settingsProject{}
}

func projectIDs(projects []settingsProject) []string {
	ids := make([]string, len(projects))
	for i, p := range projects {
		ids[i] = p.id
	}
	return ids
}

// scopeIcon is a scope's kind: Global, a server or a project.
func scopeIcon(p settingsProject) *icons.Icon {
	switch {
	case p.id == "":
		return icScopeGlobal
	case globalScope(p.id):
		return icScopeServer
	}
	return icScopeProject
}

// scopeButton is the trigger: the scope's kind, its name and the chevrons.
// Its tooltip says where the scope is, or "Scope" for this computer's Global.
func (s *settingsScreen) scopeButton(gtx C, th *ui.Theme) D {
	n := &s.nav
	tip := th.Tooltip(s.root, &n.scopeTip, cmp.Or(scopeDetail(s.scopeOf()), i18n.T("settings.settingsNav.scopeLabel")))
	tip.Side = ui.SideBottom
	return tip.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return navControl(gtx, th, &n.scopeHover, n.scopeMenu.Opened(), func(gtx C, th *ui.Theme) D {
			p := s.scopeOf()
			gtx.Constraints.Min.Y = gtx.Dp(navRowHeight)
			return layout.Inset{Left: navRowPadX, Right: navRowPadX}.Layout(gtx, func(gtx C) D {
				return layout.W.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = 0
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(inNodeColumn(func(gtx C) D { return scopeIcon(p).Layout(gtx, navIconSize, th.MutedForeground) })),
						ui.Gap(2),
						layout.Flexed(1, th.Text(ui.TextSM, scopeTitle(p)).Weight(font.Medium).Layout),
						ui.Gap(2),
						layout.Rigid(func(gtx C) D { return icScopeChevron.Layout(gtx, navIconSize, th.Dim()) }),
					)
				})
			})
		})
	})
}

// scopeTitle is a scope's name: Global, or the server's or project's.
func scopeTitle(p settingsProject) string {
	if p.id == "" {
		return i18n.T("settings.settingsNav.scopeGlobal")
	}
	return p.name
}

// scopeNote is what a menu row says to help choose: which machine Global is
// once a server is listed, the server a project lives on, or how many settings
// one of this computer's changed.
func (s *settingsScreen) scopeNote(p settingsProject, values scopedValues) string {
	switch {
	case p.id == "":
		if len(s.scopeServers()) > 0 {
			return i18n.T("settings.settingsNav.thisComputer")
		}
	case p.server != "":
		return p.server
	case !globalScope(p.id):
		if n := projectChanges(p.id, values); n > 0 {
			return i18n.T("settings.settingsNav.changed", i18n.Args{"count": n})
		}
	}
	return ""
}

// scopeDetail is where a scope is, for a tooltip: a project's path, under its
// server's name for a remote one, or a server's ssh destination.
func scopeDetail(p settingsProject) string {
	switch {
	case p.id == "" || globalScope(p.id):
		return p.path
	case p.server != "":
		return p.server + "\n" + displayPath(p.path)
	}
	return displayPath(p.path)
}

// scopeRowsOf are the menu's lines in order: scopeEntries, with nil where the
// rule before the projects stands.
func (s *settingsScreen) scopeRowsOf() []*settingsProject {
	entries := s.scopeEntries()
	var rows []*settingsProject
	for i, p := range entries {
		if i > 0 && i == len(entries)-len(s.projects) {
			rows = append(rows, nil)
		}
		rows = append(rows, &p)
	}
	return rows
}

// scopeMenu is Global and the servers, a line, then the projects, scrolled
// where the window is too short for them.
func (s *settingsScreen) scopeMenu(gtx C, th *ui.Theme, values scopedValues) D {
	rows := s.scopeRowsOf()
	return th.ThinScrollArea(&s.nav.scopeList).Layout(gtx, len(rows), func(gtx C, i int) D {
		if rows[i] == nil {
			return th.MenuLine(gtx)
		}
		return s.scopeRow(gtx, th, *rows[i], values)
	})
}

// scopeRow is one menu row: the scope's kind and name, its note at the right
// end and the check on the scope being edited.
func (s *settingsScreen) scopeRow(gtx C, th *ui.Theme, p settingsProject, values scopedValues) D {
	n := &s.nav
	click := clickableOf(n.scopeRows, p.id)
	state, ok := n.scopeTips[p.id]
	if !ok {
		state = new(ui.Tooltip)
		n.scopeTips[p.id] = state
	}
	tip := th.Tooltip(s.root, state, scopeDetail(p))
	tip.Side = ui.SideRight
	current, note := p.id == s.scope, s.scopeNote(p, values)
	return tip.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return click.Layout(gtx, func(gtx C) D {
			bg, fg := th.Surface, th.Soft()
			if current || click.Hovered() {
				bg, fg = th.Accent, th.Foreground
			}
			on := th.On(bg)
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusMD) },
				func(gtx C) D {
					// Bounded too: the list hands its rows no height, and a
					// label's area would reach down it.
					gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(scopeRowHeight), gtx.Dp(scopeRowHeight)
					return scopeRowLine(gtx, on, p, note, fg, current)
				},
			)
		})
	})
}

// scopeRowLine is what a menu row says, centered in its height.
func scopeRowLine(gtx C, th *ui.Theme, p settingsProject, note string, fg color.NRGBA, current bool) D {
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.W.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			half := gtx.Constraints.Max.X / 2
			children := []layout.FlexChild{
				layout.Rigid(inNodeColumn(func(gtx C) D { return scopeIcon(p).Layout(gtx, navIconSize, th.MutedForeground) })),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextSM, scopeTitle(p)).In(fg).Layout),
			}
			if note != "" {
				children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D {
					// A long server name is cut before the scope's own is.
					gtx.Constraints.Max.X = half
					return th.Text(ui.TextXS, note).Muted().Layout(gtx)
				}))
			}
			if current {
				children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D { return icScopeCheck.Layout(gtx, navIconSize, th.Foreground) }))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}
