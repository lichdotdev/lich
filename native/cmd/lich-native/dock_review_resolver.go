package main

// The conflict resolver: a conflicted file in three panes, our side and the
// incoming one read-only either side of the result, which the user builds with
// each chunk's buttons in the gutters and edits by hand.

import (
	"context"
	"image"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/codeview"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icTakeRight = icons.Lucide("chevrons-right")
	icTakeLeft  = icons.Lucide("chevrons-left")
	icDismiss   = icons.Lucide("x")
	icPrevChunk = icons.Lucide("chevron-up")
	icNextChunk = icons.Lucide("chevron-down")
)

// resolverGutter is the width between two panes: resolverButtons of it, on
// the side pane's edge, holds a chunk's two buttons on a level stretch of its
// band, and the rest is where the band bends to the result.
// resolverResultShare is how much wider than a side the result is.
const (
	resolverGutter      = unit.Dp(60)
	resolverButtons     = unit.Dp(40)
	resolverResultShare = 1.15
)

// The panes, by index.
const (
	paneOurs = iota
	paneResult
	paneTheirs
)

type chunkButtons struct{ take, dismiss ui.IconActionState }

type conflictResolver struct {
	rel, sep string
	model    *resolveModel
	ours     *godemirror.View
	theirs   *godemirror.View
	result   *godemirror.Editor
	// oursBtn and theirsBtn are each chunk's buttons in the left and the
	// right gutter.
	oursBtn, theirsBtn []chunkButtons
	all                [2]ui.IconActionState // accept ours, accept theirs
	prev, next, close  ui.IconActionState
	apply, changes     ui.Clickable
	applyTip           ui.Tooltip
	// scrolled is the pane the user scrolled, -1 for none, and wanted the
	// position this window set on each pane, so the echo is not followed.
	scrolled int
	wanted   [3]int
	decoKey  string
	// dismissals are the sides left out, in the order they were; depth is
	// the result's undo depth as last seen, and focused whether the result
	// was given the keys on opening.
	dismissals []dismissal
	depth      int
	focused    bool
	// sideKey is what each side pane was tinted with, and paneHeight the
	// panes' height in the last frame.
	sideKey    map[bool]string
	paneHeight int
}

// newConflictResolver builds the three panes for c, read for rel. Off the UI
// goroutine: it loads fonts.
func newConflictResolver(rel string, c api.GitConflict, family string, size unit.Sp) (*conflictResolver, error) {
	sep := ""
	if strings.Contains(c.Ours, "\r\n") {
		sep = "\r\n"
	}
	for _, t := range []*string{&c.Base, &c.Ours, &c.Theirs} {
		*t = strings.ReplaceAll(*t, "\r\n", "\n")
	}
	model, doc := newResolveModel(c)
	r := &conflictResolver{rel: rel, sep: sep, model: model, scrolled: -1, wanted: [3]int{-1, -1, -1},
		sideKey: map[bool]string{}}
	var err error
	if r.ours, err = codeview.NewEditor(family, size); err != nil {
		return nil, err
	}
	if r.theirs, err = codeview.NewEditor(family, size); err != nil {
		return nil, err
	}
	if r.result, err = codeview.NewTextEditor(family, size); err != nil {
		return nil, err
	}
	r.ours.OnScroll = func() { r.scrolled = paneOurs }
	r.theirs.OnScroll = func() { r.scrolled = paneTheirs }
	r.result.OnScroll = func() { r.scrolled = paneResult }
	r.oursBtn, r.theirsBtn = make([]chunkButtons, len(model.chunks)), make([]chunkButtons, len(model.chunks))
	err = r.result.SetState(godemirror.EditorStateConfig{Doc: doc, Filename: rel, LineSeparator: sep,
		StyleTags: codeview.StyleTags, AllowMultipleSelections: true})
	return r, err
}

func (r *conflictResolver) doc() string { return r.result.State().Doc() }

// layout draws the resolver over the Review's body; it answers whether the
// user asked to go back to the list.
func (r *conflictResolver) layout(gtx C, th *ui.Theme, p *reviewPanel) (closed bool) {
	// The panes are wells, so the tints mix over a well's ground.
	well := th.On(th.Background)
	r.result.OnUpdate = func(u godemirror.Update) { r.updated(u, well) }
	r.redecorate(well)
	closed = r.actions(gtx, th, p)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return r.header(gtx, th, p) }),
		layout.Flexed(1, func(gtx C) D { return r.panes(gtx, th, p) }),
	)
	r.follow()
	return closed
}

// actions runs what the header's and the gutters' buttons asked for.
func (r *conflictResolver) actions(gtx C, th *ui.Theme, p *reviewPanel) bool {
	doc := r.doc()
	var changes []godemirror.ChangeSpec
	acted := !r.focused
	r.focused = true
	for i := range r.model.chunks {
		if r.oursBtn[i].take.Click.Clicked(gtx) {
			changes = append(changes, r.model.take(i, true, doc))
		}
		if r.theirsBtn[i].take.Click.Clicked(gtx) {
			changes = append(changes, r.model.take(i, false, doc))
		}
		if r.oursBtn[i].dismiss.Click.Clicked(gtx) {
			r.dismiss(i, true)
			acted = true
		}
		if r.theirsBtn[i].dismiss.Click.Clicked(gtx) {
			r.dismiss(i, false)
			acted = true
		}
	}
	if r.changes.Clicked(gtx) {
		changes = r.takeChanges(doc)
	}
	for side, ours := range []bool{true, false} {
		if r.all[side].Click.Clicked(gtx) {
			changes = r.takeAll(ours, doc)
		}
	}
	if len(changes) > 0 {
		r.dropUndone()
		_ = r.result.Dispatch(godemirror.TransactionSpec{Changes: changes, UserEvent: "input.resolve",
			IsolateHistory: godemirror.IsolateFull})
		r.depth, acted = r.result.UndoDepth(), true
	}
	// The keys go to the result as the resolver opens and after each of its
	// buttons, so Ctrl+Z takes back the last one without a click first.
	if acted {
		r.result.Focus(gtx)
	}
	r.syncDismissals()
	if r.prev.Click.Clicked(gtx) {
		r.goTo(gtx, -1)
	}
	if r.next.Click.Clicked(gtx) {
		r.goTo(gtx, 1)
	}
	if left, _ := r.model.unresolved(doc); r.apply.Clicked(gtx) && left == 0 {
		p.saveResolution(r)
	}
	return r.closeAsked(gtx, th)
}

// closeAsked is the header's × or Esc.
func (r *conflictResolver) closeAsked(gtx C, th *ui.Theme) bool {
	closed := r.close.Click.Clicked(gtx)
	// Esc is an open menu's or dialog's first, then the focused editor's while
	// it has more than one cursor.
	if th.Overlays.Open() || r.result.HasFocus(gtx) && len(r.result.State().Selection().Ranges()) > 1 {
		return closed
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return closed
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			closed = true
		}
	}
}

// takeAll takes a side in every conflict still open.
func (r *conflictResolver) takeAll(ours bool, doc string) []godemirror.ChangeSpec {
	var changes []godemirror.ChangeSpec
	for i, ch := range r.model.chunks {
		if ch.Kind == api.GitChunkConflict && !r.model.resolved(i, doc) {
			changes = append(changes, r.model.take(i, ours, doc))
		}
	}
	return changes
}

// takeChanges takes every pending change that is no conflict, from the side
// that made it.
func (r *conflictResolver) takeChanges(doc string) []godemirror.ChangeSpec {
	var changes []godemirror.ChangeSpec
	for i, ch := range r.model.chunks {
		if ch.Kind != api.GitChunkConflict && !r.model.resolved(i, doc) {
			changes = append(changes, r.model.take(i, ch.Kind != api.GitChunkTheirs, doc))
		}
	}
	return changes
}

// goTo puts the result's cursor on the next pending chunk after it, or the
// last one before it, and brings it into view; the other panes follow.
func (r *conflictResolver) goTo(gtx C, dir int) {
	state := r.result.State()
	if i, ok := r.model.neighbor(state.Selection().Main().Head(), dir, state.Doc()); ok {
		at := r.model.chunks[i].from
		_ = r.result.Dispatch(godemirror.TransactionSpec{Selection: godemirror.SingleSelection(at, at), ScrollIntoView: true})
		r.result.Focus(gtx)
	}
}

// updated follows an edit of the result: the chunks move with it, and their
// colors are worked out again.
func (r *conflictResolver) updated(u godemirror.Update, th *ui.Theme) {
	if u.DocChanged() {
		r.model.remap(u.Changes)
	}
	for _, t := range u.Transactions {
		if t.DocChanged() && !t.IsUserEvent("undo") && !t.IsUserEvent("redo") {
			r.dropUndone()
		}
	}
	r.depth = r.result.UndoDepth()
	r.syncDismissals()
	r.redecorate(th)
}

// dismissal is a side of a chunk left out with ✕, and the undo depth the
// result stood at once it was.
type dismissal struct {
	depth, chunk int
	ours         bool
}

// dismiss leaves a side of a chunk out. The result's history is the one
// undo there is, and it holds only changes to the text, so the dismissal
// rides one that changes nothing: Ctrl+Z steps back over it as over a side
// taken.
// shortcut: a text of no characters has nothing to rewrite, and a dismissal
// there is not undone; godemirror's history would need effects, as CodeMirror's has.
func (r *conflictResolver) dismiss(i int, ours bool) {
	r.dropUndone()
	doc, ch := r.doc(), r.model.chunks[i]
	from, to := ch.from, ch.to
	if from == to && doc != "" {
		_, size := utf8.DecodeRuneInString(doc)
		from, to = 0, size
	}
	depth := 0
	if from < to {
		_ = r.result.Dispatch(godemirror.TransactionSpec{Changes: []godemirror.ChangeSpec{{From: from, To: to, Insert: doc[from:to]}},
			UserEvent: "input.resolve", IsolateHistory: godemirror.IsolateFull})
		depth = r.result.UndoDepth()
		r.depth = depth
	}
	r.dismissals = append(r.dismissals, dismissal{depth: depth, chunk: i, ours: ours})
	r.syncDismissals()
}

// dropUndone forgets the dismissals an undo stepped back over, as a new
// change is about to drop the redo they could have come back by.
func (r *conflictResolver) dropUndone() {
	r.dismissals = slices.DeleteFunc(r.dismissals, func(d dismissal) bool { return d.depth > r.depth })
}

// syncDismissals sets each chunk's dismissed sides to the dismissals the
// result's history still stands past.
func (r *conflictResolver) syncDismissals() {
	depth := r.result.UndoDepth()
	for i := range r.model.chunks {
		r.model.chunks[i].oursOff, r.model.chunks[i].theirsOff = false, false
	}
	for _, d := range r.dismissals {
		if d.depth > depth {
			continue
		}
		ch := &r.model.chunks[d.chunk]
		// The same change on both sides is left out from either.
		both := ch.Kind == api.GitChunkBoth
		ch.oursOff = ch.oursOff || d.ours || both
		ch.theirsOff = ch.theirsOff || !d.ours || both
	}
}

// redecorate tints the result's chunks when what they show changed: an
// edit, a side taken, the theme, or the first frame.
func (r *conflictResolver) redecorate(th *ui.Theme) {
	deco, key := r.resultDecorations(th)
	if key != r.decoKey {
		r.decoKey = key
		_ = r.result.Dispatch(godemirror.TransactionSpec{Decorations: &deco, SkipHistory: true})
	}
}

// header names the file and what is left of it, then the steps through the
// chunks, Apply and the way back.
func (r *conflictResolver) header(gtx C, th *ui.Theme, p *reviewPanel) D {
	left, _ := r.model.unresolved(r.doc())
	dir, name := splitPath(r.rel)
	count := th.Text(ui.TextXS, i18n.T("git.resolve.conflictsLeft", i18n.Args{"count": left})).Weight(font.Medium).Muted()
	why := ""
	if left > 0 {
		count, why = count.In(th.ToneWait), i18n.T("git.merge.commitBlocked")
	}
	icon := func(s *ui.IconActionState, ic *icons.Icon, label string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return th.IconAction(p.root, s, ic, label, false).Layout(gtx) })
	}
	file := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.FileIcon(r.rel, ui.Space(3.5)).Layout),
			ui.Gap(2),
			// The name and folder share what the count leaves.
			layout.Flexed(1, func(gtx C) D { return resolverPath(gtx, th, name, dir) }),
			ui.Gap(3),
			layout.Rigid(count.Layout),
		)
	}
	apply := func(gtx C) D {
		b := th.Button(&r.apply, i18n.T("git.resolve.apply"))
		b.Size, b.Disabled = ui.SizeSM, left > 0
		return th.Tooltip(p.root, &r.applyTip, why).Layout(gtx, b.Layout)
	}
	return layout.Inset{Left: ui.Space(4), Right: ui.Space(2), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, ui.Spanning(file)),
			ui.Gap(2),
			icon(&r.prev, icPrevChunk, i18n.T("git.resolve.prev")), ui.Gap(1),
			icon(&r.next, icNextChunk, i18n.T("git.resolve.next")), ui.Gap(2),
			layout.Rigid(apply), ui.Gap(1),
			icon(&r.close, icDockClose, i18n.T("git.resolve.close")),
		)
	})
}

func resolverPath(gtx C, th *ui.Theme, name, dir string) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextSM, name).Weight(font.SemiBold).Truncated().Layout),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return th.Text(ui.TextXS, dir).In(th.Dim()).Truncated().Layout(gtx)
		}),
	)
}

// paneTitle is the line over a pane: what it holds, then the button that
// writes to the result from it. It is a row tall with no button too, so the
// wells under the three start level.
func paneTitle(gtx C, th *ui.Theme, name, role string, mono bool, button layout.Widget) D {
	label := th.Text(ui.TextXS, name).Weight(font.Medium).Truncated()
	if mono {
		label = label.Mono()
	}
	height := gtx.Dp(ui.RowHeight)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, ui.Spanning(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(label.Layout), ui.Gap(2),
					layout.Flexed(1, wholeOrNothing(th.Text(ui.TextXS, role).Muted().Layout)))
			})),
			layout.Rigid(func(gtx C) D {
				if button == nil {
					return D{}
				}
				gtx.Constraints.Min = image.Point{}
				return button(gtx)
			}),
			layout.Rigid(func(C) D { return D{Size: image.Pt(0, height)} }),
		)
	})
}

// wholeOrNothing is w where the room holds it at its own width: cut short, a
// pane's role reads as noise.
func wholeOrNothing(w layout.Widget) layout.Widget {
	return func(gtx C) D {
		wide := gtx
		wide.Constraints = layout.Constraints{Max: image.Pt(unbounded, gtx.Constraints.Max.Y)}
		drawn := op.Record(gtx.Ops)
		dims := w(wide)
		call := drawn.Stop()
		if dims.Size.X > gtx.Constraints.Max.X {
			return D{}
		}
		call.Add(gtx.Ops)
		return dims
	}
}

// unbounded is wider than any label.
const unbounded = 1 << 20

// row lays three columns out at the panes' widths, the two gutters between.
// The gutters come last: their buttons stand at lines of the panes beside
// them, which this frame's layout of those panes places.
func (r *conflictResolver) row(gtx C, left, mid, right, gutterL, gutterR layout.Widget) D {
	gw := gtx.Dp(resolverGutter)
	rest := max(gtx.Constraints.Max.X-2*gw, 0)
	wl := int(float32(rest) / (2 + resolverResultShare))
	wm := rest - 2*wl
	xs := [5]int{0, wl, wl + gw, wl + gw + wm, wl + 2*gw + wm}
	ws := [5]int{wl, gw, wm, gw, rest - wl - wm}
	cells := [5]layout.Widget{left, gutterL, mid, gutterR, right}
	for _, i := range []int{0, 2, 4, 1, 3} {
		cgtx := gtx
		cgtx.Constraints.Min.X, cgtx.Constraints.Max.X = ws[i], ws[i]
		t := op.Offset(image.Pt(xs[i], 0)).Push(gtx.Ops)
		cells[i](cgtx)
		t.Pop()
	}
	return D{Size: gtx.Constraints.Max}
}

// saveResolution writes the result over the file and stages it; the
// resolver closes once that is done.
func (p *reviewPanel) saveResolution(r *conflictResolver) {
	path, rel := p.target, r.rel
	state := r.result.State()
	content := state.SliceDoc(0, len(state.Doc()))
	_, name := splitPath(rel)
	go func() {
		defer p.written(path)
		if err := p.client.For(path).GitResolveFile(context.Background(), path, rel, content); err != nil {
			p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("git.resolve.applyFailed", i18n.Args{"name": name}), Description: backend.ErrorText(err)})
			return
		}
		p.mu.Lock()
		p.resolvedRel = rel
		p.mu.Unlock()
		p.invalidate()
	}()
}

// offset draws w at y in a gutter, skipping it when it falls off the pane.
func offset(gtx C, y int, w layout.Widget) {
	if y < -gtx.Dp(ui.Space(6)) || y > gtx.Constraints.Max.Y {
		return
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	gtx.Constraints.Min = image.Point{}
	w(gtx)
}

// openResolver shows rel in the resolver, reading its conflict the first
// time.
func (p *reviewPanel) openResolver(rel string) {
	if p.resolvers[rel] != nil {
		p.resolving = rel
		return
	}
	path, family, size := p.target, p.family, p.size
	_, name := splitPath(rel)
	go func() {
		c, err := p.client.For(path).GitConflict(context.Background(), path, rel)
		var r *conflictResolver
		if err == nil {
			r, err = newConflictResolver(rel, c, family, size)
		}
		if err != nil {
			p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("git.resolve.openFailed", i18n.Args{"name": name}), Description: backend.ErrorText(err)})
			return
		}
		p.mu.Lock()
		p.built = r
		p.mu.Unlock()
		p.invalidate()
	}()
}

// takeResolvers lays in a resolver built since the last frame, drops the one
// whose file was saved, and the ones whose file is no longer in conflict.
func (p *reviewPanel) takeResolvers() {
	p.mu.Lock()
	built, saved := p.built, p.resolvedRel
	p.built, p.resolvedRel = nil, ""
	p.mu.Unlock()
	if p.resolvers == nil {
		p.resolvers = map[string]*conflictResolver{}
	}
	if built != nil {
		p.resolvers[built.rel], p.resolving = built, built.rel
	}
	for rel := range p.resolvers {
		if rel == saved || !slices.Contains(p.git.Conflicted, rel) {
			delete(p.resolvers, rel)
		}
	}
	if p.resolvers[p.resolving] == nil {
		p.resolving = ""
	}
}
