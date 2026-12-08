package bots

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// checkTimeout bounds a routine's check: it runs on the routine clock, and a
// check that hangs would hold every other routine back.
const checkTimeout = 60 * time.Second

// checkOutputLimit is how much of a check's output reaches the agent.
const checkOutputLimit = 4000

// The verdicts a check returns, read the way grep's exit status is: 0 found
// something, 1 found nothing, anything else is an error.
const (
	checkWake = iota
	checkQuiet
	checkFailed
)

type checkResult struct {
	verdict int
	output  string
}

// runCheck runs command in dir through the platform's shell.
func runCheck(ctx context.Context, dir, command string) checkResult {
	cmd := shellCommand(ctx, command)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if len(text) > checkOutputLimit {
		text = text[:checkOutputLimit]
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return checkResult{checkWake, text}
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return checkResult{checkQuiet, text}
	case ctx.Err() != nil:
		return checkResult{checkFailed, "check timed out after " + checkTimeout.String()}
	}
	if text == "" {
		text = err.Error()
	}
	return checkResult{checkFailed, text}
}
