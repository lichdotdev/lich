package main

import (
	"image/color"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const attentionToastDuration = 10 * time.Second

// attentionToast is the needs-your-input toast, raised for
// every waiting report on a session other than the one on screen, whose own
// terminal shows the prompt. It keeps no state: a second prompt in one turn
// is a second question, so a repeat raises a second toast.
type attentionToast struct {
	show func(ui.Toast)
	// open puts the session on screen, the toast's Open.
	open func(projectID, sessionID string)
}

func (a attentionToast) report(r statusReport) {
	if r.status != statusWaiting || r.onScreen {
		return
	}
	t := needsInputToast(r, a.open)
	t.ID = needsInputPrefix(r.id) + strconv.FormatUint(needsInputSeq.Add(1), 10)
	a.show(t)
}

// needsInputSeq tells one question's toast from the next one's.
var needsInputSeq atomic.Uint64

// needsInputPrefix begins the ID of every toast saying session id waits.
func needsInputPrefix(id string) string { return "needs-input:" + id + ":" }

// needsInputToast is the toast's body: the title, what the session is
// blocked on when the provider said, the project it lives in and, on a
// server, the server.
func needsInputToast(r statusReport, open func(projectID, sessionID string)) ui.Toast {
	t := ui.Toast{Title: i18n.T("shell.projectEvents.needsInput", i18n.Args{"label": r.label}), Icon: icBell, IconColor: waitTone, Duration: attentionToastDuration,
		Action: &ui.ToastButton{Label: i18n.T("shell.projectEvents.open"), OnClick: func() { open(r.projectID, r.id) }}}
	if r.reason != "" {
		t.Lines = append(t.Lines, ui.ToastLine{Text: r.reason})
	}
	if r.project != "" {
		t.Lines = append(t.Lines, ui.ToastLine{Icon: icFolder, Text: r.project})
	}
	if r.host != "" {
		t.Lines = append(t.Lines, ui.ToastLine{Icon: icServer, Text: r.host})
	}
	return t
}

func waitTone(th *ui.Theme) color.NRGBA { return th.ToneWait }
