package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A bot of an older lich keeps every git action and a new one starts with
// none, a bot another bot created too, even when its creator has all three.
func TestBotGitDefaults(t *testing.T) {
	svc := linkTestStore(t)
	if _, err := svc.db.Exec(`ALTER TABLE bots DROP COLUMN git_off; ALTER TABLE sessions DROP COLUMN git_bot`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.Exec(`INSERT INTO bots (session_id, role, daily_limit) VALUES ('keep', 'Old', 48)`); err != nil {
		t.Fatal(err)
	}
	if err := svc.tx(addBotGit); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBotRole("s1", "New", 48); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := svc.Bot("keep"); b.Git != (api.BotGit{Push: true, Tag: true, Merge: true}) {
		t.Errorf("a migrated bot's git = %+v, want every action", b.Git)
	}
	if b, _, _ := svc.Bot("s1"); b.Git != (api.BotGit{}) {
		t.Errorf("a new bot's git = %+v, want none", b.Git)
	}
	if err := svc.SetBotGit("s1", api.BotGit{Tag: true}); err != nil {
		t.Fatal(err)
	}
	bots, err := svc.Bots()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bots {
		if b.SessionID == "s1" && b.Git != (api.BotGit{Tag: true}) {
			t.Errorf("Bots reads s1's git as %+v", b.Git)
		}
	}
	if err := svc.SetBotGit("s1", api.BotGit{Push: true, Tag: true, Merge: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "child", Kind: "claude", NextSeq: 10, OriginID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSessionGitBot("child", "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBotRole("child", "Free", 48); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := svc.Bot("child"); b.Git != (api.BotGit{}) {
		t.Errorf("a bot an all-on bot created starts with %+v, want none", b.Git)
	}
}

// GitBotOf reads the bot recorded at a session's spawn, so the chain holds
// when a session in the middle goes, and a bot's resume or move carries it.
// A session the window opened from a bot's card, a fork, records none.
func TestGitBotOfReadsTheSpawnRecord(t *testing.T) {
	svc := botTestStore(t)
	for _, s := range []struct{ id, from string }{{"child", "s1"}, {"grandchild", "child"}, {"loose", "keep"}} {
		if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: s.id, Kind: "claude", NextSeq: 10, OriginID: s.from}); err != nil {
			t.Fatal(err)
		}
		if err := svc.SetSessionGitBot(s.id, s.from); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "fork", Kind: "claude", NextSeq: 11, OriginID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSession("p1", "child", ""); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"s1": true, "grandchild": true, "loose": false, "keep": false, "fork": false, "missing": false} {
		bot, _, ok, err := svc.GitBotOf(id)
		if err != nil || ok != want || (ok && bot != "s1") {
			t.Errorf("GitBotOf(%q) = %q %v %v, want held by s1: %v", id, bot, ok, err, want)
		}
	}
	// A move to another runtime opens the new session from the chat it leaves.
	if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "s2", Kind: "claude", NextSeq: 20, OriginID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveBot("s1", "s2", true); err != nil {
		t.Fatal(err)
	}
	if bot, _, ok, _ := svc.GitBotOf("grandchild"); !ok || bot != "s2" {
		t.Errorf("after the move grandchild answers to %q %v, want s2", bot, ok)
	}
	if _, _, ok, _ := svc.GitBotOf("s1"); ok {
		t.Error("the chat the bot left answers to the bot")
	}
}

// A resume reinserts the row under a new id; the bot it answers to rides along.
func TestReopenKeepsTheGitBot(t *testing.T) {
	svc := botTestStore(t)
	if err := svc.SetBotGit("s1", api.BotGit{Push: true, Tag: true, Merge: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: "child", Kind: "claude", NextSeq: 10, OriginID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSessionGitBot("child", "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "child", ActiveID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "child", NewSessionID: "child2"}); err != nil {
		t.Fatal(err)
	}
	if bot, _, ok, _ := svc.GitBotOf("child2"); !ok || bot != "s1" {
		t.Errorf("the resumed session answers to %q %v, want s1", bot, ok)
	}
}
