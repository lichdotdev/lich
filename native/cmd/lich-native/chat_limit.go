package main

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icLimit = icons.Lucide("circle-alert")

// The usage limit notice is the first row of the tray over a chat's composer:
// how much of the window that binds the session's account is spent and when it
// starts over, with a link to the account's usage. It shows from
// limitWarnAt on, and a dismissed one comes back at the next step or once the
// window starts over. A reached limit cannot be dismissed.

// limitStep is how far the binding window has gone.
type limitStep int

const (
	limitNone limitStep = iota
	limitWarn
	limitAlmost
	limitReached
)

// limitWarnAt and limitAlmostAt are the percentages the notice shows and
// comes back at.
const (
	limitWarnAt   = 80
	limitAlmostAt = 95
	limitFull     = 100
)

// limitStepOf is the step w stands at: a locked window is reached whatever
// its percentage.
func limitStepOf(w backend.QuotaWindow) limitStep {
	switch {
	case w.LockedReason != "" || w.Percent >= limitFull:
		return limitReached
	case w.Percent >= limitAlmostAt:
		return limitAlmost
	case w.Percent >= limitWarnAt:
		return limitWarn
	}
	return limitNone
}

// limitNotice is what the balloon says: the step and the window it is about.
type limitNotice struct {
	step   limitStep
	window backend.QuotaWindow
}

// limitNoticeOf is the notice a reading calls for, false under limitWarnAt or
// without an ok reading. A locked window binds before the fullest one.
func limitNoticeOf(plan backend.QuotaPlan, ok bool) (limitNotice, bool) {
	if !ok || plan.Status != "ok" {
		return limitNotice{}, false
	}
	w, found := backend.QuotaWindow{}, false
	for _, c := range plan.Windows {
		if c.LockedReason != "" {
			w, found = c, true
			break
		}
	}
	if !found {
		w, found = hottestWindow(plan)
	}
	if !found || limitStepOf(w) == limitNone {
		return limitNotice{}, false
	}
	return limitNotice{step: limitStepOf(w), window: w}, true
}

// limitDismissal is the notice the person closed: it stays hidden until the
// step rises or the window starts over.
type limitDismissal struct {
	step     limitStep
	resetsAt string
}

func (d limitDismissal) hides(n limitNotice) bool {
	return n.step != limitReached && n.step <= d.step && n.window.ResetsAt == d.resetsAt
}

// limitWords are the catalog keys that name a window: the card's title, the
// notice's sentence and a reached limit's, with what they are filled with.
func limitWords(w backend.QuotaWindow) (title, used, hit string, args i18n.Args) {
	switch {
	case w.Kind == "" && w.Label != "":
		return "chat.limit.titleNamed", "chat.limit.usedNamed", "chat.limit.reachedNamed", i18n.Args{"name": w.Label}
	case w.Seconds > 0 && w.Seconds < day:
		return "chat.limit.titleHours", "chat.limit.usedHours", "chat.limit.reachedHours", i18n.Args{"hours": roundDiv(w.Seconds, hour)}
	case w.Kind == api.QuotaWindowWeekly || roundDiv(w.Seconds, day) == 7:
		return "chat.limit.titleWeekly", "chat.limit.usedWeekly", "chat.limit.reachedWeekly", i18n.Args{}
	case w.Kind == api.QuotaWindowMonthly:
		return "chat.limit.titleMonthly", "chat.limit.usedMonthly", "chat.limit.reachedMonthly", i18n.Args{}
	}
	return "chat.limit.titlePlan", "chat.limit.usedPlan", "chat.limit.reachedPlan", i18n.Args{}
}

// limitSentence is the notice's title, and the percentage it holds ("" for a
// reached limit).
func limitSentence(n limitNotice) (string, string) {
	_, used, hit, args := limitWords(n.window)
	if n.step == limitReached {
		return i18n.T(hit, args), ""
	}
	pct := fmt.Sprintf("%d%%", n.window.Percent)
	args["percent"] = pct
	return i18n.T(used, args), pct
}

// limitResetSentence says when the window starts over: the clock time when
// that is within the day, how long until then otherwise and always once the
// limit is reached, as that is what the person waits out. "" when the
// provider reports no reset.
func limitResetSentence(n limitNotice, now time.Time) string {
	reset, err := time.Parse(time.RFC3339, n.window.ResetsAt)
	if err != nil || !reset.After(now) {
		return ""
	}
	if n.step != limitReached && reset.Sub(now) < day*time.Second {
		return i18n.T("chat.limit.resetsAt", i18n.Args{"time": reset.Local().Format("15:04")})
	}
	return i18n.T("chat.limit.resetsIn", i18n.Args{"time": timeLeft(n.window.ResetsAt, now)})
}

// chatLimit is a pane's notice state: what was dismissed and its controls.
type chatLimit struct {
	dismissed                  limitDismissal
	link, dismiss, cont, reset ui.Clickable
	// timeTip holds the reset where the row has no room to write it, and
	// facesTip the names of a channel line's members.
	dismissTip, timeTip, facesTip ui.Tooltip
}

// dismissAct runs the ×: the notice stays closed at this step of this window.
func (l *chatLimit) dismissAct(gtx C, n limitNotice) {
	if l.dismiss.Clicked(gtx) && n.step != limitReached {
		l.dismissed = limitDismissal{step: n.step, resetsAt: n.window.ResetsAt}
	}
}

// limitTone is the color the step reads in.
func limitTone(th *ui.Theme, s limitStep) color.NRGBA {
	if s == limitReached {
		return th.Destructive
	}
	return th.ToneWait
}

// composerLimit is the tray's limit row, nothing while the session's account
// has no notice or the person closed it.
func (u *window) composerLimit(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	u.chats.followQuota(u.model.quota, sv.ID)
	plan, read := planFor(u.model.quota.plans(sv.ID), sv.Kind)
	n, ok := limitNoticeOf(plan, read)
	l := &p.limit
	if !ok || l.dismissed.hides(n) {
		return D{}
	}
	acts := limitActions{resets: sv.Kind == claudeKind && len(plan.Resets) > 0}
	acts.target, acts.canMove = limitTarget(u.model.continueTargets(sv.Kind, sv.Profile))
	u.limitActs(gtx, l, n, sv, acts)
	if l.dismissed.hides(n) {
		return D{}
	}
	return u.limitRow(gtx, th, l, n, acts)
}

// limitActions are what a reached limit offers: the login to continue in,
// and whether the account has a limit reset to spend. faces stands before the
// buttons of a channel's line where there is room, nil in a chat.
type limitActions struct {
	target          continueTarget
	canMove, resets bool
	faces           layout.Widget
}

// limitTarget is the login a reached limit offers to move the conversation
// to: the first other one with quota left.
func limitTarget(targets []continueTarget) (continueTarget, bool) {
	for _, t := range targets {
		if !t.limited {
			return t, true
		}
	}
	return continueTarget{}, false
}

// limitActs runs the row's clicks: Plan usage and Use reset open the
// account's usage, Continue in moves the conversation, × dismisses.
func (u *window) limitActs(gtx C, l *chatLimit, n limitNotice, sv sessionView, acts limitActions) {
	if l.link.Clicked(gtx) || l.reset.Clicked(gtx) {
		u.usage.open, u.usage.of = true, nil
	}
	if l.cont.Clicked(gtx) && acts.canMove && n.step == limitReached {
		u.applyContinueIn(sidebarAction{continueIn: continueRequest{id: sv.ID, slug: acts.target.slug}})
	}
	l.dismissAct(gtx, n)
}

// limitRow is the row: the step's glyph, the title with the reset after it,
// then the actions.
func (u *window) limitRow(gtx C, th *ui.Theme, l *chatLimit, n limitNotice, acts limitActions) D {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return icLimit.Layout(gtx, shellGlyph, limitTone(th, n.step)) }),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D { return u.limitMessage(gtx, th, l, n, acts.faces) }),
	}
	for _, b := range u.limitButtons(th, l, n, acts) {
		children = append(children, ui.Gap(1), layout.Rigid(b))
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
	return layout.Inset{Left: trayRowPad, Right: trayPad / 2}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// limitButtons are Plan usage, then a reached limit's reset and login, or the
// × of a notice that can be dismissed.
func (u *window) limitButtons(th *ui.Theme, l *chatLimit, n limitNotice, acts limitActions) []layout.Widget {
	button := func(click *ui.Clickable, label string, v ui.Variant) layout.Widget {
		b := th.Button(click, label)
		b.Variant, b.Size = v, ui.SizeXS
		return b.Layout
	}
	usage := i18n.T("shell.planQuota.planUsage")
	if n.step != limitReached {
		x := th.Button(&l.dismiss, "")
		x.Icon, x.Variant, x.Size = icMenuClose, ui.VariantGhost, ui.SizeIconXS
		return []layout.Widget{button(&l.link, usage, ui.VariantSecondary), func(gtx C) D {
			return th.Tooltip(&u.root, &l.dismissTip, i18n.T("chat.limit.dismiss")).Layout(gtx, x.Layout)
		}}
	}
	out := []layout.Widget{button(&l.link, usage, ui.VariantGhost)}
	if acts.resets {
		out = append(out, button(&l.reset, i18n.T("chat.limit.useReset"), ui.VariantGhost))
	}
	if acts.canMove {
		out = append(out, button(&l.cont, i18n.T("sidebar.sidebarProfile.offerContinue", i18n.Args{"profile": acts.target.name}), ui.VariantSecondary))
	}
	return out
}

// limitMessage is the title and the reset after it, then a channel line's faces.
// Short of room the reset gives way first, into the row's tooltip, then the
// faces, and only then is the title cut.
func (u *window) limitMessage(gtx C, th *ui.Theme, l *chatLimit, n limitNotice, faces layout.Widget) D {
	text, _ := limitSentence(n)
	title := th.Text(ui.TextSM, text).Weight(font.Medium).Truncated()
	reset := limitResetSentence(n, gtx.Now)
	when := th.Text(ui.TextXS, reset).Muted()
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	measure := func(w layout.Widget) (op.CallOp, D) {
		m := op.Record(gtx.Ops)
		d := w(free)
		return m.Stop(), d
	}
	_, named := measure(title.Layout)
	var who op.CallOp
	var people D
	if faces != nil {
		who, people = measure(faces)
	}
	room := gtx.Constraints.Max.X
	shown := faces != nil && named.Size.X+people.Size.X <= room
	fits := false
	if reset != "" {
		_, after := measure(when.Layout)
		fits = named.Size.X+people.Size.X+gtx.Dp(ui.Space(2))+after.Size.X <= room
	}
	message := func(gtx C) D {
		switch {
		case fits:
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(title.Layout), ui.Gap(2), layout.Rigid(when.Layout))
		case reset != "":
			return th.Tooltip(&u.root, &l.timeTip, reset).Layout(gtx, title.Layout)
		}
		return title.Layout(gtx)
	}
	if !shown {
		return message(gtx)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, message),
		layout.Rigid(func(gtx C) D {
			who.Add(gtx.Ops)
			return people
		}),
	)
}
