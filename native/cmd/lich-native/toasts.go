package main

import (
	"flag"
	"fmt"
	"image"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	flagToasts         = flag.String("toasts", "", "comma-separated toasts to raise at start, the last in front, for -shot: default, success, info, warning, error, action, attention, undo, update, theme-update, progress, idle, cut")
	flagToastsExpanded = flag.Bool("toasts-expanded", false, "draw the toast stack expanded, as a hover would, for -shot")
)

// layoutToasts draws the stack in the bottom-right corner, over the composer
// or the balloons, or over the stage's foot without either: a screen keeps its
// actions in its top-right corner, and a stack there covers them.
func (u *window) layoutToasts(gtx C) {
	toasts := u.theme.Toaster(&u.toaster)
	toasts.Position = ui.ToastBottomRight
	toasts.Covered = u.toastCovered
	toasts.Expand = *flagToastsExpanded
	// a composer that fills the window would stand them over the tab strip
	toasts.Top = gtx.Dp(topbarHeight)
	// the toast stands high enough that its shadow ends where the footer's
	// balloons begin, never darkening them
	reach := gtx.Dp(ui.ElevationMid.Reach())
	floor, right := u.toastFloor, u.toastRight
	if foot, ok := u.toastsAtFoot(gtx, toasts, reach); ok {
		floor, right = foot.Y, foot.X
	}
	toasts.Bottom = floor + reach
	if u.toastLeft > 0 {
		toasts.Width, right = u.inStage(gtx, right)
	}
	if right > 0 {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, right)
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
	}
	toasts.Layout(gtx)
	if u.toaster.Empty() {
		u.toastLifted = false
	}
}

// toastsAtFoot is where the stack stands under a start screen's composer, and
// whether it does. It leaves once it no longer fits, never from under the
// pointer, and does not come back while it has a toast, so a toast arriving,
// clicked or running out moves none from under a click.
func (u *window) toastsAtFoot(gtx C, toasts ui.ToasterStyle, reach int) (image.Point, bool) {
	if u.toastRoom == 0 {
		u.toastLifted = false
		return image.Point{}, false
	}
	if u.toastLeft > 0 {
		toasts.Width, _ = u.inStage(gtx, u.toastFoot.X)
	}
	if !u.toastLifted && !u.toaster.Hovered() {
		u.toastLifted = u.toastFoot.Y+reach+toasts.Height(gtx) > u.toastRoom
	}
	return u.toastFoot, !u.toastLifted
}

// inStage is the width of a stack over a composer and the edge to give it: the
// composer's while the stack fits the stage on its left, further right where
// it does not, and narrower on a stage narrower than a toast.
func (u *window) inStage(gtx C, right int) (width, edge int) {
	left := u.toastLeft + gtx.Dp(balloonInset)
	limit := gtx.Constraints.Max.X - gtx.Dp(gutter) - gtx.Dp(balloonInset)
	side := gtx.Dp(ui.ToastSide())
	if right == 0 {
		right = gtx.Constraints.Max.X
	}
	width = max(min(gtx.Dp(ui.ToastWidth()), limit-left), 0)
	return width, min(max(right-side, left+width), limit) + side
}

// liftToasts stands the toasts over a composer h tall at the foot of gtx's
// area, ending on the right edge of its column. While that composer, p, has a
// list or a picker open, the stack steps aside instead of drawing around it.
// False leaves the stack where it was: p is not the composer they stand over.
func (u *window) liftToasts(gtx C, h int, p *chatPane) bool {
	// a composer's screen keeps the stack in the stage, lifted or not
	u.toastLeft = u.islandAt.X
	full := gtx.Constraints.Max.X
	width := chatColumnWidth(gtx, full, u.chatWidth)
	// a dock as wide as a narrow stage leaves the column nothing
	if u.composerAside || width == 0 {
		return false
	}
	u.toastCovered = p.listOpen()
	side := (full - width) / 2
	u.toastFloor = u.composerUnder + h
	// the stack keeps its side offset from the edge it is given
	u.toastRight = u.composerX + full - side + gtx.Dp(ui.ToastSide())
	return true
}

// listOpen is whether the composer has a list or a picker open over it. The
// tools panels do not count: they stay open for long, and the toast saying
// another session waits would never show.
func (p *chatPane) listOpen() bool {
	return len(p.slash.shown) > 0 || p.mention.size() > 0 || len(p.refPick.shown) > 0 ||
		p.picker.panel.Opened() || p.optionMenu(chipMode).Opened()
}

// failure is an error toast with a formatted title.
func failure(format string, args ...any) ui.Toast {
	for i, arg := range args {
		if err, ok := arg.(error); ok {
			args[i] = backend.ErrorText(err)
		}
	}
	return ui.Toast{Variant: ui.ToastError, Title: fmt.Sprintf(format, args...)}
}

// demoToasts are what -toasts raises, by name: one of each variant; action,
// an unclean-exit warning; attention and undo, the
// needs-your-input and closed-session toasts; update and progress, the app
// update's prompt and its download; theme-update, a theme pack's; idle, the question about a session
// browser nobody used. A function, so the texts that come from
// the catalog are read in the language of the moment.
func demoToasts() map[string]ui.Toast {
	return map[string]ui.Toast{
		"default": {Title: i18n.T("shell.projects.closed", i18n.Args{"label": "Claude 3"})},
		"success": {Variant: ui.ToastSuccess, Title: i18n.T("shell.projects.relocated", i18n.Args{"name": "lich", "path": "~/try/skipo"})},
		"info":    {Variant: ui.ToastInfo, Title: i18n.T("terminal.host.noRoom")},
		"warning": {Variant: ui.ToastWarning, Title: i18n.T("shell.uncleanExitGate.title")},
		"error":   {Variant: ui.ToastError, Title: i18n.T("sidebar.sessionCard.openFolderFailed", i18n.Args{"error": "no file manager found"})},
		"action":  uncleanExitToast(func() {}),
		"cut":     cutToast([]string{"Fix the LSP hover", "Queue messages", "Review the queue"}, func() {}, nil),
		"attention": needsInputToast(statusReport{label: "Claude 3", project: "skipo", host: "dev-box",
			reason: "Claude needs your permission to use Bash"}, func(string, string) {}),
		"undo": {Title: "Closed Claude 3", Action: &ui.ToastButton{Label: "Undo"}},
		"update": {Variant: ui.ToastInfo, Title: i18n.T("shell.appUpdateGate.available", i18n.Args{"version": "1.4.0"}), Cancel: &ui.ToastButton{Label: i18n.T("shell.appUpdateGate.later")},
			Secondary: &ui.ToastButton{Label: i18n.T("shell.appUpdateGate.viewRelease")}, Action: &ui.ToastButton{Label: i18n.T("shell.appUpdateGate.updateAndInstall")}},
		"theme-update": themeUpdateToast([]themePackUpdate{{pack: "Tokyo Night", version: "1.4.0"}}, func() {}, func(string) {}, func() {}),
		"idle":         idleBrowserToast(api.BrowserState{Owner: "s", URL: "http://localhost:5173/settings"}, "Claude 3", "skipo", func() {}, func() {}),
		"progress":     updateProgressToast("1.4.0", &backend.AppUpdateProgress{Phase: backend.UpdatePhaseDownload, Received: 12_300_000, Total: 41_000_000}),
	}
}

// raiseDemoToasts is -toasts. They stay up, so the shot finds them.
func (u *window) raiseDemoToasts(names string) error {
	for name := range strings.SplitSeq(names, ",") {
		t, ok := demoToasts()[name]
		if !ok {
			return fmt.Errorf("-toasts: no demo toast %q", name)
		}
		t.Duration = ui.ToastForever
		u.toaster.Show(t)
	}
	return nil
}
