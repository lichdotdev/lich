package main

import (
	"image"
	"os"
	"path/filepath"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// attachPreview is the dialog a card opens: the file's name over its path,
// and an image or the OS's picture of it whole, or the file's size.
type attachPreview struct {
	dialog ui.DialogState
	open   bool
	path   string
	size   int64
	sizeOK bool
}

// show opens the dialog on path, its image read as the card's was.
func (a *attachPreview) show(u *window, path string) {
	a.open, a.path, a.sizeOK = true, path, false
	if info, err := os.Stat(path); err == nil {
		a.size, a.sizeOK = info.Size(), true
	}
	u.thumb(path)
}

func (u *window) layoutAttachPreview(gtx C, th *ui.Theme) {
	a := &u.attachPreview
	d := th.Dialog(&a.dialog, a.open, filepath.Base(a.path), a.path)
	d.MaxWidth, d.Root = ui.DialogWidthXL, &u.root
	if img := a.image(u); img != nil {
		d.MaxWidth = viewerDialogWidth(gtx, img)
	}
	on := th.On(th.Popover)
	d.Body = func(gtx C) D {
		if r, ok := u.chats.thumbs[a.path]; ok {
			img, loading, err := r.get()
			switch {
			case img != nil:
				return viewerBody(gtx, on, img)
			case err != nil && previewKindOf(a.path) == blobImage:
				l := on.Text(ui.TextXS, backend.ErrorText(err)).Muted()
				l.MaxLines = 0
				return l.Layout(gtx)
			case loading:
				return D{}
			}
		}
		if !a.sizeOK {
			return D{}
		}
		return on.Text(ui.TextXS, formatBlobSize(int(a.size))).Mono().Muted().Layout(gtx)
	}
	if d.Layout(gtx) {
		a.open = false
	}
}

// The viewer leaves viewerMargin of window around the dialog, and blows an
// image up by a whole factor until its longest side reaches viewerMinEdge.
// viewerChrome is the dialog's height besides the image (padding, the name
// over the path, the caption), guessed before the dialog is laid out to size
// it; the body fits the image to the room it really has.
const (
	viewerMargin  unit.Dp = 48
	viewerMinEdge unit.Dp = 192
	viewerChrome  unit.Dp = 136
	viewerCaption unit.Dp = 20
	// dialogPadding is ui.DialogStyle's p-6.
	dialogPadding unit.Dp = 24
)

func (a *attachPreview) image(u *window) *previewImage {
	r, ok := u.chats.thumbs[a.path]
	if !ok {
		return nil
	}
	img, _, _ := r.get()
	return img
}

// viewerDialogWidth is the dialog as wide as its image fitted to the window,
// never narrower than a dialog's default.
func viewerDialogWidth(gtx C, img *previewImage) unit.Dp {
	pad := gtx.Dp(2 * dialogPadding)
	room := gtx.Constraints.Max.Sub(image.Pt(gtx.Dp(2*viewerMargin)+pad, gtx.Dp(2*viewerMargin+viewerChrome)))
	size := img.dpSize(gtx)
	w := float32(size.X)*viewerScale(size, room, gtx.Dp(viewerMinEdge)) + float32(pad)
	return max(ui.DialogWidthMD, unit.Dp(w/gtx.Metric.PxPerDp))
}

func viewerBody(gtx C, th *ui.Theme, img *previewImage) D {
	room := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y-gtx.Dp(2*viewerMargin+viewerCaption))
	size := img.dpSize(gtx)
	scale := viewerScale(size, room, gtx.Dp(viewerMinEdge))
	caption := img.caption()
	if scale > 1 {
		caption += " · " + strconv.Itoa(int(scale)) + "×"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return img.drawScaled(gtx, th, scale) }),
		ui.VGap(1),
		layout.Rigid(th.Text(ui.Text2XS, caption).Mono().Muted().Leading(text2XSLeading).Layout),
	)
}

// viewerScale scales size down to fit room, or up by the smallest whole
// factor that takes its longest side to minEdge, as far as room allows.
func viewerScale(size, room image.Point, minEdge int) float32 {
	fit := min(float32(room.X)/float32(size.X), float32(room.Y)/float32(size.Y))
	if fit < 1 {
		return max(0, fit)
	}
	longest := max(size.X, size.Y)
	up := (minEdge + longest - 1) / longest
	return float32(max(1, min(up, int(fit))))
}

func (p *previewImage) dpSize(gtx C) image.Point {
	return image.Pt(max(1, gtx.Dp(unit.Dp(p.width))), max(1, gtx.Dp(unit.Dp(p.height))))
}

// drawScaled is the image at scale, centered on a checkerboard as wide as the
// column; blown up, it keeps its pixels hard.
func (p *previewImage) drawScaled(gtx C, th *ui.Theme, scale float32) D {
	dp := p.dpSize(gtx)
	size := image.Pt(max(1, int(float32(dp.X)*scale)), max(1, int(float32(dp.Y)*scale)))
	box := image.Pt(gtx.Constraints.Max.X, size.Y)
	defer clip.UniformRRect(image.Rectangle{Max: box}, gtx.Dp(ui.RadiusSM)).Push(gtx.Ops).Pop()
	th.Checker(gtx, box, ui.Space(checkerCell))
	src := p.src
	if scale > 1 {
		src = src.Nearest()
	}
	gtx.Constraints = layout.Exact(box)
	return layout.Center.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(size)
		img := th.Image(src)
		img.Fit = widget.Fill
		return img.Layout(gtx)
	})
}
