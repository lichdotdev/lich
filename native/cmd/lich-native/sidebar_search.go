package main

import (
	"image"
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icStatusFilter = icons.Lucide("list-filter")

func (h *sidebarHeader) pick(index int) {
	if index == 0 {
		clear(h.phases)
	} else if p := sessionPhases[index-1]; h.phases[p] {
		delete(h.phases, p)
	} else {
		h.phases[p] = true
	}
	h.status.Close()
	h.focusQuery = true
}

func (h *sidebarHeader) statusKeys(gtx C) {
	if !h.status.Opened() {
		h.cursor = -1
		return
	}
	focus := h.status.FocusTag()
	for {
		ev, ok := gtx.Event(key.Filter{Focus: focus, Name: key.NameUpArrow}, key.Filter{Focus: focus, Name: key.NameDownArrow}, key.Filter{Focus: focus, Name: key.NameReturn})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			h.cursor = (h.cursor + 1) % len(h.chips)
		case key.NameUpArrow:
			if h.cursor <= 0 {
				h.cursor = len(h.chips)
			}
			h.cursor--
		case key.NameReturn:
			if h.cursor >= 0 {
				h.pick(h.cursor)
				return
			}
		}
	}
}

func (s *sidebar) searchField(gtx C, th *ui.Theme, m *model, view sidebarView) D {
	h := &s.header
	asked := h.focusQuery && gtx.Enabled()
	if asked {
		gtx.Execute(key.FocusCmd{Tag: &h.query})
		h.focusQuery = false
	}
	menu := th.DropdownPanel(s.root, &h.status, ui.Space(40), func(gtx C, on *ui.Theme) D {
		if !h.filter().narrows() {
			other := m.sidebarBlocksOf(sidebarFilter{}, !view.bots)
			if other.bots {
				view.named = other.named
			}
			for phase, n := range other.counts {
				view.counts[phase] += n
			}
		}
		return h.statusRows(gtx, on, view)
	}).Rounded(ui.RadiusMenu)
	menu.AlignEnd = true
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight)))
	ui.Fill(gtx, th.Raised(), ui.RadiusLG)
	on := th.On(th.Raised())
	d := layout.Inset{Left: ui.Space(2), Right: ui.Space(.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icSearch.Layout(gtx, sideGlyph, on.MutedForeground) }),
			layout.Rigid(h.phaseTag(on)),
			layout.Flexed(1, h.queryField(on)),
			layout.Rigid(func(gtx C) D {
				return menu.Layout(gtx, s.searchButton(on, &h.filterButton, icStatusFilter, "filterStatus", i18n.T("sidebar.sessionSidebar.filterStatus"), len(h.phases) > 0 || h.status.Opened()))
			}),
			layout.Rigid(s.searchButton(on, &h.closeSearch, icMenuClose, "closeSearch", i18n.T("sidebar.sessionSidebar.closeSearch"), false)),
		)
	})
	watchPresses(gtx, &h.fieldPress, d.Size)
	// The focus asked for lands next frame, and the stage is laid out before a
	// list out over it: it must already leave the keyboard alone.
	h.searchFocused = asked || gtx.Focused(&h.query)
	return d
}

func (h *sidebarHeader) queryField(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		// The bare Input keeps 10 on each side. Share that space with the
		// adjacent controls without letting its hit area cover them.
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		left := -ui.Space(.5)
		hint := i18n.T("sidebar.sessionSidebar.filter")
		if len(h.phases) > 0 {
			left = -ui.Space(1)
			if gtx.Constraints.Max.X < gtx.Dp(ui.Space(13)) {
				hint = ""
			}
		}
		field := th.Input(&h.query, hint)
		field.Bare, field.Height, field.TextSize = true, ui.RowHeight, ui.TextXS
		return layout.Inset{Left: left, Right: -ui.Space(2)}.Layout(gtx, field.Layout)
	}
}

func (s *sidebar) searchButton(th *ui.Theme, click *ui.Clickable, icon *icons.Icon, key, label string, lit bool) layout.Widget {
	tip := th.Tooltip(s.root, s.hint(key), label)
	tip.Side = ui.SideBottom
	trigger := func(gtx C) D {
		side := gtx.Dp(ui.Space(6))
		gtx.Constraints = layout.Exact(image.Pt(side, side))
		return click.Layout(gtx, func(gtx C) D {
			ink := th.MutedForeground
			if lit || click.Hovered() {
				ui.Fill(gtx, th.Accent, ui.RadiusMD)
				ink = th.Foreground
			}
			return layout.Center.Layout(gtx, func(gtx C) D { return icon.Layout(gtx, sideGlyph, ink) })
		})
	}
	return func(gtx C) D { return tip.Layout(gtx, trigger) }
}

func (h *sidebarHeader) phaseTag(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		if len(h.phases) == 0 {
			return D{}
		}
		var label string
		for _, p := range sessionPhases {
			if h.phases[p] {
				label = phaseChipLabel(p)
				break
			}
		}
		text := th.Text(ui.TextXS, label).In(th.Soft()).Layout
		if extra := len(h.phases) - 1; extra > 0 {
			text = phaseTagWithCount(th, text, extra)
		}
		return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			// Reserve two buttons and at least 24 for the scrolling editor.
			gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(ui.Space(18)))
			gtx.Constraints.Min.Y = 0
			gtx.Constraints.Max.Y = gtx.Dp(ui.Space(5))
			return layout.Background{}.Layout(gtx, func(gtx C) D { return ui.Fill(gtx, th.Accent, ui.RadiusSM) }, func(gtx C) D {
				return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5), Top: ui.Space(.5), Bottom: ui.Space(.5)}.Layout(gtx, text)
			})
		})
	}
}

// Give the count its own space so a long translation can only truncate the name.
func phaseTagWithCount(th *ui.Theme, name layout.Widget, extra int) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.X = 0
				return name(gtx)
			}),
			ui.Gap(1),
			layout.Rigid(th.Text(ui.TextXS, "+"+strconv.Itoa(extra)).In(th.Soft()).Layout),
		)
	}
}

func (h *sidebarHeader) statusRows(gtx C, th *ui.Theme, view sidebarView) D {
	counts := view.counts
	total := (sidebarFilter{}).hits(counts)
	matches := channelQuery(h.query.Text())
	for _, c := range view.named {
		if matches(c.Name) {
			total++
		}
	}
	var rows []layout.FlexChild
	for i := range h.chips {
		label, checked, count := i18n.T("sidebar.sessionPhaseChips.all"), len(h.phases) == 0, total
		if i > 0 {
			p := sessionPhases[i-1]
			label, checked, count = phaseChipLabel(p), h.phases[p], counts[p]
		}
		row := th.PopoverRow(&h.chips[i], func(gtx C, on *ui.Theme) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, on.Text(ui.TextSM, label).In(on.Soft()).Layout),
				layout.Rigid(func(gtx C) D {
					if !checked {
						return D{}
					}
					return layout.Inset{Right: ui.Space(1)}.Layout(gtx, func(gtx C) D { return icCheck.Layout(gtx, sideGlyph, on.MutedForeground) })
				}), layout.Rigid(func(gtx C) D {
					return on.Text(ui.TextXS, strconv.Itoa(count)).Mono().In(on.Dim()).Layout(gtx)
				}))
		})
		row.Lit = h.cursor == i || h.cursor < 0 && checked
		rows = append(rows, layout.Rigid(row.Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func searchHeading(th *ui.Theme, bots bool, n int) layout.FlexChild {
	title := i18n.T("tabs.rail.sessions")
	if bots {
		title = i18n.T("tabs.rail.bots")
	}
	return layout.Rigid(func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Top: ui.Space(2), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.SectionHeading(title).Layout),
				ui.Gap(1.5), layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(n)).Mono().Muted().Layout))
		})
	})
}

func (s *sidebar) searchNotice(gtx C, th *ui.Theme, detail string) D {
	tip := th.Tooltip(s.root, s.hint("noResults"), detail)
	return tip.Layout(gtx, func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, th.Text(ui.TextXS, i18n.T("sidebar.sessionSidebar.noResults")).Muted().Layout)
	})
}
