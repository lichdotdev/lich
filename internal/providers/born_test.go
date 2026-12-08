package providers

import "testing"

// The values are written out, not read back from ModelFlags and EffortFlags:
// they are what each provider measured to take at its birth (docs/ceilings.md).
func TestWhatEachProviderTakesAtBirth(t *testing.T) {
	for _, tc := range []struct {
		kind          string
		model, effort bool
	}{
		{Claude, true, true},
		{Codex, true, true},
		{Antigravity, true, true},
		{OpenCode, true, false},
		{OMP, true, true},
		{Crush, false, false},
		{Cursor, true, false},
		{Kiro, true, true},
	} {
		if got := TakesModel(tc.kind); got != tc.model {
			t.Errorf("TakesModel(%s) = %v, want %v", tc.kind, got, tc.model)
		}
		if got := TakesEffort(tc.kind); got != tc.effort {
			t.Errorf("TakesEffort(%s) = %v, want %v", tc.kind, got, tc.effort)
		}
	}
	if len(Registry) != 8 {
		t.Fatalf("the table covers 8 providers, the registry has %d", len(Registry))
	}
}
