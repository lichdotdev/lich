package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// machineLoadWait bounds each command: the machine is slow when they run.
const machineLoadWait = 20 * time.Second

// machineLoad is what the machine was doing as the loop stalled: a window
// starved by another process stalls anywhere, and its stacks do not say by
// whom.
func machineLoad(ctx context.Context) string {
	// kern.memorystatus_vm_pressure_level is 1 normal, 2 warning, 4 critical.
	system := commandOutput(ctx, "/usr/sbin/sysctl", "hw.ncpu", "hw.memsize", "vm.loadavg", "vm.swapusage", "kern.memorystatus_vm_pressure_level")
	var b strings.Builder
	b.WriteString(system)
	for _, p := range loadByProcess(commandOutput(ctx, "/bin/ps", "-axo", "pid=,ppid=,%cpu=,rss=,comm=")) {
		fmt.Fprintln(&b, p)
	}
	return b.String()
}

// commandOutput is what name printed, with why it failed after it: sysctl
// prints what it knows and fails for one name it does not.
func commandOutput(ctx context.Context, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, machineLoadWait)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return fmt.Sprintf("%s%s: %v\n", out, name, err)
	}
	return string(out)
}
