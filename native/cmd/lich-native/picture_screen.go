package main

// The screen a chat's picture or file card opens, in the sidebar's and the
// stage's place: the file's name and facts, its picture on the well, fitted or
// zoomed, and the arrows and small pictures of the other pictures of the same
// message.

import (
	"context"
	"image"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

type pictureScreen struct {
	open bool
	list messagePictures
	at   int
	// under is what the screen stands over, taken its first frame: a change
	// closes it, so a session or channel that goes away leaves nothing stuck.
	under  pictureUnder
	opened bool
	// size is a file's size where the screen reads no picture of it, sizeOK
	// false for one only its server can tell.
	size   int64
	sizeOK bool
	view   pictureView
	// large is the picture on screen where the card's is smaller than its file.
	large *remote[*previewImage]
	// full is every pixel of the picture on screen, read once it is zoomed past
	// its preview.
	full *remote[*fullPicture]
	// sharp is the file reduced to sharpAsked; sharpSize is the size drawn
	// now, settled at sharpDue.
	sharp                 *remote[*fullPicture]
	sharpSize, sharpAsked image.Point
	sharpDue              time.Time

	leave, copy, prev, next ui.Clickable
	copyTip, leaveTip       ui.Tooltip
	prevTip, nextTip        ui.Tooltip
	nameTip                 ui.Tooltip
	exits                   fileExits
	// copied is the key of the picture a copy landed of, set off the frame, and
	// shown from copiedAt while that picture is still the one on screen.
	copied   atomic.Pointer[string]
	copiedAt time.Time
	strip    pictureStrip
}

// pictureCopyToast is a failed copy's toast, one up at a time.
const pictureCopyToast = "picture-copy"

// pictureUnder is what Changes is told apart by, and the channel, Services and
// Changes itself.
type pictureUnder struct {
	gitUnder
	project, channel string
	services, git    bool
}

func (s *pictureScreen) current() picture { return s.list[s.at] }

// show opens the screen on the picture under key among list.
func (s *pictureScreen) show(list messagePictures, key string) {
	s.open, s.opened, s.list, s.strip = true, false, slices.Clone(list), pictureStrip{}
	s.moveTo(max(0, list.index(key)))
}

func (s *pictureScreen) moveTo(i int) {
	s.at = i
	s.view.reset()
	s.dropRead()
	s.copiedAt = time.Time{}
	s.copied.Store(nil)
	s.sizeOK = false
	if p := s.current(); p.server() == "" {
		if info, err := os.Stat(p.key); err == nil {
			s.size, s.sizeOK = info.Size(), true
		}
	}
}

// step moves by one picture either way, round from the ends.
func (s *pictureScreen) step(by int) {
	if n := len(s.list); n > 1 && by != 0 {
		s.moveTo((s.at + by + n) % n)
	}
}

func (s *pictureScreen) dropRead() {
	if s.large != nil {
		s.large.stop()
		s.large = nil
	}
	if s.full != nil {
		s.full.stop()
		s.full = nil
	}
	if s.sharp != nil {
		s.sharp.stop()
		s.sharp = nil
	}
	s.sharpSize, s.sharpAsked = image.Point{}, image.Point{}
}

func (s *pictureScreen) close() {
	if !s.open {
		return
	}
	s.open, s.list, s.view = false, nil, pictureView{}
	s.dropRead()
}

func (u *window) pictureUnder(v stageView) pictureUnder {
	n := pictureUnder{
		session: v.in.sessionID, console: u.model.consoleShown(), editor: v.editor,
		settings: u.settings.open, pulls: u.pulls.open, usage: u.usageView.open, extension: u.extension.open,
		services: u.model.servicesShown(), git: u.git.open,
	}
	if p, ok := u.model.project(); ok {
		n.project = p.ID
	}
	if u.model.channelsShown() {
		n.channel = u.model.channelShown()
	}
	return n
}

// actPicture runs the screen's clicks and keys, before the frame reads whether
// it has the window.
func (u *window) actPicture(gtx C, v stageView) {
	s := &u.viewer
	if !s.open {
		return
	}
	switch under := u.pictureUnder(v); {
	case !s.opened:
		s.under, s.opened = under, true
	case under != s.under:
		s.close()
		return
	}
	s.prune(u)
	leave := s.leave.Clicked(gtx)
	by := 0
	if s.prev.Clicked(gtx) {
		by--
	}
	if s.next.Clicked(gtx) {
		by++
	}
	for i, c := range s.strip.clicks(s.list) {
		if c.Clicked(gtx) {
			s.moveTo(i)
		}
	}
	// A dialog, a menu or the palette over the screen keeps its own keys.
	if u.terminalTakesKeys(gtx) && !u.theme.Overlays.Open() {
		keys, esc := pictureKeys(gtx, &s.view)
		by, leave = by+keys, leave || esc
	}
	if leave {
		s.close()
		u.model.invalidate()
		return
	}
	s.step(by)
	u.actPictureButtons(gtx)
}

// pictureKeys is how far Left and Right moved this frame, and whether Escape
// was pressed. The browser's zoom chords go to v, the numpad's among them: Gio
// names its keys as the others.
func pictureKeys(gtx C, v *pictureView) (by int, esc bool) {
	chord := func(name key.Name) key.Filter {
		return key.Filter{Name: name, Required: key.ModShortcut, Optional: key.ModShift}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow},
			chord("-"), chord("="), chord("+"), chord("0"))
		if !ok {
			return by, esc
		}
		if k, isKey := ev.(key.Event); isKey && k.State == key.Press {
			switch k.Name {
			case key.NameEscape:
				esc = true
			case key.NameLeftArrow:
				by--
			case key.NameRightArrow:
				by++
			case "-":
				v.steps--
			case "=", "+":
				v.steps++
			case "0":
				v.toFit = true
			}
		}
	}
}

// prune drops the other pictures that could not be read, from the arrows, the
// small pictures and the count; one still loading keeps its place.
func (s *pictureScreen) prune(u *window) {
	cur := s.current().key
	s.list = slices.DeleteFunc(s.list, func(p picture) bool {
		if p.key == cur || previewKindOf(p.key) != blobImage {
			return false
		}
		if h, ok := u.chats.thumbs[p.key]; ok && h.known() {
			return false
		}
		_, _, err := u.pictureImage(p)
		return err != nil
	})
	s.at = max(0, s.list.index(cur))
}

func (u *window) actPictureButtons(gtx C) {
	s := &u.viewer
	p := s.current()
	dir := p.dir
	if server := p.server(); server != "" && backend.ServerOf(dir) == "" {
		dir = backend.Key(server, dir)
	}
	s.exits.update(gtx, u.client, func(t ui.Toast) { u.toaster.Show(t) }, dir, p.rel)
	if s.copy.Clicked(gtx) {
		u.copyPicture(p)
	}
	if key := s.copied.Swap(nil); key != nil && *key == p.key {
		s.copiedAt = gtx.Now
	}
}

// copyPicture puts p's picture on this computer's clipboard, off the frame.
func (u *window) copyPicture(p picture) {
	read := u.pictureRead(p)
	s := &u.viewer
	go func() {
		ctx := context.Background()
		data, err := read(ctx)
		if err == nil {
			data, err = asPNG(data)
		}
		if err == nil {
			err = writeClipImage(ctx, data)
		}
		if err != nil {
			u.toaster.Show(ui.Toast{ID: pictureCopyToast, Variant: ui.ToastError, Title: i18n.T("chat.picture.copyFailed", i18n.Args{"name": p.name()}), Description: copyError(err)})
		} else {
			s.copied.Store(&p.key)
		}
		u.model.invalidate()
	}()
}

// pictureState is what the frame knows of the picture on screen: img nil for a
// file with none, loading or failed.
type pictureState struct {
	img     *previewImage
	loading bool
	err     error
	isImage bool
}

func (u *window) pictureState() pictureState {
	p := u.viewer.current()
	if previewKindOf(p.key) == blobImage {
		img, loading, err := u.pictureImage(p)
		return pictureState{img: u.pictureLarge(p, img), loading: loading, err: err, isImage: true}
	}
	st := pictureState{img: u.pictureLarge(p, u.thumb(p.key))}
	if r, ok := u.chats.thumbs[p.key]; ok {
		_, st.loading, _ = r.get()
	}
	return st
}

// pictureLarge is p, the picture on screen, at maxPreviewEdge: the card's until
// that is read, and for good where the card's is the whole file.
func (u *window) pictureLarge(p picture, card *previewImage) *previewImage {
	s := &u.viewer
	if card == nil || card.whole() {
		return card
	}
	if s.large == nil {
		s.large = &remote[*previewImage]{invalidate: u.model.invalidate}
		read, thumb := u.pictureRead(p), card.thumb
		s.large.want(p.key, "", func(ctx context.Context) (*previewImage, error) {
			if thumb {
				return readThumb(ctx, p.key)
			}
			data, err := read(ctx)
			if err != nil {
				return nil, err
			}
			return decodePreview(data)
		})
	}
	if large, _, _ := s.large.get(); large != nil {
		return large
	}
	return card
}

// facts is the line beside the name: a picture's dimensions, format and size,
// any other file's type and size.
func (s *pictureScreen) facts(st pictureState) string {
	if st.isImage {
		if st.img == nil {
			return ""
		}
		return st.img.caption()
	}
	var parts []string
	if t := fileType(s.current().name()); t != "" {
		parts = append(parts, t)
	}
	if s.sizeOK {
		parts = append(parts, formatBlobSize(int(s.size)))
	}
	return strings.Join(parts, " · ")
}

// pictureHeaderHeight is ui.ScreenHeader's line and the room round it.
var pictureHeaderHeight = ui.ScreenHeaderHeight + 2*ui.Space(2)

// layoutPicture is the screen on its island.
func (u *window) layoutPicture(gtx C, th *ui.Theme) {
	pullsIsland(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D {
		size := gtx.Constraints.Max
		head := gtx.Dp(pictureHeaderHeight)
		st := u.pictureState()
		// The body first: the header's percentage is what it fitted to.
		body := gtx
		body.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-head)))
		offsetBy(body, image.Pt(0, head), func(gtx C) D { return u.pictureBody(gtx, th, st) })
		header := gtx
		header.Constraints = layout.Exact(image.Pt(size.X, head))
		u.pictureHeader(header, th, st)
		return D{Size: size}
	})
}

func (u *window) pictureHeader(gtx C, th *ui.Theme, st pictureState) D {
	s := &u.viewer
	p := s.current()
	children := []layout.FlexChild{ui.Gap(1),
		layout.Rigid(func(gtx C) D {
			// A long name leaves the facts and the buttons their room.
			gtx.Constraints.Max.X /= 2
			return th.Tooltip(&u.root, &s.nameTip, p.shownPath()).Layout(gtx, th.Text(ui.TextSM, p.name()).Weight(font.SemiBold).Truncated().Layout)
		}),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, s.facts(st)).Muted().Truncated().Layout),
	}
	if len(s.list) > 1 {
		count := i18n.T("chat.picture.count", i18n.Args{"at": s.at + 1, "total": len(s.list)})
		children = append(children, layout.Rigid(th.Text(ui.TextXS, count).Muted().Layout), ui.Gap(2))
	}
	if st.isImage && st.img != nil {
		children = append(children, u.pictureZoom(th), ui.Gap(1), u.pictureCopy(th, gtx.Now))
	}
	// A file with no picture offers it in the middle of the well instead.
	if st.img != nil {
		tip := i18n.T("diff.binaryState.open")
		if s.exits.remote || p.server() != "" {
			tip = i18n.T("servers.remote.hereOnlyTip")
		}
		children = append(children, ui.Gap(1), pictureIcon(th, &u.root, &s.exits.open, &s.exits.openTip, icPictureOpen, i18n.T("diff.binaryState.open"), tip, p.server() != ""))
	}
	children = append(children, ui.Gap(1),
		pictureIcon(th, &u.root, &s.leave, &s.leaveTip, icPictureClose, i18n.T("chat.picture.close"), i18n.T("chat.picture.close"), false))
	return th.ScreenHeader(gtx, "", children...)
}

func (u *window) pictureCopy(th *ui.Theme, now time.Time) layout.FlexChild {
	s := &u.viewer
	glyph := icPictureCopy
	if now.Sub(s.copiedAt) < chatCopiedFor {
		glyph = icCheck
	}
	label := i18n.T("chat.picture.copy")
	button := pictureIcon(th, &u.root, &s.copy, &s.copyTip, glyph, label, label, false)
	if glyph != icCheck {
		return button
	}
	return layout.Rigid(func(gtx C) D {
		gtx.Execute(op.InvalidateCmd{At: s.copiedAt.Add(chatCopiedFor)})
		return layout.Flex{}.Layout(gtx, button)
	})
}

// pictureZoom is the percentage, which goes back to fitted, and from there to
// 100%.
func (u *window) pictureZoom(th *ui.Theme) layout.FlexChild {
	v := &u.viewer.view
	return layout.Rigid(func(gtx C) D {
		percent := strconv.Itoa(int(math.Round(float64(v.scale)*100))) + "%"
		if !v.zoomable || v.scale == v.fit && v.fit == 1 {
			// There is no other size to go to, so it is a fact, not a button.
			return layout.Inset{Left: ui.Space(2.5), Right: ui.Space(2.5)}.Layout(gtx, th.Text(ui.TextXS, percent).Weight(font.Medium).Layout)
		}
		label := i18n.T("chat.picture.actualSize")
		if v.scale != v.fit {
			label = i18n.T("chat.picture.fit")
		}
		b := th.Button(&v.zoom, percent)
		b.Variant = ui.VariantGhost
		return th.Tooltip(&u.root, &v.zoomTip, label).Layout(gtx, b.Layout)
	})
}

// A tiny picture is blown up by a whole factor until its longest side reaches
// viewerMinEdge.
const viewerMinEdge unit.Dp = 192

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

// dpSize is the picture at its own size, a file's pixel to a dp.
func (p *previewImage) dpSize(gtx C) image.Point {
	return image.Pt(max(1, gtx.Dp(unit.Dp(p.width))), max(1, gtx.Dp(unit.Dp(p.height))))
}
