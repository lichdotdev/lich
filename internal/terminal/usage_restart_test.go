package terminal

import (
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

// TestARestartCountsNoCodexTokenTwice: lich keeps where a Codex rollout's scan
// stopped in memory only, so a restarted lich reads the rollout from the top
// again. What it hands the store is the conversation's running total, and the
// store files it against the total it saved before the restart, so nothing is
// counted twice, whether the rollout grew meanwhile or not.
func TestARestartCountsNoCodexTokenTwice(t *testing.T) {
	root := t.TempDir()
	writeCodexTranscript(t, "codex-restart",
		codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
	rows := openUsageStore(t, root)
	ctx := t.Context()
	if _, err := rows.SetSetting(ctx, api.SetSettingOptions{Key: "usage.cost", Value: "true"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rows.AddProject(ctx, api.AddProjectOptions{ID: "p1", Name: "alpha", Path: root}); err != nil {
		t.Fatal(err)
	}
	session := api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "s1", Kind: providers.Codex, NextSeq: 2}
	if _, err := rows.AddSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	src, _ := usageSourceFor("codex-restart", "")
	count := func(rows *store.Service) {
		svc := New(rows, nil, events.New())
		svc.prices = codexTestRate
		if _, miss, ok := svc.sessionCost("s1", src, ""); !ok {
			t.Fatalf("sessionCost missed: %q", miss)
		}
	}
	count(rows)
	_ = rows.Close()

	for _, step := range []struct {
		name      string
		grow      string
		wantInput int64
	}{
		{"restarted, the rollout as it was", "", 1000},
		{"restarted, the rollout grown", codexTokenLineJSON(1500, 0, 0, 15) + "\n", 1500},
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
		if report.Total.InputTokens != step.wantInput {
			t.Errorf("%s: %d input tokens filed, want the running total %d once", step.name, report.Total.InputTokens, step.wantInput)
		}
	}
}
