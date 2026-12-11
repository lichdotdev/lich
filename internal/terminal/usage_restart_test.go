package terminal

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/store"
)

// openUsageStore opens the real store under a temporary config directory, all
// three OS redirects set (internal/spawn's realStore says why).
func openUsageStore(t *testing.T, root string) *store.Service {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	t.Setenv("HOME", root)
	if dir, err := os.UserConfigDir(); err != nil || !strings.HasPrefix(dir, root) {
		t.Fatalf("config dir %q (%v) is outside the test's temp dir %q", dir, err, root)
	}
	rows, err := store.New()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestARestartCountsNoTokenTwice: lich keeps where a Codex rollout's scan
// stopped in memory only, and reads an oh-my-pi session whole on every report,
// so a restarted lich (a new store on the same database) reads both from the
// top again. What it hands the store is the conversation's running total, and
// the store files it against the total it saved before the restart, so nothing
// lands twice in usage_daily, whether the file grew meanwhile or not, with the
// cost readout on or off.
func TestARestartCountsNoTokenTwice(t *testing.T) {
	for _, tc := range []struct {
		kind, key string
		plant     func(t *testing.T)
		grow      string
	}{
		{kind: providers.Codex, key: "codex-restart",
			plant: func(t *testing.T) {
				writeCodexTranscript(t, "codex-restart",
					codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 500)+"\n")
			},
			grow: codexTokenLineJSON(2000, 0, 0, 1000) + "\n"},
		{kind: providers.OMP, key: "omp-restart",
			plant: func(t *testing.T) { writeOMPSession(t, "omp-restart", ompAssistant("a1", "rig/one", 0.01)) },
			grow:  ompAssistant("a2", "rig/one", 0.01) + "\n"},
	} {
		for _, costOn := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s cost=%v", tc.kind, costOn), func(t *testing.T) {
				tc.plant(t)
				countRestarts(t, tc.kind, tc.key, tc.grow, costOn)
			})
		}
	}
}

// countRestarts counts the conversation once, then twice more each on a fresh
// store over the same database, growing the file by one turn of 1000 input and
// 500 output tokens before the last.
func countRestarts(t *testing.T, kind, key, grow string, costOn bool) {
	root := t.TempDir()
	rows := openUsageStore(t, root)
	ctx := t.Context()
	if _, err := rows.SetSetting(ctx, api.SetSettingOptions{Key: "usage.cost", Value: fmt.Sprint(costOn)}); err != nil {
		t.Fatal(err)
	}
	if _, err := rows.AddProject(ctx, api.AddProjectOptions{ID: "p1", Name: "alpha", Path: root}); err != nil {
		t.Fatal(err)
	}
	session := api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "s1", Kind: kind, NextSeq: 2}
	if _, err := rows.AddSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	src, _ := usageSourceFor(key, "")
	count := func(rows *store.Service) {
		svc := New(rows, nil, events.New())
		svc.prices = codexTestRate
		svc.sessionCost("s1", src, "")
	}
	count(rows)
	_ = rows.Close()

	for _, step := range []struct {
		name                  string
		grow                  string
		wantInput, wantOutput int64
	}{
		{"restarted, the file as it was", "", 1000, 500},
		{"restarted again, the file grown", grow, 2000, 1000},
	} {
		if step.grow != "" {
			appendRollout(t, src.path, step.grow)
		}
		rows = openUsageStore(t, root)
		count(rows)
		report, err := rows.UsageReport(ctx, api.UsageReportOptions{})
		_ = rows.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got := report.Total; got.InputTokens != step.wantInput || got.OutputTokens != step.wantOutput {
			t.Errorf("%s: %d/%d tokens filed, want the running total %d/%d once",
				step.name, got.InputTokens, got.OutputTokens, step.wantInput, step.wantOutput)
		}
	}
}
