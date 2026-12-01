package main

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A connect step's place: not reached, running, done, or where it failed.
type stepState int

const (
	stepTodo stepState = iota
	stepRunning
	stepDone
	stepFailed
)

// The connect's steps in order. Starting covers the probe after signing in
// too: what lich does on the server before it runs.
const (
	stepSignIn = iota
	stepInstall
	stepStart
	stepsDone
)

var (
	icStepDone   = icons.Lucide("check")
	icStepFailed = icons.Lucide("x")
)

type connectStep struct {
	step  int
	state stepState
}

// stepOf is the step a connection state is in.
func stepOf(state string) int {
	switch state {
	case api.ServerInstalling:
		return stepInstall
	case api.ServerSignedIn, api.ServerStarting:
		return stepStart
	case api.ServerReady:
		return stepsDone
	}
	return stepSignIn
}

// connectSteps is the steps a connect shows for s: install only once the
// connect went through it (installed), and on a failure the step it was in
// last, at, marked failed with the ones before done.
func connectSteps(s backend.Server, installed bool, at string) []connectStep {
	cur := stepOf(s.State)
	failed := s.State == api.ServerFailed
	if failed {
		cur = stepOf(at)
	}
	var out []connectStep
	for step := range stepsDone {
		if step == stepInstall && !installed && cur != stepInstall {
			continue
		}
		st := stepTodo
		switch {
		case step < cur:
			st = stepDone
		case step == cur && failed:
			st = stepFailed
		case step == cur:
			st = stepRunning
		}
		out = append(out, connectStep{step: step, state: st})
	}
	return out
}

func stepLabel(step int) string {
	switch step {
	case stepSignIn:
		return i18n.T("servers.open.signIn")
	case stepInstall:
		return i18n.T("servers.open.install")
	}
	return i18n.T("servers.open.start")
}

// installProgress is the install's bytes as its step shows them, "" before
// the size is known.
func installProgress(s backend.Server) string {
	if s.Total <= 0 {
		return ""
	}
	return i18n.T("servers.open.megabytes", i18n.Args{"received": wholeMegabytes(s.Received), "total": wholeMegabytes(s.Total)})
}

// stepRow is one step: its mark, its label, and the install's bytes while
// it runs. A failed one is in Destructive with ssh's error in its tooltip.
func (o *serverOpen) stepRow(gtx C, th *ui.Theme, root *ui.Root, s backend.Server, c connectStep) D {
	ink := th.Foreground
	switch c.state {
	case stepTodo:
		ink = th.MutedForeground
	case stepFailed:
		ink = th.Destructive
	}
	row := func(gtx C) D {
		return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return stepMark(gtx, th, c.state, ink) }),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextSM, stepLabel(c.step)).In(ink).Layout),
				layout.Rigid(func(gtx C) D {
					if c.step != stepInstall || c.state != stepRunning {
						return D{}
					}
					return th.Text(ui.TextXS, installProgress(s)).Muted().Mono().Layout(gtx)
				}),
			)
		})
	}
	if c.state != stepFailed || s.Error == "" {
		return row(gtx)
	}
	return th.Tooltip(root, &o.failTip, s.Error).Layout(gtx, row)
}

func stepMark(gtx C, th *ui.Theme, st stepState, ink color.NRGBA) D {
	side := ui.Space(3.5)
	switch st {
	case stepRunning:
		return th.Spinner(gtx, side, th.MutedForeground)
	case stepDone:
		return icStepDone.Layout(gtx, side, th.TonePass)
	case stepFailed:
		return icStepFailed.Layout(gtx, side, ink)
	}
	return D{Size: image.Pt(gtx.Dp(side), gtx.Dp(side))}
}
