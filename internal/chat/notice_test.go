//go:build !windows

package chat

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// noticeKinds is one provider of each of the chat's three drivers, and Crush,
// which shares ACP's and has no profiles.
var noticeKinds = []struct{ kind, why string }{
	{providers.Claude, "API Error: 401 key expired"},
	{providers.Codex, "The model is not supported"},
	{providers.OMP, "Model access is disabled"},
	{providers.Crush, "Model access is disabled"},
}

func chatRig(t *testing.T, kind string) *rig {
	t.Helper()
	r := newRig(t, kind)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	return r
}

// noticesOf is the failure notices and the person's messages of the chat.
func noticesOf(r *rig) (notices, said []api.ChatItem) {
	for _, it := range r.history() {
		switch {
		case it.Kind == api.ItemUser:
			said = append(said, it)
		case it.Kind == api.ItemNotice && (it.Notice == api.NoticeTurnFailed || it.Notice == api.NoticeNotLoggedIn):
			notices = append(notices, it)
		}
	}
	return notices, said
}

func (r *rig) sendAgain() {
	r.t.Helper()
	if _, err := r.svc.SendAgain(r.t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		r.t.Errorf("SendAgain: %v", err)
	}
}

// A failed turn says what happened apart from why, its Text whole for an
// older window, and offers the message again since nothing was done with it.
func TestAFailedTurnSaysWhatHappenedAndOffersTheMessageAgain(t *testing.T) {
	for _, tc := range noticeKinds {
		t.Run(tc.kind, func(t *testing.T) {
			r := chatRig(t, tc.kind)
			r.prompt(failPrompt(tc.kind))
			r.turnEnd(0)
			it := r.mustItem(api.ItemNotice, tc.why)
			if it.Notice != api.NoticeTurnFailed || !strings.Contains(it.Detail, tc.why) || !strings.Contains(it.Text, tc.why) {
				t.Errorf("notice %q, detail %q, text %q", it.Notice, it.Detail, it.Text)
			}
			if !it.Again {
				t.Error("a turn that did nothing is not offered again")
			}
		})
	}
}

// Two clicks send the message once, with its files; the offer moves to the
// turn that failed last.
func TestSendAgainSendsTheSameMessageOnce(t *testing.T) {
	for _, tc := range noticeKinds {
		t.Run(tc.kind, func(t *testing.T) {
			r := chatRig(t, tc.kind)
			file := filepath.Join(r.home, "shot.png")
			if err := os.WriteFile(file, []byte(pngHead), 0o600); err != nil {
				t.Fatal(err)
			}
			opts := api.ChatPromptOptions{ID: "s1", Text: failPrompt(tc.kind)}
			files := 0
			// The ACP fake takes no image, which would put the path in the text
			// it reads its cue from.
			if tc.kind == providers.Claude || tc.kind == providers.Codex {
				opts.Attachments, files = []api.DropAttachment{{Path: file}}, 1
			}
			if _, err := r.svc.Prompt(t.Context(), opts); err != nil {
				t.Fatalf("Prompt: %v", err)
			}
			r.turnEnd(0)
			var clicks sync.WaitGroup
			clicks.Go(r.sendAgain)
			clicks.Go(r.sendAgain)
			clicks.Wait()
			r.turnEnd(1)
			notices, said := noticesOf(r)
			if len(said) != 2 || said[1].Text != said[0].Text || len(said[1].Files) != files || files == 1 && said[1].Files[0] != file {
				t.Fatalf("messages %+v, want the same one twice with its file", said)
			}
			if len(notices) == 2 && notices[0].Again {
				t.Error("the first failure still offers the message")
			}
		})
	}
}

// Once the agent said or did something, sending again could repeat it.
func TestNoSendAgainOnceTheAgentAnswered(t *testing.T) {
	for _, tc := range noticeKinds {
		t.Run(tc.kind, func(t *testing.T) {
			r := chatRig(t, tc.kind)
			r.prompt("said-fail")
			r.turnEnd(0)
			notices, _ := noticesOf(r)
			if len(notices) != 1 || notices[0].Again {
				t.Fatalf("notices %+v, want one with no offer", notices)
			}
			r.sendAgain()
			if _, said := noticesOf(r); len(said) != 1 {
				t.Errorf("messages %+v, want the one", said)
			}
		})
	}
}

// Anything sent after takes the offer back.
func TestAnythingSentEndsTheOffer(t *testing.T) {
	for _, tc := range noticeKinds {
		t.Run(tc.kind, func(t *testing.T) {
			r := chatRig(t, tc.kind)
			r.prompt(failPrompt(tc.kind))
			r.turnEnd(0)
			r.prompt("hi")
			r.turnEnd(1)
			notices, _ := noticesOf(r)
			if len(notices) != 1 || notices[0].Again {
				t.Errorf("notices %+v, want the offer gone", notices)
			}
		})
	}
}

// A file gone since is not sent without: the call fails and the offer is over.
func TestSendAgainRefusesAMessageWhoseFileIsGone(t *testing.T) {
	r := chatRig(t, providers.Claude)
	file := filepath.Join(r.home, "gone.png")
	if err := os.WriteFile(file, []byte(pngHead), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := api.ChatPromptOptions{ID: "s1", Text: "noauth", Attachments: []api.DropAttachment{{Path: file}}}
	if _, err := r.svc.Prompt(t.Context(), opts); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	r.turnEnd(0)
	_ = os.Remove(file)
	if _, err := r.svc.SendAgain(t.Context(), api.SessionIDOptions{ID: "s1"}); err == nil {
		t.Error("a message whose file is gone went out")
	}
	notices, said := noticesOf(r)
	if len(said) != 1 || len(notices) != 1 || notices[0].Again {
		t.Errorf("messages %d, notices %+v", len(said), notices)
	}
}
