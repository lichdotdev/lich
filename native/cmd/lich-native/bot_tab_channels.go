package main

import (
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	botSeatHeight = ui.Space(7)
	botSeatFace   = ui.Space(6)
)

// seatRows are the page's channels: each channel the bot is in, with what its
// seat there did last and its state; a click opens the seat.
func (t *botTab) seatRows(th *ui.Theme, id string) []layout.Widget {
	var rows []layout.Widget
	for _, c := range t.channels(id) {
		i := slices.IndexFunc(c.Members, func(m api.ChannelMember) bool { return m.SessionID == id })
		if i < 0 {
			continue
		}
		rows = append(rows, func(gtx C) D { return t.seatRow(gtx, th, c, c.Members[i]) })
	}
	return rows
}

func (t *botTab) seatRow(gtx C, th *ui.Theme, c api.Channel, m api.ChannelMember) D {
	click := clickable(t.seatClicks(), c.ID)
	seat, alive := t.session(m.Seat)
	if click.Clicked(gtx) && alive {
		t.open(seat.projectID, seat.ID)
	}
	last := t.seatLast(c.ID, m.SessionID, seat, alive)
	return th.NavRow(gtx, click, false, botSeatHeight, botRowPad, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return channelPicture(gtx, th, t.looks(c), botSeatFace) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, c.Name).Weight(font.Medium).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, last).Muted().Truncated().Layout),
			layout.Rigid(func(gtx C) D {
				if !alive || seat.status == "" {
					return D{}
				}
				return t.corner(gtx, th, &seat)
			}),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D { return icChannelChevr.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		)
	})
}

// seatLast is what a seat did last: its latest worked line, else asleep while
// its process is stopped.
func (t *botTab) seatLast(channelID, member string, seat sessionView, alive bool) string {
	msgs, read := t.thread(channelID)
	if !read {
		t.readThread(channelID)
	}
	for _, w := range slices.Backward(msgs) {
		if w.Kind == api.MessageWorked && w.Author == member {
			return i18n.T("bots.tab.workedAt", i18n.Args{
				"duration": formatAge(time.Duration(w.Seconds) * time.Second),
				"time":     time.Unix(w.At, 0).Format("15:04"),
			})
		}
	}
	if alive && seat.status == "" {
		return i18n.T("bots.tab.asleep")
	}
	return ""
}

func (t *botTab) seatClicks() map[string]*ui.Clickable {
	if t.seats == nil {
		t.seats = map[string]*ui.Clickable{}
	}
	return t.seats
}
