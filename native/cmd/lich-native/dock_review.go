package main

// The Changes tab's diff: the active session's working tree, one collapsible
// card per file, with the comment batch at its foot. It is the Git panel's
// reviewTab; the panel owns the chrome around it.
//
// The window lays the discard confirmation out at its own level, before the
// content, as it does every dialog: review.layoutDialogs(gtx, th).

import (
	"context"
	"github.com/lichdotdev/lich/api"
	"hash/maphash"
	"image"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	driver "github.com/lichdotdev/gio-driver"
	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/glyphs"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/diffview"
)

// revertUndoFor is REVERT_UNDO_MS: a revert's Undo stays longer than a plain
// toast, since the reader looks at the diff that just changed first.
const revertUndoFor = 10 * time.Second

// splitMinWidth is SPLIT_MIN_WIDTH_PX: narrower, each side of a split holds
// under ~35 columns of code.
const splitMinWidth = unit.Dp(560)

// reviewSplitMinWidth is the Review panel's width from which it offers a
// split (the approved narrow-diff mockup): under it each side wraps most lines
// of code, so the panel shows only the unified diff.
const reviewSplitMinWidth = unit.Dp(820)

// reviewPanel is the Review tab. Every field is the UI goroutine's but the
// gap answers, which arrive from the backend.
type reviewPanel struct {
	client   *backend.Client
	root     *ui.Root
	comments *commentStore
	notify   func(ui.Toast)
	// invalidate is the window's, counting into version: whatever the panel
	// reads off the UI goroutine (the diff, its highlighting, gap answers)
	// arrives through it, so version moves whenever the panel has something
	// new to draw and memo replays the body while it holds.
	invalidate func()
	version    atomic.Uint64
	memo       ui.Memo
	family     string
	size       unit.Sp
	cells      *glyphs.Rasterizer

	// tour is the window's guided tour, which points at the comment menu,
	// the composer and the batch.
	tour *driver.Tour

	// wrote hears the checkout an edit of the panel's own changed, for the git
	// store the card, footer and badge read.
	wrote func(checkout string)

	// The frame's: theme, palette, checkout and its latest read. target keys
	// the comment batch, a pull request's page when its branch has no
	// checkout; checkout is always a clone the files are read from.
	th     *ui.Theme
	code   godemirror.Theme
	target string
	// resolveNext is a conflicted file to open in the resolver on the next
	// layout, once target is the checkout it belongs to.
	resolveNext string
	// wanted is a revealed file no read has answered yet: on a narrow island
	// the diffs load only after the pick, over cards that may be missing or
	// another checkout's.
	wanted   string
	checkout string
	inject   func(string) bool
	submit   func(api.RequestOptions, func(error)) bool
	shown    *diffRead
	splitOK  bool
	// git is the checkout's status from the window's store: the merge in
	// progress, and which files are conflicted.
	git   backend.DiffStats
	merge mergeStrip
	// resolvers are the conflicted files opened in the resolver, kept while
	// closed so nothing typed into a result is lost; resolving is the one on
	// screen, "" for the file list.
	resolvers map[string]*conflictResolver
	resolving string

	feed     diffFeed
	split    bool
	hiding   bool
	bulkOpen bool
	bulk     int
	// cardsFor is the checkout the cards were built from: another starts
	// them over.
	cardsFor string
	cards    map[string]*fileCard
	order    []string
	list     widget.List
	heights  itemHeights
	// viewport is the list's height and laying the item it is laying out,
	// so a Markdown preview draws only the blocks on screen.
	viewport, laying int
	batch            commentBatch
	actions          reviewActions

	pendingDiscard *patchFile
	discardShown   patchFile
	dialog         ui.DialogState
	confirm, back  ui.Clickable

	mu      sync.Mutex
	answers []gapAnswer
	// built is a resolver made off the UI goroutine, and resolvedRel a file
	// whose resolution was saved, for the next frame to take.
	built       *conflictResolver
	resolvedRel string

	// pr makes this the Pulls screen's Files tab rather than the dock's
	// Review tab; nil for the dock.
	pr *prFiles
}

// prFiles is a reviewPanel showing a pull request's diff instead of a
// checkout's working tree: nothing to revert or discard, its gaps read at the
// PR's head, and each file tickable as viewed.
type prFiles struct {
	number int
	head   string
	// base is a run of commits' old side, its first one's parent: lines and
	// ticks belong to the whole pull request's diff, so a run takes neither.
	// "" for the whole pull request.
	base string
	// mergeBase is the old side every image card reads, asked once per head.
	mergeBase mergeBaseMemo
	url       string // the pull request's page
	forge     string
	// viewed is each ticked file's diff hash when it was ticked: a commit
	// that changes the file unticks it, one that does not leaves it.
	viewed *viewedTicks
	ticks  map[string]*ui.Bool
	// toReview files a line comment into the PR's pending review; nil on a
	// merge request, which lich does not review.
	toReview func(path, lines, body string)
	// own is the account's own pull request, which takes no line comment.
	own bool
	// blocks are the review threads and pending comments under a file's
	// lines.
	blocks func(path string) []diffview.Block
}

func (f *prFiles) isViewed(c *fileCard) bool {
	return f.base == "" && f.viewed.state(c.git.path, c.gitHash) == viewedAsIs
}

func (f *prFiles) changedSinceReview(c *fileCard) bool {
	return f.base == "" && f.viewed.state(c.git.path, c.gitHash) == changedSinceReview
}

type gapAnswer struct {
	path  string
	gen   int
	gap   godemirror.Gap
	lines []string
}

func newReviewPanel(client *backend.Client, root *ui.Root, comments *commentStore,
	family string, size unit.Sp, invalidate func(), notify func(ui.Toast)) (*reviewPanel, error) {
	cells, err := glyphs.New(family)
	if err != nil {
		return nil, err
	}
	p := &reviewPanel{tour: new(driver.Tour), client: client, root: root, comments: comments, notify: notify,
		family: family, size: size, cells: cells, bulkOpen: true, cards: map[string]*fileCard{}}
	p.invalidate = func() {
		p.version.Add(1)
		invalidate()
	}
	p.feed = diffFeed{client: client, invalidate: p.invalidate}
	p.list.Axis = layout.Vertical
	return p, nil
}

// hidden stops the polling while the tab is off screen.
func (p *reviewPanel) hidden() {
	p.feed.close()
	p.memo.Drop()
	p.wanted = ""
}

// holdsKeys keeps the terminal off the note field and any open composer. The
// terminal asks before the dock is laid out, so it is read off the focus as
// it stands, never a flag the last layout left.
func (p *reviewPanel) holdsKeys(gtx C) bool {
	if gtx.Focused(&p.batch.note) {
		return true
	}
	for _, c := range p.cards {
		if c.composer.holdsKeys(gtx) {
			return true
		}
	}
	return false
}

// spot lets the tour point at w. Only the dock's panel has a tour: the Pulls
// screen's lays out the same cards with none.
func (p *reviewPanel) spot(gtx C, id string, w layout.Widget) D {
	if p.tour == nil {
		return w(gtx)
	}
	return p.tour.Anchor(gtx, id, w)
}

// menuOpen is whether a card's right-click menu is on screen.
func (p *reviewPanel) menuOpen() bool {
	for _, c := range p.cards {
		if c.menu.Opened() {
			return true
		}
	}
	return false
}

// composing is whether a card's comment composer is open.
func (p *reviewPanel) composing() bool {
	for _, c := range p.cards {
		if c.composer.isOpen() {
			return true
		}
	}
	return false
}

// layoutBody is the panel under the dock's header: the checkout's
// working-tree diff, and the comment batch at its foot.
func (p *reviewPanel) layoutBody(gtx C, th *ui.Theme, in dockInput) error {
	p.th, p.code, p.target, p.checkout = th.On(th.Background), in.code, in.checkout, in.checkout
	p.git = in.git
	p.takeResolvers()
	if rel := p.resolveNext; rel != "" {
		p.resolveNext = ""
		p.openResolver(rel)
		p.version.Add(1)
	}
	p.inject, p.submit = in.inject, in.submit
	p.feed.follow(in.checkout)
	p.takeRead(in.checkout, p.feed.latest())
	p.takeReveal()
	p.takeAnswers()
	var err error
	key := ui.MemoKey{Constraints: gtx.Constraints, Theme: th.Generation(), Version: p.memoVersion(in)}
	p.memo.Layout(gtx, key, func(gtx C) D {
		err = p.bodyWithBatch(gtx, th)
		return D{Size: gtx.Constraints.Max}
	})
	if err != nil {
		p.memo.Drop()
	}
	return err
}

// reviewLook is what the body draws from besides the panel's own reads.
type reviewLook struct {
	version                   uint64
	checkout, branch, merging string
	conflicted                string
	code                      godemirror.Theme
	comments                  int
}

var reviewLookSeed = maphash.MakeSeed()

func (p *reviewPanel) memoVersion(in dockInput) uint64 {
	rev := 0
	if p.comments != nil {
		rev = p.comments.rev
	}
	return maphash.Comparable(reviewLookSeed, reviewLook{
		comments: rev,
		version:  p.version.Load(), checkout: in.checkout, branch: in.git.Branch, merging: in.git.Merging,
		conflicted: strings.Join(in.git.Conflicted, "\x00"), code: in.code,
	})
}

// resolverShown takes what was read or saved since the last frame, and
// reports whether a conflict is open.
func (p *reviewPanel) resolverShown(in dockInput) bool {
	p.git = in.git
	p.takeResolvers()
	return p.resolvers[p.resolving] != nil
}

// bodyWithBatch is the files over the comment batch at their foot, or the
// conflict open in their place.
func (p *reviewPanel) bodyWithBatch(gtx C, th *ui.Theme) error {
	if r := p.resolvers[p.resolving]; r != nil {
		if r.layout(gtx, th, p) {
			// Opened again, it takes the keys again.
			p.resolving, r.focused = "", false
			gtx.Execute(op.InvalidateCmd{})
		}
		return nil
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			p.panelBody(gtx, th)
			return D{Size: gtx.Constraints.Max}
		}),
		layout.Rigid(func(gtx C) D {
			return p.spot(gtx, tourReviewBatch, func(gtx C) D { return p.batch.layout(gtx, th, p.comments, p.target, p.submit, p.notify) })
		}),
	)
	return nil
}

// takeRead lays the newest read into the cards. Only a changed text touches
// them, so a poll that read the same diff leaves every editor, its selection
// and its scroll as they were.
func (p *reviewPanel) takeRead(checkout string, read *diffRead) {
	if checkout != p.cardsFor {
		p.cardsFor, p.cards, p.order = checkout, map[string]*fileCard{}, nil
	}
	p.shown = read
	if read == nil || read.failed {
		return
	}
	files, err := parsePatchFiles(read.text)
	if err != nil {
		log.Printf("review: %v", err)
	}
	p.order = p.order[:0]
	seen := map[string]bool{}
	for _, f := range files {
		p.order, seen[f.path] = append(p.order, f.path), true
		if c, ok := p.cards[f.path]; ok {
			c.sync(f, p.hiding)
			continue
		}
		p.cards[f.path] = newFileCard(p, f, p.hiding, p.bulk)
	}
	if p.pr == nil {
		conflictsFirst(p.order, p.git.Conflicted)
	}
	for path := range p.cards {
		if !seen[path] {
			delete(p.cards, path)
		}
	}
}

// cellHeight is one diff row in pixels, as godemirror lays it out: its
// rasterizer's line height for the same family and size.
func (p *reviewPanel) cellHeight(gtx C) int {
	if _, err := p.cells.SetSize(float64(gtx.Sp(p.size))); err != nil {
		log.Printf("review: %v", err)
	}
	return max(p.cells.CellH(), gtx.Sp(diffLineHeight))
}

// reading is the file the diff's top stands in, counted from 1, and how many
// there are.
func (p *reviewPanel) reading() (at, total int) {
	return min(p.list.Position.First+1, len(p.order)), len(p.order)
}

// reveal opens path's card and brings it to the top: the file picked in the
// list beside it.
func (p *reviewPanel) reveal(path string) {
	if p.resolving != path {
		p.resolving = ""
	}
	p.wanted = path
	p.showCard(path)
	p.version.Add(1)
}

// takeReveal brings the revealed file up again over the checkout's own read,
// and ends the request: no later read moves the list.
func (p *reviewPanel) takeReveal() {
	if p.wanted == "" || p.shown == nil {
		return
	}
	p.showCard(p.wanted)
	p.wanted = ""
}

func (p *reviewPanel) showCard(path string) {
	if c, ok := p.cards[path]; ok {
		c.open, c.bulkSeen = true, p.bulk
		p.scrollToFile(path)
	}
}

// scrollToFile brings path's card to the top of the list.
func (p *reviewPanel) scrollToFile(path string) {
	if i, ok := p.itemOf(path); ok {
		p.list.Position.First, p.list.Position.Offset = i, 0
	}
}

// itemOf is the list item path's card is drawn in.
func (p *reviewPanel) itemOf(path string) (int, bool) {
	for i, f := range p.order {
		if f == path {
			return i, true
		}
	}
	return 0, false
}

// fold closes c. When its top had already scrolled away, the list moves back
// to it so the next file sits right under the fold instead of several files
// further down.
func (p *reviewPanel) fold(c *fileCard) {
	c.open = false
	if i, ok := p.itemOf(c.git.path); ok && p.list.Position.First == i && p.list.Position.Offset > 0 {
		p.scrollToFile(c.git.path)
	}
}

// splitShown is shownLayout: side by side only once the panel is wide
// enough.
func (p *reviewPanel) splitShown(gtx C) bool { return p.split && p.splitOK }

// expand fetches a gap's lines off the UI goroutine: from the working tree,
// or from a pull request's head.
func (p *reviewPanel) expand(c *fileCard, gen int, g godemirror.Gap) {
	path, rel, ref := p.checkout, c.git.path, ""
	if p.pr != nil {
		ref = p.pr.head
	}
	go func() {
		lines, err := p.client.For(path).FileLines(context.Background(), path, rel, ref, g.From, g.To)
		if err != nil {
			p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("diff.fileDiff.readFailed", i18n.Args{"path": rel})})
			return
		}
		p.mu.Lock()
		p.answers = append(p.answers, gapAnswer{path: rel, gen: gen, gap: g, lines: lines})
		p.mu.Unlock()
		p.invalidate()
	}()
}

func (p *reviewPanel) takeAnswers() {
	p.mu.Lock()
	answers := p.answers
	p.answers = nil
	p.mu.Unlock()
	for _, a := range answers {
		if c, ok := p.cards[a.path]; ok {
			c.fill(a.gen, a.gap, a.lines)
		}
	}
}

// written reads the checkout again after an edit the panel made itself.
func (p *reviewPanel) written(checkout string) {
	p.feed.refresh()
	if p.wrote != nil {
		p.wrote(checkout)
	}
}

// revert puts changed lines of rel back to HEAD, with no confirmation: the
// toast carries the undo for as long as it stays up.
func (p *reviewPanel) revert(rel string, lines []backend.RevertLine) {
	path := p.target
	_, name := splitPath(rel)
	go func() {
		defer p.written(path)
		undo, err := p.client.For(path).RevertLines(context.Background(), path, rel, lines)
		if err != nil {
			p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("diff.reviewPanel.revertFailed", i18n.Args{"name": name}), Description: backend.ErrorText(err)})
			return
		}
		added, deleted := revertStat(lines)
		p.notify(ui.Toast{Title: i18n.T("diff.reviewPanel.reverted", i18n.Args{"added": added, "deleted": deleted, "name": name}), Duration: revertUndoFor,
			Action: &ui.ToastButton{Label: i18n.T("diff.reviewPanel.undo"), OnClick: func() { go p.restore(path, rel, name, undo) }}})
	}()
}

func (p *reviewPanel) restore(path, rel, name string, undo backend.RevertResult) {
	defer p.written(path)
	if err := p.client.For(path).RestoreLines(context.Background(), path, rel, undo); err != nil {
		p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("diff.reviewPanel.undoFailed", i18n.Args{"name": name}), Description: backend.ErrorText(err)})
	}
}

// revertStat counts a revert the way DiffStat draws a diff.
func revertStat(lines []backend.RevertLine) (added, deleted int) {
	for _, l := range lines {
		if l.Side == "new" {
			added++
		}
	}
	return added, len(lines) - added
}

// layoutDialogs is the discard confirmation, laid out by the window before
// its content so it takes Escape first.
func (p *reviewPanel) layoutDialogs(gtx C, th *ui.Theme) {
	if p.pendingDiscard == nil && !p.dialog.Animating(gtx) {
		return
	}
	if p.pendingDiscard != nil {
		p.discardShown = *p.pendingDiscard
	}
	f := p.discardShown
	switch {
	case p.confirm.Clicked(gtx):
		p.discard(f)
	case p.back.Clicked(gtx):
		p.pendingDiscard = nil
	}
	description := i18n.T("diff.discardDialog.description", i18n.Args{"path": f.path})
	if f.status == statusAdded {
		description = i18n.T("diff.discardDialog.descriptionAdded", i18n.Args{"path": f.path})
	}
	pop := th.On(th.Popover)
	d := th.Dialog(&p.dialog, p.pendingDiscard != nil, i18n.T("diff.discardDialog.title"), description)
	d.MaxWidth = ui.DialogWidthXL
	confirm := pop.Button(&p.confirm, i18n.T("diff.discardDialog.confirm"))
	confirm.Variant = ui.VariantDestructive
	back := pop.Button(&p.back, i18n.T("common.action.cancel"))
	back.Variant = ui.VariantGhost
	d.Actions = []layout.Widget{back.Layout, confirm.Layout}
	if d.Layout(gtx) {
		p.pendingDiscard = nil
	}
}

// discard reverts the file and, for a rename, its old path too.
func (p *reviewPanel) discard(f patchFile) {
	p.pendingDiscard = nil
	path := p.target
	go func() {
		defer p.written(path)
		for _, rel := range discardTargets(f) {
			if err := p.client.For(path).DiscardFile(context.Background(), path, rel); err != nil {
				p.notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("diff.reviewPanel.discardFailed", i18n.Args{"error": backend.ErrorText(err)})})
				return
			}
		}
	}()
}

// stickyAt is where the header of the card scrolled into sits: pinned to
// the top, then pushed up by the next card. ok is false when no header needs
// drawing over the list.
func stickyAt(offset, cardHeight, headerHeight int) (y int, ok bool) {
	if offset <= 0 || offset >= cardHeight {
		return 0, false
	}
	return min(0, cardHeight-offset-headerHeight), true
}

// cardSpan is where a card sat in its list item this frame: its top, its
// height and its header's.
type cardSpan struct{ top, height, header int }

// layoutSticky draws the first visible card's header again over the list.
func (p *reviewPanel) layoutSticky(gtx C, spans map[string]cardSpan) {
	pos := p.list.Position
	if pos.First >= len(p.order) {
		return
	}
	path := p.order[pos.First]
	s, laid := spans[path]
	y, ok := stickyAt(pos.Offset-s.top, s.height, s.header)
	if !laid || !ok {
		return
	}
	pad := gtx.Dp(ui.Space(2))
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(pad, y)).Push(gtx.Ops).Pop()
	gtx.Constraints.Min.Y = 0
	gtx.Constraints.Max.X -= 2 * pad
	p.cards[path].header(gtx, p)
}

// setFont redraws the cards in family at size. Each card builds its editor
// again on its next frame, with what it had filled in forgotten.
func (p *reviewPanel) setFont(family string, size unit.Sp) error {
	if family == p.family && size == p.size {
		return nil
	}
	cells, err := glyphs.New(family)
	if err != nil {
		return err
	}
	p.cells, p.family, p.size = cells, family, size
	dropViews(p.cards)
	p.invalidate()
	return nil
}

// dropViews has each card build its diff again.
func dropViews(cards map[string]*fileCard) {
	for _, c := range cards {
		c.view, c.viewFail, c.gen, c.filled = nil, false, c.gen+1, map[int]int{}
	}
}
