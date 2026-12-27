//go:build !windows

package terminal

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/testexec"
)

// TestRunShellDumpTimeoutDegrades pins the pty trap: a pty master blocks on
// Read until the child exits, so a hung interactive shell (a stuck rc
// script, a shell dropped into its own prompt) must still be cut off by ctx
// rather than hanging ResolveShellEnv past its timeout ceiling.
func TestRunShellDumpTimeoutDegrades(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, _, _ = runShellDump(ctx, "/bin/sh", "sleep 30", shellEnvEnd, os.Environ())
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("runShellDump took %v, want it cut off near the 200ms ctx deadline", elapsed)
	}
}

// TestRunShellDumpBackgroundJobDoesNotBlockDeadline pins the trap a killed
// shell alone does not cover: an rc file that backgrounds a job (an
// ssh-agent, a prompt tool) leaves its stdio wired to the pty, so the slave
// end stays open — and a read waiting on EOF blocks on it — after the shell
// we spawned has already exited. Measured before this test existed: with
// only the shell process killed on ctx, the read did not return until the
// backgrounded sleep itself did, 30s later, ignoring a 200ms ctx entirely.
func TestRunShellDumpBackgroundJobDoesNotBlockDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, _, _ = runShellDump(ctx, "/bin/sh", "(sleep 30 &); exit 0", shellEnvEnd, os.Environ())
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("runShellDump took %v, want it cut off near the 200ms ctx deadline despite the backgrounded job", elapsed)
	}
}

// TestRunShellDumpBackgroundJobStillYieldsOutput pins the other half: a
// background job must not cost the resolution its output. The end marker is
// printed before the job is backgrounded, so it, not the far longer ctx, is
// what ends the read, and what it returns still carries what the shell said.
func TestRunShellDumpBackgroundJobStillYieldsOutput(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Drops -l: the elapsed time below is the dump's, not the startup files of
	// whoever runs the test. -i stays, or the shell's exit hangs up the job.
	shell := filepath.Join(t.TempDir(), "sh")
	if err := testexec.WriteFile(shell, []byte("#!/bin/sh\nshift 2\nexec /bin/sh -i \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	out, collected, err := runShellDump(ctx, shell, "echo REAL_OUTPUT=yes; echo "+shellEnvEnd+"; (sleep 30 &); exit 0", shellEnvEnd, append(os.Environ(), "ENV="))
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("runShellDump error: %v", err)
	}
	if !strings.Contains(out, "REAL_OUTPUT=yes") {
		t.Fatalf("output missing despite the backgrounded job: %q", out)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("runShellDump took %v, want it end on the marker rather than the 5s ctx", elapsed)
	}
	if collected == nil {
		t.Fatal("the dump ended on the pty closing, want the backgrounded job still holding it")
	}
}

// TestRunShellDumpWaitsOutSilenceBeforeEnd pins the macOS Dock launch: the
// sentinel is printed, then `env` stalls (its PATH search blocked on a
// privacy-protected folder) before printing. Measured on a user's Mac before
// this test: a 300ms silence window returned the sentinel alone, 20 bytes.
func TestRunShellDumpWaitsOutSilenceBeforeEnd(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	out, _, err := runShellDump(ctx, "/bin/sh",
		"echo "+shellEnvSentinel+"; sleep 1; printf 'LATE=yes\\0'; echo "+shellEnvEnd, shellEnvEnd, os.Environ())
	if err != nil {
		t.Fatalf("runShellDump error: %v", err)
	}
	if got := parseShellEnvDump(shellEnvSentinel, shellEnvEnd, out); !slices.Equal(got, []string{"LATE=yes"}) {
		t.Fatalf("dump after a silent stretch = %v (raw %q), want [LATE=yes]", got, out)
	}
}

// TestShellEnvDumpCmdLeavesBytesUntranslated pins the stty in the dump: under
// ONLCR a macOS pty turns a "\n" that meets a full output queue into "\r\r\n",
// which the parse cannot tell from a value's own "\r\n" (the 0.86.0 release
// suite lost a certificate's line break that way on macos-15-intel).
func TestShellEnvDumpCmdLeavesBytesUntranslated(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	out, _, err := runShellDump(ctx, "/bin/sh", shellEnvDumpCmd, shellEnvEnd, os.Environ())
	if err != nil {
		t.Fatalf("runShellDump error: %v", err)
	}
	_, after, _ := strings.Cut(out, shellEnvSentinel)
	if !strings.HasPrefix(after, "\n") {
		t.Fatalf("the sentinel line ends in %q, want the pty's ONLCR off", after[:min(len(after), 2)])
	}
}

// TestStartHoldingTTYKeepsOutputForALateReader pins the macOS loss: a child that
// exits before its output is read. The wait is longer than the 600ms XNU gives
// the master at the last close of the slave, after which pty.Start read nothing.
// Not a shell: bash opens /dev/tty, whose reference alone hides the loss.
func TestStartHoldingTTYKeepsOutputForALateReader(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("echo", "LATE_READ=yes")
	ptmx, tty, err := startHoldingTTY(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		_ = tty.Close()
		close(exited)
	}()

	time.Sleep(2 * time.Second)
	// Linux ends the read of a hung-up pty with EIO, not EOF.
	out, _ := io.ReadAll(ptmx)
	if !strings.Contains(string(out), "LATE_READ=yes") {
		t.Fatalf("a late read got %q, want the shell's output", out)
	}
	<-exited
}

func TestRunShellDumpSurfacesShellFailure(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, _, err := runShellDump(ctx, "/bin/sh", "exit 7", shellEnvEnd, os.Environ()); err == nil {
		t.Fatal("runShellDump: want the shell's exit error")
	}
}

// TestReresolveShellEnvSingleFlightWhileReaderParked pins the bound on the
// leak: an rc that backgrounds a job holds the pty open after the shell itself
// has gone, so the reader stays parked and uninterruptible. A second press must
// be refused there and then rather than spawn a second shell — one outstanding
// reader is the ceiling, however many times the button is pressed.
func TestReresolveShellEnvSingleFlightWhileReaderParked(t *testing.T) {
	t.Cleanup(func() { noteParkedReader(nil) })
	// Absolute: the resolution hands the shell the base env, whose PATH is the
	// one being replaced and resolves nothing.
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep not installed")
	}
	dir := t.TempDir()
	spawns := filepath.Join(dir, "spawns")
	fake := filepath.Join(dir, "fakeshell")
	// The dump is printed in full and then the pty is held open — the shape a
	// prompt tool or agent an rc hands off to leaves behind. The end marker
	// ends the read with its reader still blocked on that pty.
	// Held by the shell process itself rather than by a job it backgrounds:
	// whether a background job keeps the slave open is the shell's and the
	// platform's business, and this is the same edge either way.
	script := "#!/bin/sh\n" +
		"echo x >> " + spawns + "\n" +
		"echo " + shellEnvSentinel + "\n" +
		"printf 'PATH=/late/install\\0'\n" +
		"echo " + shellEnvEnd + "\n" +
		"exec " + sleep + " 30\n"
	if err := testexec.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", fake)

	if _, err := ReresolveShellEnv([]string{"PATH=/orig"}); err != nil {
		t.Fatalf("first resolution: %v", err)
	}
	if _, err := ReresolveShellEnv([]string{"PATH=/orig"}); err == nil {
		t.Fatal("second resolution: want a refusal while the reader is parked")
	}

	if got := spawnCount(t, spawns); got != 1 {
		t.Fatalf("the shell ran %d times, want 1", got)
	}
}

// TestShellDumpParkedClearsWhenCollected: the refusal lasts exactly as long as
// the read does. Whatever holds the pty letting go is the only thing that ends
// one, and nothing reports it — so the next attempt is where it is noticed.
func TestShellDumpParkedClearsWhenCollected(t *testing.T) {
	t.Parallel()
	t.Cleanup(func() { noteParkedReader(nil) })
	collected := make(chan struct{})
	noteParkedReader(collected)

	if !shellDumpParked() {
		t.Fatal("shellDumpParked() = false while the reader is still parked")
	}
	close(collected)
	if shellDumpParked() {
		t.Fatal("shellDumpParked() = true after the reader was collected")
	}
	if shellDumpParked() {
		t.Fatal("shellDumpParked() = true on a second look, want the reader forgotten")
	}
}

func spawnCount(t *testing.T, path string) int {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read spawn log: %v", err)
	}
	return strings.Count(string(body), "x")
}

// TestResolveShellEnvKeepsValuesUnquoted pins the dump against coreutils'
// env, which since 9.x quotes a value it prints to a terminal
// (GDK_BACKEND='wayland,x11,*'), and the dump runs on a pty: read as is, the
// quotes went into every session's environment and broke D-Bus and GTK there.
// Measured with coreutils 9.12, where this failed before the fix.
func TestResolveShellEnvKeepsValuesUnquoted(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on PATH")
	}
	t.Setenv("SHELL", sh)
	const want = "LICH_TEST_SPECIAL=wayland,x11,*"
	got, err := ReresolveShellEnv([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), want})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, want) {
		t.Fatalf("resolved env lost %q: %q", want, slices.DeleteFunc(got, func(kv string) bool {
			return !strings.HasPrefix(kv, "LICH_TEST_SPECIAL=")
		}))
	}
}

// TestResolveShellEnvKeepsMultiLineValues pins the NUL-separated dump: read line
// by line, a value spanning newlines lost its tail, and a continuation line
// shaped like an assignment came back as a variable of its own (a PATH= line
// there would be pinned into lich itself by PinPath).
func TestResolveShellEnvKeepsMultiLineValues(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on PATH")
	}
	t.Setenv("SHELL", sh)
	const want = "LICH_TEST_CERT=-----BEGIN-----\nLICH_TEST_INJECTED=yes\r\n-----END-----"
	got, err := ReresolveShellEnv([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), want})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, want) {
		t.Errorf("resolved env lost the multi-line value: %q", slices.DeleteFunc(slices.Clone(got), func(kv string) bool {
			return !strings.HasPrefix(kv, "LICH_TEST_")
		}))
	}
	if slices.ContainsFunc(got, func(kv string) bool { return strings.HasPrefix(kv, "LICH_TEST_INJECTED=") }) {
		t.Errorf("a continuation line came back as a variable: %q", slices.DeleteFunc(slices.Clone(got), func(kv string) bool {
			return !strings.HasPrefix(kv, "LICH_TEST_")
		}))
	}
}
