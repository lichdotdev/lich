package main

import (
	"image"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The scope rows' measures: a provider's mark at the sidebar's 1dp a cell,
// at most scopeMaxMarks of them, so the path keeps the room.
var (
	scopeMarkBox  = ui.Space(4)
	scopeMarkGap  = ui.Space(0.5)
	scopeMaxMarks = 4
)

// scopeSelector is the button at the top of the nav, the scope being edited,
// and the menu it opens: Global, each server the window holds, then each
// open project with its path, the agents open in it and how many settings it
// changed.
func (s *settingsScreen) scopeSelector(gtx C, th *ui.Theme, values scopedValues) D {
	n := &s.nav
	for _, p := range s.scopeEntries() {
		if clickableOf(n.scopeRows, p.id).Clicked(gtx) {
			s.scope = p.id
			n.scopeMenu.Close()
		}
	}
	pop := th.DropdownPanel(s.root, &n.scopeMenu, navScopeMenuW, func(gtx C, th *ui.Theme) D {
		return s.scopeMenu(gtx, th, values)
	})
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

// scopeButton is the trigger, as tall as two lines: the scope's name over its
// path, the agents open in it and the chevrons, on the raised fill.
// "Scope" is its tooltip; the menu it opens says the rest.
func (s *settingsScreen) scopeButton(gtx C, th *ui.Theme) D {
	n := &s.nav
	tip := th.Tooltip(s.root, &n.scopeTip, i18n.T("settings.settingsNav.scopeLabel"))
	tip.Side = ui.SideBottom
	return tip.Layout(gtx, func(gtx C) D {
		return n.scopeHover.Layout(gtx, func(gtx C) D {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(navScopeHeight))
			gtx.Constraints = layout.Exact(size)
			bg := th.Raised()
			if n.scopeHover.Hovered() || n.scopeMenu.Opened() {
				bg = th.Over(ui.Alpha(th.Accent, ghostHoverFill))
			}
			ui.Fill(gtx, bg, ui.RadiusLG)
			on := th.On(bg)
			p := s.scopeOf()
			return layout.Inset{Left: navRowPadX, Right: navRowPadX}.Layout(gtx, func(gtx C) D {
				return layout.W.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, s.scopeLabel(on, p, font.Medium)),
						layout.Rigid(scopeLive(on, p)),
						ui.Gap(2),
						layout.Rigid(func(gtx C) D { return icScopeChevron.Layout(gtx, ui.Space(3.5), on.MutedForeground) }),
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

// scopeLine is the line under a scope's name: what Global covers, a server's
// ssh destination, a project's path.
func (s *settingsScreen) scopeLine(p settingsProject) string {
	switch {
	case p.id == "" && len(s.scopeServers()) > 0:
		return i18n.T("settings.settingsNav.thisComputer")
	case p.id == "":
		return i18n.T("settings.settingsNav.everyProject")
	case globalScope(p.id):
		return p.path
	}
	return shortPath(p.path)
}

// scopeLabel is the name over the muted line under it, a path in mono, both cut
// with an ellipsis when the row is short; a remote project's server leads its name in
// mono.
func (s *settingsScreen) scopeLabel(th *ui.Theme, p settingsProject, weight font.Weight) layout.Widget {
	return func(gtx C) D {
		name := th.Text(ui.TextSM, scopeTitle(p)).Weight(weight).Layout
		if p.server != "" {
			host := th.Text(ui.TextXS, p.server).Muted().Mono().Layout
			name = func(gtx C) D {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(host), ui.Gap(2), layout.Flexed(1, th.Text(ui.TextSM, scopeTitle(p)).Weight(weight).Layout))
			}
		}
		line := th.Text(ui.Text2XS, s.scopeLine(p)).Muted()
		if p.id != "" {
			line = line.Mono()
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(name),
			layout.Rigid(line.Layout),
		)
	}
}

// scopeLive is what runs in a project: the spinner while one of its agents
// works, then each provider open there by its pixel mark.
func scopeLive(th *ui.Theme, p settingsProject) layout.Widget {
	return func(gtx C) D {
		var children []layout.FlexChild
		if p.working {
			children = append(children, layout.Rigid(func(gtx C) D {
				side := gtx.Dp(spriteSize)
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				return pixelSpinner(gtx, th)
			}))
		}
		for i, kind := range p.agents {
			if i == scopeMaxMarks {
				break
			}
			children = append(children, layout.Rigid(layout.Spacer{Width: scopeMarkGap}.Layout), layout.Rigid(func(gtx C) D {
				return providerGlyph(gtx, th, kind, scopeMarkBox, markPixel)
			}))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (s *settingsScreen) scopeMenu(gtx C, th *ui.Theme, values scopedValues) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return s.scopeRow(gtx, th, settingsProject{}, 0) }),
	}
	servers := s.scopeServers()
	for _, srv := range servers {
		p := settingsProject{id: serverScope(srv.id), name: srv.name, path: srv.destination}
		children = append(children, layout.Rigid(func(gtx C) D { return s.scopeRow(gtx, th, p, 0) }))
	}
	children = append(children, ui.VGap(2))
	if len(servers) > 0 && len(s.projects) > 0 {
		children = append(children, layout.Rigid(navHeading(th, i18n.T("settings.settingsNav.scopeProjects"), true)))
	}
	for _, p := range s.projects {
		children = append(children, layout.Rigid(func(gtx C) D {
			return s.scopeRow(gtx, th, p, projectChanges(p.id, values))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// scopeMenuIcon is the menu's icons.
var scopeMenuIcon = ui.Space(3.5)

// changesCount is how many settings a project changed, in mono after its
// agents, a dot between them; "" for none.
func changesCount(n int, agents bool) string {
	switch {
	case n == 0:
		return ""
	case agents:
		return "· " + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// scopeRow is one menu row: the name over the path, the agents open in the
// project, how many settings it changed, muted, and the check on the scope
// being edited.
func (s *settingsScreen) scopeRow(gtx C, th *ui.Theme, p settingsProject, changed int) D {
	click := clickableOf(s.nav.scopeRows, p.id)
	changes := changesCount(changed, p.working || len(p.agents) > 0)
	return th.PopoverRow(click, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, s.scopeLabel(th, p, font.Normal)),
			layout.Rigid(scopeLive(th, p)),
			layout.Rigid(func(gtx C) D {
				if changes == "" {
					return D{}
				}
				return layout.Inset{Left: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, changes).Muted().Mono().Layout)
			}),
			layout.Rigid(func(gtx C) D {
				if p.id != s.scope {
					return D{}
				}
				return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D { return icScopeCheck.Layout(gtx, scopeMenuIcon, th.Foreground) })
			}),
		)
	}).Layout(gtx)
}
