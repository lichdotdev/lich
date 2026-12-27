package main

// The picture under 100%: the file reduced to the size it is drawn at, so its
// text stays legible, which the GPU's own reduction does not.

import (
	"context"
	"image"
	"time"

	"gioui.org/op"
	xdraw "golang.org/x/image/draw"
)

const (
	// pictureSettle is how long the drawn size holds still before the file is
	// reduced to it: a zoom or a resize passes through many.
	pictureSettle = 150 * time.Millisecond
	// maxSharpPixels keeps one reduction within what the cards' pictures may
	// hold together; a bigger one is left to the GPU.
	maxSharpPixels = maxHeldPictures / bytesPerPixel
	// pictureSmoothMax is the furthest a zoom is drawn smoothed; past it the
	// file's pixels show as they are.
	pictureSmoothMax = 2
)

// pictureNearest is whether a picture at scale is drawn nearest: a tiny one
// that opens enlarged is, at any scale it opens at.
func pictureNearest(scale, fit float32) bool {
	return scale > pictureSmoothMax || scale == fit && fit > 1
}

// pictureSharp is the file reduced to size, read and scaled off the frame once
// size settles; nil until it lands.
func (u *window) pictureSharp(gtx C, size image.Point) *fullPicture {
	s := &u.viewer
	if size != s.sharpSize {
		// The size a picture opens at has nothing to settle from.
		if s.sharpDue = gtx.Now; s.sharpSize != (image.Point{}) {
			s.sharpDue = gtx.Now.Add(pictureSettle)
		}
		s.sharpSize = size
	}
	switch {
	case gtx.Now.Before(s.sharpDue):
		gtx.Execute(op.InvalidateCmd{At: s.sharpDue})
	case s.sharpAsked != size:
		p := s.current()
		read := u.pictureRead(p)
		if s.sharp == nil {
			s.sharp = &remote[*fullPicture]{invalidate: u.model.invalidate}
		}
		s.sharpAsked = size
		s.sharp.want(p.key+size.String(), "", func(ctx context.Context) (*fullPicture, error) {
			data, err := read(ctx)
			if err != nil {
				return nil, err
			}
			return decodeReduced(ctx, data, size)
		})
	}
	if s.sharp == nil {
		return nil
	}
	if got, _, _ := s.sharp.get(); got != nil && got.size == size {
		return got
	}
	return nil
}

func decodeReduced(ctx context.Context, data []byte, size image.Point) (*fullPicture, error) {
	img, _, err := decodeBounded(data)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dst := image.NewRGBA(image.Rectangle{Max: size})
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return tilePicture(dst), nil
}
