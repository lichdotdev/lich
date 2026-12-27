package main

import (
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The compaction's live line, mockup B: the fold glyph squeezing in place of
// the flame, its bar under the words.
const (
	chatCompactSqueeze = 1400 * time.Millisecond
	// chatCompactSquash is how far the glyph folds at the middle of a squeeze.
	chatCompactSquash = 0.45
)

var chatCompactBarW = ui.Space(55)

// compactRunning is whether the turn in flight is compacting: the last turn of
// items holds a compaction still running.
func compactRunning(items []backend.ChatItem) bool {
	if len(items) == 0 {
		return false
	}
	last := items[len(items)-1].Turn
	return slices.ContainsFunc(items, func(it backend.ChatItem) bool {
		return it.Turn == last && it.Compaction != nil && it.Compaction.State == api.CompactionRunning
	})
}

// drawnCompaction is whether a compaction item has a marker: one running is
// the live line's, and a cancelled one did nothing.
func drawnCompaction(it backend.ChatItem) bool {
	cc := it.Compaction
	return cc != nil && cc.State != api.CompactionRunning && cc.State != api.CompactionCancelled
}

// chatCompactSquish is the glyph's height at now, 1 and down to
// 1-chatCompactSquash halfway through a squeeze.
func chatCompactSquish(now time.Time) float32 {
	phase := float64(now.UnixNano()%int64(chatCompactSqueeze)) / float64(chatCompactSqueeze)
	return float32(1 - chatCompactSquash*(1-math.Cos(2*math.Pi*phase))/2)
}

// chatCompacting is the live line of a turn that compacts, set as the marker
// it becomes: the glyph, the words shimmering with the time it has run, and
// under them a stretch running along the bar, which never fills: no provider
// says how far along it is.
func chatCompacting(gtx C, th *ui.Theme, r chatRow) D {
	var since time.Time
	if r.took > 0 {
		since = gtx.Now.Add(-r.took)
	}
	glyph := func(gtx C) D {
		half := float32(gtx.Dp(shellGlyph)) / 2
		if !ui.ReduceMotion {
			defer op.Affine(f32.Affine2D{}.Scale(f32.Pt(half, half), f32.Pt(1, chatCompactSquish(gtx.Now)))).Push(gtx.Ops).Pop()
			th.Loop(gtx)
		}
		return icCompacting.Layout(gtx, shellGlyph, th.MutedForeground)
	}
	words := func(gtx C) D {
		title := th.Text(ui.TextSM, i18n.T("chat.compaction.running")).In(th.MutedForeground).Shimmer()
		row := []layout.FlexChild{layout.Rigid(title.Layout)}
		if !since.IsZero() {
			chatTick(gtx, since)
			row = append(row, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, chatElapsed(gtx.Now.Sub(since))).Muted().Layout))
		}
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, row...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return noticeSlot(gtx, glyph) }),
				ui.Gap(2),
				layout.Rigid(noticeFirstLine(words)),
			)
		}),
		ui.VGap(0.5),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: shellGlyph + ui.Space(2)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(chatCompactBarW))
				return th.SweepBar(gtx, th.MutedForeground)
			})
		}),
	)
}

// chatCompactTitle is what a finished compaction says: compacted, by itself
// for one the provider ran on its own, or not, and after it the tokens on
// each side, or why it failed.
func chatCompactTitle(cc *api.ChatCompaction) (title, detail string) {
	switch {
	case cc.State == api.CompactionFailed:
		return i18n.T("chat.compaction.failed"), cc.Error
	case cc.Auto:
		title = i18n.T("chat.compaction.auto")
	default:
		title = i18n.T("chat.compaction.done")
	}
	if cc.Before > 0 && cc.After > 0 {
		l := i18n.Current()
		detail = i18n.T("chat.compaction.tokens", i18n.Args{"before": compactCount(cc.Before, l), "after": compactCount(cc.After, l)})
	}
	return title, detail
}

// chatCompaction is a finished compaction's marker, a row of the text's column
// where it happened: the hook output in its tooltip, and the summary opening in
// a well under it on a click.
func (u *window) chatCompaction(gtx C, th *ui.Theme, p *chatPane, it backend.ChatItem) D {
	cc := it.Compaction
	title, detail := chatCompactTitle(cc)
	f := p.fold("compact:" + it.ID)
	f.update(gtx)
	opens := cc.Summary != ""
	line := noticeLine{icon: icCompacting, ink: th.MutedForeground, titleInk: th.Foreground, title: title, detail: detail}
	if cc.State == api.CompactionFailed {
		line.ink, line.titleInk = th.Destructive, th.Destructive
	}
	if opens {
		line.end = func(gtx C) D {
			ic, fg := icChatClosed, th.MutedForeground
			if f.open {
				ic = icChatOpen
			}
			if f.click.Hovered() {
				fg = th.Foreground
			}
			return ic.Layout(gtx, ui.Space(3.5), fg)
		}
	}
	mark := func(gtx C) D { return line.layout(gtx, th) }
	if opens {
		closed := mark
		mark = func(gtx C) D { return f.click.Layout(gtx, closed) }
	}
	if cc.Hooks != "" {
		inner := mark
		mark = func(gtx C) D { return th.Tooltip(&u.root, p.stamp("compact:"+it.ID), cc.Hooks).Layout(gtx, inner) }
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(mark),
		layout.Rigid(func(gtx C) D {
			if !opens || f.shut(gtx.Now) {
				return f.body.Layout(gtx, false, chatNothing)
			}
			return f.body.Layout(gtx, f.open, func(gtx C) D { return compactSummaryWell(gtx, th, cc.Summary) })
		}),
	)
}

// compactSummaryWell is the summary under its marker, on the title's column.
func compactSummaryWell(gtx C, th *ui.Theme, summary string) D {
	fill, edge := th.CardWell()
	return layout.Inset{Top: ui.Space(1), Left: shellGlyph + ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx C) D {
				size := gtx.Constraints.Min
				ui.Fill(gtx, fill, ui.RadiusLG)
				ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusLG), edge)
				return D{Size: size}
			},
			func(gtx C) D {
				return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2), Left: ui.Space(3), Right: ui.Space(3)}.Layout(gtx,
					th.Text(ui.TextSM, expandTabs(summary)).Muted().Wrapped().Layout)
			},
		)
	})
}
