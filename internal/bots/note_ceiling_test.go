package bots

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// overBy is the text a wake carries for a file over noteCeiling by n bytes.
func overBy(path string, n int) string {
	return fmt.Sprintf("%s is %d bytes over its %d-byte ceiling", path, n, noteCeiling)
}

func writeSized(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A channel wake asks its member to prune each of its two files over
// noteCeiling, by how much, and says nothing of one at or under it.
func TestChannelWakeAsksToPruneFilesOverTheCeiling(t *testing.T) {
	for _, tc := range []struct {
		name            string
		memory, channel int
	}{
		{"both under", noteCeiling, 10},
		{"memory over", noteCeiling + 7, 10},
		{"channel over", 10, noteCeiling + 1},
		{"both over", noteCeiling + 200, noteCeiling + 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, c := channelRig(t, "ada")
			r.bot(t, "ada")
			home := r.homeOf("ada")
			memory, channel := filepath.Join(home, memoryFile), filepath.Join(home, "CHANNEL-launch.md")
			writeSized(t, memory, tc.memory)
			writeSized(t, channel, tc.channel)
			r.post(t, c, "@ada status?")
			text := r.f.sent(r.wokeWith(t, c, "ada", "status?"))[0]
			for path, size := range map[string]int{memory: tc.memory, channel: tc.channel} {
				asked := strings.Contains(text, path+" is ")
				if want := size > noteCeiling; asked != want {
					t.Errorf("%s at %d bytes: asked to prune = %v, want %v:\n%s", path, size, asked, want, text)
				}
				if size > noteCeiling && !strings.Contains(text, overBy(path, size-noteCeiling)) {
					t.Errorf("the wake does not say %s is %d bytes over:\n%s", path, size-noteCeiling, text)
				}
			}
		})
	}
}

// A routine asks its bot to prune MEMORY.md once it is over noteCeiling.
func TestRoutineAsksToPruneMemoryOverTheCeiling(t *testing.T) {
	for _, size := range []int{noteCeiling, noteCeiling + 42} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			r := newRig(t, "atlas")
			r.bot(t, "atlas")
			memory := filepath.Join(r.homeOf("atlas"), memoryFile)
			writeSized(t, memory, size)
			r.routine(t, "atlas", api.Routine{Every: 30})
			r.advance(30 * time.Minute)
			sent := r.f.sent("atlas")
			text := sent[len(sent)-1]
			if !strings.Contains(text, "look around") {
				t.Fatalf("the routine was not delivered: %q", sent)
			}
			want := size > noteCeiling
			if asked := strings.Contains(text, overBy(memory, size-noteCeiling)); asked != want {
				t.Fatalf("MEMORY.md at %d bytes: asked to prune = %v, want %v:\n%s", size, asked, want, text)
			}
		})
	}
}
