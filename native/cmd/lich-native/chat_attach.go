package main

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A file dropped on a chat, or picked with its attach "+", stands over the
// composer's text, an image as its miniature and any other file as a low card
// with its name, type and size, with an × to take it off and a click that
// shows it whole. It goes with the message, which the
// backend hands the agent as an image or as the file's path
// (api.ChatPromptOptions), and the person's message keeps its cards.

var (
	// chatCardSize is the side of a card, Claude web's 120px, and
	// chatCardGap the room between two.
	chatCardSize = ui.Space(30)
	chatCardGap  = ui.Space(2)
	// chatCardPad is the room a file's name and type keep from the card's
	// edge, and chatCardRemoveInset the × from its corner.
	chatGhostWidth      = ui.Space(21)
	chatFileMiniature   = ui.Space(10)
	chatCardPad         = ui.Space(3)
	chatCardRemoveInset = ui.Space(1.5)
	// chatCardRemoveRoom is the free end of a card in the box, where its ×
	// stands: the gap from the name, the SizeIconXS button and its inset.
	chatCardRemoveRoom = ui.Space(2) + ui.Space(6) + ui.Space(1.5)
	// chatCardBadgePadX and chatCardBadgePadY are the room a type keeps in its
	// pill over a file's picture.
	chatCardBadgePadX = ui.Space(1.5)
	chatCardBadgePadY = ui.Space(0.5)
	// chatCardNameLines is how many lines a file's name wraps to.
	chatCardNameLines = 3
	// chatAttachRow is how high a sent picture stands, and the rest the low
	// card of a sent file with no picture: its height, the room in from its
	// ends and between its icon and words, and the widest it grows.
	chatAttachRow   = ui.Space(28)
	chatFileRow     = ui.Space(14)
	chatFileRowPad  = ui.Space(4)
	chatFileRowGap  = ui.Space(3)
	chatFileRowMaxW = ui.Space(70)
	chatFileRowIcon = ui.Space(5)
	// chatStripPadBottom is the room between the cards and the text under
	// them.
	chatStripPadBottom = ui.Space(3)
	// chatDragRingWidth is the dashes of the ghost and of the box while a
	// file is dragged.
	chatDragRingWidth = unit.Dp(1.5)
	// chatDragRingInk is the Foreground in those dashes.
	chatDragRingInk float32 = 0.75
)

// chatMessage is what the composer sends: its text and the files attached.
type chatMessage struct {
	text  string
	files []backend.Attachment
	// comments and typed are what text was written from, for the composer to
	// take them back as they were; no comments, text is all there is.
	comments []chatRemark
	typed    string
}

// box is m as the composer holds it.
func (m chatMessage) box() (typed string, comments []*chatComment) {
	if len(m.comments) == 0 {
		return m.text, nil
	}
	return m.typed, asComments(m.comments)
}

func (m chatMessage) empty() bool { return m.text == "" && len(m.files) == 0 }

// String is m as its queued line: the text on one line, then the files' names.
func (m chatMessage) String() string {
	parts := []string{strings.ReplaceAll(m.text, "\n", " ")}
	if m.text == "" {
		parts = nil
	}
	for _, f := range m.files {
		parts = append(parts, filepath.Base(f.Path))
	}
	return strings.Join(parts, " · ")
}

// joinMessages is msgs as the one message the turn's end sends: their texts
// joined, their files in order.
func joinMessages(msgs []chatMessage) chatMessage {
	if len(msgs) == 1 {
		return msgs[0]
	}
	var j chatMessage
	var texts []string
	for _, m := range msgs {
		if m.text != "" {
			texts = append(texts, m.text)
		}
		j.files = append(j.files, m.files...)
	}
	j.text = strings.Join(texts, chatQueueJoin)
	return j
}

// addFiles is list with each of more not already in it, by path: one file
// attached twice is one card.
func addFiles(list, more []backend.Attachment) []backend.Attachment {
	for _, f := range more {
		if !slices.ContainsFunc(list, func(g backend.Attachment) bool { return g.Path == f.Path }) {
			list = append(list, f)
		}
	}
	return list
}

// filePaths are files' paths, as the person's message shows them.
func filePaths(files []backend.Attachment) []string {
	if len(files) == 0 {
		return nil
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return paths
}

// chatFileCard is one card's controls: the card, which shows the file, and
// its ×.
type chatFileCard struct {
	open, remove   ui.Clickable
	tip, removeTip ui.Tooltip
	// facts is a sent file's type and size, read once.
	facts *string
}

// composed is what the composer holds as a message, its comments written into
// the text, the one open in its box as it reads there.
func (p *chatPane) composed() chatMessage {
	p.saveEdit()
	typed := strings.TrimSpace(p.editor.Text())
	comments := p.remarks()
	return chatMessage{text: commentedText(comments, typed), files: p.attached, comments: comments, typed: typed}
}

// clearComposer empties the text, the cards and the comments of a message that
// went.
func (p *chatPane) clearComposer() {
	p.editor.SetText("")
	p.undo.Reset()
	p.attached = nil
	p.keepUnsaved()
	p.comments = nil
}

// chatDraft is what the box held when a command came back to it.
type chatDraft struct {
	text     string
	files    []backend.Attachment
	comments []*chatComment
}

func (p *chatPane) boxEmpty() bool {
	return p.editor.Len() == 0 && len(p.attached) == 0 && len(p.comments) == 0
}

// restore puts m back in the composer, ahead of what was written since. A "!"
// command is one alone: joined with a draft, both would run in the shell, so
// the draft waits for the box to be empty (draftBack).
func (p *chatPane) restore(m chatMessage) {
	if strings.HasPrefix(m.text, chatShellMark) && len(m.files) == 0 && !p.boxEmpty() {
		p.saveEdit()
		p.drafts = append(p.drafts, chatDraft{text: p.editor.Text(), files: p.attached, comments: p.comments})
		p.clearComposer()
	}
	text, comments := m.box()
	p.comments = slices.Concat(comments, p.comments)
	if typed := strings.TrimSpace(p.editor.Text()); typed != "" {
		text = joinMessages([]chatMessage{{text: text}, {text: typed}}).text
	}
	p.editor.SetText(text)
	p.editor.SetCaret(len([]rune(text)), len([]rune(text)))
	p.attached = addFiles(addFiles(nil, m.files), p.attached)
}

// draftBack puts the last draft set aside in the box once it is empty.
func (p *chatPane) draftBack() {
	if len(p.drafts) == 0 || !p.boxEmpty() {
		return
	}
	d := p.drafts[len(p.drafts)-1]
	p.drafts = p.drafts[:len(p.drafts)-1]
	p.editor.SetText(d.text)
	p.editor.SetCaret(len([]rune(d.text)), len([]rune(d.text)))
	p.undo.Reset()
	p.attached, p.comments = d.files, d.comments
}

// composerDraft says a draft waits for the box, nothing when none does.
func (p *chatPane) composerDraft(gtx C, th *ui.Theme) D {
	if len(p.drafts) == 0 {
		return D{}
	}
	return layout.Inset{Top: chatComposerPadY, Left: chatComposerPadX, Right: chatComposerPadX}.Layout(gtx,
		th.Text(ui.TextXS, i18n.T("chat.composer.draftAside")).Muted().Wrapped().Layout)
}

func (p *chatPane) card(key string) *chatFileCard {
	c, ok := p.fileCards[key]
	if !ok {
		if p.fileCards == nil {
			p.fileCards = map[string]*chatFileCard{}
		}
		c = new(chatFileCard)
		p.fileCards[key] = c
	}
	return c
}

// attachIn hands files to session id's composer, from any goroutine, for the
// next frame to draw.
func (c *chatScreens) attachIn(id string, files []backend.Attachment) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attached == nil {
		c.attached = map[string][]backend.Attachment{}
	}
	c.attached[id] = append(c.attached[id], files...)
}

// land marks a drop on session id's composer as resolving.
func (c *chatScreens) land(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.landing == nil {
		c.landing = map[string]bool{}
	}
	c.landing[id] = true
}

// landed hands session id's composer the files a drop resolved to, in the
// same step that ends its landing, so no frame draws neither the ghost nor
// the cards.
func (c *chatScreens) landed(id string, files []backend.Attachment) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.landing, id)
	if c.attached == nil {
		c.attached = map[string][]backend.Attachment{}
	}
	c.attached[id] = append(c.attached[id], files...)
}

// takeAttached is what was handed session id's composer, now taken, and
// whether a drop on it is still resolving.
func (c *chatScreens) takeAttached(id string) ([]backend.Attachment, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	files := c.attached[id]
	delete(c.attached, id)
	return files, c.landing[id]
}

// thumb is the image at path, or the OS's picture of the file there, read off
// the frame once; nil while it reads, and for a file with neither.
// shortcut: a thumb is kept at maxPreviewEdge, the preview's size, for the
// window's life; decode a card-sized one if many large images show up.
func (u *window) thumb(path string) *previewImage {
	if previewKindOf(path) == blobImage {
		img, _, _ := u.pictureImage(attachedPicture(path))
		return img
	}
	if thumbType(path) == "" {
		return nil
	}
	img, _, _ := u.thumbRead(path, func(ctx context.Context) (*previewImage, error) { return readThumb(ctx, path) })
	return img
}

// cardActs runs the composer's cards' clicks before they are drawn: a ×
// takes its card off.
func (p *chatPane) cardActs(gtx C) {
	p.attached = slices.DeleteFunc(p.attached, func(f backend.Attachment) bool { return p.card(f.Path).remove.Clicked(gtx) })
}

// attachActs runs the chips' "+": it opens the file picker for the pane's own
// session, as the footer's attach does for the followed one.
func (u *window) attachActs(gtx C, p *chatPane, sv sessionView) {
	if p.attachPick.Clicked(gtx) {
		go u.footer.attach(footerInput{sessionID: sv.ID, checkout: sv.path, sandboxed: sv.sandbox.Confined})
	}
}

// composerStrip is the strip of the composer's cards over its text, set
// apart from it by space: a picture as its miniature and any other file as
// the low card a sent one has, with a ghost card at the end while a file is
// dragged over the session or a drop on it resolves. Nothing without either.
func (u *window) composerStrip(gtx C, th *ui.Theme, p *chatPane) D {
	ghost := p.dragging || p.landing
	if len(p.attached) == 0 && !ghost {
		return D{}
	}
	files := p.attached
	n := len(files)
	if ghost {
		n++
	}
	return layout.Inset{Top: chatComposerPadY, Bottom: chatStripPadBottom, Left: chatComposerPadX, Right: chatComposerPadX}.Layout(gtx, func(gtx C) D {
		return p.cardList.Layout(gtx, n, func(gtx C, i int) D {
			card := func(gtx C) D {
				if i == len(files) {
					return ghostCard(gtx, th)
				}
				path := files[i].Path
				if p.card(path).open.Clicked(gtx) {
					u.openCard(gtx, p, pictureSource{files: filePaths(files)}, path)
				}
				return u.composerCard(gtx, th, p.card(path), path)
			}
			if i == n-1 {
				return card(gtx)
			}
			return layout.Inset{Right: chatCardGap}.Layout(gtx, card)
		})
	})
}

// composerCard is one attached file, with its × while the pointer is on
// it.
func (u *window) composerCard(gtx C, th *ui.Theme, c *chatFileCard, path string) D {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	var d D
	img := u.thumb(path)
	switch {
	case img != nil && previewKindOf(path) == blobImage:
		d = u.pictureThumb(gtx, th, &c.open, &c.tip, filepath.Base(path), img, func(gtx C) D { return shotAt(gtx, th, img, chatFileRow) })
	case img != nil:
		// the OS's picture of the file stands where its icon would
		d = u.lowCard(gtx, th, c, path, th.Surface, chatCardRemoveRoom, func(gtx C) D { return fileMiniature(gtx, th, img) })
	default:
		d = u.lowCard(gtx, th, c, path, th.Surface, chatCardRemoveRoom, th.FileIcon(path, chatFileRowIcon).Layout)
	}
	call := m.Stop()
	call.Add(gtx.Ops)
	shown := c.open.Hovered() || c.remove.Hovered()
	over := gtx
	over.Constraints = layout.Exact(d.Size)
	layout.NE.Layout(over, func(gtx C) D {
		return layout.UniformInset(chatCardRemoveInset).Layout(gtx, func(gtx C) D {
			b := th.Button(&c.remove, "")
			b.Icon, b.Variant, b.Size = icQueueDrop, ui.VariantSecondary, ui.SizeIconXS
			return th.Tooltip(&u.root, &c.removeTip, i18n.T("chat.attach.remove")).Layout(gtx, func(gtx C) D { return revealed(gtx, shown, b.Layout) })
		})
	})
	return d
}

// ghostCard is where a dragged file will stand: a dashed card with a file's
// glyph. Gio hands the drag's files over only
// on the drop, so the ghost names none and stands for them all.
func ghostCard(gtx C, th *ui.Theme) D {
	size := image.Pt(gtx.Dp(chatGhostWidth), gtx.Dp(chatFileRow))
	gtx.Constraints = layout.Exact(size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	semantic.DescriptionOp(i18n.T("chat.attach.drop")).Add(gtx.Ops)
	ui.DashedRing(gtx, image.Rectangle{Max: size}.Inset(gtx.Dp(1)), ui.RadiusLG, chatDragRingWidth, dragInk(th), color.NRGBA{})
	layout.Center.Layout(gtx, func(gtx C) D { return icArtifactFile.Layout(gtx, chatFileRowIcon, th.MutedForeground) })
	return D{Size: size}
}

// dragInk is the dashes of a drag, the box's and the ghost's.
func dragInk(th *ui.Theme) color.NRGBA {
	return th.Over(ui.Alpha(th.Foreground, chatDragRingInk))
}

// dragRing is the composer's box edge while a file is dragged over the
// session: dashed, in the foreground a step back.
func dragRing(gtx C, th *ui.Theme, size image.Point) {
	ui.DashedRing(gtx, image.Rectangle{Max: size}.Inset(gtx.Dp(1)), ui.RadiusXL, chatDragRingWidth, dragInk(th), color.NRGBA{})
}

// sentCards is the cards a person's message attached, at the column's right
// over the message.
func (u *window) sentCards(gtx C, th *ui.Theme, p *chatPane, item string, paths []string) D {
	if len(paths) == 0 {
		return D{}
	}
	return layout.E.Layout(gtx, func(gtx C) D {
		return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D { return u.cardRows(gtx, th, p, item, paths, ui.JustifyEnd) })
	})
}

// openCard shows the file of a card at path: an image among the pictures of
// src's message, any other file alone.
func (u *window) openCard(gtx C, p *chatPane, src pictureSource, path string) {
	q := attachedPicture(path)
	list := messagePictures{q}
	if previewKindOf(path) == blobImage {
		p.source = src
		if all := p.pictures(); all.index(q.key) >= 0 {
			list = all
		}
	}
	u.viewer.show(list, q.key)
	gtx.Execute(op.InvalidateCmd{})
}

// cardRows is the files of a message, onto more rows when the column runs
// out: an image as itself, any other file as its card.
func (u *window) cardRows(gtx C, th *ui.Theme, p *chatPane, item string, paths []string, justify ui.Justify) D {
	src := p.source
	children := make([]ui.WrapChild, 0, len(paths))
	// A card in a row of pictures stands on their foot.
	var lift unit.Dp
	if len(paths) > 1 && slices.ContainsFunc(paths, func(f string) bool { return previewKindOf(f) == blobImage }) {
		lift = chatAttachRow - chatFileRow
	}
	for _, path := range paths {
		children = append(children, ui.WrapItem(func(gtx C) D {
			c := p.card(item + "\x00" + path)
			if c.open.Clicked(gtx) {
				u.openCard(gtx, p, src, path)
			}
			if previewKindOf(path) == blobImage {
				if img := u.thumb(path); img != nil {
					return u.pictureThumb(gtx, th, &c.open, &c.tip, filepath.Base(path), img, func(gtx C) D { return shotAt(gtx, th, img, chatAttachRow) })
				}
			}
			return layout.Inset{Top: lift}.Layout(gtx, func(gtx C) D { return u.sentFile(gtx, th, c, path) })
		}))
	}
	return ui.Wrap{GapX: chatShotGap, GapY: chatShotGap, Justify: justify, ContentStart: true}.Layout(gtx, children...)
}

// fileFacts is a sent file's type and size. A server's file has no size here:
// its /blob tells none.
func fileFacts(path string) string {
	var parts []string
	if t := fileType(path); t != "" {
		parts = append(parts, t)
	}
	if backend.ServerOf(path) == "" {
		if info, err := os.Stat(path); err == nil {
			parts = append(parts, formatBlobSize(int(info.Size())))
		}
	}
	return strings.Join(parts, " · ")
}

// sentFile is a sent file with no picture: its icon, name, type and size on a
// low card. Its caller takes the click.
func (u *window) sentFile(gtx C, th *ui.Theme, c *chatFileCard, path string) D {
	return u.lowCard(gtx, th, c, path, th.Raised(), chatFileRowPad, th.FileIcon(path, chatFileRowIcon).Layout)
}

// fileMiniature is the OS's picture of a file, cropped to the card's square.
func fileMiniature(gtx C, th *ui.Theme, img *previewImage) D {
	size := image.Pt(gtx.Dp(chatFileMiniature), gtx.Dp(chatFileMiniature))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusMD)).Push(gtx.Ops).Pop()
	pic := th.Image(img.src)
	pic.Fit = widget.Cover
	pic.Layout(gtx)
	return D{Size: size}
}

// lowCard is a file's low card on fill, lead beside its name and facts, end
// free after them.
func (u *window) lowCard(gtx C, th *ui.Theme, c *chatFileCard, path string, fill color.NRGBA, end unit.Dp, lead layout.Widget) D {
	if c.facts == nil {
		facts := fileFacts(path)
		c.facts = &facts
	}
	on := th.On(fill)
	name := filepath.Base(path)
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max = image.Pt(min(gtx.Constraints.Max.X, gtx.Dp(chatFileRowMaxW)), gtx.Dp(chatFileRow))
	return on.Tooltip(&u.root, &c.tip, name).Layout(gtx, func(gtx C) D {
		return c.open.Layout(gtx, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D {
					size, radius := gtx.Constraints.Min, gtx.Dp(ui.RadiusLG)
					paint.FillShape(gtx.Ops, on.Surface, clip.UniformRRect(image.Rectangle{Max: size}, radius).Op(gtx.Ops))
					ui.InsetBorder(gtx, size, radius, th.Over(th.Border))
					return D{Size: size}
				},
				func(gtx C) D { return fileRow(gtx, lead, on, name, *c.facts, end) },
			)
		})
	})
}

// fileRow is what a low card says, lead beside its name and facts.
func fileRow(gtx C, lead layout.Widget, th *ui.Theme, name, facts string, end unit.Dp) D {
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	return layout.Inset{Left: chatFileRowPad, Right: end}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(lead),
			layout.Rigid(layout.Spacer{Width: chatFileRowGap}.Layout),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextSM, name).Weight(font.SemiBold).Truncated().Layout),
					layout.Rigid(th.Text(ui.TextXS, facts).Muted().Layout),
				)
			}),
		)
	})
}

// fileCard is one file's card on fill. Its caller takes the click.
func (u *window) fileCard(gtx C, th *ui.Theme, c *chatFileCard, path string, fill color.NRGBA) D {
	side := gtx.Dp(chatCardSize)
	size := image.Pt(side, side)
	gtx.Constraints = layout.Exact(size)
	radius := gtx.Dp(ui.RadiusLG)
	img := u.thumb(path)
	c.open.Layout(gtx, func(gtx C) D {
		defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
		paint.FillShape(gtx.Ops, th.Over(fill), clip.Rect{Max: size}.Op())
		if img != nil {
			pic := th.Image(img.src)
			if img.thumb {
				pic.Layout(gtx)
				return fileCardBadge(gtx, th, path)
			}
			pic.Fit = widget.Cover
			return pic.Layout(gtx)
		}
		return fileCardText(gtx, th.On(fill), filepath.Base(path))
	})
	ui.InsetBorder(gtx, size, radius, th.Over(th.Border))
	return D{Size: size}
}

// fileCardBadge is a file's type in a pill at the foot of its picture.
func fileCardBadge(gtx C, th *ui.Theme, path string) D {
	return layout.SW.Layout(gtx, func(gtx C) D {
		return layout.UniformInset(chatCardRemoveInset).Layout(gtx, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D {
					size := gtx.Constraints.Min
					paint.FillShape(gtx.Ops, th.Over(th.Secondary), clip.UniformRRect(image.Rectangle{Max: size}, size.Y/2).Op(gtx.Ops))
					return D{Size: size}
				},
				func(gtx C) D {
					return layout.Inset{Top: chatCardBadgePadY, Bottom: chatCardBadgePadY, Left: chatCardBadgePadX, Right: chatCardBadgePadX}.Layout(gtx,
						th.On(th.Secondary).Text(ui.Text2XS, fileType(path)).Weight(font.SemiBold).Layout)
				},
			)
		})
	})
}

// fileType is a file's extension in capitals.
func fileType(name string) string {
	return strings.ToUpper(strings.TrimPrefix(filepath.Ext(name), "."))
}

// fileCardText is a file's name, wrapped to a few lines, at the card's top
// and its type in capitals at its foot, which the name then leaves out.
func fileCardText(gtx C, th *ui.Theme, name string) D {
	ext := fileType(name)
	name = strings.TrimSuffix(name, filepath.Ext(name))
	return layout.UniformInset(chatCardPad).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = gtx.Constraints.Max
		layout.NW.Layout(gtx, func(gtx C) D {
			l := th.Text(ui.TextXS, name)
			l.MaxLines = chatCardNameLines
			return l.Layout(gtx)
		})
		return layout.SW.Layout(gtx, th.Text(ui.Text2XS, ext).Weight(font.SemiBold).Muted().Layout)
	})
}
