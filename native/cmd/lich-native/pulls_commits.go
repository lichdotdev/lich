package main

import (
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// commitRows is the Commits tab: a line per commit, its body behind a click.
func (v *pullView) commitRows(gtx C, th *ui.Theme, d backend.PRDetail) []layout.Widget {
	if len(d.Commits) == 0 {
		return []layout.Widget{func(gtx C) D { return pullsNote(gtx, th, i18n.T("pulls.pullsCommits.none")) }}
	}
	now := gtx.Now
	rows := make([]layout.Widget, len(d.Commits))
	for i, c := range d.Commits {
		open := boolOf(v.commitOpen, c.OID)
		click := clickableOf(v.commitClicks, c.OID)
		body := strings.TrimSpace(c.Body)
		rows[i] = func(gtx C) D {
			if click.Clicked(gtx) && body != "" {
				open.Value = !open.Value
			}
			line := func(gtx C) D {
				return commitRow(gtx, th, c, click, body != "", open.Value, now, func(gtx C) D { return v.viewChanges(gtx, th, d, i) })
			}
			if !open.Value {
				return line(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(line),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(overviewProseWidth+2*pullsPadX))
					return layout.Inset{Left: pullsTextX, Right: pullsPadX, Top: ui.Space(0.5), Bottom: ui.Space(2)}.Layout(gtx,
						th.Text(ui.TextXS, body).Muted().Wrapped().Layout)
				}),
			)
		}
	}
	return rows
}

// commitRow is a commit's line: the chevron when it has a body to open, its
// headline and short oid, view while the pointer is on it, who and when.
func commitRow(gtx C, th *ui.Theme, c backend.PRCommit, click *ui.Clickable, hasBody, open bool, now time.Time, view layout.Widget) D {
	return pullsLine(gtx, th, click, false, func(gtx C, th *ui.Theme) D {
		narrow := gtx.Constraints.Max.X < gtx.Dp(lineWhoMin)
		children := []layout.FlexChild{
			layout.Rigid(inNodeColumn(func(gtx C) D {
				if !hasBody {
					return D{}
				}
				return foldIcon(open).Layout(gtx, ui.Space(3.5), th.MutedForeground)
			})),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
			layout.Flexed(1, ui.Spanning(func(gtx C) D {
				title := th.Text(ui.TextXS, c.Headline).Weight(font.Medium).Layout
				return lineText(gtx, naturalWidth(gtx, title), title, th.Text(ui.TextXS, shortOID(c.OID)).Mono().In(th.Dim()).Layout)
			})),
		}
		if click.Hovered() {
			children = append(children, ui.Gap(2), layout.Rigid(view))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(children, lineWho(th, narrow, authorOf(c), shortAge(c.Date, now))...)...)
	})
}
