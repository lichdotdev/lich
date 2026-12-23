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
