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
