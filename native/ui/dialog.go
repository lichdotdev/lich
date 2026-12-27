package ui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// The classes of shadcn's DialogOverlay and DialogContent.
const (
	dialogExit       = 100 * time.Millisecond // duration-100
	dialogRadius     = RadiusXL
	dialogPad        = unit.Dp(24)
	dialogScrim      = 0.65
	dialogScrimLight = 0.1 // bg-black/10
)

// scrimAlpha is bg-black/<opacity> as Gio draws it. The scrim covers whatever
// the window holds, not a known surface, so it cannot be composited with
// Theme.Over and stays translucent. A browser blends in sRGB, scaling every
// channel of what is under the scrim by 1-opacity; Gio blends in linear light,
// where the same scaling takes black at 1-(1-opacity)^2.4 (sRGB's gamma),
// exact everywhere but the near-black linear toe of the curve.
func scrimAlpha(opacity float64) float32 { return float32(1 - math.Pow(1-opacity, 2.4)) }

var black = color.NRGBA{A: 0xff}

// Dialog widths: sm:max-w-md, the DialogContent default, and the
// sm:max-w-xl ConfirmDialog widens it to.
const (
	DialogWidthMD unit.Dp = 448
	DialogWidthXL unit.Dp = 576
)

// DialogState is a dialog's widget state, owned by the caller like a
// Clickable. The open flag is not part of it: the caller owns that
// and passes it to every Layout.
type DialogState struct {
	close Clickable
	scrim popupBackdrop
	panel bool // the panel's event tag
	// head and tail are the event tags before and after the dialog's own
	// controls: the focus lands on one only by Tab leaving the dialog.
	head, tail bool
	shown      transition
	// popup is whether the last frame laid a menu or a dropdown panel out open
	// in the dialog: Escape is that one's first.
	popup bool
}

// DialogStyle draws shadcn's Dialog: a scrim over the whole window and a
// centered panel holding a header (title, description), an optional body and
// a right-aligned footer of actions, with the × in the top right corner.
// Body and Actions draw on the popover: build them with th.On(th.Popover).
type DialogStyle struct {
	State       *DialogState
	Open        bool
	Title       string
	Description string
	Body        layout.Widget   // optional
	Actions     []layout.Widget // the footer, left to right
	// Lead stands at the footer's start, apart from Actions: a destructive
	// action kept away from the one that resolves the dialog.
	Lead     layout.Widget
	MaxWidth unit.Dp
	// Scroll, when set, scrolls Body where the window is too low for the
	// panel, the header and the footer staying in view.
	Scroll *widget.List
	// HideClose drops the corner ×, showCloseButton={false}.
	HideClose bool
	// Held ignores Escape, the scrim and the ×: what the dialog started is
	// still running.
	Held bool
	// Raw, when set, is the whole panel: no padding, header or footer, no ×.
	// Top, when set, then places the panel that share of the window's height
	// from the top instead of centering it, and Scrim is its backdrop's
	// opacity (0 is the dialog's own bg-black/10). It is common/PickerDialog's
	// popup.
	Raw   layout.Widget
	Top   float32
	Scrim float64
	// Radius, when set, replaces the dialog's rounded-xl: the command palette
	// is an island, RadiusLG like the window's others.
	Radius unit.Dp
	// Root is the window's, for a dropdown or tooltip in the dialog: drawn
	// deferred, the dialog is no descendant of the Root's pointer area, so it
	// reports its presses to the Root itself. Escape closes such a popup before
	// the dialog.
	Root  *Root
	theme *Theme
}

// Dialog is a DialogStyle at the DialogContent default width.
func (th *Theme) Dialog(state *DialogState, open bool, title, description string) DialogStyle {
	return DialogStyle{State: state, Open: open, Title: title, Description: description, MaxWidth: DialogWidthMD, theme: th}
}

// Layout handles the dialog's input and defers its drawing above everything
// laid out in the frame; it occupies no space where it is called. Call it with
// the window's constraints and transform, and before the content under it, so
// it claims Escape ahead of any key filter there. Of dialogs stacked, the one
// laid out last is on top and alone reads Escape. It reports true when the
// user dismissed the dialog (Escape, a press on the scrim, the ×); the caller
// then closes it by passing Open false from the next frame on.
func (d DialogStyle) Layout(gtx C) (dismissed bool) {
	s := d.State
	dismissed = d.Open && s.dismissed(gtx, d.theme.Overlays) && !d.Held
	if d.Open && !dismissed {
		d.theme.Overlays.Hold(s)
		s.holdFocus(gtx, !d.HideClose && d.Raw == nil)
	}
	if s.shown.set(gtx, d.Open && !dismissed) && s.shown.open {
		gtx.Execute(key.FocusCmd{Tag: &s.panel})
	}
	amount, ok := s.shown.progress(gtx, s.transition())
	if !ok {
		return dismissed
	}
	d.theme.Overlays.count()
	macro := op.Record(gtx.Ops)
	d.overlay(gtx, amount)
	if d.Root != nil {
		d.Root.watchOverlay(gtx)
	}
	op.Defer(gtx.Ops, macro.Stop())
	return dismissed
}

// OverlayCount counts the dialogs and menus on screen, a fading dialog
// included, for what draws over the window and must step aside for them.
type OverlayCount struct {
	shown, last int
	// top and lastTop are what holds the keyboard over the rest, the one laid
	// out last: an open dialog, fading ones out, or a screen that called Hold.
	top, lastTop any
	boxes        []Cover
	// escape is set from the Escape press a popup or a dialog took until its
	// release.
	escape bool
}

// Frame closes a frame's count; call it once a frame, before the overlays.
func (c *OverlayCount) Frame() {
	c.last, c.shown, c.boxes = c.shown, 0, c.boxes[:0]
	c.lastTop, c.top = c.top, nil
}

// TakeHeldEscape takes the repeats of the Escape that closed a popup or a
// dialog while the key is held, so they do not reach what was under it; call
// it once a frame, before everything that reads Escape.
func (c *OverlayCount) TakeHeldEscape(gtx C) {
	const mods = key.ModCtrl | key.ModCommand | key.ModShift | key.ModAlt | key.ModSuper
	for c.escape {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape, Optional: mods})
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok {
			c.escape = ke.State == key.Press
		}
	}
}

// ReleaseEscape lets a held Escape go, for a window that lost the keyboard:
// the release goes to another one.
func (c *OverlayCount) ReleaseEscape() { c.escape = false }

// Took notes a key event read by what an Escape shuts or answers; a Theme with
// no count ignores it. What follows a press is taken at once: a reader under it would
// otherwise take the release in this same frame.
func (c *OverlayCount) Took(gtx C, ev event.Event) {
	if ke, ok := ev.(key.Event); ok && c != nil && ke.Name == key.NameEscape {
		c.escape = ke.State == key.Press
		c.TakeHeldEscape(gtx)
	}
}

// Settle asks for one more frame when this one shows fewer than the last did;
// call it once a frame, after the overlays. The focus leaves with a dialog as
// its last frame ends, and what was under it takes it back in the next.
func (c *OverlayCount) Settle(gtx C) {
	if c.shown < c.last {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// Boxes are where this frame's dialog panels landed, in window coordinates:
// what a native window over the window's content has to leave uncovered for
// them to show, as Root.Popups are for menus.
func (c *OverlayCount) Boxes() []Cover {
	if c == nil {
		return nil
	}
	return c.boxes
}

// Open is whether the last frame showed a dialog or a menu; a Theme with no
// count shows none.
func (c *OverlayCount) Open() bool { return c != nil && c.last > 0 }

// Shown is how many dialogs and menus the last frame showed, one over another.
func (c *OverlayCount) Shown() int { return c.last }

// Modal is whether a dialog is open, or a screen holds the keyboard as one:
// nothing under it may take it. The last frame counts too, for what is laid
// out before the dialog's turn.
func (c *OverlayCount) Modal() bool { return c != nil && (c.top != nil || c.lastTop != nil) }

// Hold marks tag as holding the keyboard over what was laid out before it;
// call it every frame tag does, in draw order.
func (c *OverlayCount) Hold(tag any) {
	if c != nil {
		c.top = tag
	}
}

// OnTop is whether nothing was over tag in the last frame: Escape, and any key
// that answers it, is tag's alone only then.
func (c *OverlayCount) OnTop(tag any) bool { return c == nil || c.lastTop == nil || c.lastTop == tag }

// count is one overlay on screen; a Theme with no count ignores it.
func (c *OverlayCount) count() {
	if c != nil {
		c.shown++
	}
}

// Animating reports whether the dialog is on screen or still fading out: a
// caller that skips a shut dialog must keep laying it out while this is true,
// or its close transition is cut. It is false for one that never opened.
func (s *DialogState) Animating(gtx C) bool {
	return s.shown.drawing(gtx, s.transition())
}

func (s *DialogState) dismissed(gtx C, overlays *OverlayCount) bool {
	dismissed := s.close.Clicked(gtx)
	// The press only: the release of an Escape that closed a popup inside
	// the dialog arrives a frame later, with the popup already gone.
	for !s.popup && overlays.OnTop(s) {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		overlays.Took(gtx, ev)
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			dismissed = true
		}
	}
	if s.scrim.pressed(gtx) {
		dismissed = true
	}
	// The release with the press, for the reason popupBackdrop.pressed does.
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: &s.panel}, key.FocusFilter{Target: &s.head}, key.FocusFilter{Target: &s.tail},
			pointer.Filter{Target: &s.panel, Kinds: pointer.Press | pointer.Release}); !ok {
			break
		}
	}
	return dismissed
}

// tabStop is a focusable tag that takes no press: in the panel's own area,
// the one laid last would take them from the controls.
func tabStop(gtx C, tag event.Tag) {
	defer clip.Rect{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

// holdFocus keeps the keyboard in the open dialog: Tab past either end goes
// round, and a focus that fell nowhere (a control gone, a menu shut) returns,
// so the next Tab does not start at the top of the window. Every open dialog
// asks; the top one, laid last, wins because it asks after reading its own
// events, which has Gio defer the grab past the dialog laid after it.
func (s *DialogState) holdFocus(gtx C, closable bool) {
	switch {
	case gtx.Focused(nil), gtx.Focused(&s.tail):
		gtx.Execute(key.FocusCmd{Tag: &s.panel})
	case gtx.Focused(&s.head):
		// Back from the first control is the last one: the ×.
		var last event.Tag = &s.panel
		if closable {
			last = &s.close.Clickable
		}
		gtx.Execute(key.FocusCmd{Tag: last})
	}
}

func (d DialogStyle) overlay(gtx C, amount float32) {
	if amount < 1 {
		defer paint.PushOpacity(gtx.Ops, amount).Pop()
	}
	window := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, Alpha(black, scrimAlpha(d.scrim())), clip.Rect{Max: window}.Op())
	d.State.scrim.layout(gtx, window)

	panelGtx := gtx
	width := min(gtx.Dp(d.MaxWidth), window.X-gtx.Dp(Space(8)))
	height := window.Y
	if d.Scroll != nil {
		height -= gtx.Dp(Space(8))
	}
	panelGtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	macro := op.Record(gtx.Ops)
	before := 0
	if d.Root != nil {
		before = d.Root.menus
	}
	size := d.panel(panelGtx).Size
	d.State.popup = d.Root != nil && d.Root.menus > before
	panel := macro.Stop()

	origin := window.Sub(size).Div(2)
	if d.Raw != nil && d.Top > 0 {
		origin.Y = int(d.Top * float32(window.Y))
	}
	center := f32.Pt(float32(origin.X+size.X/2), float32(origin.Y+size.Y/2))
	zoom := surfaceZoomFrom + (1-surfaceZoomFrom)*amount
	if c := d.theme.Overlays; c != nil {
		half := f32.Pt(float32(size.X), float32(size.Y)).Mul(zoom / 2)
		box := image.Rectangle{Min: center.Sub(half).Round(), Max: center.Add(half).Round()}
		c.boxes = append(c.boxes, Cover{Box: box, Radius: int(zoom * float32(gtx.Dp(d.radius()))), Ring: gtx.Dp(1)})
	}
	defer op.Affine(f32.Affine2D{}.Scale(center, f32.Pt(zoom, zoom))).Push(gtx.Ops).Pop()
	defer op.Offset(origin).Push(gtx.Ops).Pop()
	panel.Add(gtx.Ops)
}

// panel draws the ring, the surface and the content at the origin. The ring
// sits over the scrim, composited as if the window under it were the
// surface the dialog was laid out on.
func (d DialogStyle) panel(gtx C) D {
	ring := d.theme.On(d.theme.Over(Alpha(black, float32(d.scrim())))).FloatEdge()
	if isLight(d.theme) {
		// The edge sits on the white panel's rim, not on the scrim.
		ring = d.theme.On(d.theme.Popover).FloatEdge()
	}
	d.theme = d.theme.On(d.theme.Popover)
	macro := op.Record(gtx.Ops)
	content := d.content(gtx)
	call := macro.Stop()
	size := content.Size

	radius := gtx.Dp(d.radius())
	ElevationHigh.Paint(gtx, d.theme, size, radius)
	ringWidth := gtx.Dp(1)
	outer := clip.UniformRRect(image.Rectangle{Min: image.Pt(-ringWidth, -ringWidth), Max: size.Add(image.Pt(ringWidth, ringWidth))}, radius+ringWidth)
	paint.FillShape(gtx.Ops, ring, outer.Op(gtx.Ops))
	surface := clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops)
	paint.ColorOp{Color: d.theme.Popover}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	tabStop(gtx, &d.State.head)
	event.Op(gtx.Ops, &d.State.panel)
	call.Add(gtx.Ops)
	if !d.HideClose && d.Raw == nil {
		d.closeButton(gtx, size.X)
	}
	tabStop(gtx, &d.State.tail)
	surface.Pop()
	return content
}

// transition is how long the dialog's motion runs: surfaceEnter opening,
// dialogExit shutting.
func (s *DialogState) transition() time.Duration {
	if s.shown.open {
		return surfaceEnter
	}
	return dialogExit
}

func (d DialogStyle) radius() unit.Dp {
	if d.Radius > 0 {
		return d.Radius
	}
	return dialogRadius
}

// scrim is the backdrop's opacity: Scrim, else the dialog's, lighter on a
// light theme.
func (d DialogStyle) scrim() float64 {
	if d.Scrim > 0 {
		return d.Scrim
	}
	if isLight(d.theme) {
		return dialogScrimLight
	}
	return dialogScrim
}

// content is the grid of DialogContent: p-6 gap-4 over header, body, footer.
func (d DialogStyle) content(gtx C) D {
	if d.Raw != nil {
		return d.Raw(gtx)
	}
	children := []layout.FlexChild{layout.Rigid(d.header)}
	switch {
	case d.Body != nil && d.Scroll != nil:
		// Flexed is laid out last, in what the footer leaves.
		children = append(children, VGap(4), layout.Flexed(1, d.scrolledBody))
	case d.Body != nil:
		children = append(children, VGap(4), layout.Rigid(d.Body))
	}
	if len(d.Actions) > 0 {
		children = append(children, VGap(4), layout.Rigid(d.footer))
	}
	return layout.UniformInset(dialogPad).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// scrolledBody is Body in Scroll. The list reaches a Space(1) around it, so a
// field's focus ring is not cut, and further on the right, where the bar stands
// centred in the panel's padding.
func (d DialogStyle) scrolledBody(gtx C) D {
	gtx.Constraints.Min.Y = 0
	ring, margin := Space(1), (dialogPad+ThinScrollbarWidth)/2
	return layout.Inset{Top: -ring, Bottom: -ring, Left: -ring, Right: -margin}.Layout(gtx, func(gtx C) D {
		d.Scroll.Axis = layout.Vertical
		return d.theme.ThinScrollArea(d.Scroll).Layout(gtx, 1, func(gtx C, _ int) D {
			return layout.Inset{Top: ring, Bottom: ring, Left: ring, Right: margin}.Layout(gtx, d.Body)
		})
	})
}

// header is DialogHeader (flex-col gap-1) over DialogTitle (leading-none
// semibold) and DialogDescription (text-xs text-muted-foreground); both
// wrap, and a dialog with no description is its title alone.
func (d DialogStyle) header(gtx C) D {
	title := d.theme.Text(TextSM, d.Title).Weight(font.SemiBold).Leading(TextSM)
	description := d.theme.Text(TextXS, d.Description).Muted()
	title.MaxLines, description.MaxLines = 0, 0
	if d.Description == "" {
		return title.Layout(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(title.Layout),
		VGap(1),
		layout.Rigid(description.Layout),
	)
}

// footer is DialogFooter at sm and up: flex-row justify-end gap-2.
func (d DialogStyle) footer(gtx C) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	children := make([]layout.FlexChild, 0, 2*len(d.Actions)+2)
	if d.Lead != nil {
		children = append(children, layout.Rigid(d.Lead), layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 0)} }))
	}
	for i, action := range d.Actions {
		if i > 0 {
			children = append(children, Gap(2))
		}
		children = append(children, layout.Rigid(action))
	}
	return layout.Flex{Spacing: layout.SpaceStart}.Layout(gtx, children...)
}

// closeButton is the ghost icon-xs × at the top right, the × of every
// floating surface, centred on the title's line.
func (d DialogStyle) closeButton(gtx C, panelWidth int) {
	b := d.theme.Button(&d.State.close, "")
	b.Icon, b.Variant, b.Size = icons.Lucide("x"), VariantGhost, SizeIconXS
	inset := gtx.Dp(dialogPad) - (gtx.Dp(buttonSizes[SizeIconXS].height)-gtx.Sp(TextSM))/2
	defer op.Offset(image.Pt(panelWidth-inset-gtx.Dp(buttonSizes[SizeIconXS].height), inset)).Push(gtx.Ops).Pop()
	gtx.Constraints.Min = image.Point{}
	b.Layout(gtx)
}
