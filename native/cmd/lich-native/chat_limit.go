package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The usage limit notice is a balloon in the head of a chat's composer: how
// much of the window that binds the session's account is spent and when it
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

var (
	// limitBalloonInset is the room between the balloon and the box's edge:
	// the box's RadiusXL over the balloon's RadiusSM.
	limitBalloonInset = ui.Space(2)
	limitBalloonH     = ui.Space(9)
	limitBalloonPadL  = ui.Space(3)
	limitBalloonPadR  = ui.Space(1)
	// limitLinkGap is the word space before the link, kept as room rather
	// than as a trailing space the shaper may drop.
	limitLinkGap = ui.Space(1)
	// limitLinkDrop is how far under the baseline the link's underline runs.
	limitLinkDrop = ui.Space(0.5)
	// limitLinkRest is the underline's alpha at rest; it is solid under the
	// pointer.
	limitLinkRest float32 = 0.5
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

// limitSentence is the notice's first sentence, and the percentage it holds
// ("" for a reached limit), which the balloon colors.
func limitSentence(n limitNotice) (string, string) {
	w := n.window
	reached := n.step == limitReached
	pct := fmt.Sprintf("%d%%", w.Percent)
	pick := func(used, hit string, args i18n.Args) string {
		if reached {
			return i18n.T(hit, args)
		}
		args["percent"] = pct
		return i18n.T(used, args)
	}
	var text string
	switch {
	case w.Kind == "" && w.Label != "":
		text = pick("chat.limit.usedNamed", "chat.limit.reachedNamed", i18n.Args{"name": w.Label})
	case w.Seconds > 0 && w.Seconds < day:
		text = pick("chat.limit.usedHours", "chat.limit.reachedHours", i18n.Args{"hours": roundDiv(w.Seconds, hour)})
	case w.Kind == api.QuotaWindowWeekly || roundDiv(w.Seconds, day) == 7:
		text = pick("chat.limit.usedWeekly", "chat.limit.reachedWeekly", i18n.Args{})
	case w.Kind == api.QuotaWindowMonthly:
		text = pick("chat.limit.usedMonthly", "chat.limit.reachedMonthly", i18n.Args{})
	default:
		text = pick("chat.limit.usedPlan", "chat.limit.reachedPlan", i18n.Args{})
	}
	if reached {
		pct = ""
	}
	return text, pct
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
	dismissTip                 ui.Tooltip
}

// limitTone is the color the step reads in.
func limitTone(th *ui.Theme, s limitStep) color.NRGBA {
	if s == limitReached {
		return th.Destructive
	}
	return th.ToneWait
}

// composerLimit is the balloon over the composer's text, nothing while the
// session's account has no notice or the person closed it. fill is the box's
// own, opaque.
func (u *window) composerLimit(gtx C, th *ui.Theme, p *chatPane, sv sessionView, fill color.NRGBA) D {
	u.chats.followQuota(u.model.quota, sv.ID)
	plan, read := planFor(u.model.quota.plans(sv.ID), sv.Kind)
	n, ok := limitNoticeOf(plan, read)
	l := &p.limit
	if !ok || l.dismissed.hides(n) {
		return D{}
	}
	acts := limitActions{resets: sv.Kind == claudeKind && len(plan.Resets) > 0}
	acts.target, acts.canMove = limitTarget(sv)
	u.limitActs(gtx, l, n, sv, acts)
	if l.dismissed.hides(n) {
		return D{}
	}
	bg := ui.MixOKLab(fill, limitTone(th, n.step), tintRest)
	on := th.On(bg)
	inset := layout.Inset{Top: limitBalloonInset, Left: limitBalloonInset, Right: limitBalloonInset}
	return inset.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(limitBalloonH)
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, h)
		gtx.Constraints.Max.Y = h
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.InnerRadius(ui.RadiusXL, limitBalloonInset)) },
			func(gtx C) D {
				pad := layout.Inset{Left: limitBalloonPadL, Right: limitBalloonPadR}
				return pad.Layout(gtx, func(gtx C) D { return u.limitRow(gtx, on, l, n, acts) })
			})
	})
}

// limitActions are what a reached limit offers: the login to continue in,
// and whether the account has a limit reset to spend.
type limitActions struct {
	target          continueTarget
	canMove, resets bool
}

// limitTarget is the login a reached limit offers to move the conversation
// to: the first other one with quota left.
func limitTarget(sv sessionView) (continueTarget, bool) {
	for _, t := range sv.continueIn {
		if !t.limited {
			return t, true
		}
	}
	return continueTarget{}, false
}

// limitActs runs the balloon's clicks: the link and Use reset open the
// account's usage, Continue in moves the conversation, × dismisses.
func (u *window) limitActs(gtx C, l *chatLimit, n limitNotice, sv sessionView, acts limitActions) {
	if l.link.Clicked(gtx) || l.reset.Clicked(gtx) {
		u.usage.open = true
	}
	if l.cont.Clicked(gtx) && acts.canMove && n.step == limitReached {
		u.applyContinueIn(sidebarAction{continueIn: continueRequest{id: sv.ID, slug: acts.target.slug}})
	}
	if l.dismiss.Clicked(gtx) && n.step != limitReached {
		l.dismissed = limitDismissal{step: n.step, resetsAt: n.window.ResetsAt}
	}
}

// limitRow is the balloon's line: the message and its link, then the
// actions of a reached limit or the ×.
func (u *window) limitRow(gtx C, th *ui.Theme, l *chatLimit, n limitNotice, acts limitActions) D {
	children := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return u.limitMessage(gtx, th, l, n) })}
	if n.step == limitReached {
		if acts.canMove {
			cont := th.Button(&l.cont, i18n.T("sidebar.sidebarProfile.offerContinue", i18n.Args{"profile": acts.target.name}))
			cont.Variant, cont.Size = ui.VariantSecondary, ui.SizeXS
			children = append(children, ui.Gap(1), layout.Rigid(cont.Layout))
		}
		if acts.resets {
			use := th.Button(&l.reset, i18n.T("chat.limit.useReset"))
			use.Variant, use.Size = ui.VariantGhost, ui.SizeXS
			children = append(children, ui.Gap(1), layout.Rigid(use.Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
	x := th.Button(&l.dismiss, "")
	x.Icon, x.Variant, x.Size = icMenuClose, ui.VariantGhost, ui.SizeIconXS
	dismiss := func(gtx C) D {
		return th.Tooltip(&u.root, &l.dismissTip, i18n.T("chat.limit.dismiss")).Layout(gtx, x.Layout)
	}
	children = append(children, ui.Gap(1), layout.Rigid(dismiss))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// limitMessage is the sentence with its percentage in the step's tone, the
// reset after it and the link to the usage last, cut with an ellipsis where
// the line ends before them. The link keeps its room.
func (u *window) limitMessage(gtx C, th *ui.Theme, l *chatLimit, n limitNotice) D {
	text, pct := limitSentence(n)
	before, after := text, ""
	if pct != "" {
		before, after, _ = strings.Cut(text, pct)
	}
	tail := after
	if reset := limitResetSentence(n, gtx.Now); reset != "" {
		tail += " " + reset
	}
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	link := limitLink(g, th, &l.link)
	linkCall := m.Stop()
	room := gtx.Constraints.Max.X - link.Size.X - gtx.Dp(limitLinkGap)
	parts := []ui.LabelStyle{
		th.Text(ui.TextSM, before).Truncated(),
		th.Text(ui.TextSM, pct).In(limitTone(th, n.step)).Weight(font.Medium).Truncated(),
		th.Text(ui.TextSM, tail).Truncated(),
	}
	x, height := 0, link.Size.Y
	for _, part := range parts {
		if part.Text == "" || room-x <= 0 {
			continue
		}
		g.Constraints.Max.X = room - x
		m := op.Record(gtx.Ops)
		d := part.Layout(g)
		call := m.Stop()
		t := op.Offset(image.Pt(x, (gtx.Constraints.Max.Y-d.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
		x, height = x+d.Size.X, max(height, d.Size.Y)
	}
	x = min(x+gtx.Dp(limitLinkGap), room)
	t := op.Offset(image.Pt(x, (gtx.Constraints.Max.Y-link.Size.Y)/2)).Push(gtx.Ops)
	linkCall.Add(gtx.Ops)
	t.Pop()
	return D{Size: image.Pt(gtx.Constraints.Max.X, max(height, gtx.Constraints.Min.Y))}
}

// limitLink is "Plan usage" as a link: foreground text over an underline,
// solid under the pointer.
func limitLink(gtx C, th *ui.Theme, click *ui.Clickable) D {
	label := i18n.T("shell.planQuota.planUsage")
	return click.Layout(gtx, func(gtx C) D {
		semantic.Button.Add(gtx.Ops)
		semantic.DescriptionOp(label).Add(gtx.Ops)
		d := th.Text(ui.TextSM, label).Layout(gtx)
		line := th.Foreground
		if !click.Hovered() {
			line = th.Over(ui.Alpha(line, limitLinkRest))
		}
		y := d.Size.Y - d.Baseline + gtx.Dp(limitLinkDrop)
		thick := max(gtx.Dp(1), 1)
		paint.FillShape(gtx.Ops, line, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(d.Size.X, y+thick)}.Op())
		return d
	})
}
