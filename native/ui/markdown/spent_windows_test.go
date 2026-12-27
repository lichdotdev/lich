package markdown

import "time"

// renderCost is what render costs the frame that calls it, as the fastest of a
// few runs on the wall clock: a Windows thread's CPU time ticks at 15.6 ms, as
// coarse as the budget, and a shared runner preempting a run only ever adds to
// it (measured 2026-12-27 on a full machine: 7 ms of CPU, 96 ms on the clock).
func renderCost(render func()) time.Duration {
	fastest := time.Duration(1<<63 - 1)
	for range 5 {
		start := time.Now()
		render()
		fastest = min(fastest, time.Since(start))
	}
	return fastest
}
