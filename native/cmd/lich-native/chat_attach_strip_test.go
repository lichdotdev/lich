package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"sync"
	"testing"

	"gioui.org/app"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// writePNG writes a small gradient PNG at path, for a card's thumbnail.
func writePNG(t *testing.T, path string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{R: uint8(30 + x), G: uint8(40 + y), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, path, buf.String())
}

// ghost is the bounds of the ghost card in the composer's strip, and whether
// one is drawn.
func ghost(r *frameRig) (image.Rectangle, bool) {
	for _, n := range r.nodes() {
		if n.Desc.Description == i18n.T("chat.attach.drop") {
			return n.Desc.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

// The strip stands only while the composer holds a file; an emptied composer
// is the box as it was.
func TestTheStripStandsOnlyWithFiles(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	dir := t.TempDir()
	shot := writePNG(t, filepath.Join(dir, "screen.png"))
	spec := writeFile(t, filepath.Join(dir, "spec-v2.pdf"), "%PDF")
	u.chats.attachIn("s1", []backend.Attachment{{Path: shot}, {Path: spec}})
	r.settle(t)
	writeShot(t, r, "strip-rest.png")
	if !r.shows("spec-v2.pdf") {
		t.Fatalf("no card for the attached file:\n%s", r.drawn())
	}
	p := u.chats.pane("s1")
	p.attached = nil
	r.settle(t)
	if r.shows("spec-v2.pdf") {
		t.Errorf("a card stays once the files are gone:\n%s", r.drawn())
	}
}

// dragFrames is cardFrames with the whole rig a drop target for s1, as the
// stage records a session's bounds.
func dragFrames(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane, string) {
	t.Helper()
	u, r, f, p, notes := cardFrames(t)
	u.drop.add("s1", image.Rectangle{Max: r.size})
	return u, r, f, p, notes
}

// A file dragged over a chat with a file in it opens a ghost card after the
// card, dashes the box and says the drop attaches, with no terminal hint;
// dropped, the file's card takes the ghost's place.
func TestADragShowsAGhostAndTheDropKeepsItsPlace(t *testing.T) {
	u, r, _, p, notes := dragFrames(t)
	u.chats.attachIn("s1", []backend.Attachment{{Path: notes}})
	r.settle(t)
	first := labelBox(t, r, "notes.md")
	u.onDrag(enter(300, 300, uriListMIME), r.invalidate)
	r.settle(t)
	held, ok := ghost(r)
	writeShot(t, r, "strip-drag-one.png")
	if !ok || held.Min.X <= first.Min.X {
		t.Fatalf("no ghost after the card: %v, card at %v", held, first)
	}
	if !p.dragging || !r.shows(i18n.T("chat.attach.drop")) {
		t.Errorf("the drag does not say the drop attaches:\n%s", r.drawn())
	}
	if r.shows(i18n.T("terminal.dropHint.pasted")) {
		t.Error("a chat draws the terminal's drop hint")
	}
	sales := writeFile(t, filepath.Join(filepath.Dir(notes), "q4-sales.csv"), "q,total")
	u.onDrag(drop(300, 300, fileURI(sales)), r.invalidate)
	waitCards(t, r, p, notes, sales)
	r.settle(t)
	if got := labelBox(t, r, "q4-sales.csv").Min.X; got <= held.Min.X || got >= held.Max.X {
		t.Errorf("the dropped card's name stands at %d, want inside the ghost's place %v", got, held)
	}
	if _, ok := ghost(r); ok || r.shows(i18n.T("chat.attach.drop")) {
		t.Error("the ghost or its hint stays after the drop")
	}
}

// While a drop resolves its ghost holds its place, and the files take it in
// the frame that ends the landing.
func TestTheGhostHoldsWhileTheDropResolves(t *testing.T) {
	u, r, _, p, notes := dragFrames(t)
	u.chats.land("s1")
	r.settle(t)
	held, ok := ghost(r)
	if !ok || !p.landing {
		t.Fatalf("no ghost while a drop resolves:\n%s", r.drawn())
	}
	u.chats.landed("s1", []backend.Attachment{{Path: notes}})
	r.settle(t)
	if got := labelBox(t, r, "notes.md").Min; !got.In(held) || p.landing {
		t.Errorf("the card's name at %v is not where the ghost was, %v", got, held)
	}
	u.chats.land("s1")
	r.settle(t)
	u.chats.landed("s1", nil)
	r.settle(t)
	if _, ok := ghost(r); ok {
		t.Error("a drop that resolved to nothing left its ghost")
	}
}

// A drag that leaves the session takes its ghost along, and the strip it
// opened on an empty composer closes.
func TestADragThatLeavesClearsTheStrip(t *testing.T) {
	u, r, _, p, _ := dragFrames(t)
	u.onDrag(enter(300, 300, uriListMIME), r.invalidate)
	r.settle(t)
	if _, ok := ghost(r); !ok {
		t.Fatalf("a drag over an empty composer opens no strip:\n%s", r.drawn())
	}
	writeShot(t, r, "strip-drag-none.png")
	u.onDrag(app.DropEvent{Kind: app.DropLeave}, r.invalidate)
	r.settle(t)
	if _, ok := ghost(r); ok || p.dragging || r.shows(i18n.T("chat.attach.drop")) {
		t.Errorf("the strip stays after the drag left:\n%s", r.drawn())
	}
}

// The foot's "+" stands whatever the footer's layout holds and opens the
// picker each time, whose file lands as a card; on every provider the rig
// fakes, whose chips follow the "+".
func TestThePlusOpensThePickerEveryTime(t *testing.T) {
	for _, kind := range []string{claudeKind, codexKind, opencodeKind} {
		t.Run(kind, func(t *testing.T) {
			u, r, _ := chatFrames(t, api.ViewChat)
			p := u.chats.pane("s1")
			notes := writeFile(t, filepath.Join(t.TempDir(), "notes.md"), "# notes")
			u.model.projects[0].Sessions[0].Kind = kind
			u.model.chat.kinds = []string{kind}
			var mu sync.Mutex
			var writes []string
			u.footer.client = pickBackend(t, backend.Attachment{Path: notes}, &mu, &writes)
			land := holdPicks(t, u)
			u.footer.layout = footerLayout{Left: []string{"changes"}}
			r.settle(t)
			r.click(t, r.smallestClickIn(t, boxPlus))
			land()
			waitCards(t, r, p, notes)
			r.settle(t)
			other := writeFile(t, filepath.Join(filepath.Dir(notes), "spec-v2.pdf"), "%PDF")
			u.footer.client = pickBackend(t, backend.Attachment{Path: other}, &mu, &writes)
			r.click(t, r.smallestClickIn(t, boxPlus))
			land()
			waitCards(t, r, p, notes, other)
		})
	}
}
