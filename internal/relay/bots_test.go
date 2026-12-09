package relay

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func TestPeersCarryABotsRole(t *testing.T) {
	t.Parallel()
	svc := newRelay(editorWorkspace("/src/lich", "/src/lich-wt"), newFakeTerminal("s1", "s2", "s3"), nil)
	svc.SetRoles(func(id string) string {
		if id == "s2" {
			return "Builder"
		}
		return ""
	})
	peers, err := svc.Peers(t.Context(), PeersOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range peers {
		if want := map[bool]string{true: "Builder"}[p.ID == "s2"]; p.Role != want {
			t.Errorf("%s role = %q, want %q", p.Label, p.Role, want)
		}
	}
}

func TestNoticeEnvelopeForBots(t *testing.T) {
	t.Parallel()
	got := Notice(TopicRoutine, "due", Element{Tag: "prompt", Text: "look"})
	if !strings.Contains(got, `topic="routine"`) || !strings.Contains(got, "<prompt>look</prompt>") {
		t.Fatalf("notice = %q", got)
	}
}

func TestRoutineNoticeIsTitledWithItsName(t *testing.T) {
	t.Parallel()
	got := RoutineNotice("Heart & beat", "due", Element{Tag: "prompt", Text: "look"})
	if !strings.Contains(got, `topic="routine"`) || !strings.Contains(got, `title="Heart &amp; beat"`) || !strings.Contains(got, "<summary>due</summary>") {
		t.Fatalf("notice = %q", got)
	}
}

// Anything the relay hands a channel seat carries the seat's unread thread,
// whether its chat takes it or it is typed, and the thread is marked read only
// once it was delivered: a merge notice and a task alike.
func TestSeatThreadRidesOnEveryDelivery(t *testing.T) {
	t.Parallel()
	for seat, label := range map[string]string{"agent": "feat", "modded": "feat-claude"} {
		t.Run(seat, func(t *testing.T) {
			t.Parallel()
			term := newFakeTerminal("root", "agent", "modded", "other")
			term.openChat("modded", acked, acked)
			svc := newRelay(merging(), term, nil)
			var mu sync.Mutex
			committed := 0
			svc.SetSeatThread(func(id string) (string, func()) {
				if id != seat {
					return "", func() {}
				}
				return "<thread>#1323 merged</thread>", func() { mu.Lock(); committed++; mu.Unlock() }
			})
			if _, err := svc.AnnounceMerge(t.Context(), api.AnnounceMergeOptions{Checkout: "/wt/feat", Number: 1323, Title: "t", Branch: "b", Base: "main"}); err != nil {
				t.Fatal(err)
			}
			handed := func() string {
				if seat == "modded" {
					return strings.Join(term.promptsTo(seat), "\n")
				}
				return term.written(seat)
			}
			eventually(t, "the merge notice with the thread", func() bool {
				return strings.Contains(handed(), "#1323") && strings.Contains(handed(), "<thread>#1323 merged</thread>")
			})
			eventually(t, "the thread marked read", func() bool { mu.Lock(); defer mu.Unlock(); return committed == 1 })
			if _, err := svc.Send(t.Context(), SendOptions{From: "root", Target: label, Prompt: "review #1325", WaitSeconds: 1}); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the task with the thread", func() bool {
				return strings.Contains(handed(), "review #1325") && strings.Count(handed(), "<thread>") == 2
			})
			eventually(t, "the thread marked read again", func() bool { mu.Lock(); defer mu.Unlock(); return committed == 2 })
			for _, id := range []string{"agent", "modded"} {
				if id != seat && strings.Contains(term.written(id)+strings.Join(term.promptsTo(id), ""), "<thread>") {
					t.Errorf("%s, no seat, got the thread", id)
				}
			}
		})
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// A task typed into a terminal nothing read is typed again with the same seat
// thread: the first delivery marked it read, so a fresh take finds nothing.
func TestRetypedTaskKeepsItsSeatThread(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	svc := withReceipts(term)
	var mu sync.Mutex
	read := false
	svc.SetSeatThread(func(id string) (string, func()) {
		mu.Lock()
		defer mu.Unlock()
		if id != "s2" || read {
			return "", func() {}
		}
		return "<thread>#1323 merged</thread>", func() { mu.Lock(); read = true; mu.Unlock() }
	})
	if _, err := svc.Send(t.Context(), SendOptions{From: "s1", Target: "docs", Prompt: "run the tests", WaitSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if typed := term.written("s2"); strings.Count(typed, "run the tests") != 2 || strings.Count(typed, "<thread>") != 2 {
		t.Fatalf("typed at s2 = %q, want the task and its thread twice", typed)
	}
}
