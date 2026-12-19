package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const pipeHelperEnv = "LICH_PIPE_TEST_HELPER"

func TestPipeProcessHelper(t *testing.T) {
	mode := os.Getenv(pipeHelperEnv)
	if mode == "" {
		return
	}
	switch mode {
	case "echo-exit":
		_, _ = io.Copy(io.Discard, os.Stdin)
	case "ignore-stdin":
		_ = os.Stdin.Close()
		_, _ = os.Stdout.WriteString("ready\n")
		time.Sleep(10 * time.Second)
	case "lsp-hang", "sleep":
		time.Sleep(10 * time.Second)
	case "lingering-stderr":
		child := exec.Command(os.Args[0], "-test.run=^TestPipeProcessHelper$")
		child.Env = append(os.Environ(), pipeHelperEnv+"=sleep")
		child.Stderr = os.Stderr
		hideConsoleWindow(child)
		if err := child.Start(); err != nil {
			os.Exit(1)
		}
		_, _ = fmt.Fprintf(os.Stdout, "%d\n", child.Process.Pid)
	}
	os.Exit(0)
}

func pipeHelperCmd(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestPipeProcessHelper$")
	cmd.Env = append(os.Environ(), pipeHelperEnv+"="+mode)
	return cmd
}

func TestStartPipeProcessStartFailureClosesPipes(t *testing.T) {
	cmd := exec.Command(filepath.Join(t.TempDir(), "missing-binary"))
	p, err := startPipeProcess(cmd)
	if err == nil || p != nil {
		t.Fatalf("startPipeProcess = (%v, %v), want (nil, error)", p, err)
	}
	inFile, ok := cmd.Stdin.(*os.File)
	if !ok {
		t.Fatalf("cmd.Stdin = %T, want *os.File", cmd.Stdin)
	}
	outFile, ok := cmd.Stdout.(*os.File)
	if !ok {
		t.Fatalf("cmd.Stdout = %T, want *os.File", cmd.Stdout)
	}
	if err := inFile.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("stdin pipe not closed on Start failure: %v", err)
	}
	if err := outFile.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("stdout pipe not closed on Start failure: %v", err)
	}
}

func TestPipeProcessCloseIdempotent(t *testing.T) {
	p, err := startPipeProcess(pipeHelperCmd(t, "echo-exit"))
	if err != nil {
		t.Fatalf("startPipeProcess: %v", err)
	}
	if err := p.close(2 * time.Second); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := p.close(2 * time.Second); err != nil {
		t.Fatalf("second close: %v, want nil (idempotent)", err)
	}

	// Verify cached closeErr is preserved when stdin was closed before close().
	p2, err := startPipeProcess(pipeHelperCmd(t, "echo-exit"))
	if err != nil {
		t.Fatalf("startPipeProcess: %v", err)
	}
	_ = p2.stdin.Close()
	err1 := p2.close(2 * time.Second)
	if !errors.Is(err1, os.ErrClosed) {
		t.Fatalf("first close after stdin closed = %v, want os.ErrClosed", err1)
	}
	if err2 := p2.close(2 * time.Second); !errors.Is(err2, os.ErrClosed) || err2 != err1 {
		t.Fatalf("second close = %v, want same cached error %v", err2, err1)
	}
}

func TestPipeProcessWaitExitKillsAfterGrace(t *testing.T) {
	p, err := startPipeProcess(pipeHelperCmd(t, "ignore-stdin"))
	if err != nil {
		t.Fatalf("startPipeProcess: %v", err)
	}
	line, err := bufio.NewReader(p.stdout).ReadString('\n')
	if err != nil || line != "ready\n" {
		_ = p.close(50 * time.Millisecond)
		t.Fatalf("helper ready line = (%q, %v), want %q", line, err, "ready\n")
	}

	start := time.Now()
	if err := p.close(50 * time.Millisecond); err != nil {
		t.Fatalf("close: %v", err)
	}
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("close waited %v, expected kill after 50ms grace", elapsed)
	}
	select {
	case <-p.exited:
	default:
		t.Fatal("exited channel not closed after close()")
	}
	if p.cmd.ProcessState == nil || p.cmd.ProcessState.Success() {
		t.Fatalf("ProcessState = %v, want killed non-zero exit", p.cmd.ProcessState)
	}
}

func TestPipeProcessWaitDelayBoundsLingeringStderr(t *testing.T) {
	defaultCmd := pipeHelperCmd(t, "echo-exit")
	pDefault, err := startPipeProcess(defaultCmd)
	if err != nil {
		t.Fatalf("startPipeProcess(default): %v", err)
	}
	if defaultCmd.WaitDelay != pipeWaitDelay {
		_ = pDefault.close(50 * time.Millisecond)
		t.Fatalf("default WaitDelay = %v, want %v", defaultCmd.WaitDelay, pipeWaitDelay)
	}
	_ = pDefault.close(2 * time.Second)

	var stderr bytes.Buffer
	cmd := pipeHelperCmd(t, "lingering-stderr")
	cmd.Stderr = &stderr
	cmd.WaitDelay = 50 * time.Millisecond
	p, err := startPipeProcess(cmd)
	if err != nil {
		t.Fatalf("startPipeProcess(lingering-stderr): %v", err)
	}
	line, err := bufio.NewReader(p.stdout).ReadString('\n')
	if err != nil {
		_ = p.close(50 * time.Millisecond)
		t.Fatalf("read grandchild pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		_ = p.close(50 * time.Millisecond)
		t.Fatalf("parse grandchild pid %q: %v", line, err)
	}
	t.Cleanup(func() {
		if proc, err := os.FindProcess(pid); err == nil {
			_ = proc.Kill()
		}
	})

	start := time.Now()
	select {
	case <-p.exited:
	case <-time.After(2 * time.Second):
		t.Fatal("exited did not close when grandchild kept stderr pipe open")
	}
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("Wait took %v, expected WaitDelay (50ms) bound", elapsed)
	}
	_ = p.close(50 * time.Millisecond)
}
