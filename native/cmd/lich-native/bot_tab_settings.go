package main

import (
	"context"
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	botLimitWidth = ui.Space(18)
	botFactHeight = ui.RowHeight
	// settingRowH is a setting's row: a field's height, with a switch or a chip
	// at its end too.
	settingRowH = ui.Space(8)
	// identityLabelW is the column of Name and Role, which a longer word in
	// another language widens.
	identityLabelW = ui.Space(12)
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
	c, id := t.client(t.id), t.id
	go t.readSecrets(c, id)
	t.invalidate()
}

func (t *botTab) handleSettings(gtx C, id string) {
	if t.settings.back.Clicked(gtx) {
		t.settings.open = false
	}
	if !t.settings.open {
		t.secrets.form = nil
	}
	t.handleSecrets(gtx, id)
	sv, _ := t.session(id)
	if name := strings.TrimSpace(t.name.Text()); t.committed(gtx, &t.name, &t.nameFocused) && name != "" && name != t.nameShown && name != sv.Label {
		t.nameShown = name
		t.rename(id, name)
	}
	t.syncName(gtx, sv.Label)
	if t.settings.removeRole.Clicked(gtx) {
		t.settings.open = false
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, "") })
	}
}

// syncName fills the name field with a name the session took elsewhere, unless
// the person is typing in it.
func (t *botTab) syncName(gtx C, name string) {
	if (name != t.nameShown || strings.TrimSpace(t.name.Text()) == "") && !gtx.Focused(&t.name) {
		t.name.SetText(name)
		t.nameShown = name
	}
}

func (t *botTab) settingsPage(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot) D {
	sv, _ := t.session(id)
	rows := []layout.Widget{
		func(gtx C) D { return t.identity(gtx, th, root, sv, bot) },
		botSettingLine(chipRow(th.Text(ui.TextXS, i18n.T("bots.tab.runsOn")), func(gtx C) D { return t.botChip(gtx, th, root, sv) })),
		botSection(th, i18n.T("bots.tab.dailyLimits"), ""),
		t.runLimitRow(th),
	}
	now := time.Now()
	paused := botPaused(bot, now) && bot.PausedReason == api.PausedSpend
	uncounted := bot.Spend.Off == api.SpendOffCostHidden || bot.Spend.Off == api.SpendOffNotRecorded
	// "Only runs a day holds this bot" is not so while a spend limit pauses it.
	if !paused || !uncounted {
		rows = append(rows, t.spendRows(th, sv.Kind, bot.Spend)...)
	}
	if paused {
		rows = append(rows, limitNote(th, t.pausedWhy(bot, now), &t.resume, i18n.T("bots.tab.resume")))
	}
	rows = append(rows, t.accessRows(th, id, bot)...)
	t.secrets.drawn = true
	secrets, card := t.secretRows(th, id, sv.Label)
	if card >= 0 {
		card += len(rows)
	}
	rows = append(rows, secrets...)
	if known := t.homeRows(th, root, id); len(known) > 0 {
		rows = append(rows, botSection(th, i18n.T("bots.tab.knows"), ""))
		rows = append(rows, known...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(botPageHead(th, &t.settings.back, i18n.T("bots.tab.settings", i18n.Args{"name": sv.Label}), nil)),
		layout.Flexed(1, func(gtx C) D { return t.settingsRows(gtx, th, rows, card) }),
		layout.Rigid(func(gtx C) D {
			remove := th.Button(&t.settings.removeRole, i18n.T("bots.tab.removeRole"))
			remove.Variant = ui.VariantDestructiveGhost
			return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D { return layout.W.Layout(gtx, remove.Layout) })
		}),
	)
}

// identity is the bot's look over the button that changes it, beside its name
// and its role.
func (t *botTab) identity(gtx C, th *ui.Theme, root *ui.Root, sv sessionView, bot api.Bot) D {
	look := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(lookWidget(bot.Look, pickedPose(t.look.picked, gtx.Now, botPose{name: poseIdle, still: true}), lookLarge)),
			ui.VGap(1),
			layout.Rigid(func(gtx C) D {
				b := th.Button(&t.settings.change, i18n.T("bots.tab.change"))
				b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
				return t.lookPicker(gtx, th, root, sv.ID, bot.Look, b.Layout)
			}),
		)
	}
	name, role := i18n.T("bots.newBot.name"), i18n.T("bots.tab.role")
	column := gtx.Dp(identityLabelW)
	for _, label := range []string{name, role} {
		column = max(column, textWidth(gtx, th.Text(ui.TextXS, label))+gtx.Dp(ui.Space(2)))
	}
	field := func(label string, e *widget.Editor, hint string) layout.Widget {
		return func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = column
					return th.Text(ui.TextXS, label).Muted().Layout(gtx)
				}),
				layout.Flexed(1, smallInput(th, e, hint, 0)))
		}
	}
	return layout.Inset{Left: botRowPad, Right: botRowPad, Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look), ui.Gap(4),
			layout.Flexed(1, ui.Stack(2, field(name, &t.name, ""), field(role, &t.role, i18n.T("bots.tab.rolePlaceholder")))))
	})
}

// botSettingLine is w centred on a setting's row.
func botSettingLine(w layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(settingRowH))
		return layout.W.Layout(gtx, w)
	}
}

// limitRow is a daily limit: its name, how much of it the day used, and its
// field.
func limitRow(th *ui.Theme, name string, detail ui.LabelStyle, field layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, name).Layout), ui.Gap(2),
				layout.Flexed(1, detail.Layout), ui.Gap(2),
				layout.Rigid(field))
		})
	}
}

// usedToday is what a limit's row says of the day.
func usedToday(th *ui.Theme, words string) ui.LabelStyle {
	return th.Text(ui.Text2XS, words).Leading(text2XSLeading).In(th.Dim()).Truncated()
}

func (t *botTab) runLimitRow(th *ui.Theme) layout.Widget {
	used := usedToday(th, i18n.T("bots.tab.runsUsed", i18n.Args{"count": countedRuns(t.today(time.Now()))}))
	return limitRow(th, i18n.T("bots.tab.limitRuns"), used, smallInput(th, &t.limit, "", botLimitWidth))
}

// limitNote is the amber line under the limits, with a button at its right when
// there is something to press.
func limitNote(th *ui.Theme, text string, click *ui.Clickable, press string) layout.Widget {
	row := []layout.FlexChild{layout.Flexed(1, func(gtx C) D {
		return th.Stat(gtx, func(gtx C) D { return icBotNoSpend.Layout(gtx, ui.Space(3.5), th.ToneWait) }, text, th.ToneWait)
	})}
	if click != nil {
		b := th.Button(click, press)
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
		row = append(row, ui.Gap(2), layout.Rigid(b.Layout))
	}
	return func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad, Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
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
		return layout.Inset{Left: ui.Space(0.5), Top: ui.Space(1), Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(ui.Space(6))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
}

// switchRow is one thing the bot may use: its name, what it stands for, and
// the switch.
func switchRow(th *ui.Theme, name string, detail ui.LabelStyle, sw *ui.SwitchState, locked bool) layout.Widget {
	return func(gtx C) D {
		h := gtx.Dp(settingRowH)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, func(gtx C) D {
			s := th.Switch(sw)
			s.Size, s.Disabled = ui.SwitchSizeSM, locked
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, name).Truncated().Layout),
				ui.Gap(2),
				layout.Flexed(1, detail.In(th.Dim()).Leading(text2XSLeading).Truncated().Layout),
				ui.Gap(2),
				layout.Rigid(s.Layout),
			)
		})
	}
}

// settingsScroll is scrolled with the list reaching over the tab's margin, so
// the bar stands there instead of on the fields and switches at the rows' end.
func (t *botTab) settingsScroll(gtx C, th *ui.Theme, rows []layout.Widget) D {
	margin := gtx.Dp(botMargin)
	gtx.Constraints.Min.X += margin
	gtx.Constraints.Max.X += margin
	t.settings.list.Axis = layout.Vertical
	list := th.ScrollArea(&t.settings.list)
	list.AnchorStrategy = material.Overlay
	// Thumb and padding fill the margin, a dp clear on each side.
	list.Track.MinorPadding = (botMargin - list.Indicator.MinorWidth) / 2
	d := list.Layout(gtx, len(rows), func(gtx C, i int) D {
		return layout.Inset{Right: botMargin}.Layout(gtx, rows[i])
	})
	d.Size.X -= margin
	return d
}
