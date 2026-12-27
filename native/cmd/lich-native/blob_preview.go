package main

// An image read through /blob and drawn on the checkerboard with its
// dimensions, format and size under it, for the
// Code tab's preview and a binary file's card in the Review.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// maxPreviewPixels bounds an image by its header before it is decoded: the
// backend's 20 MB cap is on the compressed file, and a PNG that small can
// unpack to gigabytes. 40 MP is an 8K screenshot (33 MP) with room, held as
// 160 MB of RGBA for the moment it is scaled.
const maxPreviewPixels = 40_000_000

// maxPreviewEdge is the longest side an image is kept at once decoded. The
// dock is never wider than that at 2x, and every GPU Gio runs on takes a
// texture this size.
const maxPreviewEdge = 2048

// previewMaxHeight is BinaryPreview's max-h-[32rem].
const previewMaxHeight = 128

// checkerCell is half of .preview-checker's 0.75rem tile.
const checkerCell = 1.5

type blobKind uint8

const (
	blobNone blobKind = iota
	blobImage
	blobPDF
)

// imageExtensions are the formats this binary decodes, the same ones
// internal/project.previewTypes serves.
var imageExtensions = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true, ".tif": true, ".tiff": true}

func previewKindOf(rel string) blobKind {
	ext := strings.ToLower(path.Ext(rel))
	switch {
	case ext == ".pdf":
		return blobPDF
	case imageExtensions[ext]:
		return blobImage
	}
	return blobNone
}

// previewImage is a decoded image, scaled to a pictureEdge, and what its
// caption says about the file.
type previewImage struct {
	src           *ui.ImageData
	width, height int
	format        string
	bytes         int
	// thumb is the OS's picture of the file, whose dimensions and format are
	// not the file's own.
	thumb bool
	// standIn is the image at standInEdge.
	standIn *previewImage
}

func (p *previewImage) caption() string {
	if p.thumb {
		return formatBlobSize(p.bytes)
	}
	return fmt.Sprintf("%d × %d · %s · %s", p.width, p.height, p.format, formatBlobSize(p.bytes))
}

// decodeBounded decodes data, refused by its header over maxPreviewPixels.
func decodeBounded(data []byte) (image.Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New(i18n.T("diff.blobPreview.undecodable", i18n.Args{"error": err}))
	}
	if cfg.Width*cfg.Height > maxPreviewPixels {
		return nil, "", errors.New(i18n.T("diff.blobPreview.tooManyPixels", i18n.Args{"width": cfg.Width, "height": cfg.Height, "megapixels": maxPreviewPixels / 1_000_000}))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New(i18n.T("diff.blobPreview.undecodable", i18n.Args{"error": err}))
	}
	return img, format, nil
}

func decodePreview(data []byte) (*previewImage, error) {
	return decodeAt(data, func(int, int) int { return maxPreviewEdge })
}

// decodeAt is data's image with its longest side at most edge's.
func decodeAt(data []byte, edge pictureEdge) (*previewImage, error) {
	img, format, err := decodeBounded(data)
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	kept := fitEdge(img, edge(w, h))
	p := previewImage{width: w, height: h, format: strings.ToUpper(format), bytes: len(data)}
	left := p
	p.src, left.src = ui.NewImageData(kept), ui.NewImageData(fitEdge(kept, standInEdge))
	p.standIn = &left
	return &p, nil
}

// fitEdge scales img down so its longest side is at most edge.
func fitEdge(img image.Image, edge int) image.Image {
	b := img.Bounds()
	longest := max(b.Dx(), b.Dy())
	if longest <= edge {
		return img
	}
	w, h := max(1, b.Dx()*edge/longest), max(1, b.Dy()*edge/longest)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

const (
	blobBytesPerKB = 1024
	blobBytesPerMB = 1024 * 1024
)

// formatBlobSize formats a size: bytes below a kilobyte, KB below a megabyte,
// the last two with one decimal.
func formatBlobSize(n int) string {
	if n < blobBytesPerKB {
		return fmt.Sprintf("%d B", n)
	}
	if n < blobBytesPerMB {
		return fmt.Sprintf("%.1f KB", float64(n)/blobBytesPerKB)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/blobBytesPerMB)
}

// blobView is one side of a preview: its read, decoded off the UI goroutine.
type blobView struct {
	read remote[*previewImage]
}

func newBlobView(invalidate func()) *blobView {
	v := &blobView{}
	v.read.invalidate = invalidate
	return v
}

// want reads rel at ref in checkout; version tells a new state of the file
// from the one held.
func (v *blobView) want(client *backend.Client, checkout, rel, ref, version string) {
	key := strings.Join([]string{checkout, rel, ref, version}, "\x00")
	v.read.want(key, checkout, func(ctx context.Context) (*previewImage, error) {
		data, err := client.For(checkout).Blob(ctx, checkout, rel, ref)
		if err != nil {
			return nil, err
		}
		return decodePreview(data)
	})
}

// wantMergeBase reads rel at pull request pr's merge base, the commit its
// old side stands on.
func (v *blobView) wantMergeBase(client *backend.Client, checkout, rel string, pr *prFiles, version string) {
	number := pr.number
	key := strings.Join([]string{checkout, rel, strconv.Itoa(number), version}, "\x00")
	baseKey := strings.Join([]string{checkout, strconv.Itoa(number), pr.head}, "\x00")
	v.read.want(key, checkout, func(ctx context.Context) (*previewImage, error) {
		base, err := pr.mergeBase.get(ctx, baseKey, func() (string, error) {
			return client.For(checkout).PullRequestMergeBase(context.Background(), checkout, number)
		})
		if err != nil {
			return nil, err
		}
		data, err := client.For(checkout).Blob(ctx, checkout, rel, base)
		if err != nil {
			return nil, err
		}
		return decodePreview(data)
	})
}

// layout is the image over its caption, or the line saying why there is none.
func (v *blobView) layout(gtx C, th *ui.Theme) D {
	img, loading, err := v.read.get()
	switch {
	case errors.Is(err, backend.ErrNoBlob):
		return th.Text(ui.TextXS, i18n.T("diff.binaryPreview.missing")).Muted().Layout(gtx)
	case err != nil:
		l := th.Text(ui.TextXS, backend.ErrorText(err)).Muted()
		l.MaxLines = 0
		return l.Layout(gtx)
	case loading || img == nil:
		return th.Text(ui.TextXS, i18n.T("diff.binaryPreview.loading")).Muted().Layout(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return img.draw(gtx, th) }),
		ui.VGap(1),
		layout.Rigid(th.Text(ui.Text2XS, img.caption()).Mono().Muted().Leading(text2XSLeading).Layout),
	)
}

// draw is the image at its own size in dp, shrunk to fit the width and
// previewMaxHeight, centered on a checkerboard as wide as the column.
func (p *previewImage) draw(gtx C, th *ui.Theme) D {
	maxW, maxH := gtx.Constraints.Max.X, gtx.Dp(ui.Space(previewMaxHeight))
	w, h := float32(gtx.Dp(unit.Dp(p.width))), float32(gtx.Dp(unit.Dp(p.height)))
	scale := min(1, float32(maxW)/w, float32(maxH)/h)
	size := image.Pt(max(1, int(w*scale)), max(1, int(h*scale)))
	box := image.Pt(maxW, size.Y)
	defer clip.UniformRRect(image.Rectangle{Max: box}, gtx.Dp(ui.RadiusSM)).Push(gtx.Ops).Pop()
	th.Checker(gtx, box, ui.Space(checkerCell))
	gtx.Constraints = layout.Exact(box)
	return layout.Center.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(size)
		img := th.Image(p.src)
		img.Fit = widget.Fill
		return img.Layout(gtx)
	})
}
