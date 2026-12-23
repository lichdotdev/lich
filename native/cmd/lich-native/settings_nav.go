package main

import (
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The nav's geometry and its dimmed rows' opacity, from the mockup.
const (
	navDimOpacity = 0.45
	// navWhereOpacity is the provider's name on the Providers row, opacity-70.
	navWhereOpacity = 0.7
)

var (
	navRowHeight   = ui.RowHeight
	navInset       = ui.Space(2) // around the nav's rows, the scrollbar's room at their right
	navRowPadX     = rowInset    // a tree row's, so the nav reads on the sidebar's grid
	navScopeHeight = ui.Space(10)
	navIconSize    = ui.Space(3.5)
	navSearchIcon  = ui.Space(3.5)
	navScopeMenuW  = settingsNavWidth - 2*ui.Space(2) // the trigger's width, the nav's inside
	navBadgeSize   = unit.Dp(18)
	navBadgePadX   = unit.Dp(5)
	navBadgeFill   = float32(0.2)
	icScopeChevron = icons.Lucide("chevrons-up-down")
	icScopeCheck   = icons.Lucide("check")
	icNavSearch    = icons.Lucide("search")
)

// settingsNav is the nav column's state: the scope selector, the search
// field and the rows under it.
type settingsNav struct {
	scopeMenu  ui.DropdownPanelState
	scopeHover ui.Clickable
	scopeRows  map[string]*ui.Clickable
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

// navLayout is the nav column: the scope selector, the search field, the
// sections (or the results while searching), and the footer group.
func (s *settingsScreen) navLayout(gtx C, th *ui.Theme, values scopedValues) D {
	n := &s.nav
	hits := s.searchHits()
	if q := n.query.Text(); q != n.searched {
		n.searched, n.cursor = q, 0
	}
	s.searchKeys(gtx, hits)
	s.focusSearchKey(gtx)
	return layout.UniformInset(navInset).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
					return s.scopeSelector(gtx, th, values)
				})
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
					field := th.Input(&n.query, i18n.T("settings.settings.search"))
					field.Leading, field.LeadingSize, field.Height, field.TextSize, field.Clear = icNavSearch, navSearchIcon, ui.Space(7), ui.TextXS, &n.clear
					field.Trailing = th.KeyCap(formatCombo(searchShortcut, runtime.GOOS == "darwin")).Layout
					return filterField(gtx, th, field)
				})
			}),
			layout.Flexed(1, func(gtx C) D {
				if strings.TrimSpace(n.query.Text()) != "" {
					return s.results(gtx, th, hits)
				}
				return s.sectionList(gtx, th, values, false)
			}),
			layout.Rigid(func(gtx C) D { return s.navFooter(gtx, th, values) }),
		)
	})
}

// searchShortcut is the chord that puts the cursor in the search field, only
// while Settings is open.
var searchShortcut = combo{Mod: true, Key: "F"}

// focusSearchKey moves the focus to the search field on searchShortcut.
func (s *settingsScreen) focusSearchKey(gtx C) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.Name(searchShortcut.Key), Required: key.ModShortcut})
		if !ok {
			return
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press {
			gtx.Execute(key.FocusCmd{Tag: &s.nav.query})
		}
	}
}

// searchKeys is onSearchKey: the arrows move through the results, Enter
// opens the one they are on, Escape empties the field, and closes Settings
// once it is empty.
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
		if s.nav.query.Len() == 0 {
			s.open = false
			s.invalidate()
		}
		s.nav.query.SetText("")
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

// sectionList is the nav's entries under their headings, those a server's
// scope has, the scope note under them in a project's scope; the footer's
// entries have no heading.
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
	if !footer && s.inProject() {
		children = append(children, func(gtx C) D {
			return layout.Inset{Top: ui.Space(3), Left: navRowPadX, Right: navRowPadX}.Layout(gtx, func(gtx C) D {
				l := th.Text(ui.TextXS, i18n.T("settings.settingsNav.scopeNote")).Muted()
				l.MaxLines = 0
				return l.Layout(gtx)
			})
		})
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
		h.Inset.Top = ui.Space(1)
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

// sectionRow is one nav row: the icon, the label and the override count,
// dimmed in a project's scope when the section has nothing a project sets.
func (s *settingsScreen) sectionRow(gtx C, th *ui.Theme, e navEntry, values scopedValues) D {
	sec := e.sec
	click := clickableOf(s.nav.rows, e.key())
	where := ""
	if p, ok := s.providerScreen(); ok && sec.id == sectionProviders && sec.id == s.section {
		where = p.name
	}
	badge := sectionBadge(sec, s.scope, s.projects, values) + s.libraryBadge(sec.id)
	dim := s.inProject() && !sec.projectScoped()
	return th.NavRow(gtx, click, s.on(e), navRowHeight, navRowPadX, func(gtx C, th *ui.Theme) D {
		fg, icon := th.Foreground, th.MutedForeground
		if dim {
			fg = th.Over(ui.Alpha(th.MutedForeground, navDimOpacity))
			icon = fg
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
			append(children, layout.Rigid(func(gtx C) D { return th.CountBadge(gtx, badge) }))...)
	})
}

// results are the nav while the field has text: the count, then each hit as
// its path over its title, the one the arrows are on filled.
func (s *settingsScreen) results(gtx C, th *ui.Theme, hits []settingHit) D {
	n := &s.nav
	if len(hits) == 0 {
		return layout.Inset{Left: navRowPadX, Right: navRowPadX, Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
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
			h.Inset = layout.Inset{Left: navRowPadX, Top: ui.Space(1), Bottom: groupGapBelow}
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
					children := []layout.FlexChild{}
					if p := h.path(); p != "" {
						children = append(children, layout.Rigid(on.Text(ui.Text2XS, p).Muted().Layout))
					}
					children = append(children, layout.Rigid(on.Text(ui.TextSM, h.title).Layout))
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
