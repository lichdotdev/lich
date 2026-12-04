package main

import (
	"image/color"
	"time"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The stop reasons a chat turn ends with (api.ChatTurn.StopReason).
const (
	stopCancelled = "cancelled"
	stopError     = "error"
)

// chatDoneLabel is how a finished turn's work reads, by the stop reason the
// event carried, with the time it took when that is known: cancelled is
// Stopped and error is Failed, and any other stop a provider reports (a
// refusal, a token limit) still ended the turn.
func chatDoneLabel(reason string, took time.Duration) string {
	word, timed := "chat.done.worked", "chat.done.workedFor"
	switch reason {
	case stopCancelled:
		word, timed = "chat.done.stopped", "chat.done.stoppedAfter"
	case stopError:
		word, timed = "chat.done.failed", "chat.done.failedAfter"
	}
	if took < time.Second {
		return i18n.T(word)
	}
	return i18n.T(timed, i18n.Args{"time": chatElapsed(took)})
}

// chatDone is the line a finished turn's work is folded under: a click shows
// the calls, thoughts and texts that led to the answer, in the order they
// went. A turn stopped or failed has it with nothing to fold too.
func (u *window) chatDone(gtx C, th *ui.Theme, p *chatPane, r chatRow) D {
	label := func(gtx C, fg color.NRGBA) D {
		if r.reason == stopError {
			fg = th.Destructive
		}
		return th.Text(ui.TextSM, chatDoneLabel(r.reason, r.took)).In(fg).Layout(gtx)
	}
	if !r.folds {
		return label(gtx, th.MutedForeground)
	}
	f := p.fold(r.run)
	if f.click.Clicked(gtx) {
		p.turnFold(gtx, f)
	}
	return chatFoldLine(gtx, th, f, nil, label)
}
