package markdown

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func messageSize(src string) image.Point {
	gtx := layout.Context{
		Ops: new(op.Ops), Source: new(input.Router).Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(600, 1000)},
	}
	return (Cache{}).LayoutMessageWindow(gtx, markdownTheme(), "k", src, Links{}, whole).Size
}

// A rule in a message is as wide as what the message says, never what makes it
// wide; alone, it takes the room there is.
func TestARuleLeavesAMessageAsWideAsItsText(t *testing.T) {
	text := messageSize("> it stays 300 ms\n\ntry 150").X
	if got := messageSize("> it stays 300 ms\n\ntry 150\n\n---\n\ngo on").X; got != text || got > 300 {
		t.Errorf("with a rule the message is %d wide, want the %d of its text", got, text)
	}
	if got := messageSize("---").X; got != 600 {
		t.Errorf("a rule alone is %d wide, want 600", got)
	}
}

// A quote in a message stands 10 from its left, behind a bar of 2; anywhere
// else, 20 behind one of 4.
func TestAMessagesQuoteStandsCloseToItsBar(t *testing.T) {
	plain := messageSize("quoted").X
	if got := messageSize("> quoted").X - plain; got != 10 {
		t.Errorf("a message's quote is %d in, want 10", got)
	}
	if inset := quoteBar + quoteInset; inset != 20 {
		t.Errorf("an answer's quote is %v in, want 20", inset)
	}
}
