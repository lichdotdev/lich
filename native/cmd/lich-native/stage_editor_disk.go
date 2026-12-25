package main

// The stage editor against an agent writing the same file: with nothing
// unsaved it takes the disk's text on the line the cursor was on; with
// unsaved changes it warns over the code, with the diff of what the disk
// changed since the editor read it, and waits for Reload or Keep mine.

import (
	"context"
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// editorDiskTick is how often the editor on the stage reads its file again.
// A session that writes files says so (session-touched), which reads it at
// once; the tick only catches a write from outside lich.
const editorDiskTick = 5 * time.Second

// diskBannerDiff is the most room the warning's diff takes before it
// scrolls, so the code stays in sight under it.
const diskBannerDiff = unit.Dp(240)

// diskWatch is what the editor knows of the disk: the reads, seen the last
// text it weighed, and theirs the disk's text the user has to decide on.
type diskWatch struct {
	read  remote[string]
	nudge int
	seen  string
	// saves counts the editor's writes that landed: a read asked for before
	// one holds the text the write replaced.
	saves int
	// theirs is the disk's text since the editor read the file, while the
	// user holds changes of their own; nil while there is none.
	theirs       *string
	reload, keep ui.Clickable
}

// recheck reads the file again on the next frame: a session wrote, the
// window came back, or the editor came back to the stage.
func (f *fileEditor) recheck() {
	f.disk.nudge++
	f.invalidate()
}

// reread shows what was written to the open file since it was read. An image,
// or a file whose read failed, is opened again; text is reloaded in place.
func (f *fileEditor) reread() {
	if f.kind != blobNone || f.loaded != f.opens {
		f.opens++
		return
	}
	f.recheck()
}

// watchDisk reads the file on editorDiskTick and on every recheck, and
// weighs each new text against what the editor read and holds.
func (f *fileEditor) watchDisk(gtx C) {
	if f.kind != blobNone || f.ed == nil || f.loaded != f.opens {
		return
	}
	tick := gtx.Now.Truncate(editorDiskTick)
	gtx.Execute(op.InvalidateCmd{At: tick.Add(editorDiskTick)})
	key := fmt.Sprintf("%s\x00%d\x00%d", f.fileKey(), tick.Unix(), f.disk.nudge)
	client, root, rel := f.client, f.root(), f.rel
	f.disk.read.want(key, fmt.Sprintf("%s\x00%d", f.fileKey(), f.disk.saves), func(ctx context.Context) (string, error) { return client.For(root).ReadFile(ctx, root, rel) })
	if f.disk.reload.Clicked(gtx) && f.disk.theirs != nil {
		f.reloadFrom(*f.disk.theirs)
	}
	if f.disk.keep.Clicked(gtx) && f.disk.theirs != nil {
		f.keepMine()
	}
	f.saving.mu.Lock()
	saving := f.saving.busy
	f.saving.mu.Unlock()
	text, loading, err := f.disk.read.get()
	if saving || loading || err != nil || text == f.disk.seen {
		return
	}
	f.disk.seen = text
	f.weighDisk(text)
}

// keepMine writes the user's text over the disk's change: the disk's text is
// what the editor read now, and the save overwrites it.
func (f *fileEditor) keepMine() {
	f.base, f.disk.theirs = *f.disk.theirs, nil
	f.gen++
	f.blame.gen++
	doc, _ := f.savedText()
	f.setDirty(doc != f.base)
	f.startSave(nil, true)
}

// weighDisk takes text, the disk's, as diskVerdictOf rules.
func (f *fileEditor) weighDisk(text string) {
	disk := normalizedText(text)
	doc := f.ed.State().Doc()
	switch diskVerdictOf(f.base, doc, disk) {
	case diskSame:
		f.disk.theirs = nil
		if disk == doc && disk != f.base {
			f.base = disk
			f.gen++
			f.blame.gen++
			f.setDirty(false)
		}
	case diskReload:
		f.reloadFrom(disk)
	case diskAsk:
		f.disk.theirs = &disk
		f.diff.SetDocs(f.rel, f.base, disk)
	}
}

// reloadFrom takes text from the disk over what the editor holds, keeping
// the cursor's line and the scroll.
func (f *fileEditor) reloadFrom(text string) {
	st := f.ed.State()
	line, top := st.LineAt(st.Selection().Main().Head()).Number, f.ed.ScrollTop()
	f.disk.theirs = nil
	if err := f.setText(text); err != nil {
		return
	}
	f.followLines(st.Doc(), f.ed.State().Doc())
	st = f.ed.State()
	at := st.Line(min(line, st.Lines())).From
	_ = f.ed.Dispatch(godemirror.TransactionSpec{Selection: godemirror.SingleSelection(at, at), UserEvent: "select"})
	f.ed.SetScrollTop(top)
}

// diskBanner is the warning over the code while the disk changed under the
// user's changes: what happened, the two ways out, and the disk's diff.
func (f *fileEditor) diskBanner(gtx C, th *ui.Theme) D {
	if f.disk.theirs == nil || f.ed == nil {
		return D{}
	}
	tint := th.Over(ui.Alpha(th.ToneWait, editorBannerTint))
	on := th.On(tint)
	return editorStrip(gtx, func(gtx C) D {
		room := gtx.Constraints.Max.Y / 2
		macro := op.Record(gtx.Ops)
		d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return f.bannerRow(gtx, on) }),
			layout.Rigid(func(gtx C) D {
				height := min(room, gtx.Dp(diskBannerDiff))
				if content, err := f.diff.Height(gtx, gtx.Constraints.Max.X); err == nil {
					height = min(height, content)
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
				// The diff stands on the code's ground, not on the warning's.
				code := f.env.code
				code.Background, code.GutterBackground = th.Over(th.Background), th.Over(th.Background)
				paint.FillShape(gtx.Ops, code.Background, clip.Rect{Max: gtx.Constraints.Max}.Op())
				f.diff.SetTheme(code)
				d, _ := f.diff.Layout(gtx)
				return d
			}),
		)
		call := macro.Stop()
		shape := clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(ui.RadiusLG))
		defer shape.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, tint)
		call.Add(gtx.Ops)
		return d
	})
}

// diskDiffContext keeps the warning's diff to the changes: git's three lines
// of context around each, and a run of unchanged lines left out once it is
// longer than that.
var diskDiffContext = godemirror.Collapse{Margin: 3, MinSize: 4}

// editorBannerTint is how much of the wait tone the warning's strip takes.
const editorBannerTint = 0.14

func (f *fileEditor) bannerRow(gtx C, th *ui.Theme) D {
	// The two ways out of the warning weigh the same.
	keep := th.Button(&f.disk.keep, i18n.T("dock.editor.keepMine"))
	keep.Size, keep.Variant = ui.SizeSM, ui.VariantSecondary
	reload := th.Button(&f.disk.reload, i18n.T("dock.editor.reload"))
	reload.Size, reload.Variant = ui.SizeSM, ui.VariantSecondary
	return layout.Inset{Left: editorStripEdge, Right: editorStripEdge, Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, para(th.Text(ui.TextSM, i18n.T("dock.editor.changedOnDisk"))).Layout),
			ui.Gap(2),
			layout.Rigid(keep.Layout),
			ui.Gap(2),
			layout.Rigid(reload.Layout),
		)
	})
}
