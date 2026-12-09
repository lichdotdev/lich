package bots

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// Every way lich wakes a bot carries the same conduct: narrate in the channel
// while the turn runs, not only at its end. The relay delivers it the same to
// every provider, so no spawn path is involved.
func TestEveryBotWakeCarriesTheConduct(t *testing.T) {
	const conduct = "post short channel_post updates during the turn, not just your final message"
	for _, tc := range []struct {
		name string
		wake func(t *testing.T) string
	}{
		{"channel message", func(t *testing.T) string {
			r, c := channelRig(t, "ada")
			r.post(t, c, "the login test fails on Safari")
			seat := r.wokeWith(t, c, "ada", "Safari")
			return r.f.sent(seat)[0]
		}},
		{"channel handoff", func(t *testing.T) string {
			r, c := channelRig(t, "")
			if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "linus", Task: "fix it"}); err != nil {
				t.Fatal(err)
			}
			seat := r.wokeWith(t, c, "linus", `topic="channel-task"`)
			return r.f.sent(seat)[0]
		}},
		{"routine", func(t *testing.T) string {
			r := newRig(t, "atlas")
			r.bot(t, "atlas")
			r.routine(t, "atlas", api.Routine{Every: 30})
			r.advance(30 * time.Minute)
			sent := r.f.sent("atlas")
			return sent[len(sent)-1]
		}},
		{"became a bot", func(t *testing.T) string {
			r := newRig(t, "atlas")
			r.bot(t, "atlas")
			eventually(t, "the bot notice", func() bool { return len(r.f.sent("atlas")) == 1 })
			return r.f.sent("atlas")[0]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if text := tc.wake(t); !strings.Contains(text, conduct) || !strings.Contains(text, "Talk to other bots only in the channel: every member reads every post, naming one with @ tells it you expect its answer, and channel_handoff passes it a task") || !strings.Contains(text, "send_to_session is never for a bot") {
				t.Fatalf("wake lacks the conduct:\n%s", text)
			}
		})
	}
}
