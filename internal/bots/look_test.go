package bots

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestNewBotTakesTheFirstFreeLook(t *testing.T) {
	r := newRig(t, "a", "b", "c")
	r.bot(t, "a")
	r.bot(t, "b")
	if _, err := r.SetLook(t.Context(), api.SetBotLookOptions{SessionID: "a", Look: "mage"}); err != nil {
		t.Fatal(err)
	}
	r.bot(t, "c")
	got := map[string]string{}
	bots, err := r.db.Bots()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bots {
		got[b.SessionID] = b.Look
	}
	if got["a"] != "mage" || got["b"] != "smith" || got["c"] != "king" {
		t.Fatalf("looks = %v, want a mage, b smith, c the freed king", got)
	}
}

func TestLeastUsedLookOnceAllAreTaken(t *testing.T) {
	taken := append(append([]string{}, api.Looks...), "king", "smith", "mage")
	if got := leastUsed(api.Looks, taken); got != "scout" {
		t.Fatalf("leastUsed = %q, want scout, the earliest used once", got)
	}
	if got := leastUsed(api.Looks, nil); got != "king" {
		t.Fatalf("leastUsed of none = %q, want king", got)
	}
}

func TestSetLookRefusesAnUnknownLookAndANonBot(t *testing.T) {
	r := newRig(t, "a", "b")
	r.bot(t, "a")
	if _, err := r.SetLook(t.Context(), api.SetBotLookOptions{SessionID: "a", Look: "dragon"}); err == nil {
		t.Fatal("an unknown look was taken")
	}
	if _, err := r.SetLook(t.Context(), api.SetBotLookOptions{SessionID: "b", Look: "bard"}); err == nil {
		t.Fatal("a session that is no bot was given a look")
	}
}

// A bot whose session is closed is still a bot, and is listed with its
// project and label: a channel may hold it while it is closed.
func TestClosedBotIsListed(t *testing.T) {
	r := newRig(t, "a", "b")
	r.bot(t, "a")
	r.bot(t, "b")
	if _, err := r.db.CloseSession(t.Context(), api.ParkSessionOptions{SessionID: "b"}); err != nil {
		t.Fatal(err)
	}
	bots, err := r.db.Bots()
	if err != nil {
		t.Fatal(err)
	}
	if len(bots) != 2 || bots[1].SessionID != "b" || bots[1].Label != "b" || bots[1].ProjectID != "p1" {
		t.Fatalf("bots = %+v, want a and the closed b with its label and project", bots)
	}
}
