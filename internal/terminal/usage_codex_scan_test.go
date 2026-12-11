//go:build !windows

// Unix-tagged with the helpers it reuses (terminal_test.go, usage_cost_test.go),
// so the package still builds on Windows.

package terminal

import (
	"os"
	"path/filepath"
	"testing"
)

func appendRollout(t *testing.T, path, body string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(body); err != nil {
		t.Fatal(err)
	}
}

// TestACodexScanResumesWhereItStopped is the incremental read: a report reads
// only what the rollout gained, and the total it prices is the newest one.
func TestACodexScanResumesWhereItStopped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	appendRollout(t, path, codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
	var scans codexScans

	first, _, ok := scans.cost("s1", path, codexTestRate)
	if !ok || first[0].tokens.Input != 1000 {
		t.Fatalf("first read = %+v (ok %v), want 1000 input tokens", first, ok)
	}
	offset := scans.byID["s1"][path].offset
	// A line still being written waits for its newline.
	appendRollout(t, path, codexTokenLineJSON(3000, 0, 0, 30))
	if got, _, _ := scans.cost("s1", path, codexTestRate); got[0].tokens.Input != 1000 {
		t.Errorf("half a line read as %+v, want it left for the next read", got[0].tokens)
	}
	appendRollout(t, path, "\n")

	second, _, ok := scans.cost("s1", path, codexTestRate)
	if !ok || second[0].tokens.Input != 3000 || second[0].tokens.Output != 30 {
		t.Errorf("second read = %+v (ok %v), want the new running total", second, ok)
	}
	if scans.byID["s1"][path].offset <= offset {
		t.Error("the second read did not move past the first")
	}
}

// TestACodexScanSplitsAModelSwitchAcrossReads: a switch that lands after an
// earlier read bills the rise after it to the new model, and one no token line
// has followed yet bills nothing.
func TestACodexScanSplitsAModelSwitchAcrossReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	appendRollout(t, path, codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(1000, 0, 0, 10)+"\n")
	var scans codexScans
	scans.cost("s1", path, codexTestRate)

	appendRollout(t, path, codexTurnContextJSON("other-model")+"\n")
	if spends, _, _ := scans.cost("s1", path, codexTestRate); len(spends) != 1 {
		t.Fatalf("spends = %+v, want the first model alone: the new one billed nothing yet", spends)
	}
	appendRollout(t, path, codexTokenLineJSON(2000, 0, 0, 20)+"\n")

	spends, miss, ok := scans.cost("s1", path, codexTestRate)
	if !ok || len(spends) != 2 || spends[1].model != "other-model" || spends[1].tokens.Input != 1000 {
		t.Errorf("spends = %+v, want the 1000 after the switch on other-model", spends)
	}
	if miss != costMissUnpriced || !spends[1].unpriced || spends[0].unpriced {
		t.Errorf("miss = %q, want only the model no table knows unpriced", miss)
	}
}

// TestACodexScanStartsOverOnAShorterFile is a rollout replaced under the same
// name: what was read is not in it, so the read starts from the top.
func TestACodexScanStartsOverOnAShorterFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	appendRollout(t, path, codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(5000, 0, 0, 50)+"\n")
	var scans codexScans
	scans.cost("s1", path, codexTestRate)

	if err := os.WriteFile(path, []byte(codexTurnContextJSON("gpt-5.1-codex")+"\n"+codexTokenLineJSON(10, 0, 0, 1)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, _, ok := scans.cost("s1", path, codexTestRate)
	if !ok || got[0].tokens.Input != 10 {
		t.Errorf("read = %+v (ok %v), want the new file's 10 input tokens", got, ok)
	}
	scans.forget("s1")
	if scans.byID["s1"] != nil {
		t.Error("forget kept the session's scans")
	}
}
