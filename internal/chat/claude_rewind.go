package chat

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/terminal"
)

// How long a rewind waits on Claude Code to be done with the turn that just
// ended: rewind_conversation answers turn_running for a moment after the
// result, and took one 0.2 s later (measured on 2.1.352).
const (
	claudeRewindSettle = 2 * time.Second
	claudeRewindRetry  = 100 * time.Millisecond
	claudeTurnRunning  = "turn_running"
)

// claudeRewindReply is what rewind_conversation answers. It takes only the
// newest of the person's messages left (stale_target for an older one), so
// going back several is one call each, newest first.
type claudeRewindReply struct {
	Rewound bool   `json:"rewound"`
	Error   string `json:"error"`
	Reason  string `json:"reason"`
}

// claudeFilesReply is what rewind_files answers, a dry run included. Only the
// files Claude Code's Write and Edit tools changed while the process kept
// checkpoints come back: an edit made through Bash, or before, does not.
type claudeFilesReply struct {
	CanRewind  bool     `json:"canRewind"`
	Error      string   `json:"error"`
	Files      []string `json:"filesChanged"`
	Insertions int      `json:"insertions"`
	Deletions  int      `json:"deletions"`
}

func (d *claudeDriver) rewind(ctx context.Context, turn int, files bool) (int, bool, error) {
	targets, err := d.targets(turn)
	if err != nil {
		return 0, false, err
	}
	for i, target := range slices.Backward(targets) {
		if err := d.rewindLast(ctx, target); err != nil {
			return len(targets) - 1 - i, false, fmt.Errorf("Claude Code did not go back: %w", err)
		}
	}
	if !files {
		return len(targets), true, nil
	}
	// After the cut, which refuses rather than leave the files back and the
	// conversation where it was: rewind_files still finds the message once it
	// is out (measured on 2.1.352).
	var put claudeFilesReply
	err = d.rewindControl(ctx, map[string]any{"subtype": "rewind_files", "user_message_id": targets[0]}, &put)
	if err == nil && !put.CanRewind {
		err = errors.New(cmp.Or(put.Error, "it refused"))
	}
	if err != nil {
		return len(targets), true, fmt.Errorf("Claude Code went back but did not put the files back: %w", err)
	}
	return len(targets), true, nil
}

// rewindLast takes key, the newest of the person's messages left, out of the
// conversation, waiting out the end of a turn Claude Code is still closing.
func (d *claudeDriver) rewindLast(ctx context.Context, key string) error {
	deadline := time.Now().Add(claudeRewindSettle)
	for {
		var got claudeRewindReply
		if err := d.rewindControl(ctx, map[string]any{"subtype": "rewind_conversation", "target_message_uuid": key}, &got); err != nil {
			return err
		}
		if got.Rewound {
			return nil
		}
		if got.Reason != claudeTurnRunning || time.Now().After(deadline) {
			return errors.New(cmp.Or(got.Error, got.Reason, "it refused"))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(claudeRewindRetry):
		}
	}
}

func (d *claudeDriver) rewindFiles(ctx context.Context, turn int) (api.ChatRewindPreview, error) {
	targets, err := d.targets(turn)
	if err != nil {
		return api.ChatRewindPreview{}, err
	}
	var got claudeFilesReply
	if err := d.rewindControl(ctx, map[string]any{"subtype": "rewind_files", "user_message_id": targets[0], "dry_run": true}, &got); err != nil {
		return api.ChatRewindPreview{}, err
	}
	return api.ChatRewindPreview{
		Restorable: got.CanRewind && len(got.Files) > 0, Files: got.Files,
		Insertions: got.Insertions, Deletions: got.Deletions, Reason: got.Error,
	}, nil
}

// rewindControl sends a control request and decodes its answer into v.
func (d *claudeDriver) rewindControl(ctx context.Context, request map[string]any, v any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	r, err := d.control(ctx, request)
	if err != nil {
		return err
	}
	return json.Unmarshal(r.Body, v)
}

// targets is every line Claude Code takes back from the person's message
// turn on, oldest first: rewind_conversation takes only the newest one left,
// and more lines are one than open a turn of the chat's (claudeTarget). A
// message sent in this process is an item lich wrote and never read back, so
// the transcript is read afresh, under the rules the chat counts its messages
// by; one that counts another number of them is not the conversation on
// screen, and is refused rather than cut.
func (d *claudeDriver) targets(turn int) ([]string, error) {
	d.c.mu.Lock()
	conversation := d.c.bound
	d.c.mu.Unlock()
	read := &chatSession{id: d.c.id, conv: newConversation(func(api.ChatItem) {})}
	readClaudeHistory(read, conversation)
	if read.conv.turns() != d.c.conv.turns() {
		return nil, errors.New("Claude Code's transcript does not hold the messages this chat shows; open the chat again and retry")
	}
	key := read.conv.key(turn)
	targets := claudeTargets(conversation)
	i := slices.Index(targets, key)
	if key == "" || i < 0 {
		return nil, errors.New("Claude Code's transcript names no message to go back to")
	}
	return targets[i:], nil
}

// claudeTargets is the lines of conversation id that rewind_conversation
// takes, in order, those a rewind already took out left aside.
func claudeTargets(id string) []string {
	path, ok := terminal.ClaudeTranscript(id)
	if !ok {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cut := terminal.ClaudeCut(path)
	var targets []string
	r := bufio.NewReader(f)
	for {
		raw, err := r.ReadBytes('\n')
		var line claudeLine
		if json.Unmarshal(raw, &line) == nil && !cut[line.UUID] && claudeTarget(line) {
			targets = append(targets, line.UUID)
		}
		if err != nil {
			return targets
		}
	}
}

// claudeTarget is whether rewind_conversation takes line back, as measured on
// 2.1.352: every user line of the conversation but a tool's result, a meta
// line, a slash command's own lines and an interrupt's marker included, and a
// message queued during a turn. A tool's result answers "target splits a tool
// call".
func claudeTarget(line claudeLine) bool {
	if line.UUID == "" || line.Sidechain || (line.Parent != nil && *line.Parent != "") {
		return false
	}
	switch line.Type {
	case "attachment":
		return line.Attachment.Type == claudeQueued
	case "user":
		var blocks []claudeBlock
		if json.Unmarshal(line.Message.Content, &blocks) != nil {
			return true
		}
		return slices.ContainsFunc(blocks, func(b claudeBlock) bool { return b.Type != "tool_result" })
	}
	return false
}
