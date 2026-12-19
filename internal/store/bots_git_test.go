package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A bot of an older lich keeps every git action it had; a new one starts with
// none (docs/bots.md, Access).
func TestBotGitDefaults(t *testing.T) {
	svc := linkTestStore(t)
	if _, err := svc.db.Exec(`ALTER TABLE bots DROP COLUMN git_off`); err != nil {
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
	all := api.BotGit{Push: true, Tag: true, Merge: true}
	if b, _, _ := svc.Bot("keep"); b.Git != all {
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
}

// GitBotOf follows the sessions that opened one another up to a bot, and a
// resume of the bot keeps the sessions it opened pointing at it.
func TestGitBotOfFollowsOpeners(t *testing.T) {
	svc := botTestStore(t)
	for _, s := range []struct{ id, from string }{{"child", "s1"}, {"grandchild", "child"}, {"loose", "keep"}} {
		if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: s.id, Kind: "claude", NextSeq: 10, OriginID: s.from}); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]bool{"s1": true, "child": true, "grandchild": true, "loose": false, "keep": false, "missing": false} {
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
	for id, want := range map[string]string{"child": "s2", "s2": "s1", "s1": ""} {
		var origin string
		if err := svc.db.QueryRow(`SELECT origin_session_id FROM sessions WHERE id = ?`, id).Scan(&origin); err != nil || origin != want {
			t.Errorf("%s's opener = %q %v, want %q", id, origin, err, want)
		}
	}
	if _, _, ok, _ := svc.GitBotOf("s1"); ok {
		t.Error("the chat the bot left answers to the bot")
	}
}

// Openers that loop end the walk instead of spinning.
func TestGitBotOfEndsOnACycle(t *testing.T) {
	svc := linkTestStore(t)
	if _, err := svc.db.Exec(`UPDATE sessions SET origin_session_id = CASE id WHEN 'keep' THEN 's1' ELSE 'keep' END`); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := svc.GitBotOf("s1"); ok || err != nil {
		t.Errorf("a cycle resolved to a bot: %v %v", ok, err)
	}
}
