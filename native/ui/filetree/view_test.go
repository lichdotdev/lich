package filetree

import (
	"image"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/lichdotdev/lich/native/ui"
)

func TestAListRowIsAsTallAsEveryListRow(t *testing.T) {
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Constraints{Max: image.Pt(300, 600)}}
	th := &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(gofont.Collection())), Surface: ui.Dark.Background}
	tree := Rows{}
	dims := tree.row(gtx, th, Row{Node: &Node{Path: "a.go", Name: "a.go"}}, "", listLook)
	if want := gtx.Dp(ui.RowHeight); dims.Size.Y != want {
		t.Errorf("row = %d tall, want %d", dims.Size.Y, want)
	}
}
