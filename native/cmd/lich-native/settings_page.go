package main

import (
	"cmp"
	"image"
	"log"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// settingsColumn is the widest a page's rows run.
var settingsColumn = unit.Dp(760)

var (
	scopePillRadius = ui.Space(2.5)
	// scopePillNameMaxW leaves the header its switch beside any project name.
	scopePillNameMaxW = unit.Dp(240)
	// A detail page's chevron, its click area a step wider on each side.
	backGlyph = ui.Space(3.5)
	backPad   = ui.Space(1)
	icBack    = icons.Lucide("chevron-left")
)

// headerColumn keeps a header to the reading column, so what stands at its
// end lands on the rows' right edge.
func headerColumn(w layout.Widget) layout.Widget {
	return func(gtx C) D {
		full := gtx.Constraints.Max.X
		gtx.Constraints.Max.X = max(min(full-gtx.Dp(settingsPanePadX), gtx.Dp(settingsPanePadX+settingsColumn)), 0)
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		d := w(gtx)
		d.Size.X = full
		return d
	}
}

// headerScope is what a header draws after its title: the pill of the scope
// being edited, nothing on this computer's Global.
func (s *settingsScreen) headerScope(th *ui.Theme) []layout.FlexChild {
	if s.scope == "" {
		return nil
	}
	return []layout.FlexChild{layout.Rigid(func(gtx C) D { return s.scopePill(gtx, th) }), ui.Gap(2)}
}

// detailLeadW is what detailHeader draws before rest.
func detailLeadW(gtx C) int {
	return gtx.Dp(ui.Space(1)+backPad+backPad+ui.Space(1)) + gtx.Dp(backGlyph)
}

// detailHeader is a detail page's header line: the chevron back to its list,
// named by its tooltip, then rest.
func (s *settingsScreen) detailHeader(gtx C, th *ui.Theme, back *ui.Clickable, tip *ui.Tooltip, label string, rest ...layout.FlexChild) D {
	chevron := func(gtx C) D {
		return th.Tooltip(s.root, tip, label).Layout(gtx, func(gtx C) D {
			return back.Layout(gtx, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(backGlyph)+2*gtx.Dp(backPad), gtx.Dp(ui.ScreenHeaderHeight)))
				ink := th.MutedForeground
				if back.Hovered() {
					ink = th.Foreground
				}
				layout.Center.Layout(gtx, func(gtx C) D { return icBack.Layout(gtx, backGlyph, ink) })
				return D{Size: gtx.Constraints.Min}
			})
		})
	}
	lead := []layout.FlexChild{ui.Gap(1), layout.Rigid(chevron), ui.Gap(1)}
	return th.ScreenHeader(gtx, "", append(lead, rest...)...)
}

// pageSeparator joins a section id and a page id in the remembered section
// and the -settings flag: "general/notifications".
const pageSeparator = "/"

// settingsPage is one nav entry of a split section: the rows of one group,
// titled with the group's own name.
type settingsPage struct {
	id       string
	groupKey string
	icon     *icons.Icon
}

// settingsPageOf is the page part of a "section/page" id, "" without one.
func settingsPageOf(raw string) string {
	_, page, _ := strings.Cut(raw, pageSeparator)
	return page
}

// page is the section's page id, its first page when id names none, and
// false for a section that is not split.
func (s settingsSection) page(id string) (settingsPage, bool) {
	if len(s.pages) == 0 {
		return settingsPage{}, false
	}
	if i := slices.IndexFunc(s.pages, func(p settingsPage) bool { return p.id == id }); i >= 0 {
		return s.pages[i], true
	}
	return s.pages[0], true
}

// pageOfRow is the page of the section whose group holds the row titled
// title, "" when none does.
func (s settingsSection) pageOfRow(title string) string {
	for _, e := range s.rows {
		if e.titleText() != title {
			continue
		}
		for _, p := range s.pages {
			if p.groupKey == e.groupKey {
				return p.id
			}
		}
	}
	return ""
}

// only is the section cut down to page p: its rows, its label and its icon,
// so a page reads its badge and its dimming the way a section does. The rows
// lose their group, which the page's title already names.
func (s settingsSection) only(p settingsPage) settingsSection {
	s.labelKey, s.icon, s.pages = p.groupKey, p.icon, nil
	s.rows, s.unported = rowsIn(s.rows, p.groupKey), rowsIn(s.unported, p.groupKey)
	return s
}

func rowsIn(entries []settingEntry, groupKey string) []settingEntry {
	var in []settingEntry
	for _, e := range entries {
		if e.groupKey == groupKey {
			e.groupKey = ""
			in = append(in, e)
		}
	}
	return in
}

// shown is the section as the pane draws it: the page open on it when it is
// split.
func (s *settingsScreen) shown() settingsSection {
	sec := sectionByID(s.section)
	if p, ok := sec.page(s.page); ok {
		return sec.only(p)
	}
	return sec
}

// coverWithMarket shows the Marketplace over Settings' own page, which is
// kept: it is the rail's screen, never the page Settings reopens on.
func (s *settingsScreen) coverWithMarket(section string) {
	if !s.onMarket() {
		s.behindSection, s.behindPage = s.section, s.page
	}
	s.section, s.page = section, ""
	s.extensions.page.detail, s.bots.detail = "", ""
	if section == sectionBots && s.bots.catalog != nil {
		s.bots.catalog.refresh()
	}
	if s.theme != nil {
		s.theme.page.detail = ""
	}
	s.pane.Position, s.listAt, s.drawnDetail = layout.Position{}, layout.Position{}, ""
}

// leaveMarket puts Settings back on the page the Marketplace covered.
func (s *settingsScreen) leaveMarket() {
	if s.onMarket() {
		s.section, s.page = cmp.Or(s.behindSection, defaultSection), s.behindPage
	}
}

// openPage opens section on page, "" for its first, and remembers both.
func (s *settingsScreen) openPage(section, page string) {
	if section == sectionAppearance && page == themesPage {
		section, page = sectionThemes, ""
	}
	if isMarket(section) {
		s.coverWithMarket(section)
		return
	}
	s.section, s.page = section, page
	if s.offline.id != "" || !s.reachable(s.shownServer) {
		return
	}
	saved := section
	if page != "" {
		saved += pageSeparator + page
	}
	go func() {
		if err := s.client.SetSetting(s.ctx, settingsSectionKey, "", saved); err != nil {
			log.Printf("settings: save section: %v", err)
		}
	}()
}

// readingColumn lays w out in the pane's reading column, at its left so a row
// starts under the header's title at any width.
func (s *settingsScreen) readingColumn(gtx C, w layout.Widget) D {
	full := gtx.Constraints.Max.X
	width := min(full, gtx.Dp(settingsColumn))
	gtx.Constraints.Max.X, gtx.Constraints.Min.X = width, min(gtx.Constraints.Min.X, width)
	d := w(gtx)
	d.Size.X = full
	return d
}

// pageTitle is the pane's header, the page's count beside the title where it
// has one. The Footer page's also carries the editor's Restore default, which
// its own row would otherwise repeat under the same name.
func (s *settingsScreen) pageTitle(th *ui.Theme, sec settingsSection) layout.Widget {
	return func(gtx C) D {
		rest := s.headerScope(th)
		if count := s.pageCount(sec); count != "" {
			rest = append(rest, layout.Rigid(th.Text(ui.TextXS, count).Muted().Mono().Layout))
		}
		if _, ok := s.footerDescription(sec); ok {
			rest = append(rest, ui.FlexSpace(),
				layout.Rigid(func(gtx C) D { return s.footer.restoreButton(gtx, th) }))
		}
		return th.ScreenHeader(gtx, sec.label(), rest...)
	}
}

// footerDescription is what the Footer page's editor does, ok on that page.
func (s *settingsScreen) footerDescription(sec settingsSection) (string, bool) {
	if sec.labelKey != groupFooter || s.scope != "" {
		return "", false
	}
	desc, _ := s.footer.editorState()
	return desc, true
}

// pageCount is the count beside a page's title: how many of the
// Notifications switches are on, how many items the footer shows; "" on any
// other page.
func (s *settingsScreen) pageCount(sec settingsSection) string {
	switch sec.labelKey {
	case groupNotifications:
		p, _ := s.notify.snapshot()
		on := 0
		if p.attention == optInYes {
			on++
		}
		if p.finishedTurn {
			on++
		}
		return i18n.T("settings.notificationsSettings.onCount", i18n.Args{"on": on, "count": len(sec.rows)})
	case groupFooter:
		if !s.footer.cost.isReady() {
			return ""
		}
		l, _ := s.footer.snapshot()
		return i18n.T("settings.footerSettings.shownCount", i18n.Args{"count": len(l.Left) + len(l.Right)})
	}
	return ""
}
