package main

// The stage editor's Markdown preview: the open file rendered as the Review
// tab renders a Markdown card, in place of its source or beside it.

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// markdownMode is what the editor shows of a Markdown file.
type markdownMode int

const (
	mdSource markdownMode = iota
	mdRendered
	mdSplit
)

// codeMarkdown is the editor's rendering state; each file opens in
// markdownModeFor's mode.
type codeMarkdown struct {
	mode           markdownMode
	toggle, splits ui.IconActionState
	rendered       markdown.Cache
	scroll         widget.List
}

// markdownModeFor is how rel opens: a Markdown file rendered, unless it
// opens on lines or with a note, which only its source shows.
func markdownModeFor(rel string, line int, note agentNote) markdownMode {
	if isMarkdown(rel) && line == 0 && note.text == "" {
		return mdRendered
	}
	return mdSource
}

// markdownToggles are the header's Preview and Split actions; pressing the
// one that is on goes back to the source.
func (p *fileEditor) markdownToggles(gtx C, th *ui.Theme, root *ui.Root) D {
	if p.md.toggle.Click.Clicked(gtx) {
		p.md.mode = p.md.pick(mdRendered)
	}
	if p.md.splits.Click.Clicked(gtx) {
		p.md.mode = p.md.pick(mdSplit)
	}
	label, splitLabel := i18n.T("common.action.previewMarkdown"), i18n.T("diff.dockReviewBody.split")
	switch p.md.mode {
	case mdRendered:
		label = i18n.T("dock.filesPanel.showSource")
	case mdSplit:
		splitLabel = i18n.T("dock.filesPanel.showSource")
	}
	// The two read as one segmented control: a raised track around them.
	row := func(gtx C) D {
		return layout.UniformInset(ui.Space(0.5)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return th.IconAction(root, &p.md.splits, icSplit, splitLabel, p.md.mode == mdSplit).Layout(gtx)
				}),
				ui.Gap(0.5),
				layout.Rigid(func(gtx C) D {
					return th.IconAction(root, &p.md.toggle, icMarkdownPreview, label, p.md.mode == mdRendered).Layout(gtx)
				}),
			)
		})
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Raised(), ui.RadiusLG) }, row)
}

func (m *codeMarkdown) pick(mode markdownMode) markdownMode {
	if m.mode == mode {
		return mdSource
	}
	return mode
}

// markdownWidth is the widest a rendered page runs, centered on the stage.
const markdownWidth = unit.Dp(720)

// markdownBody renders what the editor holds, unsaved changes included.
func (p *fileEditor) markdownBody(gtx C, th *ui.Theme) D {
	text := p.ed.State().Doc()
	inset := layout.Inset{Top: ui.Space(2), Bottom: editorTextColumn, Left: ui.Space(6), Right: ui.Space(6)}
	if p.edge != 0 {
		inset.Left, inset.Right = p.edge, p.edge+artifactWell
	}
	viewport := gtx.Constraints.Max.Y
	return p.readScroll(th, &p.md.scroll).Layout(gtx, 1, func(gtx C, _ int) D {
		window := markdown.ViewportWindow(p.md.scroll.Position.Offset-gtx.Dp(inset.Top), viewport)
		return inset.Layout(gtx, func(gtx C) D {
			full := gtx.Constraints.Max.X
			width := min(full, gtx.Dp(markdownWidth))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
			defer op.Offset(image.Pt((full-width)/2, 0)).Push(gtx.Ops).Pop()
			d := p.md.rendered.LayoutDocumentWindow(gtx, th, p.rel, text, func(url string) { openLink(p.client, p.env.notify, url) }, window)
			return D{Size: image.Pt(full, d.Size.Y)}
		})
	})
}
