//go:build !windows

package chat

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A person's message read back from a transcript carries the time it was
// sent, not the time of the read: after a backend restart every message
// showed the restart's.
func TestAClaudeUserMessageReadsBackWithItsTime(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-1")
	r.writeClaudeTranscript("conv-1",
		`{"type":"user","message":{"content":"first"},"timestamp":"2026-12-02T13:26:20Z"}`,
		`{"type":"user","message":{"content":[{"type":"text","text":"second"}]},"timestamp":"2026-12-02T13:40:00.5Z"}`,
		`{"type":"user","message":{"content":"<bash-input>ls</bash-input>"},"timestamp":"2026-12-02T13:41:00Z"}`,
	)
	if _, err := r.term.Start(t.Context(), api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: r.home, Kind: providers.Claude, Resume: "conv-1", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	for text, ts := range map[string]string{
		"first":          "2026-12-02T13:26:20Z",
		"second":         "2026-12-02T13:40:00.5Z",
		shellMark + "ls": "2026-12-02T13:41:00Z",
	} {
		want, _ := time.Parse(time.RFC3339Nano, ts)
		if it := r.mustItem(api.ItemUser, text); it.At != want.UnixMilli() {
			t.Errorf("%q read back at %d, want %d", text, it.At, want.UnixMilli())
		}
	}
}

// A Codex turn says when it started; its message reads back at that time.
func TestACodexUserMessageReadsBackWithItsTurnsTime(t *testing.T) {
	r := newRig(t, providers.Codex)
	_ = r.db.SetProviderSession("s1", "codex-conv")
	r.writeCodexRollout("codex-conv")
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	for text, sec := range map[string]int64{"remember caju": 1796225635, "and then?": 1796225700} {
		if it := r.mustItem(api.ItemUser, text); it.At != sec*1000 {
			t.Errorf("%q read back at %d, want %d", text, it.At, sec*1000)
		}
	}
}
