//go:build !windows

package chat

import "strings"

// fakeTurnRunning is set once the fake answered turn_running, which it does
// once per process for a message whose id starts "busy".
var fakeTurnRunning bool

// claudeRewind answers rewind_conversation and rewind_files as Claude Code
// 2.1.352 does. A message id starting "stale" is refused as an older message,
// "busy" is refused once as the turn still closing, and "nocheck" has no file
// checkpoint.
func (f *fake) claudeRewind(subtype string, m map[string]any, ok func(any), fail func(string)) bool {
	switch subtype {
	case "rewind_conversation":
		target := str(m, "request", "target_message_uuid")
		switch {
		case strings.HasPrefix(target, "stale"):
			ok(map[string]any{"rewound": false, "error": "stale target", "reason": "stale_target"})
		case strings.HasPrefix(target, "busy") && !fakeTurnRunning:
			fakeTurnRunning = true
			ok(map[string]any{"rewound": false, "error": "turn running", "reason": "turn_running"})
		default:
			ok(map[string]any{"rewound": true, "targetMessageUuid": target, "removedUserMessageUuids": []any{target}})
		}
	case "rewind_files":
		dry, _ := m["request"].(map[string]any)["dry_run"].(bool)
		switch {
		case strings.HasPrefix(str(m, "request", "user_message_id"), "nocheck") && dry:
			ok(map[string]any{"canRewind": false, "error": "No file checkpoint found for this message."})
		case strings.HasPrefix(str(m, "request", "user_message_id"), "nocheck"):
			fail("No file checkpoint found for this message.")
		case dry:
			ok(map[string]any{"canRewind": true, "filesChanged": []any{"/proj/a.go"}, "insertions": 2, "deletions": 1})
		default:
			ok(map[string]any{"canRewind": true, "skippedLinks": 0})
		}
	default:
		return false
	}
	return true
}
