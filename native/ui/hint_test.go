package ui

import (
	"testing"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// Over a narrow pane the hint's floating panel stays inside it, its headline
// broken over lines.
func TestDropHintPanelStaysInsideANarrowPane(t *testing.T) {
	h := testTheme().DropHint(icons.Lucide("paperclip"), "Attach to ", "Fix the language server hover", "", "Its path is pasted at the prompt")
	panel := func(maxX int) (w, high int) {
		d := layoutAt(h.panel, 0, maxX)
		return d.Size.X, d.Size.Y
	}
	_, one := panel(900)
	w, high := panel(180)
	if w > 180 {
		t.Errorf("the panel is %d wide over a pane 180 wide", w)
	}
	if high <= one {
		t.Errorf("the panel is %d tall, want the headline on more lines than the %d of a wide pane", high, one)
	}
}
