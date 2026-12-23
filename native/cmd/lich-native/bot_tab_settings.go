package main

import (
	"context"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	botLimitWidth = ui.Space(18)
	botFactHeight = ui.RowHeight
)

// botSettings is the page behind the gear: what the bot is, what it may do and
// what it knows.
type botSettings struct {
	open                     bool
	list                     widget.List
	back, change, removeRole ui.Clickable
}

// openSettings shows the settings and reads the bot's home again, which only
// this page shows.
func (t *botTab) openSettings() {
	t.settings.open = true
	t.settings.list.Position = layout.Position{}
	t.seen = "\x00"
	t.invalidate()
}

func (t *botTab) handleSettings(gtx C, id string) {
	if t.settings.back.Clicked(gtx) {
		t.settings.open = false
	}
	if t.settings.removeRole.Clicked(gtx) {
		t.settings.open = false
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, "") })
	}
}

func (t *botTab) settingsPage(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot) D {
	sv, _ := t.session(id)
	rows := []layout.Widget{t.settingsFields(th, root, sv, bot)}
	rows = append(rows, t.accessRows(th, id, bot)...)
	if known := t.homeRows(th, root, id); len(known) > 0 {
		rows = append(rows, botSection(th, i18n.T("bots.tab.knows"), ""))
		rows = append(rows, known...)
	}
	rows = append(rows, func(gtx C) D {
		return layout.Inset{Top: ui.Space(4)}.Layout(gtx, func(gtx C) D {
			return layout.W.Layout(gtx, func(gtx C) D {
				return th.GhostTextButton(gtx, &t.settings.removeRole, i18n.T("bots.tab.removeRole"), th.Destructive)
			})
		})
	})
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(botPageHead(th, &t.settings.back, i18n.T("bots.tab.settings", i18n.Args{"name": sv.Label}), nil)),
		layout.Flexed(1, func(gtx C) D { return scrolled(gtx, th, &t.settings.list, rows) }),
	)
}

// settingsFields are the bot's look, its role, what it runs on and its daily
// limits.
func (t *botTab) settingsFields(th *ui.Theme, root *ui.Root, sv sessionView, bot api.Bot) layout.Widget {
	look := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(lookWidget(bot.Look, pickedPose(t.look.picked, gtx.Now, botPose{name: poseIdle, still: true}), lookSize)),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				b := th.Button(&t.settings.change, i18n.T("bots.tab.change"))
				b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
				return t.lookPicker(gtx, th, root, sv.ID, bot.Look, b.Layout)
			}),
		)
	}
	chip := func(gtx C) D { return t.botChip(gtx, th, root, sv) }
	rows := []layout.Widget{
		labelledRow(th, i18n.T("bots.tab.look"), look),
		labelledRow(th, i18n.T("bots.tab.role"), smallInput(th, &t.role, i18n.T("bots.tab.rolePlaceholder"), 0)),
		labelledRow(th, i18n.T("bots.tab.runsOn"), chip),
		labelledRow(th, i18n.T("bots.tab.dailyLimit"), t.limitField(th)),
	}
	fields := ui.Stack(2.5, append(rows, t.spendRows(th, sv.Kind, bot.Spend)...)...)
	return func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, fields)
	}
}

// limitField is the daily limit's field and how much of it the day used.
func (t *botTab) limitField(th *ui.Theme) layout.Widget {
	used := countedRuns(t.today(time.Now()))
	return inSentence(th, smallInput(th, &t.limit, "", botLimitWidth), i18n.T("bots.tab.usage", i18n.Args{"count": used, "limit": "{limit}"}))
}

// inSentence is field where sentence says {limit}. The sentence comes whole
// from the catalog, so each language keeps its own order around the field.
func inSentence(th *ui.Theme, field layout.Widget, sentence string) layout.Widget {
	before, after, _ := strings.Cut(sentence, "{limit}")
	row := []layout.Widget{field, th.Text(ui.TextXS, strings.TrimSpace(after)).Muted().Layout}
	if before = strings.TrimSpace(before); before != "" {
		row = append([]layout.Widget{th.Text(ui.TextXS, before).Muted().Layout}, row...)
	}
	return ui.Row(2, row...)
}

// botPageHead is the title of a page that took the tab's place, behind the way
// back, with end at its right.
func botPageHead(th *ui.Theme, back *ui.Clickable, title string, end layout.Widget) layout.Widget {
	b := th.Button(back, "")
	b.Icon, b.Variant, b.Size = icPullBack, ui.VariantGhost, ui.SizeIconXS
	return func(gtx C) D {
		row := []layout.FlexChild{
			layout.Rigid(b.Layout), ui.Gap(1.5),
			layout.Flexed(1, th.Text(ui.TextSM, title).Weight(font.SemiBold).Truncated().Layout),
		}
		if end != nil {
			row = append(row, ui.Gap(2), layout.Rigid(end))
		}
		return layout.Inset{Left: ui.Space(0.5), Right: ui.Space(1), Top: ui.Space(1), Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(ui.Space(6))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
}

// switchRow is one thing the bot may use: its name, what it stands for, and
// the switch.
func switchRow(th *ui.Theme, name string, detail ui.LabelStyle, sw *ui.SwitchState, locked bool) layout.Widget {
	return func(gtx C) D {
		h := gtx.Dp(botFactHeight)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, func(gtx C) D {
			s := th.Switch(sw)
			s.Size, s.Disabled = ui.SwitchSizeSM, locked
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, name).Truncated().Layout),
				ui.Gap(2),
				layout.Flexed(1, detail.Muted().Truncated().Layout),
				ui.Gap(2),
				layout.Rigid(s.Layout),
			)
		})
	}
}
