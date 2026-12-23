package main

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"testing"

	"gioui.org/io/semantic"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Every screen's header is one line: its title on one baseline, 16 from the
// island's edge, and its last control ending 8 from the other.
func TestScreenHeadersShareOneLine(t *testing.T) {
	size := image.Pt(900, 200)
	draw := func(w func(gtx C, th *ui.Theme) D, label string) (image.Rectangle, int) {
		var height int
		r := newFrameRig(size, func(gtx C, th *ui.Theme) { height = w(gtx, th).Size.Y })
		r.frames(2)
		return labelBox(t, r, label), height
	}
	client := func() *backend.Client {
		stub := &rpcStub{answer: func(string, []json.RawMessage) (any, int) { return nil, http.StatusOK }}
		return stub.client(t)
	}
	settings := newSettingsScreen(t.Context(), client(), new(ui.Root), func() {})
	usage := &usageScreen{root: new(ui.Root)}
	services := newServicesScreen()
	titles := map[string]func(gtx C, th *ui.Theme) D{
		i18n.T("usage.title"): func(gtx C, th *ui.Theme) D { return usage.header(gtx, th, nil) },
		i18n.T("sidebar.services.title"): func(gtx C, th *ui.Theme) D {
			return services.header(gtx, th, "", servicesTally{}, &sidebarAction{})
		},
		"Settings page": func(gtx C, th *ui.Theme) D {
			return settings.extensionsTitle(th, "Settings page")(gtx)
		},
		i18n.T("settings.settings.section.servers"): func(gtx C, th *ui.Theme) D {
			return settings.pageTitle(th, settingsSection{labelKey: "settings.settings.section.servers"})(gtx)
		},
	}
	var first image.Rectangle
	for label, w := range titles {
		box, height := draw(w, label)
		if first.Empty() {
			first = box
		}
		if box.Min.X != 16 || box.Min.Y != first.Min.Y || box.Dy() != first.Dy() {
			t.Errorf("%s: title at %v, want x 16 on the line of %v", label, box, first)
		}
		if height != 44 {
			t.Errorf("%s: header %d tall, want 44", label, height)
		}
	}
	pulls := newPullsScreen(newPullsStore(context.Background(), client(),
		newForgeStore(client(), func() {}), func() {}), new(ui.Root))
	create := i18n.T("pulls.pullsNav.create")
	var height int
	r := newFrameRig(size, func(gtx C, th *ui.Theme) { height = pulls.indexHeader(gtx, th).Size.Y })
	r.frames(2)
	at := labelBox(t, r, create).Min
	var box image.Rectangle
	for _, n := range r.nodes() {
		if n.Desc.Class == semantic.Button && at.In(n.Desc.Bounds) {
			box = n.Desc.Bounds
		}
	}
	if box.Min.Y != 8 || box.Max.Y != 36 || box.Max.X != size.X-8 || height != 44 {
		t.Errorf("pulls: New pull request at %v in a header %d tall", box, height)
	}
}
