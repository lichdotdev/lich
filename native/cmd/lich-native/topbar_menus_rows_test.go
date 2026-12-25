package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// Every one-line row of the topbar's menus is a list row; a row of two lines
// takes them and the insets.
func TestTopbarMenuRowsKeepTheirHeight(t *testing.T) {
	oneLine, twoLines := ui.RowHeight, ui.Space(11)
	var click, x ui.Clickable
	bell := &bellMenu{rows: map[string]*ui.Clickable{"n": &click}, dismiss: map[string]*ui.Clickable{"n": &x}}
	recent := backend.RecentProject{Name: "lich", Path: "/home/ana/code/lich"}
	for name, row := range map[string]struct {
		draw func(gtx C, th *ui.Theme) D
		want int
	}{
		"action": {func(gtx C, th *ui.Theme) D { return menuAction(gtx, th, &click, false, icFolderOpen, "Open folder") }, int(oneLine)},
		"server": {func(gtx C, th *ui.Theme) D {
			return serverRow(gtx, th, &click, false, backend.Server{Name: "devbox"})
		}, int(oneLine)},
		// A project is one line since the menu's redesign, lit or not.
		"recent": {func(gtx C, th *ui.Theme) D {
			d, _ := recentRow(gtx, th, &click, true, recent, "devbox", true)
			return d
		}, int(oneLine)},
		"bell": {func(gtx C, th *ui.Theme) D {
			return bell.row(gtx, th, notification{ID: "n", sessionLabel: "fix the tests", projectName: "lich"})
		}, int(twoLines)},
	} {
		var got int
		r := newFrameRig(image.Pt(320, 200), func(gtx C, th *ui.Theme) {
			gtx.Constraints.Min = image.Point{}
			got = row.draw(gtx, th).Size.Y
		})
		r.frames(1)
		t.Log(name, got)
		if got != row.want {
			t.Errorf("%s row is %d tall, want %d", name, got, row.want)
		}
	}
}
