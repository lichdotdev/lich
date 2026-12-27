package main

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// serviceConsole is the state behind a service's console: its head's buttons,
// which run each service's terminal shows, and the output fetched for one
// that stopped before this window saw it run.
type serviceConsole struct {
	start, stop, restart, force, edit, address ui.Clickable
	stopTip, commandTip, addressTip            ui.Tooltip

	mu sync.Mutex
	// runs is the StartedAt of the run each service's terminal holds.
	runs map[string]int64
	// tails is the output of each stopped service's last run, keyed by the
	// StoppedAt it was read for.
	tails map[string]consoleTail
}

type consoleTail struct {
	stoppedAt int64
	data      []byte
	loaded    bool
}

func newServiceConsole() serviceConsole {
	return serviceConsole{runs: map[string]int64{}, tails: map[string]consoleTail{}}
}

// hideCursor is DECTCEM off: a console nothing reads input from draws no
// cursor.
const hideCursor = "\x1b[?25l"

// serviceTermKind marks a terminal that shows a service's PTY, not a session's.
const serviceTermKind = "service"

// serviceView sets up a terminal for a service's PTY: the renderer and the
// grid that fits gtx.
func (ts *terminals) serviceView(gtx layout.Context, id string) (*termView, int, int, error) {
	ts.mu.Lock()
	family, size := ts.family, ts.size
	ts.mu.Unlock()
	r, err := gioterm.NewRenderer(ts.renderer, family, size)
	if err != nil {
		return nil, 0, 0, err
	}
	gtx.Metric = ts.unzoomed
	if err := r.Measure(gtx); err != nil {
		return nil, 0, 0, err
	}
	cols, rows := gioterm.Fit(gridArea(gtx), r)
	return &termView{id: id, kind: serviceTermKind, r: r, tag: new(int)}, cols, rows, nil
}

// showLiveService attaches a terminal to a service's running PTY, the backend
// having started it: its replayed tail, then its size. Never Start, which is
// a session's spawn.
func (ts *terminals) showLiveService(ctx context.Context, gtx layout.Context, id string) (*termView, error) {
	ts.mu.Lock()
	t := ts.byID[id]
	ts.mu.Unlock()
	if t != nil {
		return t, nil
	}
	t, cols, rows, err := ts.serviceView(gtx, id)
	if err != nil {
		return nil, err
	}
	if err := ts.attach(ctx, t, cols, rows); err != nil {
		return nil, err
	}
	return t, ts.client.For(id).Resize(ctx, id, cols, rows)
}

// showStoppedService draws what a stopped service printed in a terminal of
// its own that takes no input and answers nothing.
func (ts *terminals) showStoppedService(gtx layout.Context, id string, tail []byte) (*termView, error) {
	t, cols, rows, err := ts.serviceView(gtx, id)
	if err != nil {
		return nil, err
	}
	cellW, cellH := t.r.Cell()
	vt, err := gioterm.New(cols, rows, cellW, cellH, func([]byte) {})
	if err != nil {
		return nil, err
	}
	ts.mu.Lock()
	colors := ts.colors
	ts.mu.Unlock()
	if err := vt.SetColors(colors); err != nil {
		vt.Close()
		return nil, err
	}
	vt.Write(tail)
	vt.Write([]byte(hideCursor))
	t.vt = vt
	t.seeded.Store(true)
	t.readOnly.Store(true)
	ts.mu.Lock()
	ts.byID[id] = t
	ts.mu.Unlock()
	return t, nil
}

// consolePanel is the picked service beside the list: its head on the island,
// over the well that holds its output.
func (u *window) consolePanel(gtx C, v backend.Service) error {
	u.consoleClicks(gtx, v)
	var err error
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.consoleBar(gtx, u.theme.On(u.theme.Sidebar), v) }),
		ui.VGap(2),
		layout.Flexed(1, func(gtx C) D {
			inset := layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}
			return inset.Layout(gtx, func(gtx C) D {
				err = u.consoleWell(gtx, v)
				return D{Size: gtx.Constraints.Max}
			})
		}),
	)
	return err
}

// consoleWell is the rounded well with a service's terminal, live while it
// runs and what it printed last once it stopped.
func (u *window) consoleWell(gtx C, v backend.Service) error {
	size := gtx.Constraints.Max
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusLG)).Push(gtx.Ops).Pop()
	// A terminal painted the island's own color would leave no well to see:
	// it takes the theme's.
	fill := u.terms.backgroundOf(v.Terminal)
	if fill.A == 0 || fill == u.theme.Sidebar {
		fill = u.theme.Background
	}
	paint.Fill(gtx.Ops, fill)
	// With the terminal's own padding, its text starts consolePadX in.
	lead := image.Pt(consoleLead(gtx, u.terms.unzoomed), gtx.Dp(consolePadX)-u.terms.unzoomed.Dp(terminalPadding.Top))
	term := gtx
	term.Constraints = layout.Exact(size.Sub(lead))
	offset := op.Offset(lead).Push(gtx.Ops)
	err := u.consoleTerminal(term, v)
	offset.Pop()
	if !serviceUp(v) && v.StoppedAt == 0 {
		line := u.theme.Grounded(fill).Text(ui.TextXS, i18n.T("sidebar.services.console.waiting")).Muted()
		layout.UniformInset(consolePadX).Layout(gtx, line.Layout)
	}
	return err
}

func (u *window) consoleClicks(gtx C, v backend.Service) {
	c := &u.console
	op := serviceNone
	switch {
	case c.start.Clicked(gtx):
		op = serviceStart
	case c.stop.Clicked(gtx):
		op = serviceStop
	case c.restart.Clicked(gtx):
		op = serviceRestart
	case c.force.Clicked(gtx):
		op = serviceForceStop
	case c.edit.Clicked(gtx):
		op = serviceEdit
	case c.address.Clicked(gtx):
		u.settings.openExternal(v.URL)
	}
	u.applyService(serviceRequest{op: op, id: v.ID})
}

func (u *window) consoleTerminal(gtx C, v backend.Service) error {
	id := v.Terminal
	c := &u.console
	if serviceUp(v) {
		if c.run(v.ID) != v.StartedAt {
			u.terms.drop(id)
			c.setRun(v.ID, v.StartedAt)
		}
		u.terms.onScreen(id)
		t, err := u.terms.showLiveService(u.ctx, gtx, id)
		if err != nil {
			return err
		}
		t.readOnly.Store(false)
		return u.layoutConsole(gtx, t)
	}
	u.terms.onScreen()
	if v.StoppedAt == 0 {
		return nil
	}
	if !u.terms.has(id) || c.run(v.ID) != v.StartedAt {
		tail, ok := c.tail(v)
		if !ok {
			go u.fetchTail(v)
			return nil
		}
		u.terms.drop(id)
		if _, err := u.terms.showStoppedService(gtx, id, tail); err != nil {
			return err
		}
		c.setRun(v.ID, v.StartedAt)
	}
	u.terms.mu.Lock()
	t := u.terms.byID[id]
	u.terms.mu.Unlock()
	if t == nil {
		return nil
	}
	t.readOnly.Store(true)
	return u.layoutConsole(gtx, t)
}

func (u *window) layoutConsole(gtx C, t *termView) error {
	err := u.terms.layout(gtx, t, u.terminalTakesKeys(gtx))
	if errors.Is(err, gioterm.ErrClosed) {
		gtx.Execute(op.InvalidateCmd{})
		return nil
	}
	return err
}

func (c *serviceConsole) run(id string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runs[id]
}

func (c *serviceConsole) setRun(id string, startedAt int64) {
	c.mu.Lock()
	c.runs[id] = startedAt
	c.mu.Unlock()
}

// tail is the output fetched for v's last run, once it arrived.
func (c *serviceConsole) tail(v backend.Service) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.tails[v.ID]
	return t.data, t.loaded && t.stoppedAt == v.StoppedAt
}

// fetchTail reads what v's last run printed, once per run.
func (u *window) fetchTail(v backend.Service) {
	c := &u.console
	c.mu.Lock()
	if t, ok := c.tails[v.ID]; ok && t.stoppedAt == v.StoppedAt {
		c.mu.Unlock()
		return
	}
	c.tails[v.ID] = consoleTail{stoppedAt: v.StoppedAt}
	c.mu.Unlock()
	data, err := u.client.For(v.ID).ServiceOutput(u.ctx, v.ID)
	if err != nil {
		u.logErr("service output", err)
	}
	c.mu.Lock()
	c.tails[v.ID] = consoleTail{stoppedAt: v.StoppedAt, data: data, loaded: true}
	c.mu.Unlock()
	u.model.invalidate()
}

// consoleLead is what sets the console's terminal in from its well.
func consoleLead(gtx C, unzoomed unit.Metric) int {
	return gtx.Dp(consolePadX) - unzoomed.Dp(terminalPadding.Left)
}

// consolePadX is how far into the well the console's text starts, on the
// column of the name over it.
var consolePadX = ui.Space(2)

// consoleBar is the head over a service's output: its name and state over its
// command, then the buttons its state offers. The buttons keep their room.
func (u *window) consoleBar(gtx C, th *ui.Theme, v backend.Service) D {
	c := &u.console
	children := []layout.FlexChild{
		layout.Flexed(1, func(gtx C) D { return u.consoleHeading(gtx, th, v) }),
	}
	var buttons []ui.ButtonStyle
	add := func(click *ui.Clickable, text string, variant ui.Variant, tip *ui.Tooltip, hint string) {
		b := th.Button(click, text)
		b.Variant, b.Size = variant, ui.SizeSM
		buttons = append(buttons, b)
		children = append(children, ui.Gap(1), layout.Rigid(func(gtx C) D {
			if tip == nil {
				return b.Layout(gtx)
			}
			return th.Tooltip(&u.root, tip, hint).Layout(gtx, b.Layout)
		}))
	}
	button := func(click *ui.Clickable, key string, variant ui.Variant) {
		add(click, i18n.T(key), variant, nil, "")
	}
	// room is what the name and the other buttons leave the address.
	room := 0
	if v.State == api.ServiceRunning && v.URL != "" {
		b := th.Button(&c.address, serviceAddress(v.URL))
		b.Variant, b.Size, b.Icon = ui.VariantSecondary, ui.SizeSM, icServiceOpen
		children = append(children, ui.Gap(1), layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = max(room, 0)
			return fittedButton(gtx, th, &u.root, &c.addressTip, b, "")
		}))
	}
	button(&c.edit, "sidebar.services.editShort", ui.VariantGhost)
	switch v.State {
	case api.ServiceRunning:
		button(&c.restart, "sidebar.services.restart", ui.VariantGhost)
		add(&c.stop, i18n.T("sidebar.services.stop"), ui.VariantGhost, &c.stopTip, i18n.T("sidebar.services.console.ctrlC"))
	case api.ServiceStopping:
		button(&c.force, "sidebar.services.forceStop", ui.VariantDestructiveGhost)
	default:
		button(&c.start, "sidebar.services.start", ui.VariantSecondary)
	}
	inset := layout.Inset{Left: ui.Space(2) + consolePadX, Right: ui.Space(2)}
	return inset.Layout(gtx, func(gtx C) D {
		room = gtx.Constraints.Max.X - naturalWidth(gtx, consoleName(th, v).Layout) - consoleDotRoom(gtx) - gtx.Dp(ui.Space(1))
		for _, b := range buttons {
			// Measured only: a live button would take its events here.
			b.Disabled = true
			room -= naturalWidth(gtx, b.Layout) + gtx.Dp(ui.Space(1))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func consoleName(th *ui.Theme, v backend.Service) ui.LabelStyle {
	return th.Text(ui.TextSM, v.Name).Weight(font.SemiBold).Truncated()
}

// consoleDotRoom is the state's dot and the gaps around it after the name,
// which keep their room: the buttons would be drawn over it.
func consoleDotRoom(gtx C) int {
	return gtx.Dp(ui.Space(2)) + gtx.Dp(ui.StatusDotBox) + gtx.Dp(ui.Space(1))
}

// consoleHeading is the head's words. The state's give way first, then the
// command and the name are cut.
func (u *window) consoleHeading(gtx C, th *ui.Theme, v backend.Service) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-consoleDotRoom(gtx), 0)
					return consoleName(th, v).Layout(gtx)
				}),
				ui.Gap(1),
				layout.Flexed(1, func(gtx C) D { return consolePill(gtx, th, v) }),
			)
		}),
		ui.VGap(0.5),
		layout.Rigid(func(gtx C) D {
			command := th.Text(ui.TextXS, v.Command).Mono().Muted().Truncated()
			tip := ""
			if textWidth(gtx, command) > gtx.Constraints.Max.X {
				tip = v.Command
			}
			return th.Tooltip(&u.root, &u.console.commandTip, tip).Layout(gtx, command.Layout)
		}),
	)
}

// consolePill is a service's state on its head: the dot, and the words where
// they fit.
func consolePill(gtx C, th *ui.Theme, v backend.Service) D {
	text := consoleStateText(v, gtx.Now)
	l := th.Text(ui.TextXS, text).Muted()
	switch v.State {
	case api.ServiceRunning:
		l.Color = th.TonePass
		elapsed := gtx.Now.Sub(time.UnixMilli(v.StartedAt))
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(nextAgeChange(elapsed))})
	case api.ServiceStopping:
		l.Color = th.ToneWait
	case api.ServiceFailed:
		l.Color = th.Destructive
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			macro := op.Record(gtx.Ops)
			var d D
			if v.State == api.ServiceRunning {
				d = th.BeatingDot(gtx, th.TonePass)
			} else {
				d = stateDot(gtx, th, v.State)
			}
			dot := macro.Stop()
			// The words can be left out: the dot says the state on its own.
			area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
			semantic.DescriptionOp(text).Add(gtx.Ops)
			area.Pop()
			// Outside the area, which would cut the running dot's beat.
			dot.Add(gtx.Ops)
			return d
		}),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D {
			if textWidth(gtx, l) > gtx.Constraints.Max.X {
				return D{}
			}
			return l.Layout(gtx)
		}),
	)
}

// consoleStateText is the console head's state: how long it has run, when it
// stopped, or the code it failed with.
func consoleStateText(v backend.Service, now time.Time) string {
	switch v.State {
	case api.ServiceRunning:
		return i18n.T("sidebar.services.console.running", i18n.Args{"age": formatAge(now.Sub(time.UnixMilli(v.StartedAt)))})
	case api.ServiceStopping:
		return i18n.T("sidebar.services.stopping")
	case api.ServiceFailed:
		if v.ExitCode != nil {
			return i18n.T("sidebar.services.console.failedCode", i18n.Args{"code": *v.ExitCode})
		}
		return i18n.T("sidebar.services.failed")
	}
	if v.StoppedAt == 0 {
		return i18n.T("sidebar.services.console.never")
	}
	return i18n.T("sidebar.services.console.stoppedAt", i18n.Args{"time": time.UnixMilli(v.StoppedAt).Format("15:04")})
}
