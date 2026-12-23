package main

import (
	"cmp"
	"context"
	"image"
	"time"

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
)

// lookState is the Bot tab's look picker.
type lookState struct {
	panel ui.DropdownPanelState
	tiles map[string]*ui.Clickable
	// picked is when a look was last chosen, which the bot's look answers
	// with its hop.
	picked time.Time
}

// aimRuntime sets the bot's picker on its agents; another agent or login moves
// the bot to a new session, a model or effort changes in the one it has.
func (t *botTab) aimRuntime(sv sessionView) {
	t.runtime.logins = t.logins
	t.runtime.aim(sessionRuntime(sv), true, func(r botRuntime) {
		t.do(sv.ID, func(ctx context.Context, c *backend.Client) error {
			return c.SetBotRuntime(ctx, runtimeOptions(sv.ID, r))
		})
	})
}

// botChip is what the bot runs on, its agent, model and effort; a click opens
// the picker.
func (t *botTab) botChip(gtx C, th *ui.Theme, root *ui.Root, sv sessionView) D {
	t.aimRuntime(sv)
	label := runtimeLabel(t.providers, sessionRuntime(sv))
	if sv.Model != "" {
		// The mark says the provider already: its name goes first.
		if full := t.providers.nameOf(sv.Kind) + " · " + label; textWidth(gtx, th.Text(ui.TextXS, full)) <= runtimeRoom(gtx) {
			label = full
		}
	}
	return runtimeChip(gtx, th, root, &t.runtime, t.providers, sv.Kind, label, i18n.T("bots.runtime.agentAndModel"))
}

func sessionRuntime(sv sessionView) botRuntime {
	return botRuntime{kind: sv.Kind, model: sv.Model, effort: sv.Effort, profile: sv.Profile}
}

// routineChip is the model and effort the routine in the form runs on, its
// bot's until one is picked; the bot's own again runs it in the bot's session.
func (t *botTab) routineChip(gtx C, th *ui.Theme, root *ui.Root, sv sessionView) D {
	f := &t.form
	now := botRuntime{kind: sv.Kind, model: cmp.Or(f.model, sv.Model), effort: cmp.Or(f.effort, sv.Effort)}
	t.formRuntime.aim(now, false, func(r botRuntime) {
		f.model, f.effort = r.model, r.effort
		if r.model == sv.Model && r.effort == sv.Effort {
			f.model, f.effort = "", ""
		}
	})
	return runtimeChip(gtx, th, root, &t.formRuntime, t.providers, now.kind, runtimeLabel(t.providers, now), i18n.T("bots.runtime.routineTip"))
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
