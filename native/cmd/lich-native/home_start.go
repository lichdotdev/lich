package main

import (
	"image"
	"sort"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	// homeColumn is the widest the block with no project open grows, and
	// homeRecentGap the room between its buttons and the recent projects.
	homeColumn    = ui.Space(120)
	homeRecentGap = ui.Space(8)
	// homeHeaderHeight is the row of the word over the recent projects.
	homeHeaderHeight = ui.Space(6)
	// homeCardPad is the room between their card and its rows, as the chat's
	// cards have it.
	homeCardPad = ui.Space(2)
)

const homeRowIcon unit.Dp = 14

// noProjectScreen is the screen with no project open.
type noProjectScreen struct {
	// start is where the canvas paints the mark and calms down, as a new
	// conversation's does.
	start chatStart
	add   ui.Clickable
	why   ui.Tooltip
	// rows is each recent project's own, never its place in the list: a
	// server's answer moves the rows under a held press.
	rows map[homeProject]*homeRow
}

type homeProject struct{ server, path string }

type homeRow struct {
	click ui.Clickable
	path  ui.Tooltip
}

func (h *noProjectScreen) row(r backend.RecentProject) *homeRow {
	k := homeProject{backend.ServerOf(r.ID), r.Path}
	if h.rows[k] == nil {
		if h.rows == nil {
			h.rows = map[homeProject]*homeRow{}
		}
		h.rows[k] = &homeRow{}
	}
	return h.rows[k]
}

// homeView draws the screen with no project open on the island's canvas: the
// mark, the way to open a folder or add a server, and the recent projects of
// the "+" menu. The block stands where it would with a full list, so one
// landing late moves nothing above it. th is on the island.
func (u *window) homeView(gtx C, th *ui.Theme) D {
	h := &u.noProject
	recents, missing := u.topbar.open.snapshot()
	u.homeClicks(gtx, recents)
	size := gtx.Constraints.Max
	width := max(0, min(size.X-2*gtx.Dp(ui.Space(6)), gtx.Dp(homeColumn)))
	cg := gtx
	cg.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
	macro := op.Record(gtx.Ops)
	head := u.homeHead(cg, th)
	headCall := macro.Stop()
	slot := chatStartSlot(gtx).Size
	mark := slot.Y + gtx.Dp(chatStartGap)
	below := gtx.Dp(homeRecentGap) + 2*gtx.Dp(homeCardPad) + gtx.Dp(homeHeaderHeight) + recentLimit*gtx.Dp(ui.RowHeight)
	// A window too short for the block goes without its mark.
	fade := float32(1)
	if mark+head.Size.Y+below > size.Y {
		mark, fade = 0, 0
	}
	top := max(0, (size.Y-mark-head.Size.Y-below)/2)
	h.start.mark = image.Pt((size.X-slot.X)/2, top)
	h.start.centre = image.Pt(size.X/2, top+(mark+head.Size.Y+below)/2)
	h.start.markFade = fade
	h.start.block = image.Rect((size.X-width)/2, top, (size.X+width)/2, top+mark+head.Size.Y)
	at := image.Pt((size.X-width)/2, top+mark)
	off := op.Offset(at).Push(gtx.Ops)
	headCall.Add(gtx.Ops)
	off.Pop()
	if len(recents) > 0 {
		off = op.Offset(at.Add(image.Pt(0, head.Size.Y+gtx.Dp(homeRecentGap)))).Push(gtx.Ops)
		u.homeRecentsCard(cg, th, recents, missing)
		off.Pop()
	}
	return D{Size: size}
}

// homeClicks does what the recent rows and Add server were clicked for.
func (u *window) homeClicks(gtx C, recents []backend.RecentProject) {
	h := &u.noProject
	for _, r := range recents {
		if h.row(r).click.Clicked(gtx) {
			go u.reopenProject(r)
		}
	}
	if h.add.Clicked(gtx) {
		u.startServerAdd()
	}
}

// homeHead is the title and the two ways in, centred.
func (u *window) homeHead(gtx C, th *ui.Theme) D {
	h := &u.noProject
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(chatStartQuestionSize, i18n.T("shell.home.title")).Weight(font.SemiBold).Centered().Layout),
		layout.Rigid(layout.Spacer{Height: ui.Space(6)}.Layout),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					open := th.Button(&u.homeOpen, i18n.T("tabs.openProjectMenu.openFolder"))
					open.Icon = icFolderOpen
					return open.Layout(gtx)
				}),
				ui.Gap(2),
				layout.Rigid(func(gtx C) D {
					add := th.Button(&h.add, i18n.T("tabs.openProjectMenu.addServer"))
					add.Icon, add.Variant = icServer, ui.VariantGhost
					if serversOff == "" {
						return add.Layout(gtx)
					}
					add.Disabled = true
					return th.Tooltip(&u.root, &h.why, i18n.T(serversOff)).Layout(gtx, add.Layout)
				}),
			)
		}),
	)
}

// homeRecentsCard is the recent projects on an opaque card, so no dot of the
// canvas lies behind their text: the floating surface's fill, edged.
func (u *window) homeRecentsCard(gtx C, th *ui.Theme, recents []backend.RecentProject, missing map[string]bool) D {
	on := th.On(th.Popover)
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			size := gtx.Constraints.Min
			ui.Fill(gtx, on.Surface, ui.RadiusXL)
			ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusXL), th.Border)
			return D{Size: size}
		},
		func(gtx C) D {
			return layout.UniformInset(homeCardPad).Layout(gtx, func(gtx C) D {
				return u.homeRecents(gtx, on, recents, missing)
			})
		},
	)
}

// homeRecents are the recent projects, a path that was cut whole in its
// tooltip.
func (u *window) homeRecents(gtx C, th *ui.Theme, recents []backend.RecentProject, missing map[string]bool) D {
	h := &u.noProject
	children := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(homeHeaderHeight)
		return layout.W.Layout(gtx, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2)}.Layout(gtx,
				th.Text(ui.TextXS, i18n.T("shell.home.recent")).Weight(font.SemiBold).Muted().Layout)
		})
	})}
	for _, r := range recents {
		host := ""
		if server := backend.ServerOf(r.ID); server != "" {
			host = serverNameIn(&u.model.remotes, server)
		}
		children = append(children, layout.Rigid(func(gtx C) D {
			row := h.row(r)
			// Drawn first: only the drawing says whether the path was cut.
			macro := op.Record(gtx.Ops)
			dims, cut := homeRecentRow(gtx, th, &row.click, r, host, missing[r.Path])
			call := macro.Stop()
			tip := ""
			if cut {
				tip = displayPath(r.Path)
			}
			return th.Tooltip(&u.root, &row.path, tip).Layout(gtx, func(gtx C) D {
				call.Add(gtx.Ops)
				return dims
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// homeRecentRow is a recent project on one line, its path cut in the middle
// where it does not fit, which cut reports.
func homeRecentRow(gtx C, th *ui.Theme, click *ui.Clickable, r backend.RecentProject, host string, gone bool) (dims D, cut bool) {
	dims = th.NavRow(gtx, click, false, ui.RowHeight, ui.Space(2), func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return homeRecentLine(gtx, th, homeRecentIcon(host, gone), r, host, gone, &cut)
	})
	return dims, cut
}

func homeRecentIcon(host string, gone bool) *icons.Icon {
	switch {
	case gone:
		return icFolderGone
	case host != "":
		return icServer
	}
	return icFolderPlain
}

func homeRecentLine(gtx C, th *ui.Theme, ic *icons.Icon, r backend.RecentProject, host string, gone bool, cut *bool) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return ic.Layout(gtx, homeRowIcon, th.MutedForeground) }),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X /= 2
			return th.Text(ui.TextSM, r.Name).Weight(font.Medium).Truncated().Layout(gtx)
		}),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			path := th.Text(ui.TextXS, displayPath(r.Path)).Mono().Muted().Truncated()
			shown := middleCut(gtx, path, gtx.Constraints.Max.X)
			*cut = shown.Text != path.Text
			return shown.Layout(gtx)
		}),
	}
	tail := func(text string) {
		children = append(children, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, text).Muted().Mono().Layout))
	}
	if host != "" {
		tail(host)
	}
	if gone {
		tail(i18n.T("tabs.openProjectMenu.relocate"))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// middleCut is l with characters dropped from its middle until it fits width:
// a path's root and its last folders are what tell two apart.
func middleCut(gtx C, l ui.LabelStyle, width int) ui.LabelStyle {
	if textWidth(gtx, l) <= width {
		return l
	}
	whole := []rune(l.Text)
	cut := func(kept int) string {
		head := kept / 2
		return string(whole[:head]) + "…" + string(whole[len(whole)-(kept-head):])
	}
	kept := sort.Search(len(whole)-1, func(n int) bool {
		longer := l
		longer.Text = cut(n + 1)
		return textWidth(gtx, longer) > width
	})
	l.Text = cut(kept)
	return l
}
