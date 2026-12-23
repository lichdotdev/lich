package ui

import (
	"crypto/sha256"
	"image"
	"image/color"
	"reflect"
	"testing"
	"time"

	"gioui.org/op"
	"gioui.org/unit"
)

var toggleGroupItems = []ToggleItem{
	{Value: "worktree", Text: "Working tree"},
	{Value: "turn", Text: "Last turn"},
}

func TestToggleGroupClickChoosesAnItem(t *testing.T) {
	th, enum := testTheme(), EnumOf("worktree")
	group := th.ToggleGroup(enum, toggleGroupItems...)
	rig := newToggleRig(image.Pt(20, 20), group.Layout)
	d := rig.frame()

	rig.click(image.Pt(d.Size.X-12, d.Size.Y/2))
	if enum.Value != "turn" {
		t.Errorf("clicked the second item: value %q, want turn", enum.Value)
	}
	rig.click(image.Pt(d.Size.X-12, d.Size.Y/2))
	if enum.Value != "turn" {
		t.Errorf("clicked the chosen item again: value %q, want it kept", enum.Value)
	}
}

func TestToggleGroupSkipsADisabledItem(t *testing.T) {
	th, enum := testTheme(), EnumOf("worktree")
	items := []ToggleItem{toggleGroupItems[0], {Value: "turn", Text: "Last turn", Disabled: true}}
	rig := newToggleRig(image.Pt(20, 20), th.ToggleGroup(enum, items...).Layout)
	d := rig.frame()
	rig.click(image.Pt(d.Size.X-12, d.Size.Y/2))
	if enum.Value != "worktree" {
		t.Errorf("value %q, want the disabled item left unchosen", enum.Value)
	}
}

// The track is raised, one step over the page, with no edge.
func TestToggleGroupTrackIsRaised(t *testing.T) {
	group := testTheme().ToggleGroup(new(Enum), toggleGroupItems...)
	size := layoutAt(group.Layout, 0, 500).Size
	img := toggleRender(t, size, time.Time{}, group.Layout)
	if want := (color.NRGBA{R: 23, G: 23, B: 23, A: 255}); !toggleIs(img, image.Pt(size.X/2, 0), want) {
		t.Errorf("top edge %v, want the raised track %v", img.RGBAAt(size.X/2, 0), want)
	}
}

// A track of padding 2 around the options, side by side.
func TestToggleGroupSizesTheTrackAroundItsItems(t *testing.T) {
	th := testTheme()
	group := th.ToggleGroup(new(Enum), toggleGroupItems...)
	group.Size = ToggleSizeSM
	first, second := th.Toggle(new(Bool), "Working tree"), th.Toggle(new(Bool), "Last turn")
	first.Size, second.Size = ToggleSizeSM, ToggleSizeSM
	w1, w2 := layoutAt(first.Layout, 0, 500).Size.X, layoutAt(second.Layout, 0, 500).Size.X

	want := image.Pt(w1+w2+2*2, 32+2*2)
	if d := layoutAt(group.Layout, 0, 500); d.Size != want {
		t.Errorf("got %v, want %v", d.Size, want)
	}
}

// The group is w-fit: a parent's minimum width does not stretch it.
func TestToggleGroupIsAsWideAsItsItems(t *testing.T) {
	group := testTheme().ToggleGroup(new(Enum), toggleGroupItems...)
	natural := layoutAt(group.Layout, 0, 500).Size.X
	if d := layoutAt(group.Layout, 400, 500); d.Size.X != natural {
		t.Errorf("got width %d under a 400 minimum, want %d", d.Size.X, natural)
	}
}

// An h-6 on every item: the height changes, the size's min-w-8
// does not.
func TestToggleGroupItemOverrides(t *testing.T) {
	th := testTheme()
	group := th.ToggleGroup(new(Enum), ToggleItem{Value: "a", Text: "i"})
	group.Size = ToggleSizeSM
	group.ItemHeight = Space(6)
	if d := layoutAt(group.Layout, 0, 500); d.Size != image.Pt(32+2*2, 24+2*2) {
		t.Errorf("got %v, want a 32 wide, 24 tall item inside the track", d.Size)
	}
}

// Gio draws one frame per event and none after a click, so the frame that
// takes the click must already draw the item it chose pressed and the one
// it left not: the next frame waits for the next mouse move.
func TestToggleGroupDrawsAClickInTheFrameThatTookIt(t *testing.T) {
	th, enum := testTheme(), EnumOf("worktree")
	rig := newToggleRig(image.Pt(20, 20), th.ToggleGroup(enum, toggleGroupItems...).Layout)
	d := rig.frame()
	rig.click(image.Pt(d.Size.X-12, d.Size.Y/2))
	took := paintDigest(&rig.ops)
	rig.frame()
	if took != paintDigest(&rig.ops) {
		t.Error("the frame that took the click drew another selection than the frame after it")
	}
}

// paintDigest is a digest of what ops paint, equal for two frames that draw
// the same.
func paintDigest(ops *op.Ops) [sha256.Size]byte {
	return sha256.Sum256(reflect.ValueOf(&ops.Internal).Elem().FieldByName("data").Bytes())
}

func TestToggleGroupHeightIsTheTrackAroundItsItems(t *testing.T) {
	group := testTheme().ToggleGroup(new(Enum), toggleGroupItems...)
	group.ItemHeight, group.ItemIcon = 20, 12
	if got, want := layoutAt(group.Layout, 0, 500).Size.Y, int(ToggleGroupHeight(20)); got != want || want != 24 {
		t.Errorf("group %dpx tall, ToggleGroupHeight says %d, want 24", got, want)
	}
}

func TestToggleGroupTextIsExtraSmallUnlessASizeIsAskedFor(t *testing.T) {
	th := testTheme()
	width := func(text unit.Sp) int {
		group := th.ToggleGroup(new(Enum), toggleGroupItems...)
		group.ItemText = text
		return layoutAt(group.Layout, 0, 500).Size.X
	}
	if got, want := width(0), width(12); got != want || got >= width(14) {
		t.Errorf("group %dpx wide, want %dpx, its items in 12sp text", got, want)
	}
}
