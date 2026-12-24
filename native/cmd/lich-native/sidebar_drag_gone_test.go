package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// Whatever of the sidebar is under the pointer, closing the sidebar or
// covering the window with a screen while it is held ends in nothing dropped
// and nothing left in the air.
func TestSidebarGoneMidDrag(t *testing.T) {
	for name, set := range map[string]func(u *window, shown *bool, there bool){
		"closed to its rail": func(u *window, _ *bool, there bool) { u.sidebar.open = there },
		"off the window":     func(_ *window, shown *bool, there bool) { *shown = there },
	} {
		t.Run(name, func(t *testing.T) {
			lifted := map[string]bool{}
			for y := float32(20); y < 400; y += 12 {
				for _, travel := range []float32{3, 9} {
					dragUnderGoneSidebar(t, y, travel, set, lifted)
				}
			}
			if !lifted["card"] || !lifted["block"] {
				t.Errorf("lifted %v, want a card and a block", lifted)
			}
		})
	}
}

func dragUnderGoneSidebar(t *testing.T, y, travel float32, set func(*window, *bool, bool), lifted map[string]bool) {
	t.Helper()
	u, r, _ := chatFramesIn(t, api.ViewTerminal, image.Pt(900, 700), busySession())
	u.model.activeProject = "p"
	u.sidebar.open, u.topbar = true, newTopbar(&u.root)
	p := &u.model.projects[0]
	p.Sessions[0].Folder = "Ops"
	p.Sessions = append(p.Sessions, backend.Session{ID: "s2", Kind: "claude", Label: "Second", Folder: "Dev"})
	shown := true
	var acts []sidebarAction
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.readDragPointer(gtx)
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &u.layoutStage.pointer.tag)
			if shown {
				_, a := u.sidebar.layout(gtx, th, u.model, "s1")
				acts = append(acts, a)
			}
			area.Pop()
			u.endStrandedDrag(gtx)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.settle(t)
	at := func(kind pointer.Kind, dy float32) {
		e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(130, y+dy)}
		if kind != pointer.Release {
			e.Buttons = pointer.ButtonPrimary
		}
		r.router.Queue(e)
		r.frame()
	}
	inAir := func() [2]string { return [2]string{u.sidebar.carry.Carrying(), u.sidebar.sort.Dragging()} }
	lift := func() [2]string {
		at(pointer.Press, 0)
		at(pointer.Move, 3)
		at(pointer.Move, travel)
		return inAir()
	}
	first := lift()
	lifted["card"] = lifted["card"] || first[0] != ""
	lifted["block"] = lifted["block"] || first[1] != ""
	acts = nil
	set(u, &shown, false)
	r.frames(3)
	at(pointer.Move, travel+3)
	at(pointer.Release, travel+3)
	set(u, &shown, true)
	r.now = r.now.Add(time.Second)
	r.frames(3)
	if got := inAir(); got != [2]string{} {
		t.Errorf("y %v, %v down: %q still in the air", y, travel, got)
	}
	for _, a := range acts {
		if a.file.ids != nil || a.cardOrder.ids != nil || a.blockOrder != nil {
			t.Errorf("y %v, %v down: dropped file %v, cards %v, blocks %v", y, travel, a.file.ids, a.cardOrder.ids, a.blockOrder)
		}
	}
	if again := lift(); again != first {
		t.Errorf("y %v, %v down: the next drag lifts %q, want %q", y, travel, again, first)
	}
}
