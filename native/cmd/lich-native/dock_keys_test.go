package main

import (
	"image"
	"testing"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/ui"
)

// The terminal takes the keys every frame it may: a field of the dock it may
// take them from would send what the person types to the agent's prompt.
func TestTheDockKeepsTheKeysOfItsPageFields(t *testing.T) {
	u := &window{ctx: t.Context(), model: newModel(nil, func() {}), sidebar: &sidebar{}, footer: &footer{}, git: &gitPanel{},
		topbar: &topbar{}, palette: &commandPalette{}, worktree: &worktreeDialog{}, theme: &ui.Theme{}}
	u.dock = &dock{tab: dockArtifacts}
	u.dock.artifacts = u.newArtifactsTab()
	u.dock.artifacts.view = &artifactView{active: "s", owner: "s"}
	p := u.browserPane("s")
	for name, field := range map[string]*widget.Editor{"note": &p.notes.editor, "closing note": &p.notes.closing, "page dialog": &p.dialog.field, "page": nil} {
		t.Run(name, func(t *testing.T) {
			var tag, prompt any = &p.tag, new(int)
			if field != nil {
				tag = field
			}
			var router input.Router
			shaper := text.NewShaper(text.WithCollection(gofont.Collection()))
			frame := func(before func(C)) {
				ops := new(op.Ops)
				gtx := layout.Context{Ops: ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(600, 400))}
				if before != nil {
					before(gtx)
				}
				if u.terminalTakesKeys(gtx) {
					gtx.Execute(key.FocusCmd{Tag: prompt})
				}
				gtx.Event(key.FocusFilter{Target: prompt})
				u.browserInput(gtx, p, "s", 1, false)
				event.Op(ops, &p.tag)
				if field != nil {
					field.Layout(gtx, shaper, font.Font{}, 12, op.CallOp{}, op.CallOp{})
				}
				router.Frame(ops)
			}
			frame(nil)
			frame(func(gtx C) { gtx.Execute(key.FocusCmd{Tag: tag}) })
			frame(nil)
			frame(nil)
			if !router.Source().Focused(tag) {
				t.Fatal("the terminal took the keys from the dock")
			}
		})
	}
}

func TestTheDockKeepsTheKeysOfItsBotPanels(t *testing.T) {
	tab := &botTab{}
	for name, open := range map[string]func(image.Point){
		"look": tab.look.panel.OpenAt, "runtime": tab.runtime.picker.panel.OpenAt,
		"routine runtime": tab.formRuntime.picker.panel.OpenAt, "routine event": tab.form.event.OpenAt,
	} {
		t.Run(name, func(t *testing.T) {
			*tab = botTab{}
			d := &dock{tab: dockBot, bot: tab}
			gtx := layout.Context{Ops: new(op.Ops)}
			if d.holdsKeys(gtx) {
				t.Fatal("an idle tab holds the keys")
			}
			open(image.Point{})
			if !d.holdsKeys(gtx) {
				t.Fatal("the terminal takes the keys from an open panel")
			}
		})
	}
}
