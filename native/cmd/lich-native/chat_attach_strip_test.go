package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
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

// attachedPictures is a chat with a draft and two pictures and a file attached.
func attachedPictures(t *testing.T) (*window, *frameRig, *chatBackend, *chatPane, string) {
	t.Helper()
	u, r, f, _ := bodyRigIn(t, api.ViewChat)
	r.reading = readsPending(u)
	dir := t.TempDir()
	first := writePNG(t, filepath.Join(dir, "first.png"))
	u.chats.attachIn("s1", []backend.Attachment{
		{Path: first},
		{Path: writeFile(t, filepath.Join(dir, "notes.md"), "# notes")},
		{Path: writePNG(t, filepath.Join(dir, "second.png"))},
	})
	p := u.chats.pane("s1")
	p.editor.SetText("half a thought")
	r.settle(t)
	return u, r, f, p, first
}

// A click on an attached picture opens the picture screen on the attached
// pictures, and leaving it hands the box back as it was, the turn untouched.
func TestAnAttachedPictureOpensAmongTheAttachedOnes(t *testing.T) {
	u, r, f, p, _ := attachedPictures(t)
	open(t, u, r, "first.png")
	if got := shownNames(u); !slices.Equal(got, []string{"first.png", "second.png"}) {
		t.Errorf("it walks %q", got)
	}
	r.press(key.NameRightArrow)
	r.settle(t)
	if got := u.viewer.current().name(); got != "second.png" {
		t.Errorf("Right shows %s", got)
	}
	// a running turn animates, so it starts only once the screen is still
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.press(key.NameEscape)
	r.frames(10)
	if u.viewer.open {
		t.Error("Escape left the screen up")
	}
	if got := p.editor.Text(); got != "half a thought" || len(p.attached) != 3 {
		t.Errorf("the box came back with %q and %d files", got, len(p.attached))
	}
	if f.callsOf(api.ChatCancel.Name) > 0 {
		t.Error("Escape on the picture screen stopped the agent")
	}
}

// The × removes its file and opens nothing.
func TestAnAttachmentsCrossRemovesAndNeverOpens(t *testing.T) {
	u, r, _, p, first := attachedPictures(t)
	card := boundsOf(t, r, "first.png")
	var cross image.Rectangle
	for _, n := range r.nodes() {
		if n.Desc.Class == semantic.Button && n.Desc.Bounds.In(card) {
			cross = n.Desc.Bounds
		}
	}
	if cross.Empty() {
		t.Fatalf("no × on the card %v:\n%s", card, r.drawn())
	}
	at := cross.Min.Add(cross.Size().Div(2))
	r.hover(layout.FPt(at))
	r.click(t, layout.FPt(at))
	r.settle(t)
	if u.viewer.open || len(p.attached) != 2 {
		t.Fatalf("the × left %d files, screen open %v", len(p.attached), u.viewer.open)
	}
	if p.attached[0].Path == first {
		t.Error("the × removed another file")
	}
}

// A low card in the box keeps its end free past the name, where the × stands
// while the pointer is on it, and is filled as the island is.
func TestAnAttachmentsCrossCoversNoName(t *testing.T) {
	u, r, _, _ := bodyRigIn(t, api.ViewChat)
	r.reading = readsPending(u)
	dir := t.TempDir()
	const name = "a-long-name-of-notes.md"
	u.chats.attachIn("s1", []backend.Attachment{
		{Path: writeFile(t, filepath.Join(dir, name), "# notes")},
		{Path: writePNG(t, filepath.Join(dir, "next.png"))},
	})
	r.settle(t)
	rest, next := labelBox(t, r, name), labelBox(t, r, "next.png")
	right := next.Min.X - int(chatCardGap)
	img := renderGrounded(t, r)
	fill := img.RGBAAt(right-3, rest.Min.Y)
	if island := img.RGBAAt(next.Min.X, next.Min.Y-int(ui.Space(30))); fill != island {
		t.Errorf("the card is filled %v, want the island's %v", fill, island)
	}
	free := image.Rect(right-int(chatCardRemoveRoom), rest.Min.Y, right-2, rest.Min.Y+int(ui.Space(4)))
	for y := free.Min.Y; y < free.Max.Y; y++ {
		for x := free.Min.X; x < free.Max.X; x++ {
			if img.RGBAAt(x, y) != fill {
				t.Fatalf("the name reaches into the ×'s end at (%d,%d), inside %v", x, y, free)
			}
		}
	}
	r.hover(layout.FPt(rest.Min.Add(image.Pt(4, 4))))
	r.settle(t)
	var cross image.Rectangle
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if n.Desc.Class == semantic.Button && b.Min.X > rest.Min.X && b.Max.X <= next.Min.X && b.Dx() == b.Dy() {
			cross = b
		}
	}
	if cross.Empty() {
		t.Fatalf("no × over the card:\n%s", r.drawn())
	}
	writeShot(t, r, "card-cross.png")
	if cross.Min.X < free.Min.X {
		t.Errorf("the × at %v starts before the card's free end at x=%d", cross, free.Min.X)
	}
	if got := labelBox(t, r, "next.png"); got != next {
		t.Errorf("the neighbour moved from %v to %v", next, got)
	}
}

// The ghost card reads on a light theme: its dashes in the dragged box's tone
// and its glyph in the secondary text's gray, neither faded.
func TestTheDragGhostWearsTheBoxesTone(t *testing.T) {
	u, r, _, _, _ := dragFrames(t)
	r.theme.Palette, r.theme.Surface = ui.Light, ui.Light.Background
	u.onDrag(enter(300, 300, uriListMIME), r.invalidate)
	r.settle(t)
	held, ok := ghost(r)
	if !ok {
		t.Fatalf("no ghost:\n%s", r.drawn())
	}
	img := renderRig(t, r)
	darkest := func(box image.Rectangle) int {
		low := 255
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				low = min(low, int(img.RGBAAt(x, y).R))
			}
		}
		return low
	}
	const slack = 16
	th := r.theme
	dash := int(th.Over(ui.Alpha(th.Foreground, chatDragRingInk)).R)
	if got := darkest(held); got > dash+slack {
		t.Errorf("the ghost's darkest ink is %d, want the box's dashes, %d", got, dash)
	}
	middle := image.Rectangle{Min: held.Min.Add(held.Size().Div(3)), Max: held.Max.Sub(held.Size().Div(3))}
	if got, want := darkest(middle), int(th.MutedForeground.R); got > want+slack {
		t.Errorf("the ghost's glyph is %d, want the secondary gray, %d", got, want)
	}
}

// The × of a card's corner stands 8 past the file's name, in room the card
// keeps with no pointer on it, so nothing moves or is covered under one.
func TestAnAttachmentsRemoveStandsClearOfItsName(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	u.chats.attachIn("s1", []backend.Attachment{{Path: writeFile(t, filepath.Join(t.TempDir(), "release-notes-draft.md"), "x")}})
	r.settle(t)
	name := labelBox(t, r, "release-notes-draft.md")
	card, _ := r.smallestClickAt(name.Min.Add(image.Pt(2, 2)))
	remove, ok := r.smallestClickAt(image.Pt(card.Max.X-18, card.Min.Y+18))
	if !ok || remove == card {
		t.Fatalf("no × in the corner of the card %v:\n%s", card, r.drawn())
	}
	end := name.Min.X + drawn(r.theme.Text(ui.TextSM, "release-notes-draft.md").Weight(font.SemiBold).Layout, 5000).X
	if gap := remove.Min.X - end; gap != 8 {
		t.Errorf("%d between the name's end and the ×, want 8", gap)
	}
	r.hover(f32.Pt(float32(card.Min.X+4), float32(card.Min.Y+4)))
	if after, _ := r.smallestClickAt(name.Min.Add(image.Pt(2, 2))); after != card {
		t.Errorf("the card went from %v to %v under the pointer", card, after)
	}
}
