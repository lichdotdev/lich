package main

import (
	"context"
	"errors"
	"log"
	"os/exec"
	"time"
)

// watchSystemMotion reads macOS's Reduce motion (Accessibility) by polling
// `defaults`, as watchSystemDark does and for its reason.
func watchSystemMotion(ctx context.Context, onChange func(reduce bool)) (reduce, reported bool) {
	reduce, err := readReduceMotion()
	if err != nil {
		log.Printf("appearance: can't read reduceMotion, animations stay on: %v", err)
		return false, false
	}
	go followReduceMotion(ctx, reduce, onChange)
	return reduce, true
}

// readReduceMotion treats a non-zero exit as off: `defaults` fails when the
// key is missing, which is how macOS stores a setting never turned on.
func readReduceMotion() (bool, error) {
	out, err := exec.Command("defaults", "read", "com.apple.universalaccess", "reduceMotion").Output()
	if _, missing := errors.AsType[*exec.ExitError](err); missing {
		return false, nil
	}
	return reduceMotionOutput(string(out)), err
}

func followReduceMotion(ctx context.Context, reduce bool, onChange func(reduce bool)) {
	tick := time.NewTicker(interfaceStylePoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			now, err := readReduceMotion()
			if err != nil || now == reduce {
				continue
			}
			reduce = now
			onChange(reduce)
		}
	}
}
