package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/lichdotdev/lich/api"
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

func (d *claudeDriver) rewind(ctx context.Context, turn int, files bool) (int, error) {
	keys, err := d.keys(turn)
	if err != nil {
		return 0, err
	}
	if files {
		var put claudeFilesReply
		if err := d.rewindControl(ctx, map[string]any{"subtype": "rewind_files", "user_message_id": keys[0]}, &put); err != nil {
			return 0, fmt.Errorf("Claude Code did not put the files back: %w", err)
		}
		if !put.CanRewind {
			return 0, fmt.Errorf("Claude Code did not put the files back: %s", cmp.Or(put.Error, "it refused"))
		}
	}
	for i, key := range slices.Backward(keys) {
		if err := d.rewindLast(ctx, key); err != nil {
			return len(keys) - 1 - i, fmt.Errorf("Claude Code did not go back: %w", err)
		}
	}
	return len(keys), nil
}

// rewindLast takes key, the newest of the person's messages, out of the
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
	keys, err := d.keys(turn)
	if err != nil {
		return api.ChatRewindPreview{}, err
	}
	var got claudeFilesReply
	if err := d.rewindControl(ctx, map[string]any{"subtype": "rewind_files", "user_message_id": keys[0], "dry_run": true}, &got); err != nil {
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

// keys is Claude Code's ids of the person's messages from turn on, oldest
// first. A message sent in this process is an item lich wrote and never read
// back, so they are read from the transcript afresh, under the rules the chat
// counts its messages by; a transcript that counts another number of them is
// not the conversation on screen, and is refused rather than cut.
func (d *claudeDriver) keys(turn int) ([]string, error) {
	d.c.mu.Lock()
	conversation := d.c.bound
	d.c.mu.Unlock()
	read := &chatSession{id: d.c.id, conv: newConversation(func(api.ChatItem) {})}
	readClaudeHistory(read, conversation)
	if read.conv.turns() != d.c.conv.turns() {
		return nil, errors.New("Claude Code's transcript does not hold the messages this chat shows; open the chat again and retry")
	}
	keys, ok := read.conv.keysFrom(turn)
	if !ok {
		return nil, errors.New("Claude Code's transcript names no message to go back to")
	}
	return keys, nil
}
