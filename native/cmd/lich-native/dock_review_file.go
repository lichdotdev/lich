package main

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"log"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/lichdiff"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/diffview"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// largeFileRows is FileDiff's LARGE_FILE_LINES: a file whose diff draws more
// rows starts collapsed, so one lockfile does not swamp the panel.
const largeFileRows = 500

// diffLineHeight is the drawing's row of a diff.
const diffLineHeight = unit.Sp(20)

var (
	icChevronDown  = icons.Lucide("chevron-down")
	icChevronRight = icons.Lucide("chevron-right")
	icDiscard      = icons.Lucide("undo-2")
	icComment      = icons.Lucide("message-square")
)

// fileCard is FileDiff: one file of the diff, collapsible, its editor built
// the first time it is laid out open and kept until the card goes.
type fileCard struct {
	git, shown patchFile // as git printed it, and as drawn (whitespace hidden)
	gitText    string    // what tells a new version of the file from a refetch
	gitHash    string    // gitText's diffHash, what a pull request's Viewed tick keeps
	shownText  string
	hiding     bool
	patch      godemirror.FilePatch
	open       bool
	bulkSeen   int
	// gen counts the versions shown, so a gap answered for an older one is
	// dropped; filled is what was pulled into each gap, keyed by its last line.
	gen    int
	filled map[int]int

	view       *diffview.View
	bin        *binaryPreview
	md         *markdownPreview
	previewing bool
	viewFail   bool
	// reverts and conflicts are what view was built with: its revert buttons
	// and a conflict's colors.
	reverts, conflicts bool
	afford             *diffview.Buttons
	blocks             diffview.Blocks
	headerHeight       int
	// wrapped is the diff's measured height and what it was measured for:
	// wrapped lines are counted by measuring every one, so not every frame.
	wrapped wrappedHeight

	toggle          ui.Clickable
	attach, discard ui.IconActionState
	over            hoverArea
	resolve         ui.Clickable
	conflictTip     ui.Tooltip
	preview         ui.IconActionState
	menu            ui.MenuState
	composer        commentComposer
	panel           *reviewPanel
}

func newFileCard(p *reviewPanel, f patchFile, hiding bool, bulkSeen int) *fileCard {
	c := &fileCard{panel: p, bulkSeen: bulkSeen, afford: diffview.NewButtons(reviewDiffLabels)}
	c.sync(f, hiding)
	return c
}

// sync takes a fresh read of the file. A new text is a new file: it opens
// or folds by its size, or by its Viewed tick, again and drops what was pulled into its gaps, which
// are numbered against a file that no longer exists; hiding whitespace moves
// the gaps too.
func (c *fileCard) sync(f patchFile, hiding bool) {
	text := f.text()
	changed := text != c.gitText
	if !changed && hiding == c.hiding {
		return
	}
	c.git, c.gitText, c.hiding = f, text, hiding
	if changed && c.panel.pr != nil {
		c.gitHash = diffHash(text)
	}
	shown := f
	if hiding {
		shown = hideWhitespace(f)
	}
	c.shown = shown
	// godemirror keeps what was filled while the drawn diff stays the same,
	// so the count of filled lines starts over only when it changes.
	if shownText := shown.text(); shownText != c.shownText {
		patch, err := shown.filePatch()
		if err != nil {
			log.Printf("review %s: %v", f.path, err)
		}
		c.shownText, c.patch, c.gen, c.filled = shownText, patch, c.gen+1, map[int]int{}
	}
	if changed {
		c.open, c.previewing = c.openByDefault(), false
	}
}

func (c *fileCard) openByDefault() bool {
	if pr := c.panel.pr; pr != nil && pr.isViewed(c) {
		return false
	}
	if c.git.binary {
		return c.previewsImage()
	}
	return diffRows(c.git, false, nil) <= largeFileRows
}

func (c *fileCard) onlyWhitespace() bool { return whitespaceOnly(c.shown, c.git) }

// layout is the card: its header, then, open, its body.
func (c *fileCard) layout(gtx C, p *reviewPanel) D {
	if c.toggle.Clicked(gtx) {
		if c.open {
			p.fold(c)
		} else {
			c.open = true
		}
	}
	if c.attach.Click.Clicked(gtx) {
		p.inject(fileReference(c.git.path))
	}
	if c.preview.Click.Clicked(gtx) {
		c.previewing, c.open = !c.previewing, true
	}
	if c.discard.Click.Clicked(gtx) && p.reverts(c.git.path) {
		p.pendingDiscard = &c.git
	}
	if c.resolve.Clicked(gtx) {
		if hasConflictMarkers(c.gitText) {
			p.openResolver(c.git.path)
		} else {
			p.markResolved(c.git.path)
		}
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return codeWell(gtx, p.th, func(gtx C, _ *ui.Theme) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return c.header(gtx, p) }),
			layout.Rigid(func(gtx C) D {
				if !c.open {
					return D{}
				}
				return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D { return c.body(gtx, p) })
			}),
		)
	})
}

// codeWell is w in a well: th's Background with rounded corners and no edge,
// as tall as w.
func codeWell(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	on := th.On(th.Background)
	macro := op.Record(gtx.Ops)
	dims := w(gtx, on)
	call := macro.Stop()
	defer clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(ui.RadiusLG)).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, on.Surface)
	call.Add(gtx.Ops)
	return dims
}

// header is the file's name on top of its well. It is drawn again over the
// list once scrolled past, so it fills what its round corners leave with the
// island, or the lines behind would show there.
func (c *fileCard) header(gtx C, p *reviewPanel) D {
	on := p.th
	c.over.read(gtx)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	ground := rowGround(on, false, c.over.over)
	dims := layout.Background{}.Layout(gtx,
		func(gtx C) D {
			size := gtx.Constraints.Min
			paint.FillShape(gtx.Ops, on.Sidebar, clip.Rect{Max: size}.Op())
			r := gtx.Dp(ui.RadiusLG)
			paint.FillShape(gtx.Ops, ground, clip.RRect{Rect: image.Rectangle{Max: size}, NW: r, NE: r}.Op(gtx.Ops))
			return D{Size: size}
		},
		func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(3), Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
				return c.headerRow(gtx, on.On(ground), p)
			})
		},
	)
	c.over.watch(gtx, image.Rectangle{Max: dims.Size})
	c.headerHeight = dims.Size.Y
	return dims
}

func (c *fileCard) headerRow(gtx C, th *ui.Theme, p *reviewPanel) D {
	children := []layout.FlexChild{
		layout.Rigid(layout.Spacer{Height: ui.IconActionSize}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return c.toggle.Layout(gtx, func(gtx C) D { return c.title(gtx, th, p.pr != nil && p.pr.changedSinceReview(c)) })
		}),
	}
	conflicted := p.conflicted(c.git.path)
	if p.pr == nil && c.over.over {
		children = append(children, c.hoverActions(th, p, conflicted)...)
	}
	if !c.git.binary && !conflicted {
		children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D {
			if c.onlyWhitespace() {
				return th.Text(ui.TextXS, i18n.T("diff.fileDiff.whitespaceOnly")).Muted().Layout(gtx)
			}
			stat := th.DiffStat(c.patch.Added, c.patch.Deleted)
			stat.NonZero = true
			return stat.Layout(gtx)
		}))
	}
	if c.previewsMarkdown() {
		children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D { return c.previewToggle(gtx, th, p) }))
	}
	switch {
	case p.pr != nil:
		attachGap := ui.Gap(2)
		if c.previewsMarkdown() {
			attachGap = ui.Gap(1)
		}
		children = append(children, attachGap, c.attachAction(th, p))
		if p.pr.base == "" {
			children = append(children, ui.Gap(2), layout.Rigid(func(gtx C) D { return c.viewedTick(gtx, th, p) }))
		}
	case conflicted:
		children = append(children, c.conflictActions(gtx, th, p)...)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (c *fileCard) attachAction(th *ui.Theme, p *reviewPanel) layout.FlexChild {
	return layout.Rigid(th.IconAction(p.root, &c.attach, icAttach, i18n.T("diff.fileDiff.addAsContext"), false).Layout)
}

// hoverActions stand before the line counts, so what is there at rest does not
// move as they come and go.
func (c *fileCard) hoverActions(th *ui.Theme, p *reviewPanel, conflicted bool) []layout.FlexChild {
	actions := []layout.FlexChild{ui.Gap(2), c.attachAction(th, p)}
	if !conflicted && p.reverts(c.git.path) {
		actions = append(actions, ui.Gap(1),
			layout.Rigid(th.IconAction(p.root, &c.discard, icDiscard, i18n.T("diff.fileDiff.discard"), false).Layout))
	}
	return actions
}

// title is the toggle's face: chevron, file icon, name, directory, and
// in a pull request whether the file changed since the review.
func (c *fileCard) title(gtx C, th *ui.Theme, changed bool) D {
	dir, _ := splitPath(c.git.path)
	word, tone := gitChangeLook(th, c.state())
	if c.panel != nil && c.panel.conflicted(c.git.path) {
		word = ""
	}
	return layout.Inset{Top: ui.Space(0.5), Bottom: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(c.name(th),
			ui.Gap(2),
			// Their own width, not the slot's, so the words sit right after the path.
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.X = 0
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						gtx.Constraints.Min.X = 0
						return th.Text(ui.TextXS, dir).Muted().Truncated().Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						if word == "" {
							return D{}
						}
						return layout.Inset{Left: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, word).In(th.Ink(tone)).Layout)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				if !changed {
					return D{}
				}
				return layout.Inset{Left: ui.Space(2)}.Layout(gtx,
					th.Text(ui.TextXS, i18n.T("pulls.pullsFiles.changedSinceReview")).In(th.ToneWait).Layout)
			}),
		)...)
	})
}

// name is the title up to the file's name.
func (c *fileCard) name(th *ui.Theme) []layout.FlexChild {
	chevron := icChevronRight
	if c.open {
		chevron = icChevronDown
	}
	_, base := splitPath(c.git.path)
	if c.git.status == statusRenamed {
		base = c.git.oldPath + " → " + base
	}
	return []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(2),
		layout.Rigid(th.FileIcon(c.git.path, reviewFileIcon).Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return th.Text(ui.TextXS, base).Weight(font.SemiBold).Truncated().Layout(gtx) }),
	}
}

// reviewFileIcon is the icon's side in a file's header.
var reviewFileIcon = ui.Space(3.5)

// state is the file's change as the list beside the diff names it.
func (c *fileCard) state() string {
	switch c.git.status {
	case statusAdded:
		return api.FileUntracked
	case statusDeleted:
		return api.FileDeleted
	case statusRenamed:
		return api.FileRenamed
	}
	return api.FileModified
}

// body is what opening the file reveals: the binary line, the Markdown
// preview, the whitespace line, or the diff with its right-click menu.
func (c *fileCard) body(gtx C, p *reviewPanel) D {
	th := p.th
	switch {
	case c.git.binary:
		return c.binaryBody(gtx, p)
	case c.previewing:
		return c.markdownBody(gtx, p)
	case c.onlyWhitespace():
		return th.BodyLine(i18n.T("diff.fileDiff.onlyWhitespaceChanged")).Layout(gtx)
	}
	view := c.ensureView(p)
	if view == nil {
		return th.BodyLine(i18n.T("diff.fileDiff.readFailed", i18n.Args{"path": c.git.path})).Layout(gtx)
	}
	return th.ContextMenuLazy(p.root, &c.menu, func() []ui.MenuEntry { return c.menuEntries(p) }).Layout(gtx, func(gtx C) D {
		return c.diff(gtx, p, view)
	})
}

// reviewDiffLabels are the diff's buttons' words.
var reviewDiffLabels = diffview.Labels{
	Expand: func(count int) string { return i18n.T("git.codemirror.expand", i18n.Args{"count": count}) },
	Revert: func() string { return i18n.T("git.codemirror.revert") },
}

// diff lays the editor out exactly as tall as its rows and the composer
// open under them, so the panel scrolls and the editor never does.
func (c *fileCard) diff(gtx C, p *reviewPanel, view *diffview.View) D {
	f := diffview.Frame{
		Theme:      p.th,
		Code:       changesCode(p.th, p.code),
		Patch:      c.patch,
		Split:      p.splitShown(gtx),
		Wrap:       true,
		LineHeight: diffLineHeight,
		Blocks:     &c.blocks,
		Items:      c.cardBlocks(p),
	}
	f.Height = c.wrappedHeight(gtx, p, view, f)
	dims, changed, err := view.Layout(gtx, f)
	if err != nil && !c.viewFail {
		c.viewFail = true
		log.Printf("review %s: %v", c.git.path, err)
	}
	if changed {
		p.invalidate()
	}
	return dims
}

// changesCode colors a changed row in one color, its number included, and a
// conflict's in the window's amber.
func changesCode(th *ui.Theme, code godemirror.Theme) godemirror.Theme {
	code.Diff.Conflict.Background = th.ConflictFill(ui.ConflictShare)
	code.Diff.Conflict.Accent = th.Ink(th.ToneWait)
	for _, c := range []*godemirror.ChangeColors{&code.Diff.Added, &code.Diff.Deleted, &code.Diff.Conflict} {
		c.Accent = cmp.Or(c.Accent, c.Strip)
		c.Strip, c.HoverBackground, c.GutterBackground = color.NRGBA{}, color.NRGBA{}, c.Background
	}
	return code
}

// wrappedHeight is what a wrapped diff's height is measured for: the
// version drawn, its rows unwrapped (which move as gaps fill), the layout and
// the room.
type wrappedHeight struct {
	gen, rows, width, cell int
	split                  bool
	height                 int
}

// wrappedHeight is f's rows wrapped at the card's width, measured again only
// when what they depend on changed.
func (c *fileCard) wrappedHeight(gtx C, p *reviewPanel, view *diffview.View, f diffview.Frame) int {
	key := wrappedHeight{gen: c.gen, rows: diffRows(c.shown, f.Split, c.filled), width: gtx.Constraints.Max.X, cell: p.cellHeight(gtx), split: f.Split}
	if key.height = c.wrapped.height; key == c.wrapped {
		return key.height
	}
	f.LineHeight = diffLineHeight
	h, err := view.Height(gtx, f, key.width)
	if err != nil {
		log.Printf("review %s: %v", c.git.path, err)
		return key.rows * key.cell
	}
	key.height = h
	c.wrapped = key
	return h
}

// ensureView builds the card's editor on first need, and again when a merge
// starting or ending takes its revert away or gives it back. A rename gets no
// revert: its old side lives under another path, which the one-file revert
// cannot reach; Discard still reverts the pair.
func (c *fileCard) ensureView(p *reviewPanel) *diffview.View {
	reverts := c.git.status != statusRenamed && p.reverts(c.git.path)
	conflicts := p.conflicted(c.git.path)
	if c.view != nil && (c.reverts != reverts || c.conflicts != conflicts) {
		c.view, c.gen, c.filled = nil, c.gen+1, map[int]int{}
	}
	if c.view != nil || c.viewFail {
		return c.view
	}
	opts := diffview.Options{Buttons: c.afford,
		Expand:   func(g godemirror.Gap) { p.expand(c, c.gen, g) },
		Gutter:   godemirror.OneColumnGutter,
		RevertAt: godemirror.RevertInGutter,
		Signs:    true, Conflicts: conflicts}
	if reverts {
		opts.Revert = func(ch godemirror.Chunk) { p.revert(c.git.path, lichdiff.RevertLines(ch)) }
	}
	c.reverts, c.conflicts = reverts, conflicts
	view, err := diffview.New(p.family, p.size, opts)
	if err != nil {
		c.viewFail = true
		log.Printf("review %s: %v", c.git.path, err)
		return nil
	}
	c.view = view
	return view
}

// composerSlot is the padding of the gap the composer opens in.
var composerSlot = layout.UniformInset(ui.Space(2))

// composerBlock is the composer as the view lays it out.
func (c *fileCard) composerBlock(gtx C) D {
	p := c.panel
	if p.pr != nil {
		c.composer.toReview = p.pr.toReview
	}
	return p.spot(gtx, tourReviewComposer, func(gtx C) D {
		return c.composer.write(gtx, p.th, p.comments, p.target)
	})
}

// cardBlocks are what hangs under the card's lines: the composer while it is
// open, then on Changes the comments not yet sent, and on the Pulls screen the
// review threads and pending comments.
func (c *fileCard) cardBlocks(p *reviewPanel) []diffview.Block {
	var out []diffview.Block
	if c.composer.isOpen() {
		at := godemirror.LineRef{Side: godemirror.NewSide, Line: c.composer.at()}
		out = append(out, diffview.Block{Key: "composer", At: at, Widget: c.composerBlock})
	}
	if p.pr == nil && p.comments != nil {
		for _, m := range p.comments.list(p.target) {
			if m.path != c.git.path {
				continue
			}
			at := godemirror.LineRef{Side: godemirror.NewSide, Line: lineEnd(m.lines)}
			// The text is in the key: an edit changes the block's height.
			out = append(out, diffview.Block{Key: fmt.Sprint("comment:", m.id, ":", m.txt), At: at, Widget: c.unsentBlock(m.txt)})
		}
	}
	if p.pr != nil && p.pr.blocks != nil {
		out = append(out, p.pr.blocks(c.git.path)...)
	}
	return out
}

// unsentBlock is a comment under its line until the batch is sent.
func (c *fileCard) unsentBlock(text string) layout.Widget {
	return func(gtx C) D {
		return inlineCard(gtx, c.panel.th, func(gtx C, th *ui.Theme) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return icComment.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
					ui.Gap(2),
					layout.Flexed(1, th.Text(ui.TextXS, text).Layout),
					ui.Gap(2),
					layout.Rigid(th.Text(ui.TextXS, i18n.T("diff.reviewSlots.notSent")).Muted().Layout),
				)
			})
		})
	}
}

// menuEntries is InjectMenu over the selection as it stands.
func (c *fileCard) menuEntries(p *reviewPanel) []ui.MenuEntry {
	path, lines, changes := c.git.path, "", []godemirror.ChangedLine(nil)
	if r, ok := c.view.SelectedRange(); ok {
		if r.NewFrom > 0 {
			lines = formatLineRef(r.NewFrom, r.NewTo)
		}
		changes = c.view.SelectedChanges()
	}
	entries := injectEntries(path, lines, p.inject, func() { c.composer.open(path, lines) })
	// The last of injectEntries is Comment for the session.
	entries[len(entries)-1].Spot = func(gtx C, row layout.Widget) D { return p.spot(gtx, tourReviewItem, row) }
	if p.pr != nil {
		if p.pr.base != "" {
			// Add file alone: a run's line numbers are not the checkout's.
			return entries[:1]
		}
		if p.pr.toReview == nil {
			return entries
		}
		return append(entries, reviewCommentEntries(lines, p.pr.own, func() { c.composer.openReview(path, lines) })...)
	}
	if c.git.status == statusRenamed || !p.reverts(path) {
		return entries
	}
	revert := i18n.T("diff.injectMenu.revertSelected")
	switch n := len(changes); {
	case n > 0:
		revert = i18n.T("diff.injectMenu.revert", i18n.Args{"count": n})
	}
	reverted := lichdiff.RevertLines(godemirror.Chunk{Lines: changes})
	return append(entries, ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: revert, Variant: ui.VariantDestructive, Disabled: len(changes) == 0,
			OnClick: func() { p.revert(path, reverted) }})
}

// fill lays a gap's answer in, unless the card has moved on since it asked.
func (c *fileCard) fill(gen int, g godemirror.Gap, lines []string) {
	if gen != c.gen || c.view == nil {
		return
	}
	c.view.FillGap(g, lines)
	c.filled[g.To] += min(len(lines), g.To-g.From+1)
}
