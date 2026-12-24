package main

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var (
	// botDotTop centers the state's dot on its first line of text.
	botDotTop     = ui.Space(1.25)
	botStateWidth = ui.Space(70)
)

const botRoleShare = 0.4

// head is who the bot is and what it does now: its look, its name and role
// over one line of state with Resume beside it while paused, and the gear.
func (t *botTab) head(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot) D {
	sv, _ := t.session(id)
	now := time.Now()
	state := t.stateOf(th, bot, sv, now)
	if state.next > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(state.next)})
	}
	gear := th.IconAction(root, &t.gear, icSettings, i18n.T("bots.tab.settings", i18n.Args{"name": sv.Label}), false)
	line := func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: botDotTop}.Layout(gtx, func(gtx C) D { return ui.Dot(gtx, state.dot, botDotSize) })
			}),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, state.text).In(state.ink).Wrapped().Layout),
		)
	}
	if botPaused(bot, now) {
		resume := th.Button(&t.resume, i18n.T("bots.tab.resume"))
		resume.Variant, resume.Size = ui.VariantSecondary, ui.SizeXS
		line = besideOrUnder(line, resume.Layout)
	}
	return layout.Inset{Left: ui.Space(1), Right: ui.Space(1), Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(lookWidget(bot.Look, pickedPose(t.look.picked, gtx.Now, sv.pose(gtx.Now)), lookLarge)),
			ui.Gap(3),
			layout.Flexed(1, ui.Stack(1, nameAndRole(th, th.Text(ui.TextBase, sv.Label).Weight(font.SemiBold), bot.Role), line)),
			ui.Gap(2),
			layout.Rigid(gear.Layout),
		)
	})
}

// nameAndRole is the bot's name with its role after it; a long name gives way
// to the role, which takes at most botRoleShare of the line.
func nameAndRole(th *ui.Theme, title ui.LabelStyle, role string) layout.Widget {
	title = title.Truncated()
	after := th.Text(ui.TextXS, role).Muted().Truncated()
	return func(gtx C) D {
		// The line is as tall as its words: held taller by the row around it,
		// they would stand at its top.
		gtx.Constraints.Min.Y = 0
		room := gtx.Constraints.Max.X - gtx.Dp(ui.Space(2))
		kept := min(textWidth(gtx, after), int(float32(room)*botRoleShare))
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.X = max(room-kept, 0)
				return title.Layout(gtx)
			}),
			ui.Gap(2),
			layout.Flexed(1, after.Layout))
	}
}

// textWidth is the width l takes on one line with no limit.
func textWidth(gtx C, l ui.LabelStyle) int {
	macro := op.Record(gtx.Ops)
	defer macro.Stop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e6, gtx.Constraints.Max.Y)}
	return l.Layout(gtx).Size.X
}

// besideOrUnder is words with a button at their right, or under them in a
// header too narrow to give the words a readable line.
func besideOrUnder(words, button layout.Widget) layout.Widget {
	return func(gtx C) D {
		if gtx.Constraints.Max.X < gtx.Dp(botStateWidth) {
			return ui.Stack(1.5, words, func(gtx C) D { return layout.W.Layout(gtx, button) })(gtx)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, words), ui.Gap(2), layout.Rigid(button))
	}
}

// botState is the header's line: its words and their ink, its dot, and how
// long until the words change by themselves, 0 for not before a new state.
type botState struct {
	text     string
	ink, dot color.NRGBA
	next     time.Duration
}

// stateOf is the first of these that holds: waiting for the person, who can
// answer a paused bot too; paused, with why; working, on which routine and for
// how long; else asleep until the soonest routine.
func (t *botTab) stateOf(th *ui.Theme, bot api.Bot, sv sessionView, now time.Time) botState {
	at := t.workingIn(bot, sv)
	switch {
	case bot.RunState == api.RunWaiting || sv.status == statusWaiting:
		return botState{text: i18n.T("bots.tab.waiting"), ink: th.ToneWait, dot: th.ToneWait}
	case botPaused(bot, now):
		return botState{text: t.pausedWhy(bot, now), ink: th.ToneWait, dot: th.ToneWait}
	case bot.Running != "" || spins(sv.status):
		text := i18n.T("bots.tab.working")
		if bot.Running != "" {
			text = i18n.T("bots.tab.workingOn", i18n.Args{"routine": bot.Running})
		}
		s := botState{text: text, ink: th.Foreground, dot: th.Primary}
		if at.aged {
			s.text += " · " + formatAge(at.age)
			s.next = nextAgeChange(at.age)
		}
		return s
	}
	return botState{text: botAsleep(bot, now), ink: th.MutedForeground, dot: th.MutedForeground}
}

// workingIn is the session the bot's run in flight has its turn in: its
// routine's own, or the bot's.
func (t *botTab) workingIn(bot api.Bot, sv sessionView) sessionView {
	for _, r := range bot.Routines {
		if r.Name == bot.Running && r.Seat != "" {
			if seat, ok := t.session(r.Seat); ok {
				return seat
			}
		}
	}
	return sv
}

// pausedWhy is why the bot's routines stopped: one of its day's limits, or
// failures in a row with the last one's words.
func (t *botTab) pausedWhy(bot api.Bot, now time.Time) string {
	if bot.PausedReason == api.PausedLimit {
		return i18n.T("bots.tab.pausedLimit", i18n.Args{"used": countedRuns(t.today(now)), "count": bot.DailyLimit})
	}
	if bot.PausedReason == api.PausedSpend {
		key := "bots.tab.pausedTokens"
		if bot.Spend.LimitUnit == api.SpendUSD {
			key = "bots.tab.pausedCost"
		}
		return i18n.T(key, i18n.Args{"limit": spendAmount(bot.Spend.Limit, bot.Spend.LimitUnit, i18n.Current())})
	}
	text := i18n.T("bots.tab.pausedFailures", i18n.Args{"count": bot.Failures})
	if why := t.lastFailure(); why != "" {
		text += ": " + why
	}
	return text
}

func (t *botTab) lastFailure() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.history {
		if r.Outcome == api.RunFailed {
			return markdown.FirstLine(r.Summary)
		}
	}
	return ""
}

func botPaused(bot api.Bot, now time.Time) bool { return bot.PausedUntil > now.Unix() }

// botAsleep is a bot at rest: its soonest routine and when, if any is due.
func botAsleep(bot api.Bot, now time.Time) string {
	var soonest *api.Routine
	for i, r := range bot.Routines {
		if r.Next > 0 && (soonest == nil || r.Next < soonest.Next) {
			soonest = &bot.Routines[i]
		}
	}
	if soonest == nil {
		return i18n.T("bots.tab.asleepIdle")
	}
	return i18n.T("bots.tab.asleepUntil", i18n.Args{"routine": soonest.Name, "when": routineNext(*soonest, now)})
}
