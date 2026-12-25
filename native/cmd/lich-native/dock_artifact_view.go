package main

import (
	"image"
	"net/url"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// An artifact open in the dock: the list's row, drawn in the list's place.
// Markdown and images are read by an editor of the dock's own, everything else
// is a page of the session's browser, so it is never in the dock and on the
// stage at once: the two would lay one browser out at two sizes.

var (
	icArtifactCrumb   = icons.Lucide("chevron-right")
	icArtifactPick    = icons.Lucide("chevron-down")
	icArtifactClip    = icons.Lucide("paperclip")
	icArtifactOutside = icons.Lucide("external-link")
	icArtifactURL     = icons.Lucide("globe")
)

// artifactPickWidth is the picker's, from the approved mockup.
var artifactPickWidth = ui.Space(75)

// artifactWell is the open file's distance from the island's edge, and
// artifactEdge what is read's from the well's: together the rows' text column.
var (
	artifactWell = ui.Space(2)
	artifactEdge = ui.Space(2)
)

// artifactPickChrome is what the picker takes beside the name: its padding,
// the file's glyph, the chevron and the two gaps.
var artifactPickChrome = 2*ui.Space(2) + ui.Space(3.5) + ui.Space(3) + 2*ui.Space(1.5)

type artifactView struct {
	// active is the session on screen when it was opened, owner the one
	// whose folder holds file.
	active, owner string
	file          backend.Artifact
	// home is the address the page loaded at, "" until it did.
	home string
	// editor reads a Markdown file or an image, nil for a page.
	editor *fileEditor
	// up is set once the page's browser has an address: without one after
	// that, the browser was closed.
	up bool
}

type artifactViewUI struct {
	list, pick, clip, outside    ui.Clickable
	clipTip, outsideTip, listTip ui.Tooltip
	backAct                      ui.IconActionState
	menu                         ui.DropdownPanelState
	rows                         map[string]*ui.Clickable
}

// viewing is the artifact open over session active's list, nil for the list:
// another session, a file that is gone, or its page taken to the stage or
// closed with its browser.
func (t *artifactsTab) viewing(active string) *artifactView {
	v := t.view
	if v == nil {
		return nil
	}
	i := t.indexOf(v)
	if v.active != active || i < 0 || v.editor == nil && t.onStage(active) {
		t.view = nil
		return nil
	}
	if v.editor == nil {
		if t.address(active) != "" {
			v.up = true
		} else if v.up {
			t.view = nil
			return nil
		}
	}
	if f := t.all(active)[i].file; v.editor != nil && f.Modified != v.file.Modified {
		v.file = f
		v.editor.reread()
	}
	return v
}

type ownedArtifact struct {
	owner string
	file  backend.Artifact
}

// all is every file the list holds, in its order.
func (t *artifactsTab) all(active string) []ownedArtifact {
	own, others := t.groups(active)
	var out []ownedArtifact
	for _, f := range own {
		out = append(out, ownedArtifact{active, f})
	}
	for _, g := range others {
		for _, f := range g.files {
			out = append(out, ownedArtifact{g.session.ID, f})
		}
	}
	return out
}

func (t *artifactsTab) indexOf(v *artifactView) int {
	for i, a := range t.all(v.active) {
		if a.owner == v.owner && a.file.Name == v.file.Name {
			return i
		}
	}
	return -1
}

// show opens owner's file f over active's list. A browser with a window of its
// own has no page to draw here, and opens as the list's menu opens it.
func (t *artifactsTab) show(active, owner string, f backend.Artifact) {
	t.store.markRead(owner, f.Name)
	v := &artifactView{active: active, owner: owner, file: f}
	switch {
	case isMarkdown(f.Path) || previewKindOf(f.Name) == blobImage:
		v.editor = t.newViewer(active)
		if v.editor == nil {
			return
		}
		v.editor.openArtifact(filepath.Dir(f.Path), filepath.Base(f.Path))
	case t.headed(active):
		t.outside(active, owner, f)
		return
	default:
		t.load(active, owner, f.Name)
	}
	t.view = v
}

// wentOut is whether the page at address has left the artifact for another
// site, noting the address it loaded at.
func (v *artifactView) wentOut(address string) bool {
	at, err := url.Parse(address)
	if err != nil {
		return false
	}
	if v.home == "" {
		if strings.Contains(at.Path+"/", "/"+v.file.Name+"/") {
			v.home = address
		}
		return false
	}
	home, err := url.Parse(v.home)
	return err == nil && address != "" && (at.Scheme != home.Scheme || at.Host != home.Host)
}

// viewHeader is the open artifact's half of the dock's header, after the way
// to the file tree: the way back to the list, then the file among the others,
// or the address the page went to.
func (t *artifactsTab) viewHeader(gtx C, th *ui.Theme, root *ui.Root, v *artifactView) D {
	w := &t.widgets
	address := ""
	out := false
	if v.editor == nil {
		address = t.address(v.active)
		out = v.wentOut(address)
	}
	for w.list.Clicked(gtx) {
		t.view = nil
		gtx.Execute(op.InvalidateCmd{})
	}
	for w.backAct.Click.Clicked(gtx) {
		t.back(v.active)
	}
	for w.clip.Clicked(gtx) {
		t.attach(v.active, v.owner, v.file.Name)
	}
	for w.outside.Clicked(gtx) {
		t.outside(v.active, v.owner, v.file)
		gtx.Execute(op.InvalidateCmd{})
	}
	crumb := func(gtx C) D {
		b := th.Button(&w.list, i18n.T("dock.rightDock.tabArtifacts"))
		b.Variant = ui.VariantGhost
		return b.Layout(gtx)
	}
	// A name that does not fit beside the crumb gets its room: the way back is
	// then an arrow.
	tools := 2*ui.BarButtonSize + 2*ui.Space(1)
	room := gtx.Constraints.Max.X - widgetWidth(gtx, crumb) - gtx.Dp(ui.Space(3)+ui.Space(1)+artifactPickChrome+tools)
	narrow := textWidth(gtx, artifactPickName(th, v)) > room
	row := []layout.FlexChild{
		layout.Rigid(crumb),
		layout.Rigid(func(gtx C) D { return icArtifactCrumb.Layout(gtx, ui.Space(3), th.Faint()) }),
		ui.Gap(1),
	}
	if narrow {
		row = []layout.FlexChild{
			layout.Rigid(func(gtx C) D {
				return th.Tooltip(root, &w.listTip, i18n.T("dock.rightDock.tabArtifacts")).Layout(gtx, func(gtx C) D {
					return th.BarIconButton(&w.list, icPullBack, false).Layout(gtx)
				})
			}),
			ui.Gap(1),
		}
	}
	if out {
		row = append(row,
			layout.Rigid(func(gtx C) D {
				return th.IconAction(root, &w.backAct, icBrowserBack, i18n.T("layouts.browser.back"), false).Layout(gtx)
			}),
			ui.Gap(1),
			layout.Flexed(1, func(gtx C) D { return artifactAddress(gtx, th, shortURL(address)) }),
		)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	}
	tool := func(click *ui.Clickable, tip *ui.Tooltip, ic *icons.Icon, label string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return th.Tooltip(root, tip, label).Layout(gtx, func(gtx C) D { return th.BarIconButton(click, ic, false).Layout(gtx) })
		})
	}
	row = append(row,
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			return t.picker(gtx, th, root, v)
		}),
		ui.Gap(1),
		tool(&w.clip, &w.clipTip, icArtifactClip, i18n.T("dock.artifacts.attachToPrompt")),
		ui.Gap(1),
		tool(&w.outside, &w.outsideTip, icArtifactOutside, outsideLabel(v.file.Path)),
	)
	d := layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	return D{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
}

// outsideLabel says where the header's button takes the file.
func outsideLabel(path string) string {
	if isMarkdown(path) {
		return i18n.T("common.action.previewMarkdown")
	}
	return i18n.T("dock.artifacts.openInBrowser")
}

// artifactAddress is where a link took the page, in a box that is no field:
// the way on is the back arrow.
func artifactAddress(gtx C, th *ui.Theme, address string) D {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.BarButtonSize))
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Over(th.Accent), ui.RadiusLG) },
		func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return icArtifactURL.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
					ui.Gap(1.5),
					layout.Flexed(1, th.Text(ui.TextXS, address).Muted().Truncated().Layout),
				)
			})
		})
}

// picker is the open file's name and place among the list's, which drops the
// list itself.
func (t *artifactsTab) picker(gtx C, th *ui.Theme, root *ui.Root, v *artifactView) D {
	w := &t.widgets
	panel := th.DropdownPanel(root, &w.menu, artifactPickWidth, func(gtx C, th *ui.Theme) D { return t.pickerList(gtx, th, v) })
	return panel.Layout(gtx, func(gtx C) D {
		return w.pick.Layout(gtx, func(gtx C) D {
			ground := th.Over(th.Accent)
			on := th.On(ground)
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return ui.Fill(gtx, ground, ui.RadiusLG) },
				func(gtx C) D {
					return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min = image.Point{}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(layout.Spacer{Height: ui.BarButtonSize}.Layout),
							layout.Rigid(func(gtx C) D { return artifactIcon(v.file.Name).Layout(gtx, ui.Space(3.5), on.Foreground) }),
							ui.Gap(1.5),
							layout.Flexed(1, func(gtx C) D {
								gtx.Constraints.Min = image.Point{}
								label := artifactPickName(on, v)
								name := layout.Flexed(1, func(gtx C) D {
									gtx.Constraints.Min.X = 0
									return label.Layout(gtx)
								})
								// The place in the list goes before the name is cut.
								place := on.Text(ui.TextXS, i18n.T("dock.artifacts.position", i18n.Args{"index": t.indexOf(v) + 1, "total": len(t.all(v.active))})).Muted()
								if textWidth(gtx, label)+gtx.Dp(ui.Space(1.5))+textWidth(gtx, place) > gtx.Constraints.Max.X {
									return layout.Flex{}.Layout(gtx, name)
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx, name, ui.Gap(1.5), layout.Rigid(place.Layout))
							}),
							ui.Gap(1.5),
							layout.Rigid(func(gtx C) D { return icArtifactPick.Layout(gtx, ui.Space(3), on.MutedForeground) }),
						)
					})
				})
		})
	})
}

// artifactPickName is the open file's name as the picker sets it.
func artifactPickName(th *ui.Theme, v *artifactView) ui.LabelStyle {
	return th.Text(ui.TextXS, v.file.Name).Weight(font.Medium).Truncated()
}

// widgetWidth is the width w takes, drawn nowhere.
func widgetWidth(gtx C, w layout.Widget) int {
	macro := op.Record(gtx.Ops)
	defer macro.Stop()
	gtx.Constraints.Min = image.Point{}
	return w(gtx).Size.X
}

func (t *artifactsTab) pickerList(gtx C, th *ui.Theme, v *artifactView) D {
	all := t.all(v.active)
	kids := make([]layout.FlexChild, len(all))
	for i, a := range all {
		key := a.owner + "\x00" + a.file.Name
		if t.widgets.rows == nil {
			t.widgets.rows = map[string]*ui.Clickable{}
		}
		click := mapItem(t.widgets.rows, key)
		for click.Clicked(gtx) {
			t.widgets.menu.Close()
			t.show(v.active, a.owner, a.file)
			gtx.Execute(op.InvalidateCmd{})
		}
		kids[i] = layout.Rigid(func(gtx C) D {
			return th.PopoverRow(click, func(gtx C, on *ui.Theme) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return artifactIcon(a.file.Name).Layout(gtx, ui.Space(3.5), on.MutedForeground) }),
					ui.Gap(2),
					layout.Flexed(1, on.Text(ui.TextXS, a.file.Name).Truncated().Layout),
					ui.Gap(2),
					layout.Rigid(func(gtx C) D { return artifactAge(gtx, on, a.file.Modified) }),
				)
			}).Layout(gtx)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}

// viewBody is the open artifact, in a well of the island.
func (t *artifactsTab) viewBody(gtx C, th *ui.Theme, root *ui.Root, v *artifactView) D {
	inset := layout.Inset{Left: artifactWell, Right: artifactWell, Bottom: artifactWell}
	// A read file reaches the island's edge, where its bar stands; it keeps
	// that margin off what it reads.
	if v.editor != nil {
		inset.Right = 0
	}
	return inset.Layout(gtx, func(gtx C) D {
		size := gtx.Constraints.Max
		gtx.Constraints = layout.Exact(size)
		if v.editor == nil {
			t.page(gtx, v.active)
			return D{Size: size}
		}
		defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusLG)).Push(gtx.Ops).Pop()
		ui.Fill(gtx, th.Surface, 0)
		if err := t.preview(gtx, th.On(th.Surface), root, v.editor); err != nil {
			layout.Inset{Right: artifactWell}.Layout(gtx, th.PanelNotice(backend.ErrorText(err), artifactEdge).Layout)
		}
		return D{Size: size}
	})
}
