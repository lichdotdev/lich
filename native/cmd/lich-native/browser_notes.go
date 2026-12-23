package main

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// Notes on the page: with the bar's Select on, the pointer stops reaching the
// page; the element under it is outlined and a click opens a note on it.
// Notes collect in a tray over the page's bottom, each element pinned where it
// now stands, and reach the session's agent as one message, with the sketch
// (browser_sketch.go) when there is one. The page only reports
// what is where: the outline, the pins and the note are the pane's.

var (
	icBrowserPick = icons.Lucide("square-dashed-mouse-pointer")
	icNoteRemove  = icons.Lucide("x")
)

// noteRelocate is how often noted elements are looked up again while their
// pins show: a page scrolls, reflows and animates with no event the pane
// hears. After the person turns the wheel they are looked up every
// noteFollow for noteFollowFor, the length of the page's smooth scroll and
// then some: at the slow pace the outlines trailed the page by a step.
const (
	noteRelocate  = 400 * time.Millisecond
	noteFollow    = 30 * time.Millisecond
	noteFollowFor = 700 * time.Millisecond
)

// noteHoverGlide is how long the pick's outline takes to slide from one
// element to the next under the pointer, the variant the maintainer chose
// over a jump, a 100 ms slide and a cross-fade.
const noteHoverGlide = 160 * time.Millisecond

// browserNote is one note: the element as it was picked, what the person
// wrote, and where the element stands now (empty when it left the page).
type browserNote struct {
	el          api.BrowserElement
	text        string
	box         api.BrowserRect
	row, remove ui.Clickable
	pin         ui.Clickable
}

// browserNotes is one pane's pick and its notes.
type browserNotes struct {
	// chipMotion grows the bar or the folded tab in; chipKey is which one
	// stands.
	chipMotion panelMotion
	chipKey    string
	// cuts are where the notes drew over the page in the last layout, local to
	// it: a page the window draws itself is left out there (webview.Page.Place).
	cuts []image.Rectangle
	// rings are the outlines the notes drew over the page in the last layout,
	// which a page the window draws itself draws over its own content.
	rings   []pageRing
	picking bool
	// drawing is the pencil, on instead of the pick; stroking is a drag of it
	// under way. strokes are the sketch, drawn on the page at sketchURL.
	// erasing is the pencil turned eraser: a press or a drag takes strokes
	// off instead of drawing one.
	drawing, stroking, erasing bool
	drawMode                   sketchMode
	strokes                    []sketchStroke
	sketchURL                  string
	// sketchPast is the sketch before each stroke drawn and each erasing, for
	// Ctrl+Z.
	sketchPast [][]sketchStroke
	// The eraser's drag (browser_sketch_eraser.go): where the pointer is,
	// whether it is over the page, and the trail it leaves.
	rubAt    f32.Point
	rubOver  bool
	rubTrail []rubPoint
	// trailOnPage is the eraser trail's outline in the last layout, in CSS
	// pixels, which a page the window draws itself draws over its content.
	trailOnPage []f32.Point
	// The bar's widgets (browser_notes_dock.go). dock is its tag for the
	// pointer, and docked how tall it stood last frame, off the page's bottom.
	selectTool, drawTool, unfold, sketchGone ui.Clickable
	selectHint                               ui.Tooltip
	drawHint                                 ui.Tooltip
	shapeMenuTrigger                         ui.Clickable
	shapeMenuMenu                            ui.MenuState
	shapeMenuHint                            ui.Tooltip
	fold, eraser                             ui.IconActionState
	inks                                     []ui.Clickable
	dock                                     int
	docked                                   int
	// hover is the element under the pointer while picking; its outline
	// glides from hoverFrom, where it stood at hoverAt.
	hover     api.BrowserElement
	hoverFrom api.BrowserRect
	hoverAt   time.Time
	// draft is the element the note popover is open on; editing is the note
	// it edits, -1 for a new one.
	draft       api.BrowserElement
	editing     int
	open        bool
	focusEditor bool
	// openedAt is when the popover opened, for its animate-in.
	openedAt time.Time
	// trayShown is when the tray appeared, for its animate-in.
	trayShown time.Time
	editor    widget.Editor
	// closing is the tray's note about all of them, the message's last words.
	closing widget.Editor
	// closingHeight is how tall closing stood last frame, for the tray's height.
	closingHeight int
	// headHeight is how tall the tray's head stood last frame, the same way.
	headHeight       int
	add, cancel, del ui.Clickable
	clear, send      ui.Clickable
	list             []*browserNote
	rows             layout.List
	found            chan foundElement
	located          chan locatedNotes
	sent             chan sentNotes
	failed           chan string
	// failure is why the last send failed, shown in the tray until the next.
	failure     string
	failureList widget.List
	nextLocate  time.Time
	// reveal is the selector of a note opened from the tray or its pin,
	// which the next lookup scrolls into view first.
	reveal string
	// followUntil is when the fast lookups after a scroll end.
	followUntil time.Time
}

// sentNotes is what a send took: the notes, how many strokes of the sketch,
// and the closing note.
type sentNotes struct {
	notes   []*browserNote
	strokes int
	closing string
}

// foundElement is the element a probe found, and whether a click asked for
// it, which opens a note on it.
type foundElement struct {
	el   api.BrowserElement
	open bool
}

// locatedNotes is where the elements selectors find stand; with draft set,
// the last one is the element a new note is open on.
type locatedNotes struct {
	selectors []string
	boxes     []api.BrowserRect
	draft     bool
}

func newBrowserNotes() browserNotes {
	n := browserNotes{found: make(chan foundElement, 4), located: make(chan locatedNotes, 1), sent: make(chan sentNotes, 4), failed: make(chan string, 1), inks: make([]ui.Clickable, len(cardColorNames))}
	n.rows.Axis = layout.Vertical
	return n
}

// offer hands v to the frame, dropping the oldest value when the frame has not
// taken the last ones yet: only the newest matters.
func offer[T any](ch chan T, v T) {
	for {
		select {
		case ch <- v:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}

// setPicking turns the pick on or off; off drops the outline and an open
// note, keeping the notes.
func (n *browserNotes) setPicking(on bool) {
	n.picking = on
	n.hover = api.BrowserElement{}
	if on {
		n.drawing, n.stroking, n.erasing = false, false, false
	} else {
		n.open = false
	}
}

// setHover outlines el, the element under the pointer at now. A new element
// starts the outline's glide from where it stands; the first one under the
// pointer, or the same one answered again, is outlined where it is.
func (n *browserNotes) setHover(el api.BrowserElement, now time.Time) {
	if el.Selector != n.hover.Selector {
		from := el.Box
		if n.hover.Label != "" {
			from = n.hoverBox(now)
		}
		n.hoverFrom, n.hoverAt = from, now
	}
	n.hover = el
}

// hoverBox is where the outline of the element under the pointer stands at
// now, on its glide from the element before.
func (n *browserNotes) hoverBox(now time.Time) api.BrowserRect {
	f := easeInOutQuad(progress(now.Sub(n.hoverAt), noteHoverGlide))
	at := func(from, to int) int { return from + int(math.Round(float64(f)*float64(to-from))) }
	a, b := n.hoverFrom, n.hover.Box
	return api.BrowserRect{X: at(a.X, b.X), Y: at(a.Y, b.Y), W: at(a.W, b.W), H: at(a.H, b.H)}
}

// gliding is whether the outline is still on its way at now.
func (n *browserNotes) gliding(now time.Time) bool {
	return now.Before(n.hoverAt.Add(noteHoverGlide))
}

func easeInOutQuad(t float32) float32 {
	if t < 0.5 {
		return 2 * t * t
	}
	return 1 - (2-2*t)*(2-2*t)/2
}

// openNote opens the popover on el, for note i or a new one (-1).
func (n *browserNotes) openNote(el api.BrowserElement, i int) {
	if !n.open {
		n.openedAt = time.Now()
	}
	n.draft, n.editing, n.open, n.focusEditor = el, i, true, true
	n.hover = api.BrowserElement{}
	text := ""
	if i >= 0 {
		text = n.list[i].text
	}
	n.editor.SetText(text)
	n.editor.SetCaret(len([]rune(text)), len([]rune(text)))
}

// openListed opens the popover on note i and has the next lookup, right
// away, scroll its element into view: the box the tray knows may stand off
// the page's viewport, where the popover would open far from it.
func (n *browserNotes) openListed(gtx C, i int) {
	el := n.list[i].el
	el.Box = n.list[i].box
	n.openNote(el, i)
	n.reveal, n.nextLocate = el.Selector, time.Time{}
	gtx.Execute(op.InvalidateCmd{})
}

// draftBox is where the element the popover is open on stands now.
func (n *browserNotes) draftBox() api.BrowserRect {
	if n.editing >= 0 && n.editing < len(n.list) {
		return n.list[n.editing].box
	}
	return n.draft.Box
}

// written is whether the popover holds a note to keep: blank is not one.
func (n *browserNotes) written() bool { return strings.TrimSpace(n.editor.Text()) != "" }

// commit keeps the popover's note, replacing the one it edits; a blank one
// stays open.
func (n *browserNotes) commit() {
	if !n.written() {
		return
	}
	text := n.editor.Text()
	if n.editing >= 0 && n.editing < len(n.list) {
		n.list[n.editing].text = text
	} else {
		n.list = append(n.list, &browserNote{el: n.draft, text: text, box: n.draft.Box})
	}
	n.open = false
}

// drop removes note i.
func (n *browserNotes) drop(i int) {
	n.list = append(n.list[:i], n.list[i+1:]...)
	n.open = false
}

// probeElement asks for the element under x,y of the page; open asks for the
// note popover on it. Hover probes queued behind one in flight merge.
func (u *window) probeElement(p *browserPaneUI, session string, x, y float64, open bool) {
	merge := "hover"
	if open {
		merge = ""
	}
	p.queue.push(browserCall{merge: merge, send: func(ctx context.Context) error {
		el, err := u.client.For(session).BrowserElementAt(ctx, session, x, y)
		if err != nil {
			return fmt.Errorf("element at: %w", err)
		}
		offer(p.notes.found, foundElement{el: el, open: open})
		u.model.invalidate()
		return nil
	}})
}

// relocateNotes looks the noted elements up again, and the one a new note
// is open on, first scrolling the one opened from the tray into view.
func (u *window) relocateNotes(p *browserPaneUI, session string) {
	selectors := make([]string, 0, len(p.notes.list)+1)
	for _, n := range p.notes.list {
		selectors = append(selectors, n.el.Selector)
	}
	draft := p.notes.open && p.notes.editing < 0
	if draft {
		selectors = append(selectors, p.notes.draft.Selector)
	}
	reveal := p.notes.reveal
	p.notes.reveal = ""
	merge := "locate"
	if reveal != "" {
		// The lookups queued behind a reveal must not merge it away.
		merge = ""
	}
	p.queue.push(browserCall{merge: merge, send: func(ctx context.Context) error {
		boxes, err := u.client.For(session).BrowserLocate(ctx, session, selectors, reveal)
		if err != nil {
			return fmt.Errorf("locate notes: %w", err)
		}
		offer(p.notes.located, locatedNotes{selectors: selectors, boxes: boxes, draft: draft})
		u.model.invalidate()
		return nil
	}})
}

// takeFound applies what the probes and lookups answered since last frame,
// and looks the noted elements up again when it is time.
func (u *window) takeFound(gtx C, p *browserPaneUI, session string) {
	n := &p.notes
	for done := false; !done; {
		select {
		case f := <-n.found:
			switch {
			case !n.picking || n.open:
			case f.open && f.el.Label != "":
				n.openNote(f.el, -1)
			case !f.open:
				n.setHover(f.el, gtx.Now)
			}
		case l := <-n.located:
			n.applyBoxes(l)
		case sent := <-n.sent:
			n.delivered(sent.notes)
			n.strokes, n.sketchPast = n.strokes[min(sent.strokes, len(n.strokes)):], nil
			if n.closing.Text() == sent.closing {
				n.closing.SetText("")
			}
		case why := <-n.failed:
			n.failure, n.failureList.Position = why, layout.Position{}
		default:
			done = true
		}
	}
	if len(n.list) == 0 && !n.open {
		return
	}
	if !gtx.Now.Before(n.nextLocate) {
		every := noteRelocate
		if gtx.Now.Before(n.followUntil) {
			every = noteFollow
		}
		n.nextLocate = gtx.Now.Add(every)
		u.relocateNotes(p, session)
	}
	gtx.Execute(op.InvalidateCmd{At: n.nextLocate})
}

// applyBoxes moves each pin to where its element stands, unless the notes
// changed since the lookup left.
func (n *browserNotes) applyBoxes(l locatedNotes) {
	if l.draft && len(l.selectors) > 0 && len(l.boxes) == len(l.selectors) {
		last := len(l.selectors) - 1
		if n.open && n.editing < 0 && n.draft.Selector == l.selectors[last] {
			n.draft.Box = l.boxes[last]
		}
		l.selectors, l.boxes = l.selectors[:last], l.boxes[:last]
	}
	if len(l.selectors) != len(n.list) || len(l.boxes) != len(n.list) {
		return
	}
	for i, note := range n.list {
		if note.el.Selector != l.selectors[i] {
			return
		}
	}
	for i, note := range n.list {
		note.box = l.boxes[i]
	}
}

// notesPointer handles the pointer while picking: a move outlines the element
// under it, a press opens a note on it. Nothing reaches the page.
func (u *window) notesPointer(gtx C, p *browserPaneUI, session string, x, y float64, e pointer.Event) {
	n := &p.notes
	switch e.Kind {
	case pointer.Press:
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
		u.layoutStage.focus = browserPaneOf(session)
		if !n.open && e.Buttons.Contain(pointer.ButtonPrimary) {
			u.probeElement(p, session, x, y, true)
		}
	case pointer.Move, pointer.Drag:
		if !n.open {
			u.probeElement(p, session, x, y, false)
		}
	case pointer.Leave:
		n.hover = api.BrowserElement{}
	}
}

// notesKey takes the keys of the pick and the pencil from the page:
// Ctrl+Shift+X (Cmd on macOS) turns the pick on and off, Ctrl+Shift+D the
// pencil, Esc closes the note
// or stops the tool, Ctrl+Z takes back the last stroke and Ctrl+Enter sends
// what waits. It reports whether it took e.
func (u *window) notesKey(p *browserPaneUI, session string, e key.Event) bool {
	if e.State != key.Press {
		return false
	}
	n := &p.notes
	switch {
	case e.Name == "X" && e.Modifiers == key.ModShortcut|key.ModShift:
		n.setPicking(!n.picking)
	case e.Name == "D" && e.Modifiers == key.ModShortcut|key.ModShift:
		n.setDrawing(!n.drawing)
	case e.Name == key.NameEscape && n.picking:
		if n.open {
			n.open = false
		} else {
			n.setPicking(false)
		}
	case e.Name == key.NameEscape && n.drawing:
		n.setDrawing(false)
	case e.Name == "Z" && e.Modifiers == key.ModShortcut && n.drawing && len(n.sketchPast) > 0:
		n.undoSketch()
	case (e.Name == key.NameReturn || e.Name == key.NameEnter) && e.Modifiers == key.ModShortcut && n.pending():
		u.sendNotes(p, session)
	default:
		return false
	}
	return true
}

// sendNotes types the notes, the sketch's picture and the closing note into
// the session's prompt as one message. They leave the tray only once it is
// there: a send that fails keeps them, to send again, and says why in the tray
// rather than in a toast over the page.
func (u *window) sendNotes(p *browserPaneUI, session string) {
	n := &p.notes
	sent := sentNotes{notes: n.sending(), strokes: len(n.strokes), closing: n.closing.Text()}
	_, frame, _ := u.model.browserView(session)
	sketch := sentSketch{strokes: slices.Clone(n.strokes), frame: frame.src, viewW: p.view.W, url: n.sketchURL}
	if p.native != nil {
		// The pane shows lich-browser's window, not the backend's frame.
		sketch.frame, sketch.native = nil, true
	}
	n.setPicking(false)
	n.setDrawing(false)
	label := u.model.sessionLabel(session)
	n.failure = ""
	go func() {
		err := u.submitNotes(session, sent, sketch)
		if err != nil {
			offer(n.failed, i18n.T("layouts.browser.notesFailed", i18n.Args{"label": label, "error": backend.ErrorText(err)}))
		} else {
			offer(n.sent, sent)
		}
		u.model.invalidate()
	}()
}

// submitNotes uploads the sketch, when there is one, and submits the message
// naming it.
func (u *window) submitNotes(session string, sent sentNotes, sketch sentSketch) error {
	if len(sketch.strokes) == 0 {
		return u.client.For(session).Request(u.ctx, notesRequest(session, sent.notes, "", "", sent.closing))
	}
	path, err := u.uploadSketch(session, sketch)
	if err != nil {
		return err
	}
	return u.client.For(session).Request(u.ctx, notesRequest(session, sent.notes, path, sketch.url, sent.closing))
}

// sending is the notes a send takes: those in the tray now.
func (n *browserNotes) sending() []*browserNote {
	return append([]*browserNote(nil), n.list...)
}

// delivered takes the notes of a sent message out of the tray, keeping any
// added while it was sent.
func (n *browserNotes) delivered(sent []*browserNote) {
	n.list = slices.DeleteFunc(n.list, func(note *browserNote) bool { return slices.Contains(sent, note) })
	if n.open && n.editing >= len(n.list) {
		n.open = false
	}
}

// noteVisible is whether note's element stands on the page the pane shows:
// a pin of a page navigated away from is not drawn.
func noteVisible(note *browserNote, pageURL string) bool {
	return note.box.W > 0 && note.box.H > 0 && note.el.URL == pageURLOf(pageURL)
}

// pageURLOf is url without its query and fragment, as a note records it.
func pageURLOf(url string) string {
	for i, c := range url {
		if c == '?' || c == '#' {
			return url[:i]
		}
	}
	return url
}

// cssRect is box, in CSS pixels, as pane pixels at scale.
func cssRect(box api.BrowserRect, scale float32) image.Rectangle {
	px := func(v int) int { return int(float32(v) * scale) }
	return image.Rect(px(box.X), px(box.Y), px(box.X+box.W), px(box.Y+box.H))
}
