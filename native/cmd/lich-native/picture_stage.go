package main

// The picture screen's well and small pictures: the picture fitted or at 100%,
// dragged and scrolled where it does not fit, and what a file with no picture
// offers instead.

import (
	"context"
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icPicturePrev  = icons.Lucide("chevron-left")
	icPictureNext  = icons.Lucide("chevron-right")
	icPictureCopy  = icons.Lucide("copy")
	icPictureOpen  = icons.Lucide("external-link")
	icPictureClose = icons.Lucide("x")

	// pictureArrowSide is the room each arrow and its margins keep at the
	// well's sides, there for a picture alone too.
	pictureArrowSide = ui.Space(14)
	pictureArrowPad  = ui.Space(3)
	picturePadY      = ui.Space(4)
	pictureFileIcon  = ui.Space(12)
	// A small picture is pictureSmallH high at its own aspect, never
	// narrower or wider than the two widths.
	pictureSmallH    = ui.Space(10)
	pictureSmallMinW = ui.Space(3)
	pictureSmallMaxW = ui.Space(30)
)

// pictureSmallRing is the edge of the small picture on screen.
const pictureSmallRing = unit.Dp(2)

// pictureSlop is how far a press moves before it drags rather than clicks.
const pictureSlop = unit.Dp(3)

// pictureView is how the picture on screen is shown: fitted or at 100%, and,
// where that does not fit, how far into it pan is.
type pictureView struct {
	actual, zoomable bool
	// scale is the drawn size over the file's, what the percentage says.
	scale    float32
	pan      image.Point
	recentre bool

	down, dragged bool
	from          f32.Point
	panFrom       image.Point

	zoom    ui.Clickable
	zoomTip ui.Tooltip
}

func (v *pictureView) reset() {
	v.actual, v.pan, v.down, v.dragged = false, image.Point{}, false, false
}

func (v *pictureView) toggle() {
	v.actual, v.recentre = !v.actual, true
}

// size is the picture as drawn in room, and how far it can be panned there.
func (v *pictureView) size(dp, room image.Point, fit float32) (size, maxPan image.Point) {
	v.scale = fit
	if v.actual {
		v.scale = 1
	}
	size = image.Pt(max(1, int(float32(dp.X)*v.scale)), max(1, int(float32(dp.Y)*v.scale)))
	return size, image.Pt(max(0, size.X-room.X), max(0, size.Y-room.Y))
}

func clampPan(p, most image.Point) image.Point {
	return image.Pt(min(max(p.X, 0), most.X), min(max(p.Y, 0), most.Y))
}

// events runs the pointer on the picture: a drag and the wheel pan it, a
// click goes between fitted and 100%, which it reports.
func (v *pictureView) events(gtx C, maxPan image.Point) (clicked bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  v,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -v.pan.X, Max: maxPan.X - v.pan.X},
			ScrollY: pointer.ScrollRange{Min: -v.pan.Y, Max: maxPan.Y - v.pan.Y},
		})
		if !ok {
			return clicked
		}
		e, isPointer := ev.(pointer.Event)
		if !isPointer {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary {
				v.down, v.dragged, v.from, v.panFrom = true, false, e.Position, v.pan
			}
		case pointer.Drag:
			d := e.Position.Sub(v.from)
			slop := float64(gtx.Dp(pictureSlop))
			v.dragged = v.dragged || v.down && math.Hypot(float64(d.X), float64(d.Y)) > slop
			if v.dragged {
				v.pan = clampPan(v.panFrom.Sub(d.Round()), maxPan)
			}
		case pointer.Release:
			clicked = clicked || v.down && !v.dragged
			v.down = false
		case pointer.Cancel:
			v.down = false
		case pointer.Scroll:
			v.pan = clampPan(v.pan.Add(e.Scroll.Round()), maxPan)
		}
	}
}

// offsetBy lays w out at at.
func offsetBy(gtx C, at image.Point, w layout.Widget) D {
	defer op.Offset(at).Push(gtx.Ops).Pop()
	return w(gtx)
}

// pictureIcon is one of the header's and the well's buttons, named for whoever
// cannot see its glyph.
func pictureIcon(th *ui.Theme, root *ui.Root, click *ui.Clickable, tip *ui.Tooltip, glyph *icons.Icon, name, shown string, disabled bool) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		b := th.Button(click, "")
		b.Icon, b.Variant, b.Size, b.IconSize, b.Disabled = glyph, ui.VariantGhost, ui.SizeIconSM, ui.Space(3.5), disabled
		return th.Tooltip(root, tip, shown).Layout(gtx, func(gtx C) D { return named(gtx, name, b.Layout) })
	})
}

// named is w under name in the accessibility tree.
func named(gtx C, name string, w layout.Widget) D {
	d := w(gtx)
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	semantic.LabelOp(name).Add(gtx.Ops)
	return d
}

// pictureBody is the well, and the small pictures under it when the message
// has others.
func (u *window) pictureBody(gtx C, th *ui.Theme, st pictureState) D {
	side := gtx.Dp(ui.Space(2))
	many := len(u.viewer.list) > 1
	children := []layout.FlexChild{layout.Flexed(1, func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D { return u.pictureWell(gtx, th, st) })
	})}
	if many {
		children = append(children, layout.Rigid(func(gtx C) D { return u.pictureSmalls(gtx, th) }))
	} else {
		children = append(children, layout.Rigid(func(C) D { return D{Size: image.Pt(0, side)} }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *window) pictureWell(gtx C, th *ui.Theme, st pictureState) D {
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, th.Background, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusLG)).Op(gtx.Ops))
	on := th.On(th.Background)
	side, pad := gtx.Dp(pictureArrowSide), gtx.Dp(picturePadY)
	room := image.Rect(side, pad, max(side, size.X-side), max(pad, size.Y-pad))
	switch {
	case st.img != nil:
		u.pictureDrawn(gtx, on, st, image.Rectangle{Max: size}, room)
	case st.err != nil:
		centred(gtx, room, func(gtx C) D {
			l := on.Text(ui.TextXS, backend.ErrorText(st.err)).Muted()
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	case !st.loading && !st.isImage:
		centred(gtx, room, func(gtx C) D { return u.pictureNone(gtx, on) })
	}
	if len(u.viewer.list) > 1 {
		u.pictureArrows(gtx, on, size)
	}
	return D{Size: size}
}

// centred lays w out in the middle of room.
func centred(gtx C, room image.Rectangle, w layout.Widget) {
	offsetBy(gtx, room.Min, func(gtx C) D {
		gtx.Constraints = layout.Exact(room.Size())
		return layout.Center.Layout(gtx, w)
	})
}

func (u *window) pictureArrows(gtx C, th *ui.Theme, size image.Point) {
	s := &u.viewer
	arrow := func(click *ui.Clickable, tip *ui.Tooltip, glyph *icons.Icon, name string, x int) {
		side := gtx.Dp(ui.SizeIcon.Height())
		offsetBy(gtx, image.Pt(x, (size.Y-side)/2), func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			b := th.Button(click, "")
			b.Icon, b.Variant, b.Size = glyph, ui.VariantSecondary, ui.SizeIcon
			return th.Tooltip(&u.root, tip, name).Layout(gtx, func(gtx C) D { return named(gtx, name, b.Layout) })
		})
	}
	margin := gtx.Dp(pictureArrowPad)
	arrow(&s.prev, &s.prevTip, icPicturePrev, i18n.T("chat.picture.previous"), margin)
	arrow(&s.next, &s.nextTip, icPictureNext, i18n.T("chat.picture.next"), size.X-margin-gtx.Dp(ui.SizeIcon.Height()))
}

// pictureNone is a file lich has no picture of: its icon and the way to the
// desktop's application for it.
func (u *window) pictureNone(gtx C, th *ui.Theme) D {
	s := &u.viewer
	p := s.current()
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.FileIcon(p.name(), pictureFileIcon).Layout),
		ui.VGap(4),
		layout.Rigid(th.Text(ui.TextSM, i18n.T("chat.picture.noPreview")).Muted().Layout),
		ui.VGap(4),
		layout.Rigid(func(gtx C) D {
			b := th.Button(&s.exits.open, i18n.T("diff.binaryState.open"))
			b.Variant, b.Disabled = ui.VariantSecondary, p.server() != ""
			tip := ""
			if b.Disabled {
				tip = i18n.T("servers.remote.hereOnlyTip")
			}
			return th.Tooltip(&u.root, &s.exits.openTip, tip).Layout(gtx, b.Layout)
		}),
	)
}

// pictureDrawn is the picture fitted in room, or at 100% on the whole well,
// under the arrows: centred on an axis it fits, panned on one it does not.
func (u *window) pictureDrawn(gtx C, th *ui.Theme, st pictureState, well, room image.Rectangle) {
	v := &u.viewer.view
	dp := st.img.dpSize(gtx)
	fit := viewerScale(dp, room.Size(), gtx.Dp(viewerMinEdge))
	v.zoomable = st.isImage && fit != 1 && fit > 0
	v.actual = v.actual && v.zoomable
	if v.zoom.Clicked(gtx) && v.zoomable {
		v.toggle()
		gtx.Execute(op.InvalidateCmd{})
	}
	place := func() (view image.Rectangle, size, maxPan image.Point) {
		view = room
		if v.actual {
			view = well
		}
		size, maxPan = v.size(dp, view.Size(), fit)
		return view, size, maxPan
	}
	view, size, maxPan := place()
	if v.events(gtx, maxPan) && v.zoomable {
		v.toggle()
		view, size, maxPan = place()
		gtx.Execute(op.InvalidateCmd{})
	}
	if v.recentre {
		v.recentre, v.pan = false, image.Pt(maxPan.X/2, 0)
	}
	v.pan = clampPan(v.pan, maxPan)
	shown := image.Pt(min(size.X, view.Dx()), min(size.Y, view.Dy()))
	at := view.Min.Add(view.Size().Sub(shown).Div(2))
	defer clip.UniformRRect(well, gtx.Dp(ui.RadiusLG)).Push(gtx.Ops).Pop()
	offsetBy(gtx, at, func(gtx C) D {
		defer clip.Rect{Max: shown}.Push(gtx.Ops).Pop()
		switch {
		case maxPan != (image.Point{}) && v.dragged && v.down:
			pointer.CursorGrabbing.Add(gtx.Ops)
		case maxPan != (image.Point{}):
			pointer.CursorGrab.Add(gtx.Ops)
		case v.zoomable:
			pointer.CursorPointer.Add(gtx.Ops)
		}
		event.Op(gtx.Ops, v)
		semantic.LabelOp(u.viewer.current().name()).Add(gtx.Ops)
		th.Checker(gtx, shown, ui.Space(checkerCell))
		u.pictureDraw(gtx, th, st.img, size, shown, v.pan)
		return D{Size: shown}
	})
}

// pictureDraw draws img at size, panned, from its preview, or from the whole
// file once that is read for 100%.
func (u *window) pictureDraw(gtx C, th *ui.Theme, img *previewImage, size, shown, pan image.Point) {
	draw := func(src *ui.ImageData, r image.Rectangle) {
		if !r.Overlaps(image.Rectangle{Max: shown}) {
			return
		}
		offsetBy(gtx, r.Min, func(gtx C) D {
			gtx.Constraints = layout.Exact(r.Size())
			pic := th.Image(src)
			pic.Fit = widget.Fill
			return pic.Layout(gtx)
		})
	}
	if full := u.pictureFull(img); full != nil {
		sx, sy := float64(size.X)/float64(img.width), float64(size.Y)/float64(img.height)
		scaled := func(p image.Point) image.Point {
			return image.Pt(int(math.Round(float64(p.X)*sx)), int(math.Round(float64(p.Y)*sy))).Sub(pan)
		}
		for _, t := range full.tiles {
			draw(t.src, image.Rectangle{Min: scaled(t.at.Min), Max: scaled(t.at.Max)})
		}
		return
	}
	src := img.src
	if u.viewer.view.scale > 1 {
		src = src.Nearest()
	}
	draw(src, image.Rectangle{Max: size}.Sub(pan))
}

// pictureFull is every pixel of the picture on screen, asked for at 100% when
// the preview shrank it; nil until then.
func (u *window) pictureFull(img *previewImage) *fullPicture {
	s := &u.viewer
	if !s.view.actual || max(img.width, img.height) <= maxPreviewEdge {
		return nil
	}
	if s.full == nil {
		p := s.current()
		read := u.pictureRead(p)
		s.full = &remote[*fullPicture]{invalidate: u.model.invalidate}
		s.full.want(p.key, "", func(ctx context.Context) (*fullPicture, error) {
			data, err := read(ctx)
			if err != nil {
				return nil, err
			}
			return decodeFull(data)
		})
	}
	full, _, _ := s.full.get()
	return full
}

// pictureStrip is the small pictures: their clicks, and the one last brought
// into sight.
type pictureStrip struct {
	list  layout.List
	byKey map[string]*ui.Clickable
	seen  string
}

func (s *pictureStrip) clicks(list messagePictures) []*ui.Clickable {
	if s.byKey == nil {
		s.byKey = map[string]*ui.Clickable{}
	}
	clicks := make([]*ui.Clickable, len(list))
	for i, p := range list {
		if s.byKey[p.key] == nil {
			s.byKey[p.key] = new(ui.Clickable)
		}
		clicks[i] = s.byKey[p.key]
	}
	return clicks
}

// follow scrolls the one on screen into sight as it changes.
func (s *pictureStrip) follow(key string, at int) {
	if key == s.seen {
		return
	}
	s.seen = key
	p := s.list.Position
	last := p.First + p.Count - 1
	if at < p.First || at == p.First && p.Offset > 0 || at > last || at == last && p.OffsetLast < 0 {
		s.list.ScrollTo(max(0, at-1))
	}
}

func (u *window) pictureSmalls(gtx C, th *ui.Theme) D {
	s := &u.viewer
	clicks := s.strip.clicks(s.list)
	s.strip.follow(s.current().key, s.at)
	return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2), Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		width := gtx.Constraints.Max.X
		gtx.Constraints.Min = image.Point{}
		s.strip.list.Axis = layout.Horizontal
		// Recorded so that a strip narrower than the screen stands centred.
		rec := op.Record(gtx.Ops)
		d := s.strip.list.Layout(gtx, len(s.list), func(gtx C, i int) D {
			p := s.list[i]
			inset := layout.Inset{Right: ui.Space(1)}
			if i == len(s.list)-1 {
				inset.Right = 0
			}
			return inset.Layout(gtx, func(gtx C) D {
				return clicks[i].Layout(gtx, func(gtx C) D {
					semantic.LabelOp(p.name()).Add(gtx.Ops)
					return u.pictureSmall(gtx, th, p, i == s.at)
				})
			})
		})
		call := rec.Stop()
		offsetBy(gtx, image.Pt(max(0, (width-d.Size.X)/2), 0), func(gtx C) D { call.Add(gtx.Ops); return d })
		return D{Size: image.Pt(width, d.Size.Y)}
	})
}

func (u *window) pictureSmall(gtx C, th *ui.Theme, p picture, current bool) D {
	img, _, _ := u.pictureImage(p)
	h := gtx.Dp(pictureSmallH)
	w := h * 3 / 2
	if img != nil {
		w = min(max(h*img.width/max(1, img.height), gtx.Dp(pictureSmallMinW)), gtx.Dp(pictureSmallMaxW))
	}
	pad := gtx.Dp(ui.Space(1))
	outer := image.Pt(w+2*pad, h+2*pad)
	if current {
		ring := gtx.Dp(pictureSmallRing)
		ui.InsetBorder(gtx, outer, gtx.Dp(ui.RadiusLG), th.Foreground)
		offsetBy(gtx, image.Pt(ring/2, ring/2), func(gtx C) D {
			ui.InsetBorder(gtx, outer.Sub(image.Pt(ring, ring)), gtx.Dp(ui.RadiusLG)-ring/2, th.Foreground)
			return D{}
		})
	}
	offsetBy(gtx, image.Pt(pad, pad), func(gtx C) D {
		size := image.Pt(w, h)
		gtx.Constraints = layout.Exact(size)
		radius := gtx.Dp(ui.RadiusSM)
		func() {
			defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
			if img == nil {
				paint.FillShape(gtx.Ops, th.Over(th.Muted), clip.Rect{Max: size}.Op())
				return
			}
			pic := th.Image(img.src)
			pic.Fit = widget.Cover
			pic.Layout(gtx)
		}()
		ui.InsetBorder(gtx, size, radius, th.Over(th.Border))
		return D{Size: size}
	})
	return D{Size: outer}
}
