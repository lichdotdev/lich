package lich

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/gockup"

	"github.com/lichdotdev/lich/native/ui"
)

func (k kit) surfaces() {
	k.holder("Island", "a region of the window (sidebar, stage, dock): a rounded surface, outlined only where the theme cannot tell it from the canvas, filling the space given; islands float on the canvas 6dp apart; children stack in a column",
		func(c *gockup.Ctx, th *ui.Theme) D {
			bg := ground(c, th)
			gtx := c.Gtx
			size := gtx.Constraints.Max
			gtx.Constraints = layout.Exact(size)
			ui.Fill(gtx, bg, ui.RadiusIsland)
			body := children(c, th.On(bg), layout.Vertical, 0)
			area := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusIsland)).Push(gtx.Ops)
			layout.UniformInset(c.Dp("padding")).Layout(gtx, body)
			area.Pop()
			th.IslandEdge(gtx, size, bg)
			return D{Size: size}
		}, groundProp("sidebar"), num("padding", 0, "dp"))

	k.holder("Surface", "a rounded fill under its children, which draw against it; use it, not Box, under kit components; children stack in a column",
		func(c *gockup.Ctx, th *ui.Theme) D {
			bg, radius := ground(c, th), c.Dp("radius")
			body := children(c, th.On(bg), layout.Vertical, 0)
			return layout.Background{}.Layout(c.Gtx,
				func(gtx C) D {
					if e, ok := elevations[c.Enum("elevation")]; ok {
						e.Paint(gtx, th, gtx.Constraints.Min, gtx.Dp(radius))
					}
					size, r := gtx.Constraints.Min, gtx.Dp(radius)
					box := clip.UniformRRect(image.Rectangle{Max: size}, r)
					if c.Bool("tail") {
						box.SE = gtx.Dp(ui.RadiusSM)
					}
					paint.FillShape(gtx.Ops, bg, box.Op(gtx.Ops))
					if c.Bool("border") {
						ui.InsetBorder(gtx, size, r, th.On(bg).Over(th.Border))
					}
					if c.Bool("dashed") {
						dashed(gtx, size, radius, ui.Alpha(th.Foreground, dashedOpacity))
					}
					return D{Size: size}
				},
				func(gtx C) D {
					return layout.Inset{Left: c.Dp("padX"), Right: c.Dp("padX"), Top: c.Dp("padY"), Bottom: c.Dp("padY")}.Layout(gtx, body)
				})
		}, groundProp("card"), num("radius", float64(ui.RadiusMD), "dp: 4, 6, 8 or 12"), num("padX", 0, "dp"), num("padY", 0, "dp"),
		enum("elevation", "the shadow of what floats", "none", "low", "mid", "high"),
		flag("border", "the 1px hairline of an active project tab"), flag("tail", "a tighter bottom right corner, the person's message"), flag("dashed", "the place a dragged file will take"))

	k.holder("Tray", "the sidebar's folder tray: children on a rounded accent wash, clipped to it",
		func(c *gockup.Ctx, th *ui.Theme) D {
			bg := th.Over(ui.Alpha(th.Accent, trayFill))
			return ui.Tray(c.Gtx, bg, children(c, th.On(bg), layout.Vertical, 0))
		})

	k.holder("ScrollArea", "a vertical list of its children with the kit's scrollbar; fills the space given",
		func(c *gockup.Ctx, th *ui.Theme) D {
			state := gockup.State(c, func(l *widget.List) { l.Axis = layout.Vertical })
			area := th.ScrollArea(state)
			if c.Bool("thin") {
				area = th.ThinScrollArea(state)
			}
			nodes := c.Children()
			gtx := c.Gtx
			gtx.Constraints.Min = gtx.Constraints.Max
			return area.Layout(gtx, len(nodes), func(gtx C, i int) D { return nodes[i].Widget(gtx) })
		}, flag("thin", "the bar laid over the rows"))

	k.holder("Wrap", "children left to right, onto a new line when the width runs out",
		func(c *gockup.Ctx, _ *ui.Theme) D {
			var kids []ui.WrapChild
			for _, n := range c.Children() {
				kids = append(kids, ui.WrapItem(n.Widget))
			}
			justify := map[string]ui.Justify{"end": ui.JustifyEnd, "between": ui.JustifyBetween}[c.Enum("justify")]
			return ui.Wrap{GapX: c.Dp("gapX"), GapY: c.Dp("gapY"), Justify: justify}.Layout(c.Gtx, kids...)
		}, num("gapX", 8, "dp"), num("gapY", 8, "dp"), enum("justify", "", "start", "end", "between"))

	k.add("Separator", "a 1px rule; the window sets parts apart by space, so prefer a Spacer",
		func(c *gockup.Ctx, th *ui.Theme) D {
			if c.Bool("vertical") {
				return th.VerticalRule(c.Gtx)
			}
			return th.Separator(c.Gtx)
		}, flag("vertical", "as high as the space given: hold it in a Sized"))
	k.add("OrRule", "a word between two rules, splitting a form's two ways of doing one thing",
		func(c *gockup.Ctx, th *ui.Theme) D { return th.OrRule(c.Gtx, c.String("text")) }, str("text", ""))
	k.add("DropHint", "covers what a file drag is over; fills the space given",
		func(c *gockup.Ctx, th *ui.Theme) D {
			gtx := c.Gtx
			gtx.Constraints.Min = gtx.Constraints.Max
			// its veil paints to the clip, which in the window is the pane's
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			return th.DropHint(iconOr(c, "icon"), c.String("before"), c.String("label"), c.String("after"), c.String("detail")).Layout(gtx)
		}, iconProp("icon"), str("before", ""), str("label", "the part in its own weight"), str("after", ""), str("detail", ""))
}

// trayFill is the opacity of the accent under a folder at rest.
const trayFill = 0.4

var elevations = map[string]ui.Elevation{"low": ui.ElevationLow, "mid": ui.ElevationMid, "high": ui.ElevationHigh}

func (k kit) overlays() {
	k.holder("Popover", "an open menu or panel: the menus' surface around MenuHeader, MenuItem, MenuSeparator or rows of your own; place it with Overlay and Inset",
		func(c *gockup.Ctx, th *ui.Theme) D {
			gtx := c.Gtx
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(c.Dp("width")))
			return th.PopoverPanel(gtx, func(gtx C, th *ui.Theme) D { return children(c, th, layout.Vertical, 0)(gtx) })
		}, num("width", 224, "dp"))

	k.add("MenuItem", "a menu's row",
		func(c *gockup.Ctx, th *ui.Theme) D { return menuItem(c, th) },
		str("text", ""), iconProp("icon"), str("shortcut", "at the row's end"),
		flag("checked", "a check at the row's end"), flag("submenu", "a chevron at the row's end"),
		flag("lit", "drawn hovered"), flag("destructive", ""), flag("disabled", ""))
	k.add("MenuHeader", "a panel's title, its count at the end",
		func(c *gockup.Ctx, th *ui.Theme) D { return th.MenuHeader(c.Gtx, c.String("text"), c.String("count")) },
		str("text", ""), str("count", ""))
	k.add("MenuSeparator", "the space between a menu's groups",
		func(c *gockup.Ctx, th *ui.Theme) D { return th.MenuSeparator(c.Gtx) })

	k.holder("Dialog", "an open dialog over its scrim: put it last in an Overlay whose base is the screen; children are the body, a DialogActions last",
		dialog, str("title", ""), str("description", ""), num("width", float64(ui.DialogWidthMD), "dp: 448 or 576"),
		flag("hideClose", "no × in the corner"), flag("raw", "children are the whole panel, no padding, title or ×"),
		num("top", 0, "raw only: the share of the height above the panel, 0 to center it"), num("scrim", 0, "the backdrop's opacity, 0 for the kit's"))
	k.holder("DialogActions", "a dialog's footer: buttons on one line at the right, the one that resolves it last",
		func(c *gockup.Ctx, th *ui.Theme) D {
			return layout.E.Layout(spanning(c.Gtx), children(c, th, layout.Horizontal, 2))
		})

	k.add("Toast", "a toast in its corner of the window: put it last in an Overlay whose base is the screen",
		toast, enum("variant", "", "default", "success", "info", "warning", "error"),
		str("title", ""), str("description", ""), str("action", "the filled button"), str("cancel", "the quiet button"), str("secondary", "a second quiet button, between cancel and action"),
		iconProp("icon"), flag("spin", "a spinner for the icon"), num("progress", -1, "0 to 100; left out, no bar"),
		enum("position", "", "top-right", "top-left", "bottom-right", "bottom-left"))

	k.holder("Tooltip", "its children with the tooltip they open on hover, drawn open",
		tooltip, str("text", ""), enum("side", "", "top", "bottom", "left", "right"))
}

func spanning(gtx C) C { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return gtx }

func menuItem(c *gockup.Ctx, th *ui.Theme) D {
	fg := th.PopoverForeground
	if c.Bool("destructive") {
		fg = th.Destructive
	}
	gtx := c.Gtx
	if c.Bool("disabled") {
		fg = th.Over(ui.Alpha(fg, disabledOpacity))
		gtx = gtx.Disabled()
	}
	row := th.PopoverRow(gockup.State[ui.Clickable](c, nil), func(gtx C, th *ui.Theme) D {
		var kids []layout.FlexChild
		if ic := icon(c, "icon"); ic != nil {
			kids = append(kids, layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(4), fg) }), ui.Gap(2))
		}
		kids = append(kids, layout.Flexed(1, th.Text(ui.TextSM, c.String("text")).In(fg).Layout))
		if s := c.String("shortcut"); s != "" {
			kids = append(kids, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, s).Muted().Layout))
		}
		for _, mark := range [...]struct{ prop, icon string }{{"checked", "check"}, {"submenu", "chevron-right"}} {
			if c.Bool(mark.prop) {
				kids = append(kids, ui.Gap(2), layout.Rigid(func(gtx C) D { return lookupIcon(mark.icon).Layout(gtx, ui.Space(4), fg) }))
			}
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
	})
	row.Lit = c.Bool("lit")
	return row.Layout(gtx)
}

// disabledOpacity is the kit's, which it keeps to itself.
const disabledOpacity = 0.5

// dialogGap is the kit's gap between a dialog's parts, gap-6.
const dialogGap = 6

func dialog(c *gockup.Ctx, th *ui.Theme) D {
	build := func(s *ui.DialogState) ui.DialogStyle {
		d := th.Dialog(s, true, c.String("title"), c.String("description"))
		d.MaxWidth, d.HideClose, d.Scrim = c.Dp("width"), c.Bool("hideClose"), float64(c.Number("scrim"))
		return d
	}
	state := gockup.State(c, func(s *ui.DialogState) {
		opened(c.Gtx, func(gtx C) D { build(s).Layout(gtx); return D{} })
	})
	d := build(state)
	on, src := th.On(th.Popover), c.Gtx.Source
	if c.Bool("raw") {
		d.Raw, d.Top = sourced(src, children(c, on, layout.Vertical, 0)), c.Number("top")
	} else if len(c.Children()) > 0 {
		d.Body = sourced(src, children(c, on, layout.Vertical, dialogGap))
	}
	gtx := c.Gtx
	gtx.Source = input.Source{}
	d.Layout(gtx)
	return D{Size: gtx.Constraints.Max}
}

func toast(c *gockup.Ctx, th *ui.Theme) D {
	position := map[string]ui.ToastPosition{"top-left": ui.ToastTopLeft, "bottom-right": ui.ToastBottomRight, "bottom-left": ui.ToastBottomLeft}[c.Enum("position")]
	draw := func(s *ui.Toaster, gtx C) {
		t := th.Toaster(s, th.Palette.Background == ui.Light.Background)
		t.Position = position
		t.Layout(gtx)
	}
	state := gockup.State(c, func(s *ui.Toaster) {
		s.Show(toastOf(c))
		opened(c.Gtx, func(gtx C) D { draw(s, gtx); return D{} })
	})
	gtx := c.Gtx
	gtx.Source = input.Source{}
	draw(state, gtx)
	return D{Size: gtx.Constraints.Max}
}

func toastOf(c *gockup.Ctx) ui.Toast {
	variant := map[string]ui.ToastVariant{"success": ui.ToastSuccess, "info": ui.ToastInfo, "warning": ui.ToastWarning, "error": ui.ToastError}[c.Enum("variant")]
	t := ui.Toast{Variant: variant, Title: c.String("title"), Description: c.String("description"), Icon: icon(c, "icon"), Spin: c.Bool("spin"), Duration: ui.ToastForever}
	if s := c.String("action"); s != "" {
		t.Action = &ui.ToastButton{Label: s}
	}
	if s := c.String("cancel"); s != "" {
		t.Cancel = &ui.ToastButton{Label: s}
	}
	if s := c.String("secondary"); s != "" {
		t.Secondary = &ui.ToastButton{Label: s}
	}
	if p := c.Number("progress"); p >= 0 {
		t.Progress = &ui.ToastProgress{Percent: int(p)}
	}
	return t
}

// tooltipRoom is a window so large that the bubble never flips or shifts: the
// mockup names its side.
const tooltipRoom = 1 << 14

type openTip struct {
	root ui.Root
	tip  ui.Tooltip
}

// tooltip opens the real tooltip, which only a pointer does: the first frame
// hovers it in a router of its own, an hour ago.
func tooltip(c *gockup.Ctx, th *ui.Theme) D {
	trigger := children(c, th, layout.Horizontal, 0)
	side := map[string]ui.Side{"bottom": ui.SideBottom, "left": ui.SideLeft, "right": ui.SideRight}[c.Enum("side")]
	draw := func(s *openTip, gtx C, trigger layout.Widget) D {
		t := th.Tooltip(&s.root, &s.tip, c.String("text"))
		t.Side = side
		return t.Layout(gtx, trigger)
	}
	state := gockup.State(c, func(s *openTip) { s.hover(c.Gtx, draw) })
	gtx := c.Gtx
	src := gtx.Source
	gtx.Source = input.Source{}
	return draw(state, gtx, sourced(src, trigger))
}

func (s *openTip) hover(gtx C, draw func(*openTip, C, layout.Widget) D) {
	var router input.Router
	gtx.Ops, gtx.Source, gtx.Now = new(op.Ops), router.Source(), gtx.Now.Add(-time.Hour)
	gtx.Constraints = layout.Constraints{Max: image.Pt(tooltipRoom, tooltipRoom)}
	frame := func() {
		gtx.Ops.Reset()
		s.root.Layout(gtx, func(gtx C) D {
			defer op.Offset(image.Pt(tooltipRoom/2, tooltipRoom/2)).Push(gtx.Ops).Pop()
			return draw(s, gtx, func(gtx C) D { return layout.Spacer{Width: unit.Dp(10), Height: unit.Dp(10)}.Layout(gtx) })
		})
		router.Frame(gtx.Ops)
	}
	frame()
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(tooltipRoom/2+1, tooltipRoom/2+1)})
	frame()
	gtx.Now = gtx.Now.Add(time.Minute) // past the tooltip's open delay
	frame()
}
