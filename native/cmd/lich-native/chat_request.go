package main

import (
	"image"
	"path"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A request (kind="request") is what the person asked for with a button: drawn
// as their own message, a balloon holding the action's title, its rows and,
// folded, the whole text the agent read. Only an envelope lich wrote is one.

var (
	// requestGlyphs mark each topic's box.
	requestGlyphs = map[string]*icons.Icon{
		api.RequestConflicts:      icons.Lucide("git-merge"),
		api.RequestChecks:         icons.Lucide("circle-x"),
		api.RequestReviewThread:   icons.Lucide("message-square"),
		api.RequestReviewComments: icons.Lucide("pencil"),
		api.RequestBrowserNotes:   icons.Lucide("crosshair"),
		api.RequestIssue:          icons.Lucide("circle-dot"),
		api.RequestResume:         icMenuResume,
	}
)

// requestGlyphSize is the topic glyph and the chevron, on the summary's line.
var requestGlyphSize = unit.Dp(14)

var (
	// requestRowH is a line of the balloon, and requestWidth the balloon's own
	// width, where the column has it.
	requestRowH  = ui.Space(6)
	requestWidth = unit.Dp(360)
)

func (u *window) chatRequest(gtx C, th *ui.Theme, p *chatPane, sv sessionView, key string, env envelope) D {
	f := p.fold("request:" + key)
	f.update(gtx)
	width := min(gtx.Dp(requestWidth), int(float32(gtx.Constraints.Max.X)*chatUserShare))
	on := th.On(th.Accent)
	return layout.E.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Pt(width, 0)
		gtx.Constraints.Max.X = width
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, th.Accent, ui.RadiusXL) },
			func(gtx C) D {
				gtx.Constraints.Min.X = width
				return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2), Left: ui.Space(3), Right: ui.Space(3)}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.requestRows(gtx, on, p, sv, key, f, env)...)
				})
			})
	})
}

// requestRows are the balloon's lines: the summary with the topic's glyph, what
// it is about and the chevron, the rows, the sketch, and the text when
// unfolded.
func (u *window) requestRows(gtx C, th *ui.Theme, p *chatPane, sv sessionView, key string, f *chatFold, env envelope) []layout.FlexChild {
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return f.click.Layout(gtx, func(gtx C) D { return u.requestHead(gtx, th, sv, f, env) })
	})}
	if env.topic == api.RequestIssue {
		for _, fact := range nonEmpty(env.attrs["title"], env.attrs["url"]) {
			rows = append(rows, layout.Rigid(func(gtx C) D { return requestRow(gtx, requestMuted(th, fact)) }))
		}
	}
	for _, it := range env.items {
		rows = append(rows, layout.Rigid(func(gtx C) D { return requestRow(gtx, requestItemCells(th, env.topic, it)...) }))
	}
	if img := env.attrs["image"]; img != "" {
		rows = append(rows, ui.VGap(1.5), layout.Rigid(func(gtx C) D {
			return u.fileCard(gtx, th, p.card(key+"\x00"+img), img, th.Background)
		}))
	}
	if f.open {
		rows = append(rows, ui.VGap(3),
			layout.Rigid(th.Text(ui.TextXS, expandTabs(env.text["prompt"])).Muted().Wrapped().Layout))
	}
	return rows
}

// requestHead is the balloon's first line. A pull request's number is in its
// state's color where the session's own says which it is.
func (u *window) requestHead(gtx C, th *ui.Theme, sv sessionView, f *chatFold, env envelope) D {
	chevron := icChatClosed
	if f.open {
		chevron = icChatOpen
	}
	var about []layout.FlexChild
	if n, err := strconv.Atoi(env.attrs["pr"]); err == nil {
		tone, forge := th.MutedForeground, sv.prForge()
		if sv.pr != nil && sv.pr.Number == n {
			tone = prLookOf(th, sv.pr, forge).tone
		}
		about = []layout.FlexChild{ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, changeRef(forge, n)).Weight(font.Medium).In(tone).Layout)}
	} else if env.topic == api.RequestBrowserNotes && env.attrs["url"] != "" {
		about = []layout.FlexChild{ui.Gap(2), requestMuted(th, env.attrs["url"])}
	}
	row := []layout.FlexChild{}
	if glyph := requestGlyphs[env.topic]; glyph != nil {
		row = append(row, layout.Rigid(func(gtx C) D { return glyph.Layout(gtx, requestGlyphSize, th.MutedForeground) }), ui.Gap(2))
	}
	row = append(row, layout.Flexed(1, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		title := layout.Rigid(th.Text(ui.TextSM, env.text["summary"]).Weight(font.Medium).Truncated().Layout)
		d := layout.Flex{Alignment: layout.Middle}.Layout(gtx, append([]layout.FlexChild{title}, about...)...)
		d.Size.X = gtx.Constraints.Max.X // the chevron stands at the edge
		return d
	}), ui.Gap(2), layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, requestGlyphSize, th.MutedForeground) }))
	return requestRow(gtx, row...)
}

// requestRow is cells on one line of the balloon.
func requestRow(gtx C, cells ...layout.FlexChild) D {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(requestRowH))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, cells...)
}

func requestMuted(th *ui.Theme, s string) layout.FlexChild {
	return layout.Flexed(1, th.Text(ui.TextXS, s).Muted().Truncated().Layout)
}

// requestFile is a file's row: its icon and name, as in an answer.
func requestFile(th *ui.Theme, file, suffix string) []layout.FlexChild {
	return []layout.FlexChild{
		layout.Rigid(th.FileIcon(file, requestGlyphSize).Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, path.Base(file)+suffix).Weight(font.Medium).Truncated().Layout),
		ui.Gap(2),
	}
}

// requestItemCells are one row of the balloon's list, in the words of its
// topic.
func requestItemCells(th *ui.Theme, topic string, it envelopeItem) []layout.FlexChild {
	a := it.attrs
	quote := strings.ReplaceAll(strings.TrimSpace(it.text), "\n", " ")
	name := func(s string) []layout.FlexChild {
		return []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, s).Weight(font.Medium).Truncated().Layout), ui.Gap(2)}
	}
	switch topic {
	case api.RequestConflicts:
		dir := path.Dir(a["path"])
		if dir == "." {
			dir = ""
		}
		return append(requestFile(th, a["path"], ""), requestMuted(th, dir))
	case api.RequestChecks:
		return append([]layout.FlexChild{
			layout.Rigid(func(gtx C) D { return icChatFail.Layout(gtx, requestGlyphSize, th.Destructive) }),
			ui.Gap(2),
		}, name(a["check"])...)
	case api.RequestReviewThread:
		if a["outdated"] == "true" {
			quote = "outdated · " + quote
		}
		return append(requestFile(th, a["path"], ":"+a["lines"]), requestMuted(th, quote))
	case api.RequestReviewComments:
		if a["path"] == "" {
			return []layout.FlexChild{requestMuted(th, quote)}
		}
		line := ""
		if a["line"] != "" {
			line = ":" + a["line"]
		}
		return append(requestFile(th, a["path"], line), requestMuted(th, quote))
	case api.RequestBrowserNotes:
		cells := []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, a["label"]).Mono().Muted().Truncated().Layout), ui.Gap(2)}
		return append(cells, layout.Flexed(1, th.Text(ui.TextXS, quote).Truncated().Layout))
	}
	return []layout.FlexChild{requestMuted(th, quote)}
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
