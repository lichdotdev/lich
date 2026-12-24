package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// ringHeight is how far apart the outermost pixels differing from their
// neighbor column are painted at x: a field's ring, top edge to bottom, where
// no text stands.
func ringHeight(t *testing.T, r *frameRig, x, from, to int) int {
	t.Helper()
	img := renderRig(t, r)
	ground := img.RGBAAt(x, from)
	top, bottom := -1, -1
	for y := from; y < to; y++ {
		if img.RGBAAt(x, y) != ground {
			if top < 0 {
				top = y
			}
			bottom = y
		}
	}
	return bottom - top + 1
}

const channelFieldHeight = 22

func TestTheTopicFieldIsAsTallAsTheRenameField(t *testing.T) {
	u, r, _ := channelFrames(t)
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Topic: "top"}})
	r.frames(2)
	label := r.glyph(t, "top")
	r.clickLabel(t, "top")
	r.frames(2)
	if !u.channels.topic.Active() {
		t.Fatal("the topic opened no field")
	}
	if got := ringHeight(t, r, label.X+150, label.Y-14, label.Y+24); got != channelFieldHeight {
		t.Errorf("the topic's field is %d tall, want %d", got, channelFieldHeight)
	}
}

func TestTheRenameFieldOfAChannelIs22Tall(t *testing.T) {
	b := newBotsRig(t)
	b.setChannels(api.Channel{ID: "c", ProjectID: "p", Name: "launch", LastAt: time.Now().Unix()})
	b.frames(2)
	name := b.glyph(t, "launch")
	b.s.renames[channelRowPrefix+"c"].Start("launch")
	b.frames(2)
	if got := ringHeight(t, b.frameRig, name.X+150, name.Y-8, name.Y+18); got != channelFieldHeight {
		t.Errorf("the rename field is %d tall, want %d", got, channelFieldHeight)
	}
}

// A layout's sidebar has a row for each pane, whatever the project's list
// hides.
func TestRenameIsOfferedForALayoutsPaneTheListHides(t *testing.T) {
	m, _ := newLayoutsModel(t)
	m.splitBeside(t.Context(), "notes", "orch", edgeRight, false)
	m.setActive(t.Context(), "orch")
	u := &window{model: m, sidebar: newSidebar(&ui.Root{})}
	m.projects[0].Sessions[0].Folder = "F"
	m.folds = map[string]bool{foldKey("lich", folderKey("F")): true}
	if _, _, _, ok := m.splitSidebar(time.Now()); !ok {
		t.Fatal("no layout on screen")
	}
	if !u.canRename() {
		t.Error("the focused pane has a row and no Rename")
	}
}
