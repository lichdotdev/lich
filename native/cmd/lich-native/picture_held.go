package main

// The pictures the cards hold: each at the size a card draws it, and the ones
// longest out of sight let go once they pass maxHeldPictures together.

import (
	"context"
	"image"
	"math"
	"strconv"
	"sync/atomic"

	"gioui.org/unit"
)

const (
	// maxHeldPictures bounds what the cards' pictures hold together, about
	// 120 screenshots alone in their message at 1x and 30 at 2x. Past it the one
	// longest out of sight is read again when it comes back, over the network
	// for a server's.
	maxHeldPictures = 64 << 20
	// standInEdge is the longest side of what is left of a picture let go, 9 KB
	// at most.
	// shortcut: kept for the window's life, one a picture; bound them too if
	// windows that show tens of thousands turn up.
	standInEdge = 48
	// cardDecodes is how many pictures are decoded for the cards at once: a
	// long conversation dragged past asks for all of its own together, and a
	// 3440x1440 screenshot is 20 MB while it is scaled.
	cardDecodes = 4

	bytesPerPixel = 4
)

var cardDecodeSlots = make(chan struct{}, cardDecodes)

// pictureDecode turns a file into the picture kept of it.
type pictureDecode func(data []byte) (*previewImage, error)

// pictureEdge is the longest side a picture of w by h is kept at.
type pictureEdge func(w, h int) int

// cardEdge keeps it for the largest a card draws it at m: alone in its box, in
// a row, or covering a square.
func cardEdge(m unit.Metric) pictureEdge {
	return func(w, h int) int {
		px := func(dp unit.Dp) float64 { return float64(m.Dp(dp)) }
		alone := min(px(chatShotMaxW)/float64(w), px(chatShotMaxH)/float64(h))
		scale := max(alone, px(chatShotRow)/float64(h), px(chatCardSize)/float64(min(w, h)))
		return int(min(maxPreviewEdge, math.Ceil(scale*float64(max(w, h)))))
	}
}

// whole reports whether p is held at the file's own size.
func (p *previewImage) whole() bool { return p.src.Size() == image.Pt(p.width, p.height) }

func (p *previewImage) held() int {
	size := p.src.Size()
	return size.X * size.Y * bytesPerPixel
}

// heldPicture is a picture the cards draw.
type heldPicture struct {
	remote[*previewImage]
	asked bool
	// decoding is whether the read under way got to its decode, which is then
	// let finish out of sight: the work is mostly done.
	decoding atomic.Bool
	// scale is the display's the picture was last read for.
	scale float32
	// drawn is the last frame that asked for it.
	drawn uint64
	// left stands in for a picture let go until it is read again: the file's
	// size with it, so that nothing moves.
	left *previewImage
}

// known reports whether the picture has been read, let go since or not.
func (h *heldPicture) known() bool {
	img, _, _ := h.get()
	return img != nil || h.left != nil
}

func (h *heldPicture) letGo() {
	if img, _, _ := h.get(); img != nil {
		h.left = img.standIn
	}
	h.asked, h.scale = false, 0
	h.want("", "", nil)
}

// decode is decodeAt for a card, a few pictures at a time.
func (h *heldPicture) decode(ctx context.Context, data []byte, edge pictureEdge) (*previewImage, error) {
	select {
	case cardDecodeSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-cardDecodeSlots }()
	h.decoding.Store(true)
	return decodeAt(data, edge)
}

// thumbRead is the picture kept under key for the cards, asked of fetch once
// until it is let go.
func (u *window) thumbRead(key string, fetch func(context.Context, pictureDecode) (*previewImage, error)) (*previewImage, bool, error) {
	c := &u.chats
	h, ok := c.thumbs[key]
	if !ok {
		if c.thumbs == nil {
			c.thumbs = map[string]*heldPicture{}
		}
		h = &heldPicture{}
		h.invalidate = u.model.invalidate
		c.thumbs[key] = h
	}
	h.drawn = c.thumbFrame
	if scale := c.thumbMetric.PxPerDp; !h.asked || scale > h.scale {
		h.asked, h.scale = true, scale
		h.decoding.Store(false)
		edge := cardEdge(c.thumbMetric)
		h.want(key+"\x00"+strconv.FormatFloat(float64(scale), 'g', -1, 32), "", func(ctx context.Context) (*previewImage, error) {
			return fetch(ctx, func(data []byte) (*previewImage, error) { return h.decode(ctx, data, edge) })
		})
	}
	img, loading, err := h.get()
	if img == nil {
		img = h.left
	}
	return img, loading, err
}

// sweepThumbs begins a frame at m: of the pictures the last one did not draw,
// it lets go the longest unseen past maxHeldPictures, and the reads nobody
// waits for. A read that failed on the way back is tried again the next time
// its card comes into sight.
func (c *chatScreens) sweepThumbs(m unit.Metric) {
	total := 0
	for _, h := range c.thumbs {
		img, loading, err := h.get()
		switch {
		case img != nil:
			total += img.held()
		case h.drawn != c.thumbFrame && (loading && !h.decoding.Load() || err != nil && h.left != nil):
			h.letGo()
		}
	}
	for total > maxHeldPictures {
		h, held := c.longestUnseen()
		if h == nil {
			break
		}
		h.letGo()
		total -= held
	}
	c.thumbFrame++
	c.thumbMetric = m
}

// longestUnseen is the held picture drawn the longest ago and what it holds,
// nil when the last frame drew them all.
func (c *chatScreens) longestUnseen() (*heldPicture, int) {
	var oldest *heldPicture
	held := 0
	for _, h := range c.thumbs {
		if h.drawn == c.thumbFrame || oldest != nil && h.drawn >= oldest.drawn {
			continue
		}
		if img, _, _ := h.get(); img != nil {
			oldest, held = h, img.held()
		}
	}
	return oldest, held
}
