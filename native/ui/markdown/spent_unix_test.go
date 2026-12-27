//go:build unix

package markdown

import (
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// renderCost is what render costs the frame that calls it.
func renderCost(render func()) time.Duration {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	start := spent()
	render()
	return spent() - start
}

// spent is the CPU time the calling thread has used, so a caller locked to
// its thread counts its own work and the GC assists it pays. The process's
// time also counted the GC's mark workers on the other cores, up to twice the
// render's own time (measured 2026-12-01), and a loaded runner's other tests;
// neither is on the frame's path.
func spent() time.Duration {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &ts); err != nil {
		panic(err)
	}
	return time.Duration(ts.Nano())
}
