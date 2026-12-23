package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A bot another bot created is billed for its own spend, whichever of the two
// ids sorts first.
func TestABotAnotherBotCreatedIsBilledForItself(t *testing.T) {
	for _, tc := range []struct{ creator, created string }{{"atlas", "zed"}, {"zed", "atlas"}} {
		t.Run(tc.created, func(t *testing.T) {
			svc := usageWorkspace(t)
			addSession(t, svc, "p1", tc.creator, "claude")
			if _, err := svc.AddSessionFrom(t.Context(), api.AddSessionFromOptions{
				ProjectID: "p1", SessionID: tc.created, Label: tc.created, Kind: "claude", NextSeq: 3, OriginID: tc.creator,
			}); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{tc.creator, tc.created} {
				if _, err := svc.SetBotRole(id, "role", 48); err != nil {
					t.Fatal(err)
				}
			}
			if err := svc.SaveCostLedger(tc.created, "uuid", Ledger{Tokens: Tokens{Input: 100}, Provider: "claude"}); err != nil {
				t.Fatal(err)
			}
			if bots := usageReport(t, svc, "", "").Bots; len(bots) != 1 || bots[0].Key != tc.created {
				t.Errorf("bots = %+v, want %s billed for its own tokens", bots, tc.created)
			}
		})
	}
}

// A bot keeps the spend it had when it moves to another session, by a change
// of agent or by a resume, and stays one bot on the Usage screen.
func TestABotThatMovesKeepsItsSpend(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "old", "claude")
	addSession(t, svc, "p1", "new", "codex")
	if _, err := svc.SetBotRole("old", "role", 48); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCostLedger("old", "a", Ledger{Tokens: Tokens{Input: 100}, Provider: "claude"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveBot("old", "new", false); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCostLedger("new", "b", Ledger{Tokens: Tokens{Input: 10}, Provider: "codex"}); err != nil {
		t.Fatal(err)
	}
	if bots := usageReport(t, svc, "", "").Bots; len(bots) != 1 || bots[0].Key != "new" || bots[0].InputTokens != 110 {
		t.Errorf("bots = %+v, want one with 110 tokens", bots)
	}
}

// A session counted earlier in the day is billed to the bot it became.
func TestASessionThatBecomesABotIsBilledThatDay(t *testing.T) {
	svc := usageWorkspace(t)
	addSession(t, svc, "p1", "s1", "claude")
	if err := svc.SaveCostLedger("s1", "a", Ledger{Offset: 1, Tokens: Tokens{Input: 100}, Provider: "claude"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBotRole("s1", "role", 48); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCostLedger("s1", "a", Ledger{Offset: 2, Tokens: Tokens{Input: 130}, Provider: "claude"}); err != nil {
		t.Fatal(err)
	}
	if bots := usageReport(t, svc, "", "").Bots; len(bots) != 1 || bots[0].Key != "s1" || bots[0].InputTokens != 130 {
		t.Errorf("bots = %+v, want s1 with the day's 130 tokens", bots)
	}
}

// A session is billed to the first bot, or bot's seat, up the chain of the
// sessions that opened it; one with neither is billed to no bot.
func TestASessionIsBilledToTheBotUpItsChain(t *testing.T) {
	svc := usageWorkspace(t)
	// Each session and the one that opened it.
	origins := [][2]string{
		{"atlas", ""}, {"seat", "atlas"}, {"triage", "atlas"}, {"former-seat", "atlas"},
		{"seat-worker", "seat"}, {"triage-worker", "triage"}, {"former-seat-worker", "former-seat"},
		{"worker", "atlas"}, {"worker-of-worker", "worker"}, {"deep", "worker-of-worker"},
		{"born-of-bot", "atlas"}, {"born-of-bot-worker", "born-of-bot"},
		{"born-of-seat", "seat"}, {"born-of-seat-worker", "born-of-seat"},
		{"plain", ""}, {"plain-worker", "plain"},
		{"loop-a", "loop-b"}, {"loop-b", "loop-a"}, {"loop-self", "loop-self"}, {"into-loop", "loop-a"},
		{"gone", "atlas"}, {"orphan", "gone"}, {"orphan-worker", "orphan"},
	}
	for _, o := range origins {
		addSession(t, svc, "p1", o[0], "claude")
		if _, err := svc.db.Exec(`UPDATE sessions SET origin_session_id = ? WHERE id = ?`, o[1], o[0]); err != nil {
			t.Fatal(err)
		}
	}
	for _, bot := range []string{"atlas", "born-of-bot", "born-of-seat"} {
		if _, err := svc.SetBotRole(bot, "role", 48); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.db.Exec(`
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
INSERT INTO channel_members (channel_id, session_id, seat) VALUES ('c1', 'atlas', 'seat');
INSERT INTO routines (id, session_id, name, prompt, anchor, seat) VALUES ('r1', 'atlas', 'triage', 'look', 0, 'triage');
DELETE FROM sessions WHERE id = 'gone';`); err != nil {
		t.Fatal(err)
	}
	for session, want := range map[string]string{
		"atlas": "atlas", "seat": "atlas", "triage": "atlas", "worker": "atlas", "former-seat": "atlas",
		"seat-worker": "atlas", "triage-worker": "atlas", "former-seat-worker": "atlas",
		"worker-of-worker": "atlas", "deep": "atlas",
		"born-of-bot": "born-of-bot", "born-of-bot-worker": "born-of-bot",
		"born-of-seat": "born-of-seat", "born-of-seat-worker": "born-of-seat",
		"plain": "", "plain-worker": "",
		"loop-a": "", "loop-b": "", "loop-self": "", "into-loop": "",
		"orphan": "", "orphan-worker": "",
	} {
		if err := svc.SaveCostLedger(session, "uuid-"+session, Ledger{Tokens: Tokens{Input: 1}, Provider: "claude"}); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := svc.db.QueryRow(`SELECT bot_id FROM usage_daily WHERE session_id = ?`, session).Scan(&got); err != nil {
			t.Fatal(session, err)
		}
		if got != want {
			t.Errorf("%s is billed to %q, want %q", session, got, want)
		}
	}
}
