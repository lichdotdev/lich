package main

import (
	"strings"
	"testing"
)

func TestMachineLoadReadsThisMachine(t *testing.T) {
	got := machineLoad(t.Context())
	for _, want := range []string{"hw.memsize: ", "vm.swapusage: ", "kern.memorystatus_vm_pressure_level: ", "other x"} {
		if !strings.Contains(got, want) {
			t.Errorf("machineLoad has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "exit status") {
		t.Errorf("a command failed:\n%s", got)
	}
}
