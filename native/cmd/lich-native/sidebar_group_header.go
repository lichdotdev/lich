package main

import (
	"image"
	"image/color"
	"maps"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// ui.Text2XS sets no line height, so a 16px line is taken for the row.
const text2XSLeading unit.Sp = 16

// The header's tints: its glyph's opacity, its name's, the drop target's fill
// and a refusing header's opacity.
const (
	headerTitleOpacity  = 0.7
	folderTitleOpacity  = 0.85
	headerDropFill      = 0.15
	headerRefuseOpacity = 0.45
)

// valueMarker stands for a value the message renders in a weight of its own
// (a folder's typed name, a peer): the message splits around it.
const valueMarker = "\x00"

// aroundValue is the text before and after the value in the message under key
// at {placeholder}; rest fills the message's other placeholders.
func aroundValue(key, placeholder string, rest ...i18n.Args) (before, after string) {
	args := i18n.Args{placeholder: valueMarker}
	for _, r := range rest {
		maps.Copy(args, r)
	}
	before, after, _ = strings.Cut(i18n.T(key, args), valueMarker)
	return before, after
}

var (
	icGroupFolder     = icons.Lucide("folder")
	icGroupFolderOpen = icons.Lucide("folder-open")
	icGroupMore       = icons.Lucide("ellipsis")
)

// botFolderLook is the size of the look that leads a bot's folder.
const botFolderLook = unit.Dp(22)

// folderGlyph is a folder's glyph, open over its rows and closed without them.
func folderGlyph(b blockView) *icons.Icon {
	if b.collapsed {
		return icGroupFolder
	}
	return icGroupFolderOpen
}

// groupHeader is a block's header: the title (or the folder's rename field) and the …,
// and under them the note a rename onto another folder earns. While a card is
// carried, a header whose block refuses it fades.
func (s *sidebar) groupHeader(gtx C, th *ui.Theme, b blockView, st *blockState, f blockFrame) D {
	_, refuses := s.headerDrop(b, f.view)
	if st.toggle.Clicked(gtx) && !f.headerDragEnded {
		f.act.fold = b.key
	}
	row := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return s.headerLine(gtx, th, b, st, f, refuses) }),
			layout.Rigid(func(gtx C) D { return s.mergeNote(gtx, th, b, st, f.view.folders) }),
		)
	}
	return row(gtx)
}

// headerDrop is how the header answers the card in the air: whether it takes
// it, and whether it refuses it.
func (s *sidebar) headerDrop(b blockView, view sidebarView) (takes, refuses bool) {
	carried := s.carry.Carrying()
	if carried == "" {
		return false, false
	}
	card, ok := carriedCard(view.blocks, carried)
	takes = ok && takesCard(b, card)
	return takes, !takes
}

func (s *sidebar) headerLine(gtx C, th *ui.Theme, b blockView, st *blockState, f blockFrame, refuses bool) D {
	title := func(gtx C) D {
		if st.rename.Active() {
			return s.folderRenameField(gtx, th, b, st, f.act)
		}
		w := func(gtx C) D { return s.titleButton(gtx, th, b, st, refuses) }
		if b.kind == blockPinned || f.filtering {
			return w(gtx)
		}
		return s.sort.Item(gtx, b.key, w, nil)
	}
	// The line is a row's height, so its hover lights as a row's does.
	rowHeight := gtx.Dp(railRow)
	children := []layout.FlexChild{layout.Flexed(1, func(gtx C) D {
		gtx.Constraints.Min.Y = rowHeight
		return title(gtx)
	})}
	hooks := blockMenuHooks{rename: func() { st.rename.Start(b.folder) }, newFolder: s.askFolderName}
	entries := headerEntries(b, f, s.launchProviders, s.defaultKind, hooks)
	// The whole line lights under the pointer, as a row does, the … included.
	lit := st.toggle.Hovered() || st.more.Hovered() || st.options.Opened() || st.context.Opened()
	if entries != nil {
		children = append(children, ui.Gap(1), layout.Rigid(func(gtx C) D {
			return s.headerMenu(gtx, th, st, i18n.T("sidebar.sessionGroupHeader.optionsFor", i18n.Args{"name": b.title}), entries, lit)
		}))
	}
	fill := cardLayer(th, "", false, lit)
	if s.carry.Over() == b.key {
		// The card in the air lights the whole line it would drop on.
		fill = th.Over(ui.Alpha(th.TonePass, headerDropFill))
	}
	line := func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusMD) },
			func(gtx C) D {
				return layout.Inset{Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = rowHeight
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
				})
			},
		)
	}
	if entries == nil {
		return line(gtx)
	}
	// The right click opens the …'s entries, as on every row.
	return th.ContextMenuLazy(s.root, &st.context, func() []ui.MenuEntry {
		return headerEntries(b, f, s.launchProviders, s.defaultKind, hooks)
	}).Layout(gtx, line)
}

// headerEntries is the header's …: a session opened in the block, a click
// on it opening defaultKind where the block has one place, then the block's
// own options. nil hides the button.
func headerEntries(b blockView, f blockFrame, providers []launchProvider, defaultKind string, hooks blockMenuHooks) []ui.MenuEntry {
	var entries []ui.MenuEntry
	if launch := blockLaunch(b, providers, f.act); launch != nil {
		var click func()
		if at, ok := blockDefaultLaunch(b); ok {
			click = defaultClick(defaultKind, func(kind string) { at.kind = kind; f.act.launch = at })
		}
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuSubTrigger, Label: i18n.T("sidebar.checkoutRow.newSessionHere"), Icon: icPlus, Sub: launch, OnClick: click})
	}
	return append(entries, blockOptions(b, f.view.folders, f.filtering, f.act, hooks)...)
}

// headerMenu is the line's corner slot, as a card's: the … that opens entries,
// seen while the line is lit. It stays laid out unseen, so the pointer coming
// straight onto it lights the line.
func (s *sidebar) headerMenu(gtx C, th *ui.Theme, st *blockState, hint string, entries []ui.MenuEntry, lit bool) D {
	size := gtx.Dp(cardSlotSize)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	if !lit {
		defer paint.PushOpacity(gtx.Ops, 0).Pop()
	}
	return layout.Center.Layout(gtx, func(gtx C) D {
		return th.DropdownMenu(s.root, &st.options, entries).Layout(gtx, func(gtx C) D {
			return th.Tooltip(s.root, s.hint(hint), hint).Layout(gtx, th.CornerButton(&st.more, icGroupMore, st.options.Opened()).Layout)
		})
	})
}

// titleButton is the header's title button: the block's glyph, which is the
// fold's chevron under the pointer, its name and count and the folded block's
// mark.
func (s *sidebar) titleButton(gtx C, th *ui.Theme, b blockView, st *blockState, refuses bool) D {
	hint := i18n.T("sidebar.sessionGroupHeader.collapse", i18n.Args{"name": b.title})
	if b.collapsed {
		hint = i18n.T("sidebar.sessionGroupHeader.expand", i18n.Args{"name": b.title})
	}
	return th.Tooltip(s.root, s.hint("fold:"+b.key), hint).Layout(gtx, func(gtx C) D {
		return st.toggle.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return s.titleContent(gtx, th, b, st.toggle.Hovered(), refuses)
		})
	})
}

func (s *sidebar) titleContent(gtx C, th *ui.Theme, b blockView, hovered, refuses bool) D {
	fade := func(c color.NRGBA, opacity float32) color.NRGBA {
		if refuses {
			opacity *= headerRefuseOpacity
		}
		return th.Over(ui.Alpha(c, opacity))
	}
	fg := fade(th.MutedForeground, headerTitleOpacity)
	if hovered {
		fg = fade(th.MutedForeground, 1)
	}
	// The glyph sits in the ring's column and turns into the fold's chevron
	// under the pointer, as a tree node does.
	glyph, tint := icMenuPin, ""
	if b.kind == blockFolder {
		glyph, tint = folderGlyph(b), b.color
	}
	glyphColor := fade(headGlyphTone(th, tint))
	if hovered {
		glyph, glyphColor = foldIcon(!b.collapsed), fg
	}
	if b.head != nil {
		glyphColor = ui.Alpha(glyphColor, 1-b.head.entry.glyph)
	}
	lead := layout.Rigid(func(gtx C) D {
		side := gtx.Dp(sessionTreeRingR) * 2
		gtx.Constraints = layout.Exact(image.Pt(side, gtx.Dp(ui.Space(3))))
		// The morph names the icon's own box, as the rail's is, so it flies
		// from where it is drawn.
		return layout.Center.Layout(gtx, func(gtx C) D {
			return s.morph.glyph(gtx, glyphNode+b.key, func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(ui.Space(3)), gtx.Dp(ui.Space(3))))
				return ui.CenteredIcon(gtx, glyph, ui.Space(3), glyphColor)
			})
		})
	})
	if b.look != "" {
		// The bot's face leads its folder in the glyph's place, a little
		// taller than the line's text, so it is not squeezed into the ring's box.
		lead = layout.Rigid(lookWidget(b.look, botPose{name: poseIdle, still: true}, botFolderLook))
	}
	kids := []layout.FlexChild{lead, ui.Gap(1.5)}
	kids = append(kids, headerWords(th, b, hovered, fade)...)
	// The line is a row's height already (headerLine); the content centres in it.
	return layout.Inset{Left: rowInset, Right: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
	})
}

// headerWords follow the header's glyph: the folder's name as typed, or
// Pinned, its count, then the folded block's mark.
func headerWords(th *ui.Theme, b blockView, hovered bool, fade func(color.NRGBA, float32) color.NRGBA) []layout.FlexChild {
	name := fade(th.Foreground, folderTitleOpacity)
	if hovered {
		name = fade(th.Foreground, 1)
	}
	words := []layout.FlexChild{
		layout.Rigid(th.Text(ui.TextXS, b.title).In(name).Weight(font.Medium).Layout),
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(rootCount(b.sessions))).In(fade(th.MutedForeground, 1)).Layout),
	}
	if dot, ok := markColor(th, b); ok {
		words = append(words, ui.Gap(1.5), layout.Rigid(func(gtx C) D { return ui.MarkDot(gtx, fade(dot, 1)) }))
	}
	return append(words, layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }))
}

// markColor is the folded block's dot: amber for a session waiting on the
// user, emerald for a turn nobody read.
func markColor(th *ui.Theme, b blockView) (color.NRGBA, bool) {
	if !b.collapsed {
		return color.NRGBA{}, false
	}
	switch b.mark {
	case markWait:
		return th.ToneWait, true
	case markDone:
		return th.TonePass, true
	}
	return color.NRGBA{}, false
}

// folderRenameField is the header's input while a folder is renamed: the
// title alone swaps for it, so the menu it was chosen from stays mounted.
func (s *sidebar) folderRenameField(gtx C, th *ui.Theme, b blockView, st *blockState, act *sidebarAction) D {
	return layout.Inset{Left: -ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Inset{Left: ui.Space(1), Right: ui.Space(1), Top: ui.Space(0.5), Bottom: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
			d, res := th.InlineEdit(&st.rename, ui.TextXS).Weight(font.Medium).Layout(gtx)
			if res.Outcome == ui.InlineEditCommitted {
				act.folder = folderRename{from: b.folder, to: res.Value}
			}
			return d
		})
	})
}

// mergeNote is the note a rename onto another folder earns, the typed name in
// medium-weight foreground.
func (s *sidebar) mergeNote(gtx C, th *ui.Theme, b blockView, st *blockState, folders []string) D {
	typed := strings.TrimSpace(st.rename.Text())
	if b.kind != blockFolder || !st.rename.Active() || !mergesInto(b.folder, typed, folders) {
		return D{}
	}
	before, after := aroundValue("sidebar.sessionGroupHeader.mergesInto", "name")
	rest := th.Text(ui.TextXS, after).Muted()
	rest.MaxLines = 0
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(1), Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, before).Muted().Layout),
			layout.Rigid(th.Text(ui.TextXS, typed).Weight(font.Medium).Layout),
			layout.Flexed(1, rest.Layout),
		)
	})
}

// headGlyphTone is a group head's glyph at rest, its color and the opacity
// it draws at: a folder's color whole, or the title's muted tone.
func headGlyphTone(th *ui.Theme, tint string) (color.NRGBA, float32) {
	if c, ok := cardColors[tint]; ok {
		return c, 1
	}
	return th.MutedForeground, headerTitleOpacity
}

// headGlyphColor is headGlyphTone over the theme's surface, as the rail and
// the morph draw the glyph.
func headGlyphColor(th *ui.Theme, tint string) color.NRGBA {
	return th.Over(ui.Alpha(headGlyphTone(th, tint)))
}

// rootCount is how many pieces of work a folder holds: its sessions that hang
// under none of the others in it, a child or a terminal a session opened left
// out.
func rootCount(sessions []sessionView) int {
	in := make(map[string]bool, len(sessions))
	for _, sv := range sessions {
		in[sv.ID] = true
	}
	n := 0
	for _, sv := range sessions {
		if up := sv.OriginSessionID; !in[up] || up == sv.ID {
			n++
		}
	}
	return n
}
