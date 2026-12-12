package terminal

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// antigravityContextUsage reads the active context-window occupancy of an
// Antigravity conversation from its transcript tail (`PLANNER_RESPONSE`).
// ok is false when the file cannot be read or holds no PLANNER_RESPONSE with
// token usage yet.
func antigravityContextUsage(path string) (contextUsage, bool) {
	tail, ok := readTail(path, usageTailBytes)
	if !ok {
		return contextUsage{}, false
	}
	return parseAntigravityContextUsage(tail)
}

func parseAntigravityContextUsage(tail []byte) (contextUsage, bool) {
	lines := bytes.Split(tail, []byte("\n"))
	compacted := false
	for _, line := range slices.Backward(lines) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var entry struct {
			Type            string `json:"type"`
			Model           string `json:"model"`
			InputTokens     int    `json:"input_tokens"`
			CacheReadTokens int    `json:"cache_read_tokens"`
		}
		if json.Unmarshal(line, &entry) != nil {
			continue
		}
		// What a compaction leaves behind. Its own counts are the summary call's.
		compacted = compacted || entry.Type == "CHECKPOINT"
		if entry.Type != "PLANNER_RESPONSE" {
			continue
		}
		if entry.InputTokens <= 0 && entry.CacheReadTokens <= 0 {
			continue
		}
		tokens := entry.InputTokens + entry.CacheReadTokens
		window := antigravityWindowForModel(entry.Model, tokens)
		return contextUsage{
			tokens:  tokens,
			percent: min(tokens*100/window, 100),
			window:  window,
			model:   entry.Model,
			cache: &api.SessionCache{
				Read:     entry.CacheReadTokens,
				Uncached: entry.InputTokens,
			},
			compacted: compacted,
		}, true
	}
	return contextUsage{}, false
}

// antigravityWindowForModel resolves the fallback context window for an
// Antigravity model when statusLine has not reported context_window_size yet.
func antigravityWindowForModel(model string, tokens int) int {
	lower := strings.ToLower(model)
	if strings.Contains(lower, "claude") && !strings.Contains(lower, "1m") && tokens <= smallWindow {
		return smallWindow
	}
	return defaultWindow
}
