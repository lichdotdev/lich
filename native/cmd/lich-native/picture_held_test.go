package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// heldBytes is what the decoded pictures of the cards hold, each kept at four
// bytes a pixel.
func heldBytes(u *window) int {
	total := 0
	for _, h := range u.chats.thumbs {
		if img, _, _ := h.get(); img != nil {
			size := img.src.Size()
			total += size.X * size.Y * 4
		}
	}
	return total
}

func TestPicturesLeftBehindAreLetGo(t *testing.T) {
	const messages, each, most = 14, 10, 64 << 20
	blobs, shot := map[string][]byte{}, gradientPNG(t, 960, 540)
	name := func(message, i int) string { return fmt.Sprintf("%d-%d.png", message, i) }
	u, r, f := pictureRig(t, blobs)
	for m := range messages {
		text := ""
		f.mu.Lock()
		for i := range each {
			blobs[name(m, i)] = shot
			text += "`" + name(m, i) + "` "
		}
		f.mu.Unlock()
		// The chat holds this message alone: the ones before are left behind.
		u.model.chat.history("s1", []backend.ChatItem{{ID: fmt.Sprint(m), Kind: api.ItemAgent, Turn: 1, Text: text}})
		r.settle(t)
		if last := name(m, each-1); !r.shows(last) {
			t.Fatalf("%s is not drawn:\n%s", last, r.drawn())
		}
	}
	if got := heldBytes(u); got > most {
		t.Errorf("%d pictures shown %d at a time hold %d MB, want at most %d", messages*each, each, got>>20, most>>20)
	}
}

// A picture read again keeps its box, drawn from what is left of it, and one
// whose file is gone by then keeps it for good.
func TestAPictureReadAgainKeepsItsBox(t *testing.T) {
	u, r, f := pictureRig(t, map[string][]byte{"wide.png": gradientPNG(t, 960, 540)}, answered("`wide.png`")...)
	before := boundsOf(t, r, "wide.png")
	h := u.chats.thumbs[filepath.Join(shotFolder, "wide.png")]
	f.mu.Lock()
	f.blobs = nil
	f.mu.Unlock()
	h.letGo()
	r.frame()
	if got := boundsOf(t, r, "wide.png"); got != before {
		t.Errorf("while it is read again the picture is at %v, was at %v", got, before)
	}
	r.settle(t)
	if _, _, err := h.get(); err == nil {
		t.Fatal("the file is still there")
	}
	if got := boundsOf(t, r, "wide.png"); got != before {
		t.Errorf("with its file gone the picture is at %v, was at %v", got, before)
	}
}

// heldRig asks a bare window for pictures by name, each 2048x1024,
// 8 MB, unless failing.
type heldRig struct {
	u       *window
	reads   atomic.Int64
	failing atomic.Bool
}

func newHeldRig() *heldRig {
	u := &window{model: new(model)}
	u.model.invalidate = func() {}
	return &heldRig{u: u}
}

func (h *heldRig) fetch(context.Context, pictureDecode) (*previewImage, error) {
	h.reads.Add(1)
	if h.failing.Load() {
		return nil, errors.New("gone")
	}
	src := ui.NewImageData(image.NewRGBA(image.Rect(0, 0, 2048, 1024)))
	return &previewImage{src: src, width: 2048, height: 1024, standIn: &previewImage{src: src, width: 2048, height: 1024}}, nil
}

// frame is a frame at scale that draws names, once they have been read.
func (h *heldRig) frame(t *testing.T, scale float32, names ...string) {
	t.Helper()
	h.u.chats.sweepThumbs(unit.Metric{PxPerDp: scale, PxPerSp: scale})
	for _, name := range names {
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
			_, _, err := h.u.thumbRead(name, h.fetch)
			r := h.u.chats.thumbs[name]
			r.mu.Lock()
			settled := r.settled
			r.mu.Unlock()
			if settled || err != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s was never read", name)
			}
		}
	}
}

func (h *heldRig) wantReads(t *testing.T, want int64, when string) {
	t.Helper()
	if got := h.reads.Load(); got != want {
		t.Errorf("%s: %d reads, want %d", when, got, want)
	}
}

func TestThePictureLongestUnseenGoesFirst(t *testing.T) {
	h := newHeldRig()
	for i := range 8 {
		h.frame(t, 1, fmt.Sprint(i))
	}
	h.frame(t, 1, "0")
	h.frame(t, 1, "8")
	h.frame(t, 1)
	for name, held := range map[string]bool{"0": true, "1": false, "2": true, "8": true} {
		if img, _, _ := h.u.chats.thumbs[name].get(); (img != nil) != held {
			t.Errorf("%s held %v, want %v", name, img != nil, held)
		}
	}
	h.wantReads(t, 9, "each once")
	h.frame(t, 1, "1")
	h.wantReads(t, 10, "back in sight")
}

// More on screen than the bound allows is held all the same, and read once.
func TestPicturesOnScreenAreNeverLetGo(t *testing.T) {
	h := newHeldRig()
	var names []string
	for i := range 12 {
		names = append(names, fmt.Sprint(i))
	}
	for range 5 {
		h.frame(t, 1, names...)
	}
	h.wantReads(t, 12, "five frames of twelve")
	if got := heldBytes(h.u); got != 12*8<<20 {
		t.Errorf("held %d MB, want the 96 on screen", got>>20)
	}
}

func TestAFailedReadWaitsForItsCardToComeBack(t *testing.T) {
	h := newHeldRig()
	h.frame(t, 1, "a")
	h.u.chats.thumbs["a"].letGo()
	h.failing.Store(true)
	for range 5 {
		h.frame(t, 1, "a")
	}
	h.wantReads(t, 2, "failed while on screen")
	h.failing.Store(false)
	h.frame(t, 1)
	h.frame(t, 1)
	h.frame(t, 1, "a")
	h.wantReads(t, 3, "back in sight")
	if img, _, _ := h.u.chats.thumbs["a"].get(); img == nil {
		t.Error("it was not read on the way back")
	}
}

func TestACardsPictureFollowsTheDisplayScale(t *testing.T) {
	h := newHeldRig()
	h.frame(t, 1, "a")
	h.frame(t, 2, "a")
	h.wantReads(t, 2, "onto a display at 2x")
	h.frame(t, 1, "a")
	h.wantReads(t, 2, "back to 1x")
}

func TestCardEdge(t *testing.T) {
	for _, c := range []struct {
		name  string
		scale float32
		w, h  int
		want  int
	}{
		{"a screenshot", 1, 1920, 1080, 480},
		{"a screenshot at 2x", 2, 1920, 1080, 960},
		{"an ultrawide", 1, 3440, 1440, 480},
		{"a phone's", 1, 1000, 2000, 320},
		{"a panorama fills a row's height", 1, 4000, 624, 1000},
		{"a sliver", 1, 40, 8000, maxPreviewEdge},
	} {
		m := unit.Metric{PxPerDp: c.scale, PxPerSp: c.scale}
		if got := cardEdge(m)(c.w, c.h); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// The picture screen reads the large one, and lets it go as it moves on or
// closes.
func TestTheScreenHoldsTheLargePictureWhileItIsUp(t *testing.T) {
	u, r, _ := pictureRig(t, map[string][]byte{"big.png": gradientPNG(t, 1920, 1080), "tiny.png": gradientPNG(t, 40, 40)}, answered("`big.png` and `tiny.png`")...)
	open(t, u, r, "big.png")
	r.until(t, "the large picture", func() bool { return u.pictureState().img.whole() })
	if got := u.pictureState().img.src.Size(); got != image.Pt(1920, 1080) {
		t.Errorf("the screen draws %v", got)
	}
	card, _, _ := u.chats.thumbs[u.viewer.current().key].get()
	if got := card.src.Size(); got != image.Pt(480, 270) {
		t.Errorf("the card holds %v, want 480x270", got)
	}
	u.viewer.step(1)
	r.settle(t)
	if u.viewer.large != nil {
		t.Error("a picture its card holds whole was read again, or the last one is still held")
	}
	u.viewer.step(1)
	r.frame()
	if u.viewer.large == nil {
		t.Fatal("the large picture is not read")
	}
	u.viewer.close()
	if u.viewer.large != nil {
		t.Error("the closed screen keeps the large picture")
	}
}

// A picture scrolled past before its turn to be decoded is given up, and one
// being decoded lands for the way back.
func TestAPictureScrolledPastIsGivenUpUntilItsDecodeBegins(t *testing.T) {
	h := newHeldRig()
	h.u.chats.sweepThumbs(unit.Metric{})
	waiting, release := make(chan struct{}), make(chan struct{})
	h.u.thumbRead("queued", func(ctx context.Context, _ pictureDecode) (*previewImage, error) {
		close(waiting)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	h.u.thumbRead("begun", func(ctx context.Context, d pictureDecode) (*previewImage, error) {
		h.u.chats.thumbs["begun"].decoding.Store(true)
		<-release
		return h.fetch(ctx, d)
	})
	<-waiting
	for !h.u.chats.thumbs["begun"].decoding.Load() {
		time.Sleep(time.Millisecond)
	}
	h.u.chats.sweepThumbs(unit.Metric{})
	h.u.chats.sweepThumbs(unit.Metric{})
	if h.u.chats.thumbs["queued"].asked || !h.u.chats.thumbs["begun"].asked {
		t.Error("want the queued one given up and the begun one kept")
	}
	close(release)
	h.frame(t, 0, "begun")
	h.wantReads(t, 1, "the one begun")
}
