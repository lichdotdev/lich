package bots

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

const briefMark = "INSTRUCTIONS.md"

// A seat idle past seatIdle starts its next wake on a fresh conversation:
// resuming it would have every wake re-read the whole history. A seat that
// exits within seatIdle (a crash, the person closing it) resumes its own.
func TestIdleSeatStartsAFreshConversation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after func(r *rig, seat string)
		want  string
	}{
		{"idle past seatIdle", func(r *rig, _ string) { r.advance(seatIdle) }, ""},
		{"exited within seatIdle", func(r *rig, seat string) {
			r.f.set(&r.f.down, seat, true)
			r.ObserveEvent(api.TerminalExitEvents.Of(seat).Name, api.SessionExit{})
		}, "conv-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, c := pairRig(t)
			r.post(t, c, "@ada #m1")
			seat := r.wokeWith(t, c, "ada", "#m1")
			if err := r.db.SetProviderSession(seat, "conv-1"); err != nil {
				t.Fatal(err)
			}
			r.turn(seat, "", stateDone)
			r.settle(t, c)
			tc.after(r, seat)
			r.post(t, c, "@ada #m2")
			r.wokeWith(t, c, "ada", "#m2")
			i := slices.Index(r.sp.list(func(sp *seats) []string { return sp.restarted }), seat)
			if i < 0 {
				t.Fatal("the seat was not restarted")
			}
			if got := r.sp.list(func(sp *seats) []string { return sp.resumed })[i]; got != tc.want {
				t.Fatalf("restart resumed %q, want %q", got, tc.want)
			}
		})
	}
}

// The seat's brief (who it is, its files, the conduct, its skills) goes in
// the first wake of a conversation alone: later wakes carry the summary line
// and the messages, and a fresh conversation after seatIdle gets it again,
// told to read its files first.
func TestOnlyAConversationsFirstWakeCarriesTheBrief(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "#m1")
	var seats []string
	// Contract change: the person's message wakes members in turn, not at once.
	for _, member := range []string{"ada", "linus"} {
		seat := r.wokeWith(t, c, member, "#m1")
		if !strings.Contains(r.f.sent(seat)[0], briefMark) {
			t.Fatalf("first wake lacks the brief:\n%s", r.f.sent(seat)[0])
		}
		r.turn(seat, "", stateDone)
		seats = append(seats, seat)
	}
	ada, linus := seats[0], seats[1]
	r.settle(t, c)
	r.post(t, c, "#m2")
	for _, seat := range []string{ada, linus} {
		member, _, _ := strings.Cut(seat, "-")
		text := r.f.sent(r.wokeWith(t, c, member, "#m2"))[1]
		if strings.Contains(text, briefMark) || strings.Contains(text, "during the turn") {
			t.Fatalf("a later wake carries the brief:\n%s", text)
		}
		r.turn(seat, "", stateDone)
	}
	if last := r.f.sent(linus)[1]; !strings.Contains(last, api.QuietMarker) {
		t.Fatalf("a later wake lost the quiet marker:\n%s", last)
	}
	r.settle(t, c)
	r.advance(seatIdle)
	r.post(t, c, "#m3")
	text := r.f.sent(r.wokeWith(t, c, "ada", "#m3"))[2]
	if !strings.Contains(text, briefMark) || !strings.Contains(text, "before anything else") {
		t.Fatalf("a fresh conversation's first wake lacks the brief:\n%s", text)
	}
}

// A notice lich hands a seat whose conversation has no brief yet carries it,
// once.
func TestSeatThreadBriefsAFreshConversationOnce(t *testing.T) {
	r, c := channelRig(t, "ada")
	seat := r.seatOf(t, c, "ada")
	linus := r.seatOf(t, c, "linus")
	say := func(text string) {
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: linus, Channel: "launch", Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	say("#1323 merged")
	text, commit := r.SeatThread(seat)
	if !strings.Contains(text, briefMark) {
		t.Fatalf("seat thread lacks the brief:\n%s", text)
	}
	commit()
	say("#1324 merged")
	if text, _ := r.SeatThread(seat); text == "" || strings.Contains(text, briefMark) {
		t.Fatalf("second seat thread carries the brief or nothing:\n%s", text)
	}
}

// A seat the person reopens after seatIdle runs a new conversation before any
// wake reaches it, so the next wake still carries the brief.
func TestSeatReopenedAfterIdleIsBriefedAgain(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada #m1")
	seat := r.wokeWith(t, c, "ada", "#m1")
	r.turn(seat, "", stateDone)
	r.settle(t, c)
	r.advance(seatIdle)
	r.f.set(&r.f.down, seat, false)
	r.post(t, c, "@ada #m2")
	if text := r.f.sent(r.wokeWith(t, c, "ada", "#m2"))[1]; !strings.Contains(text, briefMark) {
		t.Fatalf("the reopened seat's first wake lacks the brief:\n%s", text)
	}
}

// A seat whose conversation cannot be forgotten keeps running: stopped, its
// next start would resume the conversation idling meant to drop.
func TestUnforgottenSeatKeepsRunning(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada #m1")
	seat := r.wokeWith(t, c, "ada", "#m1")
	r.turn(seat, "", stateDone)
	r.settle(t, c)
	r.f.mu.Lock()
	r.f.failForget = true
	r.f.mu.Unlock()
	r.advance(seatIdle)
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	if slices.Contains(r.f.stopped, seat) {
		t.Fatal("a seat whose conversation was kept was stopped")
	}
}

// A seat born without the person's own setup still has the bot's: its first
// wake names the home's instructions, memory, channel file and skills, and its
// spawn still binds that home writable (SpawnOf).
func TestALeanSeatKeepsTheBotsOwnFiles(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.bot(t, "ada")
	home := r.homeOf("ada")
	if !filepath.IsAbs(home) {
		t.Fatalf("bot home %q, want an absolute path", home)
	}
	writeSkill(t, home, "release", "---\nname: release\ndescription: Cut a release\n---\n")
	r.post(t, c, "the login test fails on Safari")
	seat := r.wokeWith(t, c, "ada", "Safari")
	if !r.db.SessionLean(seat) {
		t.Fatal("the seat was not born lean")
	}
	text := r.f.sent(seat)[0]
	for _, want := range []string{
		filepath.Join(home, "INSTRUCTIONS.md"), filepath.Join(home, "MEMORY.md"), filepath.Join(home, "CHANNEL-launch.md"),
		filepath.Join(home, skillsDir), "release",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the lean seat's first wake lacks %q:\n%s", want, text)
		}
	}
	if got, _ := r.SpawnOf(seat); got != home {
		t.Errorf("the lean seat's spawn writes %q, want the bot's home %q", got, home)
	}
}
