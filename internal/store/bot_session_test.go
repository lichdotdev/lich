package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A session works for a bot when it is one, is a channel seat or a routine's
// session of one, or descends from any of those by origin, at any depth.
func TestBotSession(t *testing.T) {
	svc := botTestStore(t)
	add := func(id, from string) {
		t.Helper()
		if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: id, Kind: "claude", NextSeq: 10, OriginID: from}); err != nil {
			t.Fatal(err)
		}
		if from != "" {
			if err := svc.SetSessionGitBot(id, from); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("child", "s1")
	add("grandchild", "child")
	add("middle", "s1")
	add("survivor", "middle")
	add("loose", "keep")
	add("early", "keep")
	add("early-child", "early")
	if err := svc.DeleteSession("p1", "middle", ""); err != nil {
		t.Fatal(err)
	}
	// Became a bot after it opened its child.
	if _, err := svc.SetBotRole("early", "Late", 48); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "team", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	add("seat", "")
	if err := svc.SetSeat("c1", "s1", "seat"); err != nil {
		t.Fatal(err)
	}
	add("seat-child", "seat")
	if err := svc.SaveRoutine(StoredRoutine{ID: "r1", SessionID: "s1", Name: "hb", Every: 30, Prompt: "x", Anchor: 1}); err != nil {
		t.Fatal(err)
	}
	add("routine", "")
	if err := svc.SetRoutineSeat("r1", "routine"); err != nil {
		t.Fatal(err)
	}

	for id, want := range map[string]bool{
		"s1": true, "child": true, "grandchild": true, "survivor": true, "seat": true, "seat-child": true,
		"routine": true, "early": true, "early-child": true,
		"keep": false, "loose": false, "missing": false, "": false,
	} {
		got, err := svc.BotSession(id)
		if err != nil || got != want {
			t.Errorf("BotSession(%q) = %v, %v; want %v", id, got, err, want)
		}
	}
}
