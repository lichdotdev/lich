package main

import (
	"image/color"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icExtension = icons.Lucide("puzzle")

// surfaceButton is one extension surface's button on the app rail.
type surfaceButton struct {
	key                 extensionKey
	title, icon, status string
}

// surfaceButtons is a button per full screen surface of every extension that
// is not invalid, in the list's order: an invalid one never started, so it has
// nothing to show. A dock or panel surface opens from the footer instead.
func surfaceButtons(list []backend.Extension) []surfaceButton {
	var out []surfaceButton
	for _, e := range list {
		if e.Status == api.ExtensionInvalid {
			continue
		}
		for _, s := range e.Surfaces {
			if s.Place != string(extension.PlaceScreen) {
				continue
			}
			out = append(out, surfaceButton{key: extensionKey{e.ID, s.ID}, title: surfaceTitle(e, s), icon: s.Icon, status: e.Status})
		}
	}
	return out
}

// surfaceDot is the corner dot's color for an extension in status, false for
// none: waiting while it restarts, destructive once it failed.
func surfaceDot(th *ui.Theme, status string) (color.NRGBA, bool) {
	switch status {
	case api.ExtensionRestarting:
		return th.ToneWait, true
	case api.ExtensionFailed:
		return th.Destructive, true
	}
	return color.NRGBA{}, false
}

// extensionList is the surfaces' buttons, scrolling in what the rail has left
// between its own.
func (t *topbar) extensionList(gtx C, on *ui.Theme, f topbarFrame, act *topbarAction) D {
	buttons := surfaceButtons(f.extensions)
	return t.surfaces.Layout(gtx, len(buttons), func(gtx C, i int) D {
		b := buttons[i]
		click := t.surfaceClick(b.key)
		if click.Clicked(gtx) {
			act.extension = b.key
		}
		e := railEntry{click: click, icon: surfaceGlyph(b.icon), key: extensionItemID(b.key), hint: b.title, on: f.extension == b.key}
		if img := f.surfaceImages[b.key]; img != nil {
			e.icon = img
		}
		e.dot, _ = surfaceDot(on, b.status)
		return layout.Inset{Top: appRailGap}.Layout(gtx, func(gtx C) D { return t.railButton(gtx, on, e) })
	})
}

func (t *topbar) surfaceClick(k extensionKey) *ui.Clickable {
	if t.surfaceClicks == nil {
		t.surfaceClicks = map[extensionKey]*ui.Clickable{}
	}
	c, ok := t.surfaceClicks[k]
	if !ok {
		c = new(ui.Clickable)
		t.surfaceClicks[k] = c
	}
	return c
}
