package main

import (
	"image"
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The nav's geometry, from the mockup.
const (
	// navWhereOpacity is the provider's name on the Providers row, opacity-70.
	navWhereOpacity = 0.7
)

var (
	navRowHeight = ui.RowHeight
	navInset     = ui.Space(2) // around the nav's rows, the scrollbar's room at their right
	navRowPadX   = rowInset    // a tree row's, so the nav reads on the sidebar's grid
	navIconSize  = ui.Space(3.5)
	// navTextLeft is where a row's label starts: past the padding, the node
	// column and the gap. The search field's text lands on it.
	navTextLeft    = navRowPadX + 2*sessionTreeRingR + ui.Space(2)
	navScopeMenuW  = settingsNavWidth - 2*ui.Space(2) // the nav's inside
	icScopeChevron = icons.Lucide("chevrons-up-down")
	icScopeCheck   = icons.Lucide("check")
	icScopeGlobal  = icons.Lucide("globe")
	icScopeServer  = icons.Lucide("server")
	icScopeProject = icons.Lucide("folder")
	icNavSearch    = icons.Lucide("search")
	icNavClear     = icons.Lucide("x")
)

// settingsNav is the nav column's state: the scope selector, the search that
// takes its line and the rows under it.
type settingsNav struct {
	scopeMenu  ui.DropdownPanelState
	scopeHover ui.Clickable
	scopeRows  map[string]*ui.Clickable
	scopeTips  map[string]*ui.Tooltip
	search     ui.Clickable
	searchTip  ui.Tooltip
	open       bool // the search holds the scope's line, with or without text
	query      widget.Editor
	clear      ui.Clickable
	cursor     int
	searched   string // the query the cursor was placed for
	rows       map[string]*ui.Clickable
	hits       []ui.Clickable
	list       widget.List
	sections   widget.List
	scopeTip   ui.Tooltip
}

func (n *settingsNav) init() {
	n.scopeRows, n.rows = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}
	n.scopeTips = map[string]*ui.Tooltip{}
	n.list.Axis, n.sections.Axis = layout.Vertical, layout.Vertical
}

// navEntry is one nav row: a section, or one page of a split one, cut down
// to that page so its badge and dimming read as the section's do.
type navEntry struct {
	sec     settingsSection
	section string
	page    string
}

func (e navEntry) key() string { return e.section + pageSeparator + e.page }

// navEntries are the nav's rows in order, the footer's or the body's.
func navEntries(footer bool) []navEntry {
	var entries []navEntry
	for _, sec := range settingsSections {
		if sec.footer != footer {
			continue
		}
		if len(sec.pages) == 0 {
			entries = append(entries, navEntry{sec: sec, section: sec.id})
		}
		for _, p := range sec.pages {
			entries = append(entries, navEntry{sec: sec.only(p), section: sec.id, page: p.id})
		}
	}
	return entries
}

// on reports whether e is the entry the pane shows.
func (s *settingsScreen) on(e navEntry) bool {
	if e.section != s.section {
		return false
	}
	p, split := sectionByID(s.section).page(s.page)
	return !split || p.id == e.page
}

// navLayout is the nav column: the scope's line, which the search takes over,
// the sections (or the results once something is typed), and the footer group.
func (s *settingsScreen) navLayout(gtx C, th *ui.Theme, values scopedValues) D {
	n := &s.nav
	if n.search.Clicked(gtx) {
		s.openSearch(gtx)
	}
	if n.clear.Clicked(gtx) {
		n.closeSearch(gtx)
	}
	s.focusSearchKey(gtx)
	hits := s.searchHits()
	if q := n.query.Text(); q != n.searched {
		n.searched, n.cursor = q, 0
	}
	// A closed search reads no keys: the focus its field held would still
	// hand it the Escape that closes Settings.
	if n.searching() {
		s.searchKeys(gtx, hits)
	}
	found := strings.TrimSpace(n.query.Text()) != ""
	return layout.UniformInset(navInset).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gap := ui.Space(1)
				if found {
					gap = ui.Space(2)
				}
				return layout.Inset{Bottom: gap}.Layout(gtx, func(gtx C) D {
					if n.searching() {
						return s.searchField(gtx, th)
					}
					return s.scopeLine(gtx, th, values)
				})
			}),
			layout.Flexed(1, func(gtx C) D {
				if found {
					return s.results(gtx, th, hits)
				}
				return s.sectionList(gtx, th, values, false)
			}),
			layout.Rigid(func(gtx C) D {
				if found {
					return D{}
				}
				return s.navFooter(gtx, th, values)
			}),
		)
	})
}

// searching reports whether the search holds the scope's line: opened, or
// given its text by whoever set it.
func (n *settingsNav) searching() bool { return n.open || n.query.Len() > 0 }

func (s *settingsScreen) openSearch(gtx C) {
	s.nav.open = true
	s.nav.scopeMenu.Close()
	gtx.Execute(key.FocusCmd{Tag: &s.nav.query})
}

// closeSearch gives the scope its line back, the field's focus and text gone.
func (n *settingsNav) closeSearch(gtx C) {
	if gtx.Focused(&n.query) {
		gtx.Execute(key.FocusCmd{})
	}
	n.open, n.cursor = false, 0
	n.query.SetText("")
}

// navControl is the fill of the scope's line and the search beside it: raised,
// the accent while pointed at or lit.
func navControl(gtx C, th *ui.Theme, click *ui.Clickable, lit bool, content func(gtx C, th *ui.Theme) D) D {
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Raised()
		if click.Hovered() || lit {
			bg = th.Accent
		}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
			func(gtx C) D { return content(gtx, th.On(bg)) },
		)
	})
}

// searchButton is the square beside the scope that opens the search, its
// shortcut in the tooltip.
func (s *settingsScreen) searchButton(gtx C, th *ui.Theme) D {
	n := &s.nav
	tip := th.TooltipCard(s.root, &n.searchTip, func(gtx C) D {
		on := th.On(th.Popover)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(on.Text(ui.TextXS, i18n.T("settings.settings.search")).Layout),
			ui.Gap(2),
			layout.Rigid(on.KeyCap(formatCombo(searchShortcut, runtime.GOOS == "darwin")).Layout),
		)
	})
	tip.Side = ui.SideBottom
	return tip.Layout(gtx, func(gtx C) D {
		return navControl(gtx, th, &n.search, false, func(gtx C, th *ui.Theme) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(navRowHeight), gtx.Dp(navRowHeight)))
			return layout.Center.Layout(gtx, func(gtx C) D { return icNavSearch.Layout(gtx, navIconSize, th.MutedForeground) })
		})
	})
}

// searchField is the search on the scope's line: the icon on the rows' icon
// column, the text on their labels', and the × that gives the scope back.
func (s *settingsScreen) searchField(gtx C, th *ui.Theme) D {
	n := &s.nav
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Raised(), ui.RadiusLG) },
		func(gtx C) D {
			on := th.On(th.Raised())
			field := on.Input(&n.query, i18n.T("settings.settings.search"))
			field.Leading, field.LeadingSize, field.TextLeft = icNavSearch, navIconSize, navTextLeft
			field.Height, field.Bare = navRowHeight, true
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, field.Layout),
				layout.Rigid(func(gtx C) D {
					return n.clear.Layout(gtx, func(gtx C) D {
						ink := on.MutedForeground
						if n.clear.Hovered() {
							ink = on.Foreground
						}
						size := image.Pt(gtx.Dp(navIconSize+2*navRowPadX), gtx.Dp(navRowHeight))
						gtx.Constraints = layout.Exact(size)
						return layout.Center.Layout(gtx, func(gtx C) D { return icNavClear.Layout(gtx, navIconSize, ink) })
					})
				}),
			)
		},
	)
}

// searchShortcut is the chord that puts the cursor in the search field, only
// while Settings is open.
var searchShortcut = combo{Mod: true, Key: "F"}

// focusSearchKey opens the search on searchShortcut.
func (s *settingsScreen) focusSearchKey(gtx C) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.Name(searchShortcut.Key), Required: key.ModShortcut})
		if !ok {
			return
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press {
			s.openSearch(gtx)
		}
	}
}

// searchKeys is onSearchKey: the arrows move through the results, Enter
// opens the one they are on, Escape gives the scope back.
func (s *settingsScreen) searchKeys(gtx C, hits []settingHit) {
	n := &s.nav
	names := []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter}
	filters := make([]event.Filter, len(names))
	for i, name := range names {
		filters[i] = key.Filter{Focus: &n.query, Name: name}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		n.cursor = s.searchKey(gtx, e.Name, hits, n.cursor)
	}
}

// searchKey carries out one key and answers where the cursor is after it.
func (s *settingsScreen) searchKey(gtx C, name key.Name, hits []settingHit, cursor int) int {
	if name == key.NameEscape {
		s.nav.closeSearch(gtx)
		return 0
	}
	if len(hits) == 0 {
		return 0
	}
	switch name {
	case key.NameDownArrow:
		return (cursor + 1) % len(hits)
	case key.NameUpArrow:
		return (cursor + len(hits) - 1) % len(hits)
	}
	s.choose(gtx, hits[min(cursor, len(hits)-1)])
	return cursor
}

// sectionList is the nav's entries under their headings, those the scope has;
// the footer's entries have no heading.
func (s *settingsScreen) sectionList(gtx C, th *ui.Theme, values scopedValues, footer bool) D {
	var children []layout.Widget
	heading := ""
	for _, e := range navEntries(footer) {
		if e.section == sectionExtensions || !s.shows(e.section, s.scope) {
			continue
		}
		if g := e.sec.navGroupKey; g != heading {
			children = append(children, navHeading(th, i18n.T(g), heading == ""))
			heading = g
		}
		children = append(children, func(gtx C) D { return s.sectionRow(gtx, th, e, values) })
	}
	if footer {
		flex := make([]layout.FlexChild, len(children))
		for i, c := range children {
			flex[i] = layout.Rigid(c)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, flex...)
	}
	// The list reaches over the nav's inset, so its scrollbar stands beside the
	// rows rather than on them.
	gutter := gtx.Dp(navInset)
	gtx.Constraints.Max.X += gutter
	d := th.ThinScrollArea(&s.nav.sections).Layout(gtx, len(children), func(gtx C, i int) D {
		return layout.Inset{Right: navInset}.Layout(gtx, children[i])
	})
	d.Size.X -= gutter
	return d
}

// navHeading is a group's label over its entries.
func navHeading(th *ui.Theme, label string, first bool) layout.Widget {
	h := th.SectionHeading(label)
	h.Inset = layout.Inset{Left: navRowPadX, Right: navRowPadX, Top: groupGapAbove, Bottom: groupGapBelow}
	if first {
		h.Inset.Top = ui.Space(2)
	}
	return h.Layout
}

// navFooter is the footer group, Updates and Help, set apart by space.
func (s *settingsScreen) navFooter(gtx C, th *ui.Theme, values scopedValues) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		ui.VGap(3),
		layout.Rigid(func(gtx C) D { return s.sectionList(gtx, th, values, true) }),
	)
}

// navClicks opens the section whose row was clicked before any row is
// drawn: a row handling its own click would leave the rows above it lit.
func (s *settingsScreen) navClicks(gtx C) {
	for _, e := range append(navEntries(false), navEntries(true)...) {
		if !clickableOf(s.nav.rows, e.key()).Clicked(gtx) {
			continue
		}
		s.openPage(e.section, e.page)
		if e.section == sectionProviders {
			s.providers.open = ""
		}
		s.forgetLibraryVisit()
	}
}

// sectionRow is one nav row: the icon, the label and the override count.
func (s *settingsScreen) sectionRow(gtx C, th *ui.Theme, e navEntry, values scopedValues) D {
	sec := e.sec
	click := clickableOf(s.nav.rows, e.key())
	where := ""
	if p, ok := s.providerScreen(); ok && sec.id == sectionProviders && sec.id == s.section {
		where = p.name
	}
	badge := sectionBadge(sec, s.scope, s.projects, values) + s.libraryBadge(sec.id)
	on := s.on(e)
	return th.NavRow(gtx, click, on, navRowHeight, navRowPadX, func(gtx C, th *ui.Theme) D {
		fg, icon := th.Soft(), th.MutedForeground
		if on {
			fg, icon = th.Foreground, th.Foreground
		}
		children := []layout.FlexChild{
			layout.Rigid(inNodeColumn(func(gtx C) D { return sec.icon.Layout(gtx, navIconSize, icon) })),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, sec.label()).In(fg).Layout),
		}
		if where != "" {
			children = append(children, layout.Rigid(th.Text(ui.TextXS, where).In(th.Over(ui.Alpha(fg, navWhereOpacity))).Layout), ui.Gap(2))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			append(children, layout.Rigid(func(gtx C) D { return th.TallyBadge(gtx, badge) }))...)
	})
}

// results are the nav while the field has text: the count, then each hit as
// its title over its path, the one the arrows are on filled.
func (s *settingsScreen) results(gtx C, th *ui.Theme, hits []settingHit) D {
	n := &s.nav
	if len(hits) == 0 {
		return layout.Inset{Left: navRowPadX, Right: navRowPadX}.Layout(gtx, func(gtx C) D {
			l := th.Text(ui.TextXS, i18n.T("settings.settings.noMatch", i18n.Args{"query": strings.TrimSpace(n.query.Text())})).Muted()
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	if len(n.hits) < len(hits) {
		n.hits = make([]ui.Clickable, len(hits))
	}
	for i := range hits {
		if n.hits[i].Clicked(gtx) {
			n.cursor = i
			s.choose(gtx, hits[i])
		}
	}
	count := i18n.T("settings.settings.resultCount", i18n.Args{"count": len(hits)})
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			h := th.SectionHeading(count)
			h.Inset = layout.Inset{Left: navRowPadX, Bottom: groupGapBelow}
			return h.Layout(gtx)
		}),
		layout.Flexed(1, func(gtx C) D {
			return n.list.Layout(gtx, len(hits), func(gtx C, i int) D { return s.hitRow(gtx, th, i, hits[i]) })
		}),
	)
}

func (s *settingsScreen) hitRow(gtx C, th *ui.Theme, i int, h settingHit) D {
	click := &s.nav.hits[i]
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Surface
		switch {
		case i == s.nav.cursor:
			bg = th.Accent
		case click.Hovered():
			bg = th.Over(ui.Alpha(th.Accent, ghostHoverFill))
		}
		on := th.On(bg)
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
			func(gtx C) D {
				return layout.Inset{Left: navRowPadX, Right: navRowPadX, Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
					fg := on.Soft()
					if i == s.nav.cursor {
						fg = on.Foreground
					}
					children := []layout.FlexChild{layout.Rigid(on.Text(ui.TextSM, h.title).In(fg).Layout)}
					if p := h.path(); p != "" {
						children = append(children, ui.VGap(0.5), layout.Rigid(on.Text(ui.TextXS, p).In(on.Dim()).Layout))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	})
}

// filterField is a search that only filters a list: the raised fill with no
// edge.
func filterField(gtx C, th *ui.Theme, field ui.InputStyle) D {
	field.Bare = true
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Raised(), ui.RadiusLG) },
		field.Layout,
	)
}
