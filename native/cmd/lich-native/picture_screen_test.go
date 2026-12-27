package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var shotFolder = filepath.FromSlash("/cfg/lich/artifacts/k1")

// pictureRig is the window under the strip on s1's chat holding items, with
// blobs in its artifact folder, once every picture has been read.
func pictureRig(t *testing.T, blobs map[string][]byte, items ...backend.ChatItem) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f, _ := bodyRigIn(t, api.ViewChat)
	f.mu.Lock()
	f.answers = map[string]any{api.ArtifactFolder.Name: api.ArtifactDir{Path: shotFolder}}
	f.blobs = blobs
	f.mu.Unlock()
	u.model.chat.history("s1", items)
	r.reading = readsPending(u)
	r.settle(t)
	return u, r, f
}

// readsPending is settle's wait on u's reads. One can start in a frame and
// land before it is asked about, so a new one counts as on its way and the
// frame that draws it runs.
func readsPending(u *window) func() bool {
	var seen [5]any
	return func() bool {
		now := [5]any{len(u.chats.thumbs), u.chats.pane("s1").artifacts.key, u.viewer.full, u.viewer.large, u.viewer.sharpAsked}
		fresh := now != seen
		seen = now
		return fresh || reading(u)
	}
}

// reading is whether a picture, or the folder one is read from, is still on
// its way.
func reading(u *window) bool {
	a := &u.chats.pane("s1").artifacts
	if _, loading, _ := a.get(); loading && a.key != "" {
		return true
	}
	for _, th := range u.chats.thumbs {
		if _, loading, _ := th.get(); loading {
			return true
		}
	}
	if u.viewer.full != nil {
		if _, loading, _ := u.viewer.full.get(); loading {
			return true
		}
	}
	// A reduction to a new size keeps the old one meanwhile, and is no load.
	if u.viewer.sharp != nil {
		if got, _, err := u.viewer.sharp.get(); err == nil && (got == nil || got.size != u.viewer.sharpAsked) {
			return true
		}
	}
	if u.viewer.large != nil {
		_, loading, _ := u.viewer.large.get()
		return loading
	}
	return false
}

func answered(text string) []backend.ChatItem {
	return []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "shoot it"},
		{ID: "a1", Kind: api.ItemAgent, Turn: 1, Text: text},
	}
}

// boundsOf is the box of what is drawn under label.
func boundsOf(t *testing.T, r *frameRig, label string) image.Rectangle {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			return n.Desc.Bounds
		}
	}
	t.Fatalf("nothing drawn under %q:\n%s", label, r.drawn())
	return image.Rectangle{}
}

// open clicks the picture or card named label.
func open(t *testing.T, u *window, r *frameRig, label string) {
	t.Helper()
	r.click(t, r.at(t, label))
	r.settle(t)
	if !u.viewer.open {
		t.Fatalf("a click on %q opened nothing:\n%s", label, r.drawn())
	}
}

func shownNames(u *window) []string {
	var names []string
	for _, p := range u.viewer.list {
		names = append(names, p.name())
	}
	return names
}

func threeShapes(t *testing.T) map[string][]byte {
	t.Helper()
	return map[string][]byte{"wide.png": gradientPNG(t, 320, 180), "tall.png": gradientPNG(t, 120, 400), "square.png": gradientPNG(t, 200, 200), "tiny.png": gradientPNG(t, 40, 40)}
}

func TestSeveralPicturesStandInRowsOfOneHeight(t *testing.T) {
	_, r, _ := pictureRig(t, threeShapes(t), answered("`wide.png`, `tall.png` and `square.png`")...)
	writeShot(t, r, "rows.png")
	wide, tall, square := boundsOf(t, r, "wide.png"), boundsOf(t, r, "tall.png"), boundsOf(t, r, "square.png")
	for name, c := range map[string]struct {
		box   image.Rectangle
		width int
	}{"wide": {wide, 277}, "tall": {tall, 47}, "square": {square, 156}} {
		if c.box.Dy() != 156 || c.box.Dx() != c.width {
			t.Errorf("%s is %v, want %dx156", name, c.box.Size(), c.width)
		}
	}
	if tall.Min.X-wide.Max.X != 8 || square.Min.X-tall.Max.X != 8 {
		t.Errorf("gaps %d and %d, want 8", tall.Min.X-wide.Max.X, square.Min.X-tall.Max.X)
	}
}

func TestOnePictureKeepsItsAspectAndHasNoArrows(t *testing.T) {
	u, r, _ := pictureRig(t, map[string][]byte{"foot.png": gradientPNG(t, 520, 240)}, answered("See `foot.png`.")...)
	if got := boundsOf(t, r, "foot.png").Size(); got != image.Pt(480, 221) {
		t.Errorf("alone it is %v, want 480x221", got)
	}
	open(t, u, r, "foot.png")
	writeShot(t, r, "alone.png")
	if r.shows(i18n.T("chat.picture.next")) || r.shows(i18n.T("chat.picture.count", i18n.Args{"at": 1, "total": 1})) {
		t.Errorf("one alone has arrows or a count:\n%s", r.drawn())
	}
	if !r.showsAll("520 × 240 · PNG · "+formatBlobSize(len(gradientPNG(t, 520, 240))), "100%") {
		t.Errorf("the header lacks the facts or the percentage:\n%s", r.drawn())
	}
	before := u.viewer.view.scale
	r.click(t, r.at(t, "100%"))
	r.settle(t)
	if u.viewer.view.scale != before {
		t.Error("a picture that fits went to another size")
	}
}

// The arrows, the small pictures and the count follow the message across its
// blocks, one entry per file, without the ones that cannot be read.
func TestTheScreenWalksTheMessagesPictures(t *testing.T) {
	u, r, _ := pictureRig(t, threeShapes(t),
		answered("First `wide.png` and `gone.png`\n\n- `tall.png`, `wide.png` again\n- `square.png`")...)
	open(t, u, r, "tall.png")
	writeShot(t, r, "opened.png")
	if got := shownNames(u); !slices.Equal(got, []string{"wide.png", "tall.png", "square.png"}) {
		t.Fatalf("it walks %q", got)
	}
	want := func(at int, what string) {
		t.Helper()
		r.settle(t)
		if u.viewer.at != at || !r.shows(i18n.T("chat.picture.count", i18n.Args{"at": at + 1, "total": 3})) {
			t.Errorf("%s: at %d, want %d:\n%s", what, u.viewer.at, at, r.drawn())
		}
	}
	want(1, "opened")
	r.press(key.NameRightArrow)
	want(2, "Right")
	r.press(key.NameRightArrow)
	want(0, "Right at the last")
	r.press(key.NameLeftArrow)
	want(2, "Left at the first")
	r.click(t, r.at(t, i18n.T("chat.picture.previous")))
	want(1, "the left arrow")
	r.click(t, r.at(t, i18n.T("chat.picture.next")))
	want(2, "the right arrow")
	u.viewer.strip.byKey[filepath.Join(shotFolder, "wide.png")].Click()
	want(0, "a small picture")
	r.press(key.NameEscape)
	r.settle(t)
	if u.viewer.open || u.fullScreen() {
		t.Error("Escape left the screen up")
	}
}

// Another message's picture opens on that message's alone, and a file two
// messages name opens on the one clicked.
func TestEachMessageHasItsOwnPictures(t *testing.T) {
	u, r, _ := pictureRig(t, threeShapes(t),
		backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 1, Text: "`wide.png`"},
		backend.ChatItem{ID: "u2", Kind: api.ItemUser, Turn: 2, Text: "again"},
		backend.ChatItem{ID: "a2", Kind: api.ItemAgent, Turn: 2, Text: "`tall.png` and `square.png`"})
	open(t, u, r, "square.png")
	if got := shownNames(u); !slices.Equal(got, []string{"tall.png", "square.png"}) {
		t.Errorf("it walks %q", got)
	}
}

func TestTheScreenTakesTheWindowAndLeavesWithItsSession(t *testing.T) {
	for name, leave := range map[string]func(*window, *testing.T, *frameRig){
		"×":                  func(u *window, t *testing.T, r *frameRig) { r.click(t, r.at(t, i18n.T("chat.picture.close"))) },
		"Agents in the rail": func(u *window, _ *testing.T, _ *frameRig) { u.showAgents() },
		"Settings":           func(u *window, _ *testing.T, _ *frameRig) { u.settings.open = true },
		"the session closing": func(u *window, _ *testing.T, _ *frameRig) {
			u.model.mu.Lock()
			u.model.projects[0].Sessions = nil
			u.model.mu.Unlock()
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := pictureRig(t, threeShapes(t), answered("`wide.png`")...)
			open(t, u, r, "wide.png")
			if !u.fullScreen() || !u.stageCovered() || r.shows(i18n.T("sidebar.sessionSidebar.newSessionButton")) {
				slid(t, r)
				if r.shows(i18n.T("sidebar.sessionSidebar.newSessionButton")) {
					t.Errorf("the screen did not take the window:\n%s", r.drawn())
				}
			}
			leave(u, t, r)
			slid(t, r)
			if u.viewer.open {
				t.Error("the screen stayed up")
			}
		})
	}
}

// A picture the preview shrank is read whole for 100%, dragged and scrolled
// there, and let go of as the screen closes.
func TestActualSizeReadsTheWholeFileAndPans(t *testing.T) {
	u, r, _ := pictureRig(t, map[string][]byte{"big.png": gradientPNG(t, 3000, 2400)}, answered("`big.png`")...)
	open(t, u, r, "big.png")
	v := &u.viewer.view
	fitted := v.scale
	if fitted >= 1 || u.viewer.full != nil {
		t.Fatalf("opened at %v, whole file %v", fitted, u.viewer.full)
	}
	middle := boundsOf(t, r, "big.png").Min.Add(boundsOf(t, r, "big.png").Max).Div(2)
	at := f32.Pt(float32(middle.X), float32(middle.Y))
	v.zoom.Click()
	r.settle(t)
	writeShot(t, r, "actual.png")
	if v.scale != 1 || !r.shows("100%") || v.pan.X <= 0 || v.pan.Y != 0 {
		t.Fatalf("the percentage: at %v, pan %v", v.scale, v.pan)
	}
	full, _, err := u.viewer.full.get()
	if err != nil || full == nil || len(full.tiles) != 4 || full.tiles[3].at != image.Rect(2048, 2048, 3000, 2400) {
		t.Fatalf("the whole file in tiles: %+v, %v", full, err)
	}
	start := v.pan
	r.dragAcross(at, at.Sub(f32.Pt(50, 30)))
	if v.scale != 1 || v.pan != start.Add(f32.Pt(50, 30)) {
		t.Errorf("a drag: at %v, pan %v from %v", v.scale, v.pan, start)
	}
	dragged := v.pan
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 100)})
	r.settle(t)
	if v.pan != dragged.Add(f32.Pt(0, 100)) {
		t.Errorf("the wheel: pan %v from %v", v.pan, dragged)
	}
	// The last tile draws the file's own pixels at the bottom right.
	v.pan = f32.Pt(1<<20, 1<<20)
	r.settle(t)
	area := boundsOf(t, r, "big.png")
	p := image.Pt(area.Max.X-10, area.Max.Y-10)
	file := p.Sub(area.Min).Add(v.pan.Round())
	want := color.NRGBA{R: uint8(30 + file.X%200), G: uint8(40 + file.Y%200), B: 90, A: 255}
	if got := renderRig(t, r).RGBAAt(p.X, p.Y); !inkNear(got, want) {
		t.Errorf("at %v of the file: %v, want %v (pan %v, area %v)", file, got, want, v.pan, area)
	}
	r.click(t, r.at(t, "100%"))
	r.settle(t)
	if v.scale != fitted {
		t.Errorf("the percentage: at %v, want fitted %v", v.scale, fitted)
	}
	r.press(key.NameEscape)
	r.settle(t)
	if u.viewer.full != nil || u.viewer.list != nil {
		t.Error("the closed screen keeps the file")
	}
}

func TestATinyPictureIsScaledUpAndGoesToItsSize(t *testing.T) {
	u, r, _ := pictureRig(t, threeShapes(t), answered("`tiny.png`")...)
	open(t, u, r, "tiny.png")
	if !r.shows("500%") {
		t.Fatalf("a tiny one is not scaled up:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "500%"))
	r.settle(t)
	if !r.shows("100%") {
		t.Errorf("the percentage did not go to 100%%:\n%s", r.drawn())
	}
}

// A file with no picture, a broken PDF among them, offers the desktop's
// application for it.
func TestAFileWithNoPictureOffersItsApplication(t *testing.T) {
	for _, name := range []string{"notes.md", "hover-spec.pdf"} {
		t.Run(name, func(t *testing.T) {
			path := writeFile(t, filepath.Join(t.TempDir(), name), "not a picture")
			u, r, f := pictureRig(t, nil, backend.ChatItem{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "read", Files: []string{path}})
			u.viewer.show(messagePictures{attachedPicture(path)}, path)
			r.settle(t)
			writeShot(t, r, "no-picture-"+name+".png")
			if !r.showsAll(i18n.T("chat.picture.noPreview"), fileType(name)+" · "+formatBlobSize(len("not a picture"))) || r.shows(i18n.T("chat.picture.copy")) {
				t.Fatalf("the screen of a file with no picture:\n%s", r.drawn())
			}
			r.click(t, r.at(t, i18n.T("diff.binaryState.open")))
			body := f.waitCall(t, api.SystemOpenFile.Name)
			dir, _ := json.Marshal(filepath.Dir(path))
			if !strings.Contains(body, string(dir)) || !strings.Contains(body, name) {
				t.Errorf("asked %s", body)
			}
		})
	}
}

// The person's attached pictures stand as themselves, and walk each other; a
// file with no picture keeps its card.
func TestAttachedPicturesStandAsThemselves(t *testing.T) {
	dir := t.TempDir()
	one := writeFile(t, filepath.Join(dir, "one.png"), string(gradientPNG(t, 320, 180)))
	two := writeFile(t, filepath.Join(dir, "two.png"), string(gradientPNG(t, 200, 200)))
	notes := writeFile(t, filepath.Join(dir, "notes.md"), "# notes")
	u, r, _ := pictureRig(t, nil, backend.ChatItem{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "look", Files: []string{one, notes, two}})
	writeShot(t, r, "attached.png")
	// The contract changed: a sent picture stood 156 high, and a sent file
	// with no picture was a square card with its name's extension apart.
	if got := boundsOf(t, r, "one.png").Size(); got != image.Pt(199, 112) {
		t.Errorf("an attached picture is %v, want 199x112", got)
	}
	if !r.showsAll("notes.md", "MD · 7 B") {
		t.Errorf("the file with no picture lost its card:\n%s", r.drawn())
	}
	open(t, u, r, "two.png")
	if got := shownNames(u); !slices.Equal(got, []string{"one.png", "two.png"}) {
		t.Errorf("it walks %q", got)
	}
}

// A picture on a server is read through its /blob, and its application is out
// of reach from here.
func TestAServersPicture(t *testing.T) {
	data := gradientPNG(t, 320, 180)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/blob" && r.URL.Query().Get("path") == "/srv/drop" && r.URL.Query().Get("rel") == "far.png" {
			_, _ = w.Write(data)
			return
		}
		_, _ = w.Write([]byte("null"))
	}))
	t.Cleanup(srv.Close)
	at, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(at.Port())
	u, r, _, _ := bodyRigIn(t, api.ViewChat)
	if _, err := u.client.AddServer("box", backend.Runtime{Port: port, Token: "tok"}); err != nil {
		t.Fatal(err)
	}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "look", Files: []string{backend.Key("box", "/srv/drop/far.png")}}})
	r.reading = readsPending(u)
	r.settle(t)
	open(t, u, r, "far.png")
	writeShot(t, r, "server.png")
	if st := u.pictureState(); st.img == nil || st.img.width != 320 {
		t.Fatalf("not read from the server: %+v", st)
	}
	// Copy reads through the same door.
	if got, err := u.pictureRead(u.viewer.current())(t.Context()); err != nil || !bytes.Equal(got, data) {
		t.Errorf("copy would read %d bytes, %v", len(got), err)
	}
	u.viewer.exits.open.Click()
	r.settle(t)
	if !u.viewer.exits.remote {
		t.Error("a server's file opens here")
	}
}

// Back from the screen the conversation is where it was, an agent's and a
// channel's.
func TestBackFromAPictureTheChatHasNotMoved(t *testing.T) {
	all := userTurns(60)
	items := slices.Insert(slices.Clone(all), len(all)/2, backend.ChatItem{ID: "shot", Kind: api.ItemAgent, Turn: 30, Text: "`wide.png`"})
	u, r, _ := pictureRig(t, threeShapes(t), items...)
	p := u.chats.pane("s1")
	scrollTo(t, r, "wide.png")
	before := p.list.Position
	if !before.BeforeEnd {
		t.Fatal("the chat was not scrolled up")
	}
	open(t, u, r, "wide.png")
	slid(t, r)
	r.press(key.NameEscape)
	slid(t, r)
	r.settle(t)
	if after := p.list.Position; after.First != before.First || after.Offset != before.Offset {
		t.Errorf("back at %d+%d, left at %d+%d", after.First, after.Offset, before.First, before.Offset)
	}
}

func TestAChannelsPicturesOpenAndComeBack(t *testing.T) {
	dir := t.TempDir()
	one := writeFile(t, filepath.Join(dir, "one.png"), string(gradientPNG(t, 320, 180)))
	two := writeFile(t, filepath.Join(dir, "two.png"), string(gradientPNG(t, 200, 200)))
	u, r, f, _ := bodyRigIn(t, api.ViewChat)
	f.mu.Lock()
	f.answers = map[string]any{api.ArtifactFolder.Name: api.ArtifactDir{Path: shotFolder}}
	f.blobs = threeShapes(t)
	f.mu.Unlock()
	u.channels = newChannelsScreen()
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}}}})
	u.model.channels.setThread("c1", []api.ChannelMessage{
		{ID: 1, Kind: api.MessagePost, Text: "mine", Files: []string{one}},
		{ID: 2, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "`wide.png` and `tall.png`", Files: []string{two}},
	})
	u.channels.loaded["c1"] = "1"
	u.model.openChannel("c1")
	r.reading = readsPending(u)
	r.settle(t)
	writeShot(t, r, "channel.png")
	for label, want := range map[string][]string{
		"one.png":  {"one.png"},
		"tall.png": {"wide.png", "tall.png", "two.png"},
		"two.png":  {"wide.png", "tall.png", "two.png"},
	} {
		open(t, u, r, label)
		if got := shownNames(u); !slices.Equal(got, want) {
			t.Errorf("%s walks %q, want %q", label, got, want)
		}
		r.press(key.NameEscape)
		slid(t, r)
		r.settle(t)
		if u.viewer.open || u.model.channelShown() != "c1" || !u.model.channelsShown() {
			t.Fatalf("%s: back on open %v, channel %q", label, u.viewer.open, u.model.channelShown())
		}
	}
}

func TestViewerScale(t *testing.T) {
	room := image.Pt(1000, 600)
	tests := []struct {
		name       string
		size, room image.Point
		want       float32
	}{
		{"wider than the room shrinks to its width", image.Pt(2000, 500), room, 0.5},
		{"taller than the room shrinks to its height", image.Pt(800, 1200), room, 0.5},
		{"fits and is big enough stays as is", image.Pt(800, 400), room, 1},
		{"tiny grows by the whole factor that reaches the minimum", image.Pt(48, 48), room, 4},
		{"just short of the minimum doubles", image.Pt(191, 20), room, 2},
		{"exactly the minimum stays as is", image.Pt(192, 100), room, 1},
		{"tiny in a short room grows only by what fits whole", image.Pt(40, 40), image.Pt(1000, 130), 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := viewerScale(tt.size, tt.room, 192); got != tt.want {
				t.Errorf("viewerScale(%v) = %v, want %v", tt.size, got, tt.want)
			}
		})
	}
}

// Among several, the picture on screen stays as it was put.
func TestActualSizeHoldsAmongSeveral(t *testing.T) {
	u, r, _ := pictureRig(t, map[string][]byte{"big.png": gradientPNG(t, 3000, 2400), "wide.png": gradientPNG(t, 320, 180)}, answered("`big.png` and `wide.png`")...)
	open(t, u, r, "big.png")
	u.viewer.view.zoom.Click()
	r.settle(t)
	r.frames(2)
	if u.viewer.view.scale != 1 || u.viewer.full == nil {
		t.Errorf("at %v, the whole file %v after two more frames", u.viewer.view.scale, u.viewer.full)
	}
}

// Back from the screen a channel's thread is where it was.
func TestBackFromAPictureTheChannelHasNotMoved(t *testing.T) {
	u, r, f, _ := bodyRigIn(t, api.ViewChat)
	f.mu.Lock()
	f.answers = map[string]any{api.ArtifactFolder.Name: api.ArtifactDir{Path: shotFolder}}
	f.blobs = threeShapes(t)
	f.mu.Unlock()
	var msgs []api.ChannelMessage
	for i := range 60 {
		m := api.ChannelMessage{ID: int64(i + 1), Kind: api.MessagePost, Text: fmt.Sprintf("message %d", i)}
		if i == 30 {
			m.Author, m.AuthorLabel, m.Text = "s1", "Atlas", "`wide.png`"
		}
		msgs = append(msgs, m)
	}
	u.channels = newChannelsScreen()
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}}}})
	u.model.channels.setThread("c1", msgs)
	u.channels.loaded["c1"] = "1"
	u.model.openChannel("c1")
	r.reading = readsPending(u)
	r.settle(t)
	p := u.channels.pane("c1")
	scrollTo(t, r, "wide.png")
	before := p.list.Position
	if !before.BeforeEnd {
		t.Fatal("the thread was not scrolled up")
	}
	open(t, u, r, "wide.png")
	slid(t, r)
	r.press(key.NameEscape)
	slid(t, r)
	r.settle(t)
	if after := p.list.Position; after.First != before.First || after.Offset != before.Offset {
		t.Errorf("back at %d+%d, left at %d+%d", after.First, after.Offset, before.First, before.Offset)
	}
}

// scrollTo scrolls the list up until label stands clear of the header and the
// composer, so a click reaches it.
func scrollTo(t *testing.T, r *frameRig, label string) {
	t.Helper()
	for range 60 {
		if r.shows(label) {
			if b := boundsOf(t, r, label); b.Min.Y > 150 && b.Max.Y < 600 {
				return
			}
		}
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(800, 400), Scroll: f32.Pt(0, -150)})
		r.settle(t)
	}
	t.Fatalf("%q never came into view:\n%s", label, r.drawn())
}

// wellRect is where the picture's well is in the window: the island under the
// header, over the small pictures when there are others.
func wellRect(many bool) image.Rectangle {
	side := int(ui.Space(2))
	foot := side
	if many {
		foot = int(2*ui.Space(2) + pictureSmallH + 2*ui.Space(1))
	}
	return image.Rect(bareEdge+side, int(topbarHeight+pictureHeaderHeight), 1440-int(gutter)-side, 900-int(gutter)-foot)
}

// At 100% a picture that does not fit reaches the well's edges, on the axis it
// does not fit on alone, and pans to its four corners.
func TestActualSizeFillsTheWell(t *testing.T) {
	well := wellRect(false)
	for name, c := range map[string]struct{ w, h int }{
		"both axes": {3000, 2400},
		"too wide":  {3000, 300},
		"too tall":  {300, 2400},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := pictureRig(t, map[string][]byte{"big.png": gradientPNG(t, c.w, c.h)}, answered("`big.png`")...)
			open(t, u, r, "big.png")
			fitted := boundsOf(t, r, "big.png")
			if !fitted.In(well.Inset(1)) {
				t.Errorf("fitted it is %v, want inside the well %v", fitted, well)
			}
			u.viewer.view.zoom.Click()
			r.settle(t)
			want := well
			if c.w < well.Dx() {
				want.Min.X = well.Min.X + (well.Dx()-c.w)/2
				want.Max.X = want.Min.X + c.w
			}
			if c.h < well.Dy() {
				want.Min.Y = well.Min.Y + (well.Dy()-c.h)/2
				want.Max.Y = want.Min.Y + c.h
			}
			if got := boundsOf(t, r, "big.png"); got != want {
				t.Fatalf("at 100%% it is %v, want %v", got, want)
			}
			most := f32.Pt(float32(c.w-want.Dx()), float32(c.h-want.Dy()))
			for _, pan := range []f32.Point{{}, {X: most.X}, {Y: most.Y}, most} {
				u.viewer.view.pan = pan
				r.settle(t)
				if u.viewer.view.pan != pan {
					t.Errorf("pan %v was held to %v", pan, u.viewer.view.pan)
				}
			}
			u.viewer.view.pan = f32.Pt(1<<20, 1<<20)
			r.settle(t)
			if u.viewer.view.pan != most {
				t.Errorf("the furthest pan is %v, want %v", u.viewer.view.pan, most)
			}
		})
	}
}

// The arrows stand over a picture that reaches them, and take their own click.
func TestTheArrowsStandOverAPictureAtActualSize(t *testing.T) {
	u, r, _ := pictureRig(t, map[string][]byte{"big.png": gradientPNG(t, 3000, 2400), "wide.png": gradientPNG(t, 320, 180)}, answered("`big.png` and `wide.png`")...)
	open(t, u, r, "big.png")
	u.viewer.view.zoom.Click()
	r.settle(t)
	if got := boundsOf(t, r, "big.png"); got != wellRect(true) {
		t.Fatalf("at 100%% it is %v, want %v", got, wellRect(true))
	}
	r.click(t, r.at(t, i18n.T("chat.picture.next")))
	r.settle(t)
	if u.viewer.at != 1 {
		t.Errorf("the arrow over the picture did not move on: at %d", u.viewer.at)
	}
}
