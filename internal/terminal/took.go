package terminal

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/internal/providers"
)

// Took is whether the agent in session id's terminal has read a message holding
// mark, and whether lich can tell (relay.Terminal). A provider files a message
// in the conversation as a turn takes it, whether it runs its queue one message
// a turn or joins it into the turn running; opencode files it as it is typed,
// and takes it into the turn running. Cursor CLI keeps no conversation lich
// reads, and a chat says which message each turn carries itself.
func (s *Service) Took(id, mark string) (took, known bool) {
	if s.chatSink(id) != nil {
		return false, false
	}
	providerSessionID, err := s.store.ProviderSession(id)
	if err != nil || providerSessionID == "" {
		return false, false
	}
	src, ok := usageSourceFor(providerSessionID, s.spawnOf(id).cwd)
	if !ok {
		return false, false
	}
	return tookIn(src, mark)
}

func tookIn(src usageSource, mark string) (took, known bool) {
	if path, read, ok := transcriptReaderFor(src); ok {
		if src.kind == providers.Claude {
			read = claudeTaken
		}
		return transcriptTook(path, read, mark)
	}
	queries := queriesFor(src)
	texts := sessionDBTexts(src.path, queries.asked, src.id)
	for _, data := range sessionDBTexts(src.path, queries.pasted, src.id) {
		text, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return false, false
		}
		texts = append(texts, string(text))
	}
	return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, mark) }), len(texts) > 0
}

// transcriptTook walks the whole file: a message can sit behind any amount of
// tool output. Only a line holding mark's own bytes is parsed.
func transcriptTook(path string, read turnReader, mark string) (took, known bool) {
	quoted, err := json.Marshal(mark)
	if err != nil {
		return false, false
	}
	raw := bytes.Trim(quoted, `"`)
	f, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer f.Close()
	for r := bufio.NewReader(f); ; {
		line, err := r.ReadBytes('\n')
		if bytes.Contains(line, raw) {
			if t, ok := read(line); ok && t.role == roleUser && strings.Contains(t.text, mark) {
				return true, true
			}
		}
		if err != nil {
			return false, true
		}
	}
}

// claudeTaken is claudeTurn reading also the attachment Claude Code writes, in
// place of a user line, for a message its queue handed the turn running. The
// queue-operation line it writes as the message is typed is not one.
func claudeTaken(line []byte) (turn, bool) {
	var entry struct {
		Type        string `json:"type"`
		IsSidechain bool   `json:"isSidechain"`
		Attachment  struct {
			Type   string          `json:"type"`
			Prompt json.RawMessage `json:"prompt"`
		} `json:"attachment"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Type != "attachment" {
		return claudeTurn(line)
	}
	if entry.IsSidechain || entry.Attachment.Type != "queued_command" {
		return turn{}, false
	}
	var text string
	if json.Unmarshal(entry.Attachment.Prompt, &text) == nil {
		return turn{role: roleUser, text: text}, true
	}
	var blocks []textBlock
	if json.Unmarshal(entry.Attachment.Prompt, &blocks) != nil {
		return turn{}, false
	}
	text, ok := joinText(blocks, "text")
	return turn{role: roleUser, text: text}, ok
}
