package browser

import (
	"context"
	"sync"
	"time"
)

// quietFor and quietMax are chrome-devtools-mcp's stableDomFor and
// stableDomTimeout (src/utils/WaitForHelper.ts): an action's page answer
// waits for the document to go quietFor without a change, and a page that
// never stops changing answers at quietMax.
const (
	quietFor = 100 * time.Millisecond
	quietMax = 3 * time.Second
)

// settlePoll is how often a settle looks at the page again.
const settlePoll = 40 * time.Millisecond

// Reading the clock must give up promptly if the page is busy or held.
const actionClockWait = 500 * time.Millisecond

type browserTime struct {
	wall  time.Time
	ticks time.Duration
}

// Using the browser's ticks on both sides keeps system clock changes out of the comparison.
func (at browserTime) before(other browserTime) bool {
	if at.ticks != 0 && other.ticks != 0 {
		return at.ticks < other.ticks
	}
	return at.wall.Before(other.wall)
}

// fetches are a tab's fetch and XHR requests in flight, by when they began.
type fetches struct {
	mu sync.Mutex
	at map[string]browserTime
}

// begin keeps the first time of a request: a redirect sends it again.
func (f *fetches) begin(id string, at browserTime) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.at == nil {
		f.at = map[string]browserTime{}
	}
	if _, ok := f.at[id]; !ok {
		f.at[id] = at
	}
}

// clear forgets every request: the tab they were of left the front.
func (f *fetches) clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.at)
}

func (f *fetches) end(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.at, id)
}

// since says whether one that began at or after t is still in flight. One
// from before, a long poll, never holds an action that did not start it.
func (f *fetches) since(start browserTime) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, at := range f.at {
		if !at.before(start) {
			return true
		}
	}
	return false
}

// quietScript resolves true once the document has gone quiet ms without a
// mutation, or false at max ms.
const quietScript = `((quiet, max) => new Promise(done => {
  let t, m;
  const end = (ok) => { o.disconnect(); clearTimeout(t); clearTimeout(m); done(ok); };
  const o = new MutationObserver(() => { clearTimeout(t); t = setTimeout(end, quiet, true); });
  o.observe(document, {subtree: true, childList: true, attributes: true, characterData: true});
  t = setTimeout(end, quiet, true);
  m = setTimeout(end, max, false);
}))(%d, %d)`

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
