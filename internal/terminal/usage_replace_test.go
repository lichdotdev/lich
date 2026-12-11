//go:build !windows

// Unix-tagged with the helpers it reuses (terminal_test.go, usage_cost_test.go),
// so the package still builds on Windows.

package terminal

import (
	"os"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
)

// TestAReplacedFileFilesNothingNegative: a file shorter than what its row
// counted is a new file under the same name, so its count from the top comes
// out below what usage_daily already holds. That count is the row's new
// starting point: nothing negative is filed, and what the new file gains from
// there is filed as usual.
func TestAReplacedFileFilesNothingNegative(t *testing.T) {
	for _, tc := range []struct {
		kind, key, model      string
		plant                 func(t *testing.T)
		replaced, grown       string
		wantInput, wantOutput int64
	}{
		{kind: providers.Claude, key: "uuid-replaced", model: modelOpus,
			plant: func(t *testing.T) {
				writeTranscript(t, "uuid-replaced", costLineJSON("m1", modelOpus, 100, 20, 0, 0)+"\n"+
					costLineJSON("m2", modelOpus, 50, 10, 0, 0)+"\n")
			},
			replaced:  costLineJSON("m3", modelOpus, 7, 1, 0, 0) + "\n",
			grown:     costLineJSON("m4", modelOpus, 10, 2, 0, 0) + "\n",
			wantInput: 160, wantOutput: 32},
		{kind: providers.Codex, key: "codex-replaced", model: "gpt-5.1-codex",
			plant: func(t *testing.T) {
				writeCodexTranscript(t, "codex-replaced", codexTurnContextJSON("gpt-5.1-codex")+"\n"+
					codexTokenLineJSON(1000, 0, 0, 100)+"\n"+codexTokenLineJSON(1500, 0, 0, 150)+"\n")
			},
			replaced:  codexTurnContextJSON("gpt-5.1-codex") + "\n" + codexTokenLineJSON(300, 0, 0, 30) + "\n",
			grown:     codexTokenLineJSON(500, 0, 0, 50) + "\n",
			wantInput: 1700, wantOutput: 170},
		{kind: providers.Codex + " replaced with more output", key: "codex-mixed", model: "gpt-5.1-codex",
			plant: func(t *testing.T) {
				writeCodexTranscript(t, "codex-mixed", codexTurnContextJSON("gpt-5.1-codex")+"\n"+
					codexTokenLineJSON(1000, 0, 0, 100)+"\n"+codexTokenLineJSON(1500, 0, 0, 150)+"\n")
			},
			// Fewer tokens in, more out: still a new file, so its output is
			// its starting point too, not 50 tokens more of the old one.
			replaced:  codexTurnContextJSON("gpt-5.1-codex") + "\n" + codexTokenLineJSON(300, 0, 0, 200) + "\n",
			grown:     codexTokenLineJSON(500, 0, 0, 250) + "\n",
			wantInput: 1700, wantOutput: 200},
	} {
		for _, costOn := range []bool{true, false} {
			t.Run(tc.kind+map[bool]string{true: " cost on", false: " cost off"}[costOn], func(t *testing.T) {
				tc.plant(t)
				rows := openUsageStore(t, t.TempDir())
				defer func() { _ = rows.Close() }()
				ctx := t.Context()
				value := map[bool]string{true: "true", false: "false"}[costOn]
				if _, err := rows.SetSetting(ctx, api.SetSettingOptions{Key: "usage.cost", Value: value}); err != nil {
					t.Fatal(err)
				}
				if _, err := rows.AddProject(ctx, api.AddProjectOptions{ID: "p1", Name: "alpha", Path: t.TempDir()}); err != nil {
					t.Fatal(err)
				}
				session := api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "s1", Kind: tc.kind, NextSeq: 2}
				if _, err := rows.AddSession(ctx, session); err != nil {
					t.Fatal(err)
				}
				svc := New(rows, nil, events.New())
				svc.prices = fixedRates{modelOpus: testRate[modelOpus], "gpt-5.1-codex": codexTestRate["gpt-5.1-codex"]}
				src, _ := usageSourceFor(tc.key, "")
				svc.sessionCost("s1", src, tc.model)
				if err := os.WriteFile(src.path, []byte(tc.replaced), 0o644); err != nil {
					t.Fatal(err)
				}
				svc.sessionCost("s1", src, tc.model)
				appendRollout(t, src.path, tc.grown)
				svc.sessionCost("s1", src, tc.model)

				report, err := rows.UsageReport(ctx, api.UsageReportOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if got := report.Total; got.InputTokens != tc.wantInput || got.OutputTokens != tc.wantOutput || got.CostUSD < 0 {
					t.Errorf("filed %d/%d tokens and $%v, want %d/%d: the first file, then what the new one gained",
						got.InputTokens, got.OutputTokens, got.CostUSD, tc.wantInput, tc.wantOutput)
				}
				for _, day := range report.Days {
					if day.CostUSD < 0 || day.InputTokens < 0 || day.OutputTokens < 0 {
						t.Errorf("day %s filed a negative figure: %+v", day.Key, day)
					}
				}
			})
		}
	}
}
