//go:build !windows

package chat

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

// fakeLongOutput is what every fake's "long-output" call prints: colored, its
// start and its end told apart, and far past outputLimit between them.
func fakeLongOutput() string {
	return "\x1b[32mfirst line\x1b[0m\n" + strings.Repeat("in the middle é\n", 1000) + "progress 10%\rprogress 100%\r\n\x1b[31mlast line\x1b[0m\x07"
}

// Every provider with a chat: a long output keeps its start and, for the
// most part, its end, says the middle is gone, and carries no terminal code.
func TestALongOutputKeepsItsStartAndEnd(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			r.prompt("long-output")
			r.turnEnd(0)
			var call *api.ChatToolCall
			for _, it := range r.history() {
				if it.Kind == api.ItemTool {
					call = it.Tool
				}
			}
			if call == nil {
				t.Fatalf("no call in %+v", r.history())
			}
			checkKeptEnds(t, call.Output, call.OutputEnd)
		})
	}
}

func checkKeptEnds(t *testing.T, head, tail string) {
	t.Helper()
	if !strings.HasPrefix(head, "first line\nin the middle é\n") {
		t.Errorf("start = %q", head[:min(len(head), 60)])
	}
	if !strings.HasSuffix(tail, "in the middle é\nprogress 100%\nlast line") {
		t.Errorf("end = %q", tail[max(len(tail)-60, 0):])
	}
	if n := len(head) + len(tail); n > outputLimit {
		t.Errorf("kept %d bytes, want at most %d", n, outputLimit)
	}
	if len(tail) <= 2*len(head) {
		t.Errorf("start %d bytes and end %d, want most of it for the end", len(head), len(tail))
	}
	if !utf8.ValidString(head) || !utf8.ValidString(tail) {
		t.Error("cut inside a rune")
	}
}

// An output within the limit stays whole, and one line longer than it is cut
// on its runes.
func TestOutputWithinTheLimitStaysWhole(t *testing.T) {
	t.Parallel()
	var call api.ChatToolCall
	setOutput(&call, strings.Repeat("é", outputLimit))
	if !utf8.ValidString(call.Output) || !utf8.ValidString(call.OutputEnd) || call.OutputEnd == "" ||
		len(call.Output)+len(call.OutputEnd) > outputLimit {
		t.Errorf("one long line kept %d and %d bytes", len(call.Output), len(call.OutputEnd))
	}
	setOutput(&call, " M a.txt\n\tb")
	if call.Output != " M a.txt\n\tb" || call.OutputEnd != "" {
		t.Errorf("a short output = %q and %q", call.Output, call.OutputEnd)
	}
}
