package main

import (
	"testing"

	"gioui.org/layout"
)

// A channel read back to 5000 messages, framed at its end and in its middle.
func BenchmarkLongChannel(b *testing.B) {
	for name, at := range map[string]layout.Position{"end": {}, "middle": {BeforeEnd: true, First: 2500}} {
		b.Run(name, func(b *testing.B) {
			u, r, _ := channelFrames(b, spokenLines(1, 5000)...)
			u.channels.pane("c1").list.Position = at
			framesOf(b, u, r, func(*window, *frameRig, int) {})
		})
	}
}
