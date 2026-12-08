package main

import (
	"context"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The look picker from the mockup's BotLookPick: four 64dp looks a row.
var (
	lookPickWidth = ui.Space(79)
	lookTile      = ui.Space(17.5)
	botSeatHeight = ui.Space(7)
)

// lookState is the Bot tab's look picker.
type lookState struct {
	panel ui.DropdownPanelState
	open  ui.Clickable
	tiles map[string]*ui.Clickable
	// picked is when a look was last chosen, which the bot's look answers
	// with its hop.
	picked time.Time
}

// roleRow is the top of the tab: the bot's look, its role, and Change look.
func (t *botTab) roleRow(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot) D {
	in := th.Input(&t.role, i18n.T("bots.tab.rolePlaceholder"))
	in.Height, in.TextSize, in.Borderless = ui.Space(7), ui.TextXS, true
	sv, _ := t.session(id)
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(1), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(lookWidget(bot.Look, pickedPose(t.look.picked, gtx.Now, sv.pose(gtx.Now)), lookLarge)),
			ui.Gap(3),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(in.Layout),
					ui.VGap(0.5),
					layout.Rigid(func(gtx C) D { return t.lookPicker(gtx, th, root, id, bot.Look) }),
				)
			}),
		)
	})
}

// lookPicker is Change look and its grid of every look, the bot's lit; a pick
// sets it.
func (t *botTab) lookPicker(gtx C, th *ui.Theme, root *ui.Root, id, current string) D {
	if t.look.tiles == nil {
		t.look.tiles = map[string]*ui.Clickable{}
	}
	for _, look := range api.Looks {
		if clickable(t.look.tiles, look).Clicked(gtx) && look != current {
			t.look.panel.Close()
			t.look.picked = gtx.Now
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotLook(ctx, id, look) })
		}
	}
	panel := th.DropdownPanel(root, &t.look.panel, lookPickWidth, func(gtx C, th *ui.Theme) D {
		return t.lookGrid(gtx, th, current)
	})
	b := th.Button(&t.look.open, i18n.T("bots.tab.changeLook"))
	b.Variant, b.Size = ui.VariantGhost, ui.SizeXS
	return layout.W.Layout(gtx, func(gtx C) D { return panel.Layout(gtx, b.Layout) })
}

func (t *botTab) lookGrid(gtx C, th *ui.Theme, current string) D {
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D { return th.MenuHeader(gtx, i18n.T("bots.tab.look"), "") })}
	for i := 0; i < len(api.Looks); i += 4 {
		var tiles []layout.FlexChild
		for _, look := range api.Looks[i:min(i+4, len(api.Looks))] {
			tiles = append(tiles, layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(lookTile), gtx.Dp(lookTile)))
				return th.NavRow(gtx, clickable(t.look.tiles, look), look == current, lookTile, 0, func(gtx C, th *ui.Theme) D {
					gtx.Constraints.Min = gtx.Constraints.Max
					return layout.Center.Layout(gtx, lookWidget(look, botPose{name: poseIdle, still: true}, lookLarge))
				})
			}), ui.Gap(1))
		}
		rows = append(rows, ui.VGap(1), layout.Rigid(func(gtx C) D { return layout.Flex{}.Layout(gtx, tiles...) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// seatRows are the CHANNELS group: each channel the bot is in, with what its
// seat there did last and its state; a click opens the seat.
func (t *botTab) seatRows(th *ui.Theme, id string) []layout.Widget {
	var rows []layout.Widget
	for _, c := range t.channels(id) {
		i := slices.IndexFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == id })
		if i < 0 {
			continue
		}
		rows = append(rows, func(gtx C) D { return t.seatRow(gtx, th, c, c.Members[i]) })
	}
	if len(rows) == 0 {
		return nil
	}
	head := func(gtx C) D { return sectionHeader(gtx, th, i18n.T("bots.tab.channels"), countText(len(rows))) }
	return append([]layout.Widget{head}, rows...)
}

func (t *botTab) seatRow(gtx C, th *ui.Theme, c api.Channel, m api.ChannelMember) D {
	click := clickable(t.seatClicks(), c.ID)
	seat, alive := t.session(m.Seat)
	if click.Clicked(gtx) && alive {
		t.open(seat.projectID, seat.ID)
	}
	last := t.seatLast(c.ID, m.SessionID, seat, alive)
	return th.NavRow(gtx, click, false, botSeatHeight, ui.Space(2), func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icChannel.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, c.Name).Weight(font.Medium).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, last).Muted().Truncated().Layout),
			layout.Rigid(func(gtx C) D {
				if !alive || seat.status == "" {
					return D{}
				}
				return t.corner(gtx, th, &seat)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D { return icChannelChevr.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		)
	})
}

// seatLast is what a seat did last: its latest worked line, else asleep while
// its process is stopped.
func (t *botTab) seatLast(channelID, member string, seat sessionView, alive bool) string {
	msgs, read := t.thread(channelID)
	if !read {
		t.readThread(channelID)
	}
	for _, w := range slices.Backward(msgs) {
		if w.Kind == api.MessageWorked && w.Author == member {
			return i18n.T("bots.tab.workedAt", i18n.Args{
				"duration": formatAge(time.Duration(w.Seconds) * time.Second),
				"time":     time.Unix(w.At, 0).Format("15:04"),
			})
		}
	}
	if alive && seat.status == "" {
		return i18n.T("bots.tab.asleep")
	}
	return ""
}

func (t *botTab) seatClicks() map[string]*ui.Clickable {
	if t.seats == nil {
		t.seats = map[string]*ui.Clickable{}
	}
	return t.seats
}

// channelFiles are the bot's notes on each channel it is in, CHANNEL-<name>.md
// (internal/bots), among its artifacts.
func channelFiles(files []backend.Artifact) []backend.Artifact {
	var out []backend.Artifact
	for _, f := range files {
		if strings.HasPrefix(f.Name, "CHANNEL-") && strings.HasSuffix(f.Name, ".md") {
			out = append(out, f)
		}
	}
	return out
}
