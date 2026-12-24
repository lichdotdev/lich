package main

import (
	"image"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

func clickable(m map[string]*ui.Clickable, key string) *ui.Clickable {
	c, ok := m[key]
	if !ok {
		c = new(ui.Clickable)
		m[key] = c
	}
	return c
}

// card is SessionCard: folders are where its menu can file it, every folder
// of the project but its own.
func (s *sidebar) card(gtx C, th *ui.Theme, sv *sessionView, active bool, folders []string) (D, sidebarAction) {
	var act sidebarAction
	click := clickable(s.cards, sv.ID)
	for {
		c, ok := click.Update(gtx)
		if !ok {
			break
		}
		// A pinned card keeps its close out of every menu, the selection's too.
		if c.Modifiers.Contain(key.ModShortcut) {
			if !sv.Pinned {
				s.selection.toggle(sv.ID)
			}
			continue
		}
		s.selection.clear()
		act.activate = sv.ID
	}
	if clickable(s.mothers, sv.ID).Clicked(gtx) {
		act.fold = motherKey(sv.ID)
	}
	lit := click.Hovered() || s.selection.has(sv.ID)
	fill := cardFill(th, sv.Color, active, lit)
	th = th.On(fill)
	// A card at rest with no tint of its own, or on a tray of its color,
	// paints nothing, so the surface under it shows through.
	paint := fill
	resting := !active && !lit
	if cardLayer(th, sv.Color, active, lit).A == 0 || resting && sv.place.onTray {
		paint = color.NRGBA{}
	}
	tip, ok := s.tips[sv.ID]
	if !ok {
		tip = new(ui.Tooltip)
		s.tips[sv.ID] = tip
	}
	menu, ok := s.menus[sv.ID]
	if !ok {
		menu = new(ui.MenuState)
		s.menus[sv.ID] = menu
	}
	tooltip := th.TooltipCard(s.root, tip, sessionTooltip(th, sv))
	tooltip.Side = ui.SideRight
	rename, ok := s.renames[sv.ID]
	if !ok {
		rename = new(ui.InlineEdit)
		s.renames[sv.ID] = rename
	}
	entries := func() []ui.MenuEntry {
		if group := s.selection.menu(sv.ID, &act); group != nil {
			return group
		}
		var extra []ui.MenuEntry
		if len(sv.continueIn) > 0 {
			extra = append(extra, continueInItem(th, sv, &act))
		}
		e := cardMenu(sv, folders, &act, func() { rename.Start(sv.Label) }, func() { s.askFolderName([]string{sv.ID}) }, extra...)
		if !sv.guest {
			e = append([]ui.MenuEntry{s.newSessionHere(sv, &act)}, e...)
		}
		e = append(continueTurnEntries(sv, &act), e...)
		if active {
			tourBrowserSpot(e, s.tour)
		}
		return e
	}
	more, ok := s.moreMenus[sv.ID]
	if !ok {
		more = new(ui.MenuState)
		s.moreMenus[sv.ID] = more
	}
	moreButton := func(gtx C) D {
		click := clickable(s.moreClicks, sv.ID)
		return th.DropdownMenu(s.root, more, entries()).Layout(gtx, func(gtx C) D {
			return th.CornerButton(click, icGroupMore, more.Opened()).Layout(gtx)
		})
	}
	d := th.ContextMenuLazy(s.root, menu, entries).Layout(gtx, func(gtx C) D {
		return tooltip.Layout(gtx, func(gtx C) D { return s.cardFace(gtx, th, sv, click, moreButton, more.Opened(), paint) })
	})
	if s.renamed.id == sv.ID {
		act.rename, s.renamed = s.renamed, sessionRename{}
	}
	if act.copyText != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(act.copyText))})
	}
	return d, act
}

// newSessionHere is a card's first menu entry: a session in the checkout the
// card runs in, filed with it.
func (s *sidebar) newSessionHere(sv *sessionView, act *sidebarAction) ui.MenuEntry {
	launch := launchEntries(s.launchProviders, func(kind string) {
		act.launch = launchRequest{kind: kind, dir: sv.path, folder: sv.Folder}
	})
	click := defaultClick(s.defaultKind, func(kind string) { act.launch = launchRequest{kind: kind, dir: sv.path, folder: sv.Folder} })
	return newSessionEntry(s.defaultKind, click, launch)
}

// cardFace is the card itself, under its tooltip.
func (s *sidebar) cardFace(gtx C, th *ui.Theme, sv *sessionView, click *ui.Clickable, more layout.Widget, moreOpen bool, fill color.NRGBA) D {
	return click.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return treeRowFill(gtx, fill, sv.place) },
			func(gtx C) D {
				return s.cardBody(gtx, th, sv, more, click.Hovered() || moreOpen)
			},
		)
	})
}

// inHand is a session carried over the window, a card out of the sidebar
// or a pane by its header: a pill with its ring and name just right of the
// pointer at p, or left of it where the window ends first.
func (s *sidebar) inHand(gtx C, th *ui.Theme, sv *sessionView, p image.Point) {
	size := gtx.Constraints.Max
	on := th.On(th.Popover)
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(cardInHandWidth), size.Y)}
	pill := layout.Inset{Left: ui.Space(1), Right: ui.Space(3), Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(cgtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return s.statusGlyph(gtx, on, sv) }),
			ui.Gap(1.5),
			layout.Rigid(on.Text(ui.TextSM, sv.Label).Weight(font.Medium).Layout),
		)
	})
	body := m.Stop()
	gap := gtx.Dp(cardInHandGap)
	x := p.X + gap
	if x+pill.Size.X > size.X {
		x = p.X - gap - pill.Size.X
	}
	at := image.Pt(x, p.Y-pill.Size.Y/2)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	shape := clip.UniformRRect(image.Rectangle{Max: pill.Size}, pill.Size.Y/2)
	ui.ElevationMid.Paint(gtx, th, pill.Size, pill.Size.Y/2)
	paint.FillShape(gtx.Ops, th.Popover, shape.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, th.FloatEdge(), clip.Stroke{Path: shape.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	body.Add(gtx.Ops)
}

// The pill a carried session becomes sits cardInHandGap right of the
// pointer, clear of the cursor, or as far left of it where the window ends
// first, its name cut short past cardInHandWidth.
var (
	cardInHandGap   = ui.Space(3)
	cardInHandWidth = unit.Dp(240)
)

func (s *sidebar) renaming(id string) bool {
	rename := s.renames[id]
	return rename != nil && rename.Active()
}

// cardBody is the card's one line: its place in the tree, the title row, a
// folded mother's count, then the corner slot. The branch and its pull
// request are the tooltip's alone.
func (s *sidebar) cardBody(gtx C, th *ui.Theme, sv *sessionView, more layout.Widget, hovered bool) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	sv.place.hot = hovered && sv.place.kids > 0
	if sv.isBot() && !sv.guest {
		return s.botBody(gtx, th, sv, more, hovered)
	}
	row := append(treeLead(sv.place), s.titleRow(th, sv, hovered)...)
	if sv.place.folded {
		row = append(row, ui.Gap(1.5))
		row = append(row, foldedCount(th, sv.place.kids, sv.place.mark)...)
	}
	if sv.idled {
		row = append(row, ui.Gap(1.5), layout.Rigid(func(gtx C) D {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(nextAgeChange(sv.idle))})
			return th.Text(ui.TextXS, formatAge(sv.idle)).Muted().Mono().Layout(gtx)
		}))
	}
	return s.cardLine(gtx, th, sv, more, hovered, row)
}

// rowPose is the pose of a bot's look on its row: its state's, or at rest
// its gaze, which the pointer over the row brings to the centre.
func (s *sidebar) rowPose(sv *sessionView, hovered bool, now time.Time) botPose {
	h := s.lookHovers[sv.ID]
	if h == nil {
		h = new(lookHover)
		s.lookHovers[sv.ID] = h
	}
	h.track(hovered, now)
	p := sv.pose(now)
	sheet := sheetOf(sv.look)
	if p.name != poseIdle || !p.still || sheet == nil {
		return p
	}
	return gazePose(sheet, gazeOf(sv.ID), *h, now)
}

// cardLine ends row with the corner slot and lays it out in the card's insets.
func (s *sidebar) cardLine(gtx C, th *ui.Theme, sv *sessionView, more layout.Widget, hovered bool, row []layout.FlexChild) D {
	// In a layout's own list every card is in it, so the mark says nothing.
	if sv.split != "" && !sv.guest {
		row = append(row, ui.Gap(1.5), layout.Rigid(func(gtx C) D { return icSplit.Layout(gtx, 12, th.MutedForeground) }))
	}
	gap, height := float32(2), itemNode
	if sv.isBot() {
		gap, height = botRoleGap, layoutBotRow
	}
	row = append(row, ui.Gap(gap), layout.Rigid(func(gtx C) D { return s.cardSlot(gtx, th, sv, more, hovered) }))
	return treeRowInset.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(height)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

// botBody is a bot's two lines beside its face: its name and when it was last
// active, then its role and the corner slot.
func (s *sidebar) botBody(gtx C, th *ui.Theme, sv *sessionView, more layout.Widget, hovered bool) D {
	top := s.cardMarks(th, sv)
	if s.renaming(sv.ID) {
		top = append(top, layout.Flexed(1, func(gtx C) D { return s.renameField(gtx, th, sv.ID, s.renames[sv.ID]) }))
	} else {
		top = append(top, layout.Flexed(1, th.Text(ui.TextSM, sv.Label).Weight(font.Medium).In(rowInk(th, th.Surface == th.Accent)).Truncated().Layout))
	}
	if sv.split != "" && !sv.guest {
		top = append(top, ui.Gap(1.5), layout.Rigid(func(gtx C) D { return icSplit.Layout(gtx, 12, th.MutedForeground) }))
	}
	top = append(top, rowStamp(th, sv.lastAt))
	bottom := []layout.FlexChild{layout.Flexed(1, th.Text(ui.TextXS, sv.role).In(th.Dim()).Truncated().Layout)}
	if sv.place.folded {
		bottom = append(bottom, ui.Gap(1.5))
		bottom = append(bottom, foldedCount(th, sv.place.kids, sv.place.mark)...)
	}
	bottom = append(bottom, ui.Gap(1.5), layout.Rigid(func(gtx C) D { return s.cardSlot(gtx, th, sv, more, hovered) }))
	face := func(gtx C) D {
		if sv.place.kids == 0 {
			return s.cardLead(gtx, th, sv, hovered)
		}
		return clickable(s.mothers, sv.ID).Layout(gtx, func(gtx C) D { return s.cardLead(gtx, th, sv, hovered) })
	}
	return itemRow(gtx, face, top, bottom)
}

// cardMarks are what stands before a row's name: a shield on a session that
// runs sandboxed, a fork on one born of a fork, a globe while a fold hides its
// browser's row, what it has scheduled and a bot's pause.
func (s *sidebar) cardMarks(th *ui.Theme, sv *sessionView) []layout.FlexChild {
	var row []layout.FlexChild
	mark := func(icon *icons.Icon) {
		row = append(row, layout.Rigid(func(gtx C) D { return icon.Layout(gtx, 12, th.MutedForeground) }), ui.Gap(1.5))
	}
	if sv.sandbox.Confined {
		mark(s.icShield)
	}
	if sv.Forked {
		mark(icMenuFork)
	}
	if (sv.browser || len(sv.seatPages) > 0) && sv.place.folded {
		mark(icBrowser)
	}
	if icon := scheduleMark(sv); icon != nil {
		mark(icon)
	}
	if sv.paused {
		mark(icBotPaused)
	}
	return row
}

// titleRow is the start of a card's one line: the status ring around the
// provider mark, or a bot's look, its marks and its label.
func (s *sidebar) titleRow(th *ui.Theme, sv *sessionView, hovered bool) []layout.FlexChild {
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			if sv.place.kids == 0 {
				return s.cardLead(gtx, th, sv, hovered)
			}
			// A mother's lead is her fold: it shows the chevron under the pointer.
			return clickable(s.mothers, sv.ID).Layout(gtx, func(gtx C) D { return s.cardLead(gtx, th, sv, hovered) })
		}),
		ui.Gap(2),
	}
	if sv.place.inset > 0 {
		row = append(row, layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(underBotInset), 0)} }))
	}
	row = append(row, s.cardMarks(th, sv)...)
	if s.renaming(sv.ID) {
		return append(row, layout.Flexed(1, func(gtx C) D { return s.renameField(gtx, th, sv.ID, s.renames[sv.ID]) }))
	}
	ink := th.Soft()
	if th.Surface == th.Accent {
		ink = th.Foreground
	}
	name := th.Text(ui.TextSM, sv.Label).In(ink)
	if sv.role == "" {
		return append(row, layout.Flexed(1, name.Layout))
	}
	// The role follows the name in muted text, no pill: the name keeps the
	// row's width and the role gives way first.
	return append(row, layout.Flexed(1, func(gtx C) D {
		// The line's height is the row's (itemNode); held here it would lift
		// the words to the top of it.
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(name.Truncated().Layout),
			ui.Gap(1.5),
			layout.Flexed(1, th.Text(ui.TextXS, sv.role).In(th.Dim()).Truncated().Layout),
		)
	}))
}

// sessionKind is the provider sv runs, the agent it reported over its kind.
func sessionKind(sv *sessionView) string {
	if sv.agent != "" {
		return sv.agent
	}
	return sv.Kind
}

// renameField is the label as a field while the card is being renamed.
func (s *sidebar) renameField(gtx C, th *ui.Theme, id string, rename *ui.InlineEdit) D {
	field := th.InlineEdit(rename, ui.TextSM)
	d, res := field.Layout(gtx)
	if res.Outcome == ui.InlineEditCommitted {
		s.renamed = sessionRename{id: id, label: res.Value}
	}
	return d
}

// cardSlot is the corner every card keeps free, so nothing on its line moves
// when it fills: under the pointer, or while its menu is open, the … that opens
// the card's menu (more, nil for none); at rest, the session's status, else the
// mark of a turn cut or of work left in the background, else the pin of a
// pinned card.
func (s *sidebar) cardSlot(gtx C, th *ui.Theme, sv *sessionView, more layout.Widget, hovered bool) D {
	size := gtx.Dp(cardSlotSize)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	switch {
	case hovered && more != nil && !s.renaming(sv.ID):
		return layout.Center.Layout(gtx, more)
	case !hovered:
		if d, ok := s.statusCorner(gtx, th, sv); ok {
			return d
		}
	}
	switch {
	case sv.Cut:
		return ui.CenteredIcon(gtx, icCut, cornerMarkSize, th.MutedForeground)
	case sv.background:
		return ui.CenteredIcon(gtx, icBackground, cornerMarkSize, th.MutedForeground)
	case sv.Pinned:
		return layout.Center.Layout(gtx, func(gtx C) D { return s.icPin.LayoutFilled(gtx, 12, th.MutedForeground) })
	}
	return D{Size: gtx.Constraints.Min}
}

// cornerMarkSize is a still mark in the corner slot.
const cornerMarkSize = 14

// cardSlotSize is the corner slot's side: the provider mark's box, so the
// spinner it holds while the session works stays clear of the branch.
var cardSlotSize = 2 * sessionTreeRingR

// statusRing is SessionStatusIcon: the provider mark (the agent live in the
// PTY, else the session's kind) in a ring that spins while busy, is amber
// when waiting on the user and emerald when done, faded once that turn is
// read.
func (s *sidebar) statusRing(gtx C, th *ui.Theme, sv *sessionView) D {
	s.morph.keepPlace(sv.ID, sv.place)
	return s.morph.glyph(gtx, glyphSession+sv.ID, func(gtx C) D { return s.statusGlyph(gtx, th, sv) })
}

// statusGlyph is the session's provider: its book's mark in pixel art, or
// the vector mark of a provider with no book. A mother shows her fold's
// chevron in its place under the pointer.
func (s *sidebar) statusGlyph(gtx C, th *ui.Theme, sv *sessionView) D {
	size := gtx.Dp(2 * sessionTreeRingR)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	kind := sessionKind(sv)
	if sv.place.hot {
		return ui.CenteredIcon(gtx, foldIcon(!sv.place.folded), 13, th.Foreground)
	}
	fade := 1 - sv.place.entry.glyph
	if mark := providerMark(kind); mark != nil {
		ink, ok := markColors[kind]
		if !ok {
			ink = th.Foreground
		}
		return pixelGrid(gtx, mark, ui.Alpha(ink, fade), markPixel)
	}
	return ui.CenteredIcon(gtx, providerIcon(kind), 13, ui.Alpha(th.MutedForeground, fade))
}

// cardLead is what starts a card's line.
type cardLead int

const (
	leadRing cardLead = iota
	leadLook
	leadFold
)

// cardLeadOf is the ring, or for a bot its look, which plays the state the
// ring would show; a bot's fold takes the look's room under the pointer, so
// the title does not move.
func cardLeadOf(sv *sessionView) cardLead {
	switch {
	case !sv.isBot():
		return leadRing
	case sv.place.hot:
		return leadFold
	}
	return leadLook
}

func (s *sidebar) cardLead(gtx C, th *ui.Theme, sv *sessionView, hovered bool) D {
	lead := cardLeadOf(sv)
	if lead == leadRing {
		return s.statusRing(gtx, th, sv)
	}
	// Tracked under the chevron too, so the eyes leave the pointer on their way
	// out when the look comes back.
	pose := s.rowPose(sv, hovered, gtx.Now)
	size, side := image.Pt(gtx.Dp(botTile), gtx.Dp(botTile)), botFaceSize
	if sv.guest {
		// The face is taller than the node's column, which keeps the name on
		// the rows' line, so it is drawn centred over it.
		side = layoutBotFace
		size = image.Pt(gtx.Dp(2*sessionTreeRingR), gtx.Dp(side))
	}
	gtx.Constraints = layout.Exact(size)
	if lead == leadFold {
		return ui.CenteredIcon(gtx, foldIcon(!sv.place.folded), 13, th.Foreground)
	}
	face := gtx.Dp(side)
	defer op.Offset(image.Pt((size.X-face)/2, (size.Y-face)/2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(face, face))
	drawLook(gtx, sv.look, pose, side)
	return D{Size: size}
}
