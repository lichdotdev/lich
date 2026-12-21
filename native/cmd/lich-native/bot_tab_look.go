package main

import (
	"cmp"
	"context"
	"image"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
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

var (
	icBotLook    = icons.Lucide("palette")
	icBotRuntime = icons.Lucide("cpu")
)

// roleRow is the tab's header: the bot's look, which opens Change look, its
// role with ⋯ for Agent and model, Change look and Remove bot role, and under
// it what it runs next.
func (t *botTab) roleRow(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot) D {
	in := th.Input(&t.role, i18n.T("bots.tab.rolePlaceholder"))
	in.Height, in.TextSize, in.Borderless = ui.Space(7), ui.TextXS, true
	sv, _ := t.session(id)
	look := lookWidget(bot.Look, pickedPose(t.look.picked, gtx.Now, sv.pose(gtx.Now)), lookLarge)
	next := botNext(bot, time.Now())
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(1), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return t.lookPicker(gtx, th, root, id, bot.Look, look) }),
			ui.Gap(3),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, in.Layout),
							ui.Gap(2),
							layout.Rigid(func(gtx C) D { return t.botMenu(gtx, th, root, id) }),
						)
					}),
					layout.Rigid(func(gtx C) D {
						if next == "" {
							return D{}
						}
						// The field's own text inset, so the line starts under the role.
						return layout.Inset{Left: ui.Space(2.5), Top: ui.Space(0.5)}.Layout(gtx, th.Text(ui.TextXS, next).Muted().Truncated().Layout)
					}),
				)
			}),
		)
	})
}

// showRuntime opens the bot's picker at the pointer, on its agents; another
// agent or login moves the bot to a new session, a model or effort changes in
// the one it has.
func (t *botTab) showRuntime(root *ui.Root, sv sessionView) {
	t.runtime.logins = t.logins
	t.runtime.show(root, sessionRuntime(sv), true, func(r botRuntime) {
		t.do(sv.ID, func(ctx context.Context, c *backend.Client) error {
			return c.SetBotRuntime(ctx, runtimeOptions(sv.ID, r))
		})
	})
}

func sessionRuntime(sv sessionView) botRuntime {
	return botRuntime{kind: sv.Kind, model: sv.Model, effort: sv.Effort, profile: sv.Profile}
}

// routineChip is the model and effort the routine in the form runs on, its
// bot's until one is picked; the bot's own again runs it in the bot's session.
func (t *botTab) routineChip(gtx C, th *ui.Theme, root *ui.Root, sv sessionView) D {
	f := &t.form
	now := botRuntime{kind: sv.Kind, model: cmp.Or(f.model, sv.Model), effort: cmp.Or(f.effort, sv.Effort)}
	return runtimeChip(gtx, th, root, &t.formRuntime, t.providers, now, i18n.T("bots.runtime.routineTip"), func(r botRuntime) {
		f.model, f.effort = r.model, r.effort
		if r.model == sv.Model && r.effort == sv.Effort {
			f.model, f.effort = "", ""
		}
	})
}

// botMenu is the header's ⋯: Agent and model with what the bot runs on,
// Change look, then Remove bot role.
func (t *botTab) botMenu(gtx C, th *ui.Theme, root *ui.Root, id string) D {
	sv, _ := t.session(id)
	entries := []ui.MenuEntry{
		{Label: i18n.T("bots.runtime.agentAndModel"), Icon: icBotRuntime, Shortcut: runtimeLabel(t.providers, sessionRuntime(sv)),
			OnClick: func() { t.showRuntime(root, sv) }},
		{Label: i18n.T("bots.tab.changeLook"), Icon: icBotLook, OnClick: func() { t.look.panel.OpenAtPointer(root) }},
		{Kind: ui.MenuSeparator},
		{Label: i18n.T("bots.tab.removeRole"), Icon: icRoutineDel, Variant: ui.VariantDestructive, OnClick: func() {
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, "") })
		}},
	}
	return th.DropdownMenu(root, &t.menu, entries).Layout(gtx, func(gtx C) D {
		return th.CornerButton(&t.more, icGroupMore, t.menu.Opened()).Layout(gtx)
	})
}

// botNext is what the bot runs next, its soonest routine and when, or nothing
// while it is paused or has no routine due.
func botNext(bot api.Bot, now time.Time) string {
	if botPaused(bot, now) {
		return ""
	}
	var soonest *api.Routine
	for i, r := range bot.Routines {
		if r.Next > 0 && (soonest == nil || r.Next < soonest.Next) {
			soonest = &bot.Routines[i]
		}
	}
	if soonest == nil {
		return ""
	}
	return i18n.T("bots.tab.next", i18n.Args{"routine": soonest.Name, "when": routineNext(*soonest, now)})
}

// lookPicker is the bot's look as the trigger of its grid of every look, the
// bot's lit; a pick sets it.
func (t *botTab) lookPicker(gtx C, th *ui.Theme, root *ui.Root, id, current string, look layout.Widget) D {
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
	return panel.Layout(gtx, look)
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

// seatRows are the Channels sub-tab: each channel the bot is in, with what its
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
	return rows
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
