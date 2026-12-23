//go:build !windows

package chat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// rewindTranscript is a conversation of one message and one answer per id,
// each message's uuid the id, chained as Claude Code chains them.
func rewindTranscript(ids ...string) []string {
	var lines []string
	parent := "null"
	for i, id := range ids {
		answer := fmt.Sprintf("a%d", i+1)
		lines = append(lines,
			fmt.Sprintf(`{"type":"user","uuid":%q,"parentUuid":%s,"message":{"content":"message %d"}}`, id, parent, i+1),
			fmt.Sprintf(`{"type":"assistant","uuid":%q,"parentUuid":%q,"message":{"id":"m%d","content":[{"type":"text","text":"answer %d"}]}}`, answer, id, i+1, i+1))
		parent = fmt.Sprintf("%q", answer)
	}
	return lines
}

// newRewindChat is a Claude Code chat resumed on a transcript of ids.
func newRewindChat(t *testing.T, ids ...string) *rig {
	t.Helper()
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r", rewindTranscript(ids...)...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemUser, fmt.Sprintf("message %d", len(ids)))
	return r
}

func (r *rig) rewind(turn int, files bool) (api.ChatRewound, error) {
	return r.svc.Rewind(r.t.Context(), api.ChatRewindOptions{ID: "s1", Turn: turn, Files: files})
}

// fakeRequests is the value of field in every control request of subtype the
// fake read, in order.
func (r *rig) fakeRequests(subtype, field string) []string {
	var got []string
	for line := range strings.SplitSeq(r.fakeLog(), "\n") {
		if !strings.Contains(line, `"subtype":"`+subtype+`"`) {
			continue
		}
		_, rest, _ := strings.Cut(line, `"`+field+`":"`)
		value, _, _ := strings.Cut(rest, `"`)
		got = append(got, value)
	}
	return got
}

func (r *rig) spawns() int { return strings.Count(r.fakeLog(), "argv ") }

// Every provider with a chat answers a rewind: Claude Code's goes back, its
// process keeping the file checkpoints that puts back, and the others refuse it
// as a provider that cannot, files preview included.
func TestRewindRefusesWhereTheProviderCannot(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			if got, want := strings.Contains(r.fakeLog(), "checkpoints=true"), kind == providers.Claude; got != want {
				t.Errorf("file checkpoints on = %v, want %v", got, want)
			}
			_, err := r.rewind(1, false)
			_, perr := r.svc.RewindFiles(t.Context(), api.ChatRewindOptions{ID: "s1", Turn: 1})
			if kind == providers.Claude {
				if err == nil || errors.Is(err, errNoRewind) || perr == nil || errors.Is(perr, errNoRewind) {
					t.Fatalf("Rewind = %v, RewindFiles = %v; want a chat with no message 1", err, perr)
				}
				return
			}
			if !errors.Is(err, errNoRewind) || !errors.Is(perr, errNoRewind) {
				t.Errorf("Rewind = %v, RewindFiles = %v; want %v", err, perr, errNoRewind)
			}
		})
	}
}

// Going back to message 2 of 3 takes the newest out first, then message 2,
// then puts the files back when asked, hands message 2 back and starts the
// chat again for the window to read.
func TestClaudeRewindGoesBackNewestFirst(t *testing.T) {
	for _, files := range []bool{false, true} {
		t.Run(fmt.Sprint("files=", files), func(t *testing.T) {
			r := newRewindChat(t, "u1", "u2", "u3")
			before, views := r.spawns(), r.viewSends()
			got, err := r.rewind(2, files)
			if err != nil {
				t.Fatalf("Rewind: %v", err)
			}
			if got.Text != "message 2" {
				t.Errorf("handed back %q, want message 2", got.Text)
			}
			if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, []string{"u3", "u2"}) {
				t.Errorf("rewind_conversation targets = %v, want [u3 u2]", steps)
			}
			want := []string(nil)
			if files {
				want = []string{"u2"}
			}
			if put := r.fakeRequests("rewind_files", "user_message_id"); !slices.Equal(put, want) {
				t.Errorf("rewind_files = %v, want %v", put, want)
			}
			if log := r.fakeLog(); files && strings.LastIndex(log, `"rewind_conversation"`) > strings.Index(log, `"rewind_files"`) {
				t.Error("the files went back before the conversation")
			}
			if r.spawns() != before+1 {
				t.Errorf("spawns = %d, want the chat started again once after %d", r.spawns(), before)
			}
			if r.viewSends() == views {
				t.Error("the window was not told to read the conversation again")
			}
		})
	}
}

// Claude Code refuses a rewind for a moment after a turn's result: the rewind
// waits that out.
func TestClaudeRewindWaitsOutTheTurnClosing(t *testing.T) {
	r := newRewindChat(t, "u1", "busy-2")
	if _, err := r.rewind(2, false); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, []string{"busy-2", "busy-2"}) {
		t.Errorf("rewind_conversation targets = %v, want busy-2 twice", steps)
	}
}

// A refusal before anything went back leaves the chat as it ran.
func TestClaudeRewindRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		ids   []string
		files bool
	}{
		"the newest message":             {ids: []string{"u1", "stale-2"}},
		"the newest message, with files": {ids: []string{"u1", "stale-2"}, files: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRewindChat(t, tc.ids...)
			before := r.spawns()
			if _, err := r.rewind(2, tc.files); err == nil || !strings.Contains(err.Error(), "Claude Code did not") {
				t.Fatalf("Rewind = %v, want Claude Code's refusal", err)
			}
			if got := r.spawns() - before; got != 0 {
				t.Errorf("restarts = %d, want none", got)
			}
			if put := r.fakeRequests("rewind_files", "user_message_id"); len(put) != 0 {
				t.Errorf("the files went back with the conversation where it was: %v", put)
			}
		})
	}
}

// A refusal part way is a result, not an error: it says the conversation was
// cut short of the message, apart from whether the chat started again on what
// is left, and puts no file back.
func TestClaudeRewindPartWay(t *testing.T) {
	for name, starts := range map[string]bool{"starts again": true, "does not start again": false} {
		t.Run(name, func(t *testing.T) {
			r := newRewindChat(t, "u1", "stale-2", "u3")
			if !starts {
				r.loseClaude()
			}
			before, views := r.spawns(), r.viewSends()
			got, err := r.rewind(2, true)
			if err != nil {
				t.Fatalf("Rewind: %v", err)
			}
			if !strings.Contains(got.Partial, "Claude Code did not go back") || got.Text != "" || got.Failed != "" || (got.NotStarted == "") != starts {
				t.Errorf("rewound = %+v, want why it stopped, no message, and started again = %v", got, starts)
			}
			if restarted := r.spawns() == before+1; restarted != starts {
				t.Errorf("restarted = %v, want %v", restarted, starts)
			}
			if r.viewSends() == views {
				t.Error("no window was told to read the conversation again")
			}
			if put := r.fakeRequests("rewind_files", "user_message_id"); len(put) != 0 {
				t.Errorf("the files went back with the conversation cut part way: %v", put)
			}
		})
	}
}

// A window that reads a conversation whose agent does not start is given what
// the transcript holds, a rewind's cut included, and why there is no agent;
// with no conversation to show, the failure alone.
func TestClaudeHistoryWithoutItsAgent(t *testing.T) {
	r := newRewindChat(t, "u1", "u2")
	r.loseClaude()
	if got, err := r.rewind(2, false); err != nil || got.NotStarted == "" {
		t.Fatalf("Rewind = %+v, %v; want a chat that did not start again", got, err)
	}
	r.writeClaudeTranscript("conv-r", append(rewindTranscript("u1", "u2"),
		`{"type":"last-prompt","leafUuid":"a1","rewound":true,"cutUuid":"u2"}`)...)
	items, err := r.svc.History(t.Context(), api.SessionIDOptions{ID: "s1"})
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	var kinds []string
	for _, it := range items {
		kinds = append(kinds, it.Kind)
	}
	if !slices.Equal(kinds, []string{api.ItemUser, api.ItemAgent, api.ItemNotice}) || items[0].Text != "message 1" || items[2].Text == "" {
		t.Errorf("read back %+v, want message 1, its answer and why no agent runs", items)
	}

	_ = r.db.SetProviderSession("s1", "conv-none")
	if items, err := r.svc.History(t.Context(), api.SessionIDOptions{ID: "s1"}); err == nil {
		t.Errorf("read back %+v of a conversation with no transcript, want the failure", items)
	}
}

// loseClaude points lich at a Claude Code that is not there, so no chat starts.
func (r *rig) loseClaude() {
	r.t.Helper()
	if _, err := r.db.SetSetting(r.t.Context(), api.SetSettingOptions{Key: "claude.bin", Value: r.home + "/gone"}); err != nil {
		r.t.Fatal(err)
	}
}

// A message of images alone is one of the conversation's when it is read back,
// so a rewind past it is no transcript that disagrees; stopped before an
// answer, it is taken back as it was live.
func TestClaudeRewindPastAMessageOfImagesAlone(t *testing.T) {
	const image = `{"type":"user","uuid":"u2","parentUuid":"a1","message":{"content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AA=="}}]}}`
	r := newRewindChat(t, "u1")
	png := writeAttachment(t, "a.png", pngHead)
	r.promptWith("", png)
	r.writeClaudeTranscript("conv-r", append(rewindTranscript("u1"), image)...)
	got, err := r.rewind(2, false)
	if err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if !slices.Equal(got.Files, []string{png}) {
		t.Errorf("handed back %+v, want the image", got)
	}

	c := &chatSession{conv: newConversation(func(api.ChatItem) {})}
	r.writeClaudeTranscript("conv-i", append(rewindTranscript("u1"), image,
		`{"type":"user","uuid":"i2","parentUuid":"u2","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`)...)
	readClaudeHistory(c, "conv-i")
	if n := c.conv.turns(); n != 1 {
		t.Errorf("%d messages after the image was stopped unanswered, want 1", n)
	}
}

// Files that cannot come back once the conversation went back do not take the
// message with them: it comes back for the box, with what failed.
func TestClaudeRewindHandsTheMessageBackWhenFilesStay(t *testing.T) {
	r := newRewindChat(t, "u1", "nocheck-2")
	got, err := r.rewind(2, true)
	if err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if got.Text != "message 2" || !strings.Contains(got.Failed, "did not put the files back") {
		t.Errorf("rewound = %+v, want message 2 and the files' failure", got)
	}
}

// Claude Code takes back more lines than open a turn of the chat's: a slash
// command's, a meta line, a message sent during a turn and an interrupt's
// marker. A rewind walks them all, newest first, and a message sent during a
// turn is a turn of its own, read back and taken back.
func TestClaudeRewindWalksEveryLineClaudeCodeTakes(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r", append(rewindTranscript("u1", "u2"),
		`{"type":"attachment","uuid":"q3","parentUuid":"a2","attachment":{"type":"queued_command","prompt":"sent mid-turn","commandMode":"prompt"}}`,
		`{"type":"user","uuid":"r3","parentUuid":"q3","message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"ok"}]}}`,
		`{"type":"user","uuid":"m4","parentUuid":"r3","isMeta":true,"message":{"content":"<local-command-caveat>Caveat</local-command-caveat>"}}`,
		`{"type":"user","uuid":"c4","parentUuid":"m4","message":{"content":"<command-name>/effort</command-name>\n<command-message>effort</command-message>\n<command-args>low</command-args>"}}`,
		`{"type":"user","uuid":"x5","parentUuid":"c4","message":{"content":"never answered"}}`,
		`{"type":"user","uuid":"i5","parentUuid":"x5","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`,
	)...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	third := r.mustItem(api.ItemUser, "sent mid-turn")
	if third.Turn != 3 {
		t.Fatalf("the message sent mid-turn is turn %d, want 3", third.Turn)
	}
	if _, err := r.rewind(2, false); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	want := []string{"i5", "x5", "c4", "m4", "q3", "u2"}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, want) {
		t.Errorf("rewind_conversation targets = %v, want %v", steps, want)
	}
}

// A background task's notice Claude Code queued during a turn is no message
// of the person's, yet a line rewind_conversation takes back (measured on
// 2.1.352).
func TestClaudeTaskNotificationIsNoMessage(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r", append(rewindTranscript("u1", "u2"),
		`{"type":"attachment","uuid":"n3","parentUuid":"a2","attachment":{"type":"queued_command","prompt":"<task-notification>\n<status>completed</status>\n</task-notification>","commandMode":"task-notification","origin":{"kind":"task-notification"}}}`,
		`{"type":"assistant","uuid":"a3","parentUuid":"n3","message":{"id":"m3","content":[{"type":"text","text":"the task ended"}]}}`,
	)...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemAgent, "the task ended")
	if it, ok := r.item(api.ItemUser, "task-notification"); ok {
		t.Fatalf("the task's notice reads as the person's message %d", it.Turn)
	}
	if _, err := r.rewind(2, false); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	want := []string{"n3", "u2"}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, want) {
		t.Errorf("rewind_conversation targets = %v, want %v", steps, want)
	}
}

// A user line of several text blocks opens a turn for each, all of them named
// by that line.
func TestClaudeRewindToATurnOfAManyBlockLine(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r",
		`{"type":"user","uuid":"u1","parentUuid":null,"message":{"content":[{"type":"text","text":"first block"},{"type":"text","text":"second block"}]}}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"id":"m1","content":[{"type":"text","text":"answer"}]}}`)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemUser, "second block")
	if _, err := r.rewind(1, false); err != nil {
		t.Fatalf("Rewind to the line's first turn: %v", err)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); !slices.Equal(steps, []string{"u1"}) {
		t.Errorf("rewind_conversation targets = %v, want [u1]", steps)
	}
}

// Going back to a later turn of a line of several text blocks takes the whole
// line out, so every message of it goes back to the box, not the last alone.
func TestClaudeRewindToALaterTurnOfAManyBlockLine(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r",
		`{"type":"user","uuid":"u1","parentUuid":null,"message":{"content":[{"type":"text","text":"first block"},{"type":"text","text":"second block"}]}}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"id":"m1","content":[{"type":"text","text":"answer"}]}}`)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemUser, "second block")
	got, err := r.rewind(2, false)
	if err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if got.Text != "first block\nsecond block" {
		t.Errorf("rewound text = %q, want both blocks of the line", got.Text)
	}
}

// No message reaches the agent while the chat is being taken back or started
// again: it would land in a conversation cut part way, or a process on its way
// out.
func TestNoMessageWhileTheChatSwitches(t *testing.T) {
	r := newChat(t, providers.Claude)
	release, err := r.svc.claim("s1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	for name, send := range map[string]func(context.Context, api.ChatPromptOptions) (api.None, error){
		"Prompt": r.svc.Prompt, "Steer": r.svc.Steer,
	} {
		if _, err := send(t.Context(), api.ChatPromptOptions{ID: "s1", Text: "hi"}); !errors.Is(err, errBusy) {
			t.Errorf("%s while switching = %v, want %v", name, err, errBusy)
		}
	}
	if _, err := r.svc.RunShell(t.Context(), api.ChatRunShellOptions{ID: "s1", Command: "ls"}); !errors.Is(err, errBusy) {
		t.Errorf("RunShell while switching = %v, want %v", err, errBusy)
	}
}

// The files preview is Claude Code's dry run, and says why when nothing can
// come back.
func TestClaudeRewindFilesPreview(t *testing.T) {
	r := newRewindChat(t, "u1", "u2")
	got, err := r.svc.RewindFiles(t.Context(), api.ChatRewindOptions{ID: "s1", Turn: 2})
	if err != nil {
		t.Fatalf("RewindFiles: %v", err)
	}
	if want := (api.ChatRewindPreview{Restorable: true, Files: []string{"/proj/a.go"}, Insertions: 2, Deletions: 1}); !slices.Equal(got.Files, want.Files) ||
		got.Restorable != want.Restorable || got.Insertions != want.Insertions || got.Deletions != want.Deletions {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); len(steps) != 0 {
		t.Errorf("the preview went back: %v", steps)
	}

	r = newRewindChat(t, "u1", "nocheck-2")
	got, err = r.svc.RewindFiles(t.Context(), api.ChatRewindOptions{ID: "s1", Turn: 2})
	if err != nil || got.Restorable || got.Reason == "" {
		t.Errorf("preview = %+v, %v; want nothing restorable, with the reason", got, err)
	}
}

// A message sent in this process that Claude Code's transcript does not hold
// is not the conversation lich would cut: refused, nothing sent.
func TestClaudeRewindRefusesATranscriptThatDisagrees(t *testing.T) {
	r := newRewindChat(t, "u1")
	r.prompt("hi")
	r.turnEnd(0)
	if _, err := r.rewind(2, false); err == nil || !strings.Contains(err.Error(), "does not hold") {
		t.Fatalf("Rewind = %v, want the transcript refused", err)
	}
	if steps := r.fakeRequests("rewind_conversation", "target_message_uuid"); len(steps) != 0 {
		t.Errorf("rewound on a transcript that disagrees: %v", steps)
	}
}

// No rewind while the agent works, in a turn or in the background.
func TestRewindWaitsForTheAgent(t *testing.T) {
	r := newRewindChat(t, "u1")
	r.prompt("slow")
	r.mustItem(api.ItemAgent, "counting")
	if _, err := r.rewind(1, false); !errors.Is(err, errBusy) {
		t.Errorf("Rewind during a turn = %v, want %v", err, errBusy)
	}

	r = newChat(t, providers.Claude)
	r.prompt("background")
	r.turnEnd(0)
	if _, err := r.rewind(1, false); !errors.Is(err, errBackgroundRewind) {
		t.Errorf("Rewind with background work = %v, want %v", err, errBackgroundRewind)
	}
}

// A conversation read back after a rewind is the branch Claude Code resumes:
// the messages it took out stay in the file and not in the chat.
func TestClaudeHistoryFollowsTheRewoundBranch(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	lines := rewindTranscript("u1", "u2")
	lines = append(lines,
		`{"type":"last-prompt","leafUuid":"a1","rewound":true,"cutUuid":"u2"}`,
		`{"type":"user","uuid":"u3","parentUuid":"a1","message":{"content":"message 2 again"}}`)
	r.writeClaudeTranscript("conv-r", lines...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemUser, "message 2 again")
	var users []string
	for _, it := range r.history() {
		if it.Kind == api.ItemUser {
			users = append(users, it.Text)
		}
	}
	if !slices.Equal(users, []string{"message 1", "message 2 again"}) {
		t.Errorf("messages read back = %q, want message 1 and message 2 again", users)
	}
	if _, ok := r.item(api.ItemAgent, "answer 2"); ok {
		t.Error("the answer the rewind took out was read back")
	}
}

// viewSends counts the times the window was told to read the chat again.
func (r *rig) viewSends() int {
	n := 0
	for _, e := range r.snapshot() {
		if e.name == api.SessionViewEvent.Name {
			n++
		}
	}
	return n
}

// A rewind of the first message names no leaf: everything is out.
func TestClaudeHistoryAfterTheFirstMessageWentBack(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r", append(rewindTranscript("u1", "u2"),
		`{"type":"last-prompt","leafUuid":null,"rewound":true,"cutUuid":"u1"}`)...)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	for _, it := range r.history() {
		if it.Kind == api.ItemUser || it.Kind == api.ItemAgent {
			t.Errorf("read back %s %q from a conversation taken back to its start", it.Kind, it.Text)
		}
	}
}

// A turn's parallel tool calls branch off the answer that made them; a rewind
// of a later message leaves their results in the chat read back.
func TestClaudeHistoryKeepsParallelToolsAfterARewind(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-r")
	r.writeClaudeTranscript("conv-r",
		`{"type":"user","uuid":"u1","parentUuid":null,"message":{"content":"message 1"}}`,
		`{"type":"assistant","uuid":"t1","parentUuid":"u1","message":{"id":"m1","content":[{"type":"tool_use","id":"x","name":"Read","input":{"file_path":"/a"}}]}}`,
		`{"type":"assistant","uuid":"t2","parentUuid":"t1","message":{"id":"m1","content":[{"type":"tool_use","id":"y","name":"Read","input":{"file_path":"/b"}}]}}`,
		`{"type":"user","uuid":"r1","parentUuid":"t1","message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"read a"}]}}`,
		`{"type":"user","uuid":"r2","parentUuid":"t2","message":{"content":[{"type":"tool_result","tool_use_id":"y","content":"read b"}]}}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"r2","message":{"id":"m2","content":[{"type":"text","text":"answer 1"}]}}`,
		`{"type":"user","uuid":"u2","parentUuid":"a1","message":{"content":"message 2"}}`,
		`{"type":"last-prompt","leafUuid":"a1","rewound":true,"cutUuid":"u2"}`)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	r.mustItem(api.ItemAgent, "answer 1")
	for _, it := range r.history() {
		if it.Kind == api.ItemTool && (it.Tool == nil || it.Tool.State != api.ToolDone) {
			t.Errorf("tool %s read back without its result: %+v", it.ID, it.Tool)
		}
		if it.Kind == api.ItemUser && it.Text == "message 2" {
			t.Error("the message the rewind took out was read back")
		}
	}
}

// A message steered into a turn waits for no switch: it is refused while the
// chat is taken back or started again, as a prompt is.
func TestNoSteerWhileTheChatSwitches(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OMP} {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			r.prompt("slow")
			r.mustItem(api.ItemAgent, "counting")
			release, err := r.svc.claim("s1")
			if err != nil {
				t.Fatal(err)
			}
			_, err = r.svc.Steer(t.Context(), api.ChatPromptOptions{ID: "s1", Text: "steered while switching"})
			release()
			if !errors.Is(err, errBusy) {
				t.Errorf("Steer during a turn while switching = %v, want %v", err, errBusy)
			}
			if _, ok := r.item(api.ItemUser, "steered while switching"); ok {
				t.Error("the refused message is in the chat")
			}
			if _, err := r.svc.Cancel(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
			r.turnEnd(0)
		})
	}
}

// A message the relay hands over while the chat is taken back or started
// again waits for the switch to end, then reaches the agent.
func TestRelayedMessageWaitsOutTheSwitch(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OMP} {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			if err := r.svc.Open(t.Context(), "s1"); err != nil {
				t.Fatalf("Open: %v", err)
			}
			release, err := r.svc.claim("s1")
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := r.svc.Take("s1", "relayed while switching", nil)
				done <- err
			}()
			select {
			case err := <-done:
				release()
				t.Fatalf("Take returned during the switch: %v", err)
			case <-time.After(300 * time.Millisecond):
			}
			if strings.Contains(r.fakeLog(), "relayed while switching") {
				t.Error("the message reached the agent during the switch")
			}
			release()
			if err := <-done; err != nil {
				t.Fatalf("Take: %v", err)
			}
			r.eventually("the relayed message at the agent", func() bool { return strings.Contains(r.fakeLog(), "relayed while switching") })
		})
	}
}

// A chat that went back and could not start again hands the message back
// saying so, apart from the files, and still has every window read the
// conversation: the messages it took out are gone.
func TestClaudeRewindWhoseChatDoesNotStartAgain(t *testing.T) {
	for id, filesFailed := range map[string]bool{"u2": false, "nocheck-2": true} {
		t.Run(id, func(t *testing.T) {
			r := newRewindChat(t, "u1", id)
			r.loseClaude()
			views := r.viewSends()
			got, err := r.rewind(2, true)
			if err != nil {
				t.Fatalf("Rewind: %v", err)
			}
			if r.viewSends() == views {
				t.Error("no window was told to read the conversation again")
			}
			if got.Text != "message 2" || got.NotStarted == "" || (got.Failed != "") != filesFailed {
				t.Errorf("rewound = %+v, want message 2, why the chat did not start, and the files' failure %v", got, filesFailed)
			}
		})
	}
}

// The providers the window offers a rewind on are those whose driver has one.
func TestRewindKindsAreTheDriversThatGoBack(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			_, can := r.svc.running("s1").drv.(rewindDriver)
			listed, err := r.svc.RewindKinds(t.Context(), api.None{})
			if err != nil || slices.Contains(listed, kind) != can {
				t.Errorf("RewindKinds = %v, %v; the driver goes back = %v", listed, err, can)
			}
		})
	}
}
