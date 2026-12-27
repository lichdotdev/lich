package ui

import (
	"cmp"
	"image"
	"image/color"
	"math"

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

// The geometry of shadcn's input: h-9, px-2.5, py-1, and the pl-8 + left-2.5
// of an icon tucked into the field.
var (
	inputHeight        = Space(8)
	inputPadX          = Space(2.5)
	inputPadY          = Space(1)
	inputLeadingPadX   = Space(8)
	inputLeadingIconX  = Space(2.5)
	inputLeadingIconSz = Space(4)
	inputBorderWidth   = unit.Dp(1)
	inputRingWidth     = unit.Dp(3) // ring-3
	// The clear button sits like an InputGroup inline-end addon holding an
	// icon-xs button: pr-2 -mr-1 from the edge, the control's pr-1.5 beside it.
	inputClearInset    = inputGroupAddonPad - inputGroupButtonPull
	inputClearPadRight = inputClearInset + buttonSizes[SizeIconXS].height + inputGroupControlNear
	inputClearIcon     = icons.Lucide("x")
	// inputTrailingInset is the Trailing widget's room from the right edge.
	inputTrailingInset = Space(2)
)

// The dark-mode alphas of shadcn's input: dark:bg-input/30, focus-visible:ring-ring/50,
// dark:aria-invalid:border-destructive/50 and ring-destructive/40.
const (
	inputFillAlpha          = 0.3
	inputFocusRingAlpha     = 0.5
	inputInvalidBorderAlpha = 0.5
	inputInvalidRingAlpha   = 0.4
	// inputSelectionAlpha is the selection highlight: primary at 25%.
	inputSelectionAlpha = 0.25
)

// inputState is what the aria and :focus-visible classes of an input select on.
type inputState struct {
	focused, invalid, disabled, bare bool
	// steady keeps the frame as it is unfocused: the caret says where the
	// keyboard is.
	steady bool
	// radius is the frame's corner, RadiusLG when 0.
	radius unit.Dp
}

// inputPaint is the box's three layers, opaque, or transparent where a layer
// is not drawn.
type inputPaint struct{ fill, border, ring color.NRGBA }

// inputFill is the input color washed over the surface. The fill runs under
// the border (background-clip is border-box), so the border lands on it. A
// translucent input is the edge's color, far stronger than a fill: it washes by
// half as much, which in the bundled themes is Raised.
func inputFill(th *Theme) color.NRGBA {
	in := th.Palette.Input
	if in.A < 255 {
		return th.Over(Alpha(in, inputFillAlpha/2))
	}
	return th.Over(Alpha(in, inputFillAlpha))
}

// InputFill is the opaque fill an input or a textarea paints on th's surface,
// for what is drawn inside one and tints its own ground from it.
func (th *Theme) InputFill() color.NRGBA { return inputFill(th) }

// inputPaintFor resolves the box colors of a state. An invalid field keeps its
// destructive border while focused: aria-invalid sits after focus-visible in
// the class list, which is how shadcn means it to win. The ring is a
// box-shadow, so it lands on the surface, not on the fill.
func inputPaintFor(th *Theme, st inputState, borderless bool) inputPaint {
	if st.bare {
		return inputPaint{}
	}
	p := th.Palette
	fill := inputFill(th)
	box := th.On(fill)
	c := inputPaint{fill: fill, border: box.Over(p.Input)}
	switch {
	case st.invalid:
		c.border, c.ring = box.Over(Alpha(p.Destructive, inputInvalidBorderAlpha)), th.Over(Alpha(p.Destructive, inputInvalidRingAlpha))
	case st.focused && !st.steady:
		c.border, c.ring = p.Ring, th.Over(Alpha(p.Ring, inputFocusRingAlpha))
	}
	if borderless {
		c.border = color.NRGBA{}
		if !st.invalid {
			c.ring = color.NRGBA{}
		}
	}
	if st.disabled {
		c = inputPaint{th.fade(c.fill), th.fade(c.border), th.fade(c.ring)}
	}
	return c
}

// InputStyle draws shadcn's Input around a caller-owned Editor. It is one
// line (Layout sets Editor.SingleLine), fills the maximum width unless Width
// says otherwise, and draws its focus ring outside its bounds like a
// box-shadow does, so the parent must leave room for the 3px.
type InputStyle struct {
	Editor      *widget.Editor
	Placeholder string
	// Leading is an icon inside the left edge, like common/SearchInput.
	Leading     *icons.Icon
	LeadingSize unit.Dp // 0 is size-4
	// TextLeft is where the text starts beside Leading, 0 for pl-8: for a
	// field that lines up with the labels of the rows under it.
	TextLeft unit.Dp
	Height   unit.Dp // 0 is h-8; the dense fields are Space(7) and Space(8)
	Width    unit.Dp // 0 is w-full
	TextSize unit.Sp // 0 is text-sm; the dense fields use TextXS
	Mono     bool
	// Borderless is border-0 focus-visible:ring-0, for a field that sits in a
	// panel that is already a box.
	Borderless bool
	// Bare draws no box at all, neither fill, border nor ring: the text
	// field of common/PickerDialog, which is a row of its panel.
	Bare bool
	// Clear, when set, is a ghost X at the right edge while the field has
	// text: pressing it empties the field, as an undo step, and leaves the
	// focus in it.
	Clear *Clickable
	// Trailing, when set, is drawn at the right edge while the field is
	// empty, the placeholder kept clear of it: the key cap of a field a
	// shortcut focuses. It yields to the placeholder, drawing nothing where
	// both do not fit whole.
	Trailing layout.Widget
	Disabled bool
	Invalid  bool
	theme    *Theme
}

// Input is a default input over editor.
func (th *Theme) Input(editor *widget.Editor, placeholder string) InputStyle {
	return InputStyle{Editor: editor, Placeholder: placeholder, theme: th}
}

func (s InputStyle) Layout(gtx C) D {
	if s.Disabled {
		gtx = gtx.Disabled()
	}
	s.Editor.SingleLine = true
	height := s.Height
	if height == 0 {
		height = inputHeight
	}
	gtx.Constraints.Max.X = inputWidth(gtx, s.Width)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	h := gtx.Dp(height)
	left := inputPadX
	if s.Leading != nil {
		left = cmp.Or(s.TextLeft, inputLeadingPadX)
	}
	if s.Clear != nil && s.Clear.Clicked(gtx) {
		clearEditor(gtx, s.Editor)
	}
	showClear := s.Clear != nil && s.Editor.Len() > 0
	field := s.field(left)
	if showClear {
		field.padRight = inputClearPadRight
	}
	trailing, tsize := s.trailing(gtx, field)
	if trailing != nil {
		field.padRight = gtx.Metric.PxToDp(tsize.X) + inputTrailingInset + inputGroupControlNear
	}
	st := inputState{invalid: s.Invalid, disabled: s.Disabled, bare: s.Bare}
	return inputFrame(gtx, s.theme, s.Editor, st, s.Borderless, func(gtx C) D {
		d := field.layout(gtx, h)
		s.layoutLeading(gtx, h)
		if showClear {
			s.layoutClear(gtx, h)
		}
		if trailing != nil {
			off := op.Offset(image.Pt(gtx.Constraints.Max.X-gtx.Dp(inputTrailingInset)-tsize.X, (h-tsize.Y)/2)).Push(gtx.Ops)
			trailing.Add(gtx.Ops)
			off.Pop()
		}
		return d
	})
}

// trailing is the Trailing widget recorded and its size, nil while the field
// has text or where the placeholder and it do not fit whole.
func (s InputStyle) trailing(gtx C, field inputText) (*op.CallOp, image.Point) {
	if s.Trailing == nil || s.Editor.Len() > 0 {
		return nil, image.Point{}
	}
	tg := gtx
	tg.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	d := s.Trailing(tg)
	call := macro.Stop()
	room := gtx.Constraints.Max.X - gtx.Dp(field.padLeft) - d.Size.X - gtx.Dp(inputTrailingInset+inputGroupControlNear)
	if field.hintWidth(gtx) > room {
		return nil, image.Point{}
	}
	return &call, d.Size
}

// clearEditor empties editor the way select-all and Backspace would. The
// field's owner reads the text before the field is drawn, so the next frame
// is the one that sees it empty.
func clearEditor(gtx C, editor *widget.Editor) {
	editor.SetCaret(editor.Len(), 0)
	editor.Delete(1)
	gtx.Execute(key.FocusCmd{Tag: editor})
	gtx.Execute(op.InvalidateCmd{})
}

func (s InputStyle) layoutClear(gtx C, h int) {
	inner := s.theme.On(inputPaintFor(s.theme, inputState{disabled: s.Disabled}, s.Borderless).fill)
	b := inner.Button(s.Clear, "")
	b.Icon, b.Variant, b.Size, b.Disabled = inputClearIcon, VariantGhost, SizeIconXS, s.Disabled
	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	d := b.Layout(gtx)
	call := macro.Stop()
	defer op.Offset(image.Pt(gtx.Constraints.Max.X-gtx.Dp(inputClearInset)-d.Size.X, (h-d.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (s InputStyle) field(left unit.Dp) inputText {
	f := inputText{theme: s.theme, editor: s.Editor, placeholder: s.Placeholder, size: s.TextSize,
		font: font.Font{Typeface: s.theme.Sans}, padLeft: left, padRight: inputPadX, padY: inputPadY, single: true}
	if s.Mono {
		f.font.Typeface = s.theme.Mono
	}
	if f.size == 0 {
		f.size = TextSM
	}
	return f
}

func (s InputStyle) layoutLeading(gtx C, h int) {
	if s.Leading == nil {
		return
	}
	size := s.LeadingSize
	if size == 0 {
		size = inputLeadingIconSz
	}
	col := s.theme.MutedForeground
	if s.Disabled {
		col = s.theme.fade(col)
	}
	px := gtx.Dp(size)
	defer op.Offset(image.Pt(gtx.Dp(inputLeadingIconX), (h-px)/2)).Push(gtx.Ops).Pop()
	s.Leading.Layout(gtx, size, col)
}

// inputWidth is w-full, or the fixed width of a w-* class when it fits.
func inputWidth(gtx C, width unit.Dp) int {
	if width == 0 {
		return gtx.Constraints.Max.X
	}
	return min(gtx.Dp(width), gtx.Constraints.Max.X)
}

// inputText is the editor and its placeholder inside a frame's padding.
type inputText struct {
	theme                   *Theme
	editor                  *widget.Editor
	placeholder             string
	font                    font.Font
	size                    unit.Sp
	padLeft, padRight, padY unit.Dp
	single                  bool
	// minHeight is the frame's floor (min-h-16) for a field that grows.
	minHeight unit.Dp
	// leading is the line height, the Tailwind one for size when 0.
	leading unit.Sp
}

// lineHeight is the line height of the text, and whether it has one.
func (f inputText) lineHeight() (unit.Sp, bool) {
	if f.leading > 0 {
		return f.leading, true
	}
	leading, ok := tailwindLeading[f.size]
	return leading, ok
}

// layout draws the text and returns the frame's size. A single-line field is
// exactly height tall with its line centered; a growing one is as tall as its
// text plus padding, between minHeight and the maximum constraint.
func (f inputText) layout(gtx C, height int) D {
	width := gtx.Constraints.Max.X
	left, right, padY := gtx.Dp(f.padLeft), gtx.Dp(f.padRight), gtx.Dp(f.padY)
	inner := image.Pt(max(width-left-right, 0), 0)
	padTop, padBottom := padY, padY
	oneLine := 0
	if !f.single {
		// The leading Gio leaves off the first and last lines rides on the
		// padding, so the text box is lines × line-height.
		leading := f.missingLeading(gtx)
		padTop += leading / 2
		padBottom += leading - leading/2
		if lineHeight, ok := f.lineHeight(); ok {
			// An empty editor is shorter than one with a line in it.
			oneLine = gtx.Sp(lineHeight) - leading
		}
	}
	padding := padTop + padBottom
	growMin, growMax := max(gtx.Dp(f.minHeight)-padding, oneLine), max(gtx.Constraints.Max.Y-padding, 0)
	gtx.Constraints.Min = image.Pt(inner.X, 0)
	gtx.Constraints.Max = image.Pt(inner.X, growMax)
	if f.single {
		gtx.Constraints.Max.Y = max(height-padding, 0)
	} else {
		gtx.Constraints.Min.Y = growMin
	}
	macro := op.Record(gtx.Ops)
	d := f.layoutEditor(gtx)
	call := macro.Stop()
	h, y := height, padTop
	if f.single {
		y = (height - d.Size.Y) / 2
	} else {
		h = d.Size.Y + padding
	}
	defer op.Offset(image.Pt(left, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return D{Size: image.Pt(width, h)}
}

// missingLeading is the px Gio's text leaves off a block's first and last
// lines together: it spaces lines at the line height but sizes a line alone
// to its glyphs. 0 for a size the leading table does not hold.
func (f inputText) missingLeading(gtx C) int {
	leading, ok := f.lineHeight()
	if !ok {
		return 0
	}
	macro := op.Record(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(math.MaxInt32, math.MaxInt32)}
	line := widget.Label{MaxLines: 1, LineHeight: leading, LineHeightScale: 1}.Layout(gtx, f.theme.Shaper, f.font, f.size, "Mg", op.CallOp{})
	macro.Stop()
	return max(gtx.Sp(leading)-line.Size.Y, 0)
}

// hintWidth is the placeholder's width on one line, untruncated.
func (f inputText) hintWidth(gtx C) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	macro := op.Record(gtx.Ops)
	d := widget.Label{MaxLines: 1}.Layout(gtx, f.theme.Shaper, f.font, f.size, f.placeholder, op.CallOp{})
	macro.Stop()
	return d.Size.X
}

// layoutEditor is material.EditorStyle's recipe: the placeholder is measured
// first so the editor is at least as wide and tall as it, then drawn where an
// empty editor's text would be.
func (f inputText) layoutEditor(gtx C) D {
	th := f.theme
	p := th.Palette
	// The highlight lands on the fill, under the glyphs.
	text, hint, selection := p.Foreground, p.MutedForeground, th.On(inputFill(th)).Over(Alpha(p.Primary, inputSelectionAlpha))
	if !gtx.Enabled() {
		text, hint, selection = th.fade(text), th.fade(hint), th.fade(selection)
	}
	textMat, hintMat, selMat := inputMaterial(gtx, text), inputMaterial(gtx, hint), inputMaterial(gtx, selection)
	maxLines := 0
	if f.single {
		maxLines = 1
	}
	hintLabel := widget.Label{MaxLines: maxLines, Truncator: "…"}
	if leading, ok := f.lineHeight(); ok {
		// Gio scales an explicit LineHeight by 1.2 unless told otherwise.
		hintLabel.LineHeight, hintLabel.LineHeightScale = leading, 1
		f.editor.LineHeight, f.editor.LineHeightScale = leading, 1
	}
	hintMacro := op.Record(gtx.Ops)
	hd := hintLabel.Layout(gtx, f.theme.Shaper, f.font, f.size, f.placeholder, hintMat)
	hintCall := hintMacro.Stop()
	gtx.Constraints.Min.Y = max(gtx.Constraints.Min.Y, hd.Size.Y)
	d := f.editor.Layout(gtx, f.theme.Shaper, f.font, f.size, textMat, selMat)
	if f.editor.Len() == 0 {
		hintCall.Add(gtx.Ops)
	}
	return d
}

func inputMaterial(gtx C, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	return m.Stop()
}

// inputFrame draws the box around content: the focus ring outside it, the
// translucent fill, and the 1px border over the fill. Pressing anywhere in it,
// padding included, focuses the editor, as a click on an <input> does.
func inputFrame(gtx C, th *Theme, editor *widget.Editor, st inputState, borderless bool, content layout.Widget) D {
	macro := op.Record(gtx.Ops)
	d := content(gtx)
	call := macro.Stop()
	// Read after the editor ran: a focus change reaches it as an event of this
	// frame, and the ring must not trail the caret by one.
	st.focused = gtx.Focused(editor)
	col := inputPaintFor(th, st, borderless)
	radius := gtx.Dp(RadiusLG)
	if st.radius > 0 {
		radius = gtx.Dp(st.radius)
	}
	if col.ring.A != 0 {
		inputStroke(gtx, d.Size, radius, float32(gtx.Dp(inputRingWidth)), true, col.ring)
	}
	paint.FillShape(gtx.Ops, col.fill, clip.UniformRRect(image.Rectangle{Max: d.Size}, radius).Op(gtx.Ops))
	if col.border.A != 0 {
		inputStroke(gtx, d.Size, radius, float32(gtx.Dp(inputBorderWidth)), false, col.border)
	}
	inputFocusOnPress(gtx, editor, d.Size)
	call.Add(gtx.Ops)
	return d
}

// inputStroke paints a rounded-rect band of width px that lies fully outside
// size (a box-shadow ring) or fully inside it (a border).
func inputStroke(gtx C, size image.Point, radius int, width float32, outside bool, c color.NRGBA) {
	grow := width / 2
	if !outside {
		grow = -grow
	}
	rect := image.Rectangle{Max: size.Add(image.Pt(int(2*grow), int(2*grow)))}
	rr := clip.UniformRRect(rect, radius+int(math.Round(float64(grow))))
	defer op.Affine(f32.Affine2D{}.Offset(f32.Pt(-grow, -grow))).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: rr.Path(gtx.Ops), Width: width}.Op())
}

// inputFocusTag keys the press handler of one editor's frame.
type inputFocusTag struct{ editor *widget.Editor }

func inputFocusOnPress(gtx C, editor *widget.Editor, size image.Point) {
	tag := inputFocusTag{editor}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			gtx.Execute(key.FocusCmd{Tag: editor})
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	pointer.CursorText.Add(gtx.Ops)
	event.Op(gtx.Ops, tag)
}
