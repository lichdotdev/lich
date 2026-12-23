package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// agentNote is the comment an agent left on the lines it pointed at.
type agentNote struct {
	text, author, kind string
}

// notes is what is said about the file over its code: the agent's note on
// the lines it pointed at, and the comment box a "Comment for the session"
// opens. Both sit over the code rather than under their lines: godemirror's
// Editor, unlike its read-only View, hangs no block under a line.
func (f *fileEditor) notes(gtx C, th *ui.Theme) D {
	if f.kind != blobNone || f.md.mode == mdRendered || (f.note.text == "" && !f.composer.isOpen()) {
		return D{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if f.note.text == "" {
				return D{}
			}
			return editorStrip(gtx, f.noteBlock)
		}),
		layout.Rigid(func(gtx C) D {
			if !f.composer.ready(gtx, f.env.comments, f.checkout) {
				return D{}
			}
			return editorStrip(gtx, func(gtx C) D { return f.composerStrip(gtx, th) })
		}),
	)
}

// stripBox is a raised box over the code, editorStripEdge around what it holds.
func stripBox(gtx C, th *ui.Theme, body func(gtx C, on *ui.Theme) D) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	bg := th.Raised()
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
		func(gtx C) D {
			return layout.UniformInset(editorStripEdge).Layout(gtx, func(gtx C) D { return body(gtx, th.On(bg)) })
		})
}

// composerStrip is the session's comment box in the editor's strip: the
// Review's field and buttons under where the comment goes.
func (f *fileEditor) composerStrip(gtx C, th *ui.Theme) D {
	return stripBox(gtx, th, func(gtx C, on *ui.Theme) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(on.Text(ui.TextXS, f.composer.heading()).In(on.Dim()).Layout),
			ui.VGap(2),
			layout.Rigid(f.composer.box(on)),
		)
	})
}

// noteBlock is the agent's note in its strip: the author's mark, then who
// wrote on which lines over what it says.
func (f *fileEditor) noteBlock(gtx C) D {
	return stripBox(gtx, f.th.On(f.th.Sidebar), f.noteBody)
}

func (f *fileEditor) noteBody(gtx C, th *ui.Theme) D {
	author := f.note.author
	if f.line > 0 {
		author = i18n.T("dock.editor.noteOn", i18n.Args{"author": f.note.author, "lines": formatLineRef(f.line, max(f.line, f.endLine))})
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
				return providerIcon(f.note.kind).Layout(gtx, ui.Space(3.5), th.MutedForeground)
			})
		}),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextXS, author).In(th.Dim()).Layout),
				ui.VGap(0.5),
				layout.Rigid(func(gtx C) D { return th.Text(ui.TextSM, f.note.text).Wrapped().Layout(gtx) }),
			)
		}),
	)
}
