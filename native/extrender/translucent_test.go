package extrender

import (
	"testing"

	"github.com/lichdotdev/lich/extension"
)

// A translucent fill an extension names has to reach its children composited:
// a theme draws over an opaque surface only.
func TestAColoredChildDrawsOnATranslucentFill(t *testing.T) {
	const fill = "#ffffff14"
	dot := extension.Dot.New(extension.DotProps{Color: "primary", Size: 8})
	label := extension.Label.New(extension.LabelProps{Text: "x", Color: "tone-pass"})
	for name, tree := range map[string]extension.Node{
		"box":       extension.Box.New(extension.BoxProps{Background: fill}, dot, label),
		"tray":      extension.Tray.New(extension.TrayProps{Fill: fill}, dot, label),
		"drop tray": extension.DropTray.New(extension.DropTrayProps{Fill: fill, Edge: "tone-wait"}, dot, label),
	} {
		t.Run(name, func(t *testing.T) { newRig(t, tree) })
	}
}
