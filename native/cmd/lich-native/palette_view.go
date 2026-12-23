package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The geometry of the popup and its rows.
const (
	paletteWidth unit.Dp = 640
	// paletteTop is the popup's offset from the top, as a fraction of the
	// window height.
	paletteTop = 0.14
	// paletteMaxHeight is the popup's height cap, in percent of the window.
	paletteMaxHeight = 70
	// paletteMarkWidth is the column of a row's mark, and of the field's
	// glyph, so the query and every title start on one line.
	paletteMarkWidth      unit.Dp = 18
	paletteTinySize       unit.Sp = ui.TinyTextSize
	paletteTinyLeading    unit.Sp = ui.TinyTextLeading
	paletteInputHeight    unit.Dp = 44
	paletteSaidHeight     unit.Dp = 44 // a row with a snippet under its title
	paletteGlyphSize              = 14
	paletteDimOpacity             = 0.4 // a tab with nothing in it
	paletteCountOpacity           = 0.7 // the count's
	paletteSnippetOpacity         = 0.8 // the snippet's
)

// The filter tabs are the segmented control: the current one filled in a
// raised track.
var (
	paletteTrayPad = ui.Space(0.5)
	paletteTabPadX = ui.Space(2.5)
)

var (
	icPaletteSearch     = icons.Lucide("search")
	icPaletteScopeClear = icons.Lucide("x")
	icPaletteFolder     = icons.Lucide("folder")
	icPaletteFolderGone = icons.Lucide("folder-x")
	icPaletteBranch     = icons.Lucide("git-branch")
	icPaletteMessage    = icons.Lucide("message-square-text")
	icPaletteAction     = icons.Lucide("chevron-right")
)

// paletteRing draws a session's status mark: the provider's glyph in the ring
// a card wears.
type paletteRing func(gtx C, th *ui.Theme, sv *sessionView) D

// recorded is a widget laid out and held, so the panel can size its parts
// before it places any of them.
type recorded struct {
	call op.CallOp
	size image.Point
}

func record(gtx C, w layout.Widget) recorded {
	macro := op.Record(gtx.Ops)
	d := w(gtx)
	return recorded{call: macro.Stop(), size: d.Size}
}

// layout replays r where gtx stands, as a widget.
func (r recorded) layout(gtx C) D {
	r.call.Add(gtx.Ops)
	return D{Size: r.size}
}

func (r recorded) place(gtx C, y int) {
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	r.call.Add(gtx.Ops)
}

// panel is the popup: the field, a rule, then the filters and the list. The
// list takes what is over it leaves of 70% of the window, and no more than its
// rows need, so the panel is as tall as its content.
func (p *commandPalette) panel(gtx C, th *ui.Theme, v *paletteView, ring paletteRing, now time.Time) D {
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Pt(width, 0)
	limit := gtx.Constraints.Max.Y * paletteMaxHeight / 100
	head := record(gtx, func(gtx C) D { return p.header(gtx, th, v) })
	room := gtx
	room.Constraints.Max.Y = max(limit-head.size.Y, 0)
	listed := record(room, func(gtx C) D {
		// No right inset: the list reaches the edge and its rows pad that side
		// themselves, so the bar lies in the gap.
		return layout.Inset{Left: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return p.body(gtx, th, v, ring, now)
		})
	})
	head.place(gtx, 0)
	listed.place(gtx, head.size.Y)
	return D{Size: image.Pt(width, head.size.Y+listed.size.Y)}
}

// header is the query field over the filter tray: an action search has no
// kinds to filter, so no tray.
func (p *commandPalette) header(gtx C, th *ui.Theme, v *paletteView) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return p.field(gtx, th) }),
		layout.Rigid(func(gtx C) D {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
			paint.FillShape(gtx.Ops, th.FloatEdge(), clip.Rect{Max: size}.Op())
			return D{Size: size}
		}),
	}
	if !v.actionMode {
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: ui.Space(2), Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D { return p.filters(gtx, th, v) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// field is the search glyph and the bare input, no box: it never loses the
// focus, and the rule under it parts it from the rows.
func (p *commandPalette) field(gtx C, th *ui.Theme) D {
	return layout.Inset{Left: ui.Space(4), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(paletteMark(func(gtx C) D { return icPaletteSearch.Layout(gtx, paletteGlyphSize, th.MutedForeground) })),
			layout.Flexed(1, func(gtx C) D {
				// The input pads itself Space(2.5): pulled back, the query starts
				// Space(2) after the glyph's column, as a row's title does.
				return layout.Inset{Left: -ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
					in := th.Input(&p.query, i18n.T("palette.commandPalette.placeholder"))
					in.Bare, in.Height = true, paletteInputHeight
					return in.Layout(gtx)
				})
			}),
		)
	})
}

// paletteMark centres mark in the mark column.
func paletteMark(mark layout.Widget) layout.Widget {
	return func(gtx C) D {
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		r := record(cgtx, mark)
		width := gtx.Dp(paletteMarkWidth)
		defer op.Offset(image.Pt((width-r.size.X)/2, 0)).Push(gtx.Ops).Pop()
		r.call.Add(gtx.Ops)
		return D{Size: image.Pt(width, r.size.Y)}
	}
}

// filters is the tab tray. A tab with no match is dimmed rather than dropped:
// a row of tabs that reshuffles as the query changes costs more to aim at than
// the space it saves.
func (p *commandPalette) filters(gtx C, th *ui.Theme, v *paletteView) D {
	tray := th.Raised()
	on := th.On(tray)
	var children []layout.FlexChild
	for _, tab := range paletteTabs {
		children = append(children, layout.Rigid(func(gtx C) D { return p.filterTab(gtx, on, v, tab) }))
	}
	trayed := func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, tray, ui.RadiusLG) },
			func(gtx C) D {
				return layout.UniformInset(paletteTrayPad).Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
				})
			})
	}
	if v.scope == "" {
		return trayed(gtx)
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(trayed),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Right: ui.Space(2)}.Layout(gtx, func(gtx C) D { return p.scopeChip(gtx, th, v.scope) })
		}),
	)
}

// scopeChip is the project History is narrowed to, at the row's end; a click
// widens it to every project.
func (p *commandPalette) scopeChip(gtx C, th *ui.Theme, name string) D {
	return p.scopeClear.Layout(gtx, func(gtx C) D {
		fg := th.MutedForeground
		if p.scopeClear.Hovered() {
			fg = th.Foreground
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icPaletteFolder.Layout(gtx, ui.Space(3.5), fg) }),
			ui.Gap(1),
			layout.Rigid(th.Text(ui.TextXS, name).In(fg).Layout),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D { return icPaletteScopeClear.Layout(gtx, ui.Space(3.5), fg) }),
		)
	})
}

// filterTab is one filter: its name and count, the current one filled with the
// accent, a hovered one with the hover fill.
func (p *commandPalette) filterTab(gtx C, th *ui.Theme, v *paletteView, tab paletteTab) D {
	click := p.tabClick(tab)
	count, counted := v.counts[tab]
	current := tab == p.tab
	fill := color.NRGBA{}
	switch {
	case current:
		fill = th.Accent
	case click.Hovered():
		fill = ui.Alpha(th.Accent, hoverFill)
	}
	on := th.On(th.Over(fill))
	fg := on.MutedForeground
	switch {
	case current, click.Hovered():
		fg = on.Foreground
	case counted && count == 0:
		fg = on.Over(ui.Alpha(fg, paletteDimOpacity))
	}
	return click.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, th.Over(fill), ui.InnerRadius(ui.RadiusLG, paletteTrayPad)) },
			func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight - 2*paletteTrayPad)
				return layout.Inset{Left: paletteTabPadX, Right: paletteTabPadX}.Layout(gtx, func(gtx C) D {
					children := []layout.FlexChild{layout.Rigid(on.Text(ui.TextXS, tab.label()).In(fg).Weight(font.Medium).Layout)}
					if counted {
						num := on.Text(paletteTinySize, fmt.Sprint(count)).Leading(paletteTinyLeading).Mono().In(on.Over(ui.Alpha(fg, paletteCountOpacity)))
						children = append(children, ui.Gap(1.5), layout.Rigid(num.Layout))
					}
					return layout.W.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min = image.Point{}
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
					})
				})
			})
	})
}

// paletteItem is one line of the list: a group's heading, or one of its rows.
type paletteItem struct {
	group int
	row   int // flat row index, -1 for a heading
}

func paletteItems(v *paletteView) []paletteItem {
	var items []paletteItem
	for gi, g := range v.groups {
		items = append(items, paletteItem{group: gi, row: -1})
		for i := range g.rows {
			items = append(items, paletteItem{group: gi, row: v.offsets[gi] + i})
		}
	}
	return items
}

// body is the rows under their group headings, or what stands in for them.
func (p *commandPalette) body(gtx C, th *ui.Theme, v *paletteView, ring paletteRing, now time.Time) D {
	gap := layout.Inset{Right: ui.Space(2)}
	if len(v.rows) == 0 {
		return gap.Layout(gtx, func(gtx C) D { return p.empty(gtx, th, v) })
	}
	if len(p.rows) < len(v.rows) {
		p.rows = make([]ui.Clickable, len(v.rows))
	}
	items := paletteItems(v)
	p.keepInView(items, v)
	gtx.Constraints.Min.Y = 0
	return th.ThinScrollArea(&p.list).Layout(gtx, len(items), func(gtx C, i int) D {
		return gap.Layout(gtx, func(gtx C) D {
			it := items[i]
			if it.row < 0 {
				return p.heading(gtx, th, v.groups[it.group])
			}
			return p.row(gtx, th, v, it.row, ring, now)
		})
	})
}

// keepInView scrolls the cursor's row into the list when the keys moved it,
// its group's heading with it when it is the first of its group.
func (p *commandPalette) keepInView(items []paletteItem, v *paletteView) {
	if !p.reveal {
		return
	}
	p.reveal = false
	at := p.active(len(v.rows))
	idx := -1
	for i, it := range items {
		if it.row == at {
			idx = i
		}
	}
	if idx < 0 {
		return
	}
	first := idx
	if idx > 0 && items[idx-1].row < 0 {
		first = idx - 1
	}
	pos := p.list.Position
	switch {
	case first < pos.First:
		p.list.ScrollTo(first)
	case pos.Count > 0 && idx >= pos.First+max(pos.Count-1, 1):
		p.list.ScrollTo(max(idx-pos.Count+2, 0))
	}
}

// heading is a group's label, uppercase, and opposite it what the group is
// holding back.
func (p *commandPalette) heading(gtx C, th *ui.Theme, g paletteGroup) D {
	trailing := g.note
	if trailing == "" && g.total > len(g.rows) {
		trailing = i18n.T("palette.commandPalette.shownOfTotal", i18n.Args{"shown": len(g.rows), "total": g.total})
	}
	return layout.Inset{Left: rowInset, Right: rowInset, Top: ui.Space(3), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		label := th.SectionHeading(g.label)
		label.Leading = text2XSLeading
		children := []layout.FlexChild{layout.Flexed(1, label.Layout)}
		if trailing != "" {
			children = append(children, layout.Rigid(th.Text(ui.Text2XS, trailing).Mono().Muted().Leading(text2XSLeading).Layout))
		}
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
	})
}

// empty stands where the first row would. Two different empties, deliberately
// not sharing a sentence: one says the query found nothing, the other says
// nothing has ever been closed, and states the retention rule where somebody
// wondering what this remembers will read it.
func (p *commandPalette) empty(gtx C, th *ui.Theme, v *paletteView) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: rowInset, Right: rowInset, Top: ui.Space(3), Bottom: ui.Space(4)}.Layout(gtx, func(gtx C) D {
		line := func(s string) layout.Widget {
			l := th.Text(ui.TextSM, s).Muted()
			l.MaxLines = 0
			return l.Layout
		}
		if v.emptyHistory {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextSM, i18n.T("palette.commandPalette.nothingClosed")).Layout),
				ui.VGap(0.5),
				layout.Rigid(line(i18n.T("palette.commandPalette.nothingClosedHint"))),
			)
		}
		key, args := "palette.commandPalette.noMatches", i18n.Args{"query": v.query}
		if !v.actionMode && p.tab != tabAll {
			key, args["tab"] = "palette.commandPalette.noMatchesInTab", strings.ToLower(p.tab.label())
		}
		return line(i18n.T(key, args))(gtx)
	})
}

// row is one result, filled while the cursor is on it, with what Enter does to
// it at its end.
func (p *commandPalette) row(gtx C, th *ui.Theme, v *paletteView, i int, ring paletteRing, now time.Time) D {
	row := v.rows[i]
	selected := i == p.active(len(v.rows))
	height := ui.RowHeight
	if row.kind == rowHistory && (row.history.Snippet != "" || v.query != "" && historyIndexNote(row.history) != "") {
		height = paletteSaidHeight
	}
	return th.NavRow(gtx, &p.rows[i], selected, height, rowInset, func(gtx C, on *ui.Theme) D {
		fg := on.Soft()
		if selected {
			fg = on.Foreground
		}
		face := paletteFaceOf(on, v, row, fg, ring, now)
		gtx.Constraints.Min.Y = 0
		children := []layout.FlexChild{
			layout.Rigid(paletteMark(face.lead)), ui.Gap(2),
			layout.Flexed(1, face.text),
		}
		if face.trailing != nil {
			children = append(children, ui.Gap(2), layout.Rigid(face.trailing))
		}
		if selected {
			children = append(children, ui.Gap(4), layout.Rigid(paletteSmall(on, rowVerb(row)+"  ↵")))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// paletteFace is what a row says of itself: its leading mark, its lines and
// what trails them.
type paletteFace struct {
	lead     layout.Widget
	text     layout.Widget
	trailing layout.Widget
}

func paletteFaceOf(on *ui.Theme, v *paletteView, r paletteRow, fg color.NRGBA, ring paletteRing, now time.Time) paletteFace {
	switch r.kind {
	case rowSession:
		s := r.session
		face := paletteFace{
			lead: paletteRingOf(on, ring, s.kind, s.status, s.unread, s.agent),
			text: paletteLine(on, fg, s.label, shortPath(s.path)),
		}
		// the ring says it waits, in its tone; no chip repeats it
		return face
	case rowMessage:
		m := r.message
		face := paletteFace{
			lead: on.MutedGlyph(icPaletteMessage, paletteGlyphSize).Layout,
			text: paletteLine(on, fg, m.snippet, m.label),
		}
		if m.count > 1 {
			face.trailing = paletteSmall(on, i18n.T("palette.commandPalette.matches", i18n.Args{"count": m.count}))
		}
		return face
	case rowProject:
		return paletteFace{
			lead:     on.MutedGlyph(icPaletteFolder, paletteGlyphSize).Layout,
			text:     paletteLine(on, fg, r.project.Name, shortPath(r.project.Path)),
			trailing: paletteSmall(on, i18n.T("palette.commandPalette.sessions", i18n.Args{"count": v.sessionCount[r.project.ID]})),
		}
	case rowClosed:
		icon, word := icPaletteFolder, i18n.T("palette.commandPalette.reopen")
		if v.missing[r.project.Path] {
			icon, word = icPaletteFolderGone, i18n.T("palette.commandPalette.relocate")
		}
		return paletteFace{
			lead:     on.MutedGlyph(icon, paletteGlyphSize).Layout,
			text:     paletteLine(on, fg, r.project.Name, shortPath(r.project.Path)),
			trailing: paletteSmall(on, word),
		}
	case rowHistory:
		return paletteHistoryFace(on, r.history, v.query, fg, ring, now)
	case rowExternal:
		e := r.external
		dir := e.Path
		if dir == "" {
			dir = e.ProjectPath
		}
		return paletteFace{
			lead:     paletteRingOf(on, ring, e.Kind, "", false, ""),
			text:     paletteLine(on, fg, externalLabel(e), shortPath(dir)),
			trailing: paletteSmall(on, shortAgo(e.UpdatedAt, now)),
		}
	}
	return paletteFace{
		lead: on.MutedGlyph(icPaletteAction, paletteGlyphSize).Layout,
		text: func(gtx C) D { return on.Text(ui.TextSM, hotkeyLabel(r.action)).In(fg).Layout(gtx) },
		trailing: func(gtx C) D {
			if r.keys == hotkeyUnassigned {
				return on.Text(ui.TextXS, r.keys).Muted().Layout(gtx)
			}
			return on.KeyCap(r.keys).Layout(gtx)
		},
	}
}

// paletteHistoryFace names a closed session the way its card did, plus the two
// facts a card never needed: the branch, because a worktree keeps the name it
// was created with while the branch moves on, and when it was closed. The mark
// carries no ring: nothing runs in a closed session, and its absence is what
// tells a history row from a live one at a glance.
//
// A checkout that is gone replaces the branch rather than sitting beside it:
// there is no branch to read off a directory that is not there, and it is the
// same absence that makes the row unresumable.
//
// Under a query a second line says why the row matched: the conversation's
// snippet with the query's words marked, and the note that only the newest
// part of a large transcript was searched.
func paletteHistoryFace(on *ui.Theme, h paletteHistory, query string, fg color.NRGBA, ring paletteRing, now time.Time) paletteFace {
	dir := h.Path
	if dir == "" {
		dir = h.ProjectPath
	}
	title := paletteLine(on, fg, h.Label, shortPath(dir))
	var why []layout.FlexChild
	if h.Snippet != "" {
		why = append(why, layout.Flexed(1, paletteSnippet(on, h.Snippet, query)))
	}
	if note := historyIndexNote(h); note != "" && query != "" {
		why = append(why, layout.Rigid(paletteSmall(on, note)))
	}
	text := title
	if len(why) > 0 {
		text = func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(title),
				layout.Rigid(func(gtx C) D { return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, why...) }),
			)
		}
	}
	mark := on.MonoGlyph(icPaletteBranch, h.branch, on.MutedForeground).Layout
	if h.gone {
		mark = on.TinyChip(i18n.T("palette.commandPalette.checkoutGone"), on.ToneWait).Layout
	}
	return paletteFace{
		lead: paletteRingOf(on, ring, h.Kind, "", false, ""),
		text: text,
		trailing: func(gtx C) D {
			children := []layout.FlexChild{}
			if h.gone || h.branch != "" {
				children = append(children, layout.Rigid(mark), ui.Gap(2))
			}
			children = append(children, layout.Rigid(paletteSmall(on, shortAgo(h.ClosedAt, now))))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		},
	}
}

// paletteSnippet is one line of what was said, the query's words in the
// foreground over the muted rest.
func paletteSnippet(on *ui.Theme, snippet, query string) layout.Widget {
	return func(gtx C) D {
		segs := querySegments(snippet, query)
		kids := make([]layout.FlexChild, len(segs))
		for i, seg := range segs {
			l := on.Text(ui.TextXS, seg.Text).In(on.Over(ui.Alpha(on.MutedForeground, paletteSnippetOpacity)))
			if seg.Marked {
				l = on.Text(ui.TextXS, seg.Text).In(on.Foreground).Weight(font.Medium)
			}
			l.MaxLines = 1
			kids[i] = layout.Rigid(l.Layout)
		}
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, kids...)
	}
}

// paletteLine is a title and, after it on the same line, a muted mono note
// that gives up its start when the row is too narrow, as a card's path does.
func paletteLine(on *ui.Theme, fg color.NRGBA, title, note string) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(on.Text(ui.TextSM, title).In(fg).Layout),
			ui.Gap(2),
			layout.Flexed(1, on.Text(ui.TextXS, note).Mono().In(on.Dim()).LayoutTail),
		)
	}
}

// paletteSmall is the trailing note: monospace, tiny, muted.
func paletteSmall(on *ui.Theme, s string) layout.Widget {
	return on.Text(paletteTinySize, s).Leading(paletteTinyLeading).Mono().Muted().Layout
}

func paletteRingOf(on *ui.Theme, ring paletteRing, kind, status string, unread bool, agent string) layout.Widget {
	sv := &sessionView{Kind: kind, status: status, unread: unread, agent: agent}
	return func(gtx C) D { return ring(gtx, on, sv) }
}
