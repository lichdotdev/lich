package chat

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"os"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/terminal"
)

// readTranscript is conversation transcript, session id's, as Claude Code's transcript
// holds it, apart from any chat running on it.
func readTranscript(id, transcript string) *conversation {
	c := &chatSession{id: id, conv: newConversation(func(api.ChatItem) {})}
	readClaudeHistory(c, transcript)
	return c.conv
}

// readClaudeHistory reads conversation id back from Claude Code's transcript
// into the chat. Claude Code's stream-json does not replay a resumed
// conversation the way an ACP load does, and the transcript holds the same
// message lines the stream writes, in the same shape.
func readClaudeHistory(c *chatSession, id string) {
	path, ok := terminal.ClaudeTranscript(id)
	if !ok {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		slog.Warn("chat: read transcript", "session", c.id, "err", err)
		return
	}
	defer f.Close()
	// The messages a rewind took out stay in the file, out of the
	// conversation Claude Code resumes, and out of the chat.
	cut := terminal.ClaudeCut(path)
	c.conv.setQuiet(true)
	defer c.conv.setQuiet(false)
	r := bufio.NewReader(f)
	for {
		raw, err := r.ReadBytes('\n')
		if raw := strings.TrimSpace(string(raw)); raw != "" {
			var line claudeLine
			if json.Unmarshal([]byte(raw), &line) == nil && !cut[line.UUID] {
				readClaudeMessage(c, line, true)
			}
		}
		if err != nil {
			c.declineUnanswered()
			return
		}
	}
}
