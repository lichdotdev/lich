package main

import (
	"image/color"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// eventIcons is the glyph of each of api.RoutineEvents.
var eventIcons = map[string]*icons.Icon{
	api.EventPROpened:        icons.Lucide("git-pull-request"),
	api.EventReviewRequested: icons.Lucide("eye"),
	api.EventChecksFailed:    icons.Lucide("circle-x"),
	api.EventPRComment:       icons.Lucide("message-square"),
	api.EventMyPRReviewed:    icons.Lucide("check-check"),
	api.EventPRMerged:        icons.Lucide("git-merge"),
	api.EventIssueOpened:     icons.Lucide("circle-dot"),
	api.EventRunFinished:     icons.Lucide("circle-play"),
}

func routineGlyph(r api.Routine) *icons.Icon {
	if icon, ok := eventIcons[r.Event]; ok {
		return icon
	}
	if r.Clock != "" {
		return icRoutineAt
	}
	return icRoutine
}

func eventTitle(event string) string { return i18n.T("bots.kind." + event + ".title") }

// eventPick is the event as a chip, over the list of all of them.
func (f *routineForm) eventPick(th *ui.Theme, root *ui.Root) layout.Widget {
	return func(gtx C) D {
		if f.events == nil {
			f.events = map[string]*ui.Clickable{}
		}
		for _, e := range api.RoutineEvents {
			if clickable(f.events, e).Clicked(gtx) {
				f.event.Close()
				f.pick(e)
			}
		}
		panel := th.DropdownPanel(root, &f.event, eventPickW, f.eventList)
		return panel.Layout(gtx, func(gtx C) D {
			return hungLeft(func(gtx C) D {
				return buttonFace(gtx, th, true, f.event.Opened(), false, eventChip(eventTitle(f.mode)))
			})(gtx)
		})
	}
}

func (f *routineForm) eventList(gtx C, th *ui.Theme) D {
	rows := make([]layout.Widget, 0, len(api.RoutineEvents))
	for _, e := range api.RoutineEvents {
		rows = append(rows, th.PopoverRow(clickable(f.events, e), func(gtx C, th *ui.Theme) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, th.TwoLines(eventTitle(e), i18n.T("bots.kind."+e+".detail")).Layout),
				ui.Gap(2),
				layout.Rigid(pickerCheck(th, e == f.mode)))
		}).Layout)
	}
	return ui.Stack(0, rows...)(gtx)
}

// eventChip is the picked event's words and a chevron.
func eventChip(title string) footerContent {
	return func(gtx C, th *ui.Theme, _ color.NRGBA) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.X = 0
				return th.Text(ui.TextXS, title).Truncated().Layout(gtx)
			}),
			ui.Gap(1.5),
			layout.Rigid(func(gtx C) D { return icPullDown.Layout(gtx, chatCrumbGlyph, th.Dim()) }))
	}
}
