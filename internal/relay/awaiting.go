package relay

import (
	"slices"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

type AwaitingEvent = api.SessionAwaiting

// awaiting counts, per caller, the waits it is blocked in on each target. A
// caller can block in several at once (parallel tool calls), so a target
// stays awaited until the last of them lets go.
type awaiting struct {
	// mu also covers the emit, so two changes to one caller reach the window
	// in the order they happened and the last event is the true set.
	mu sync.Mutex
	on map[string]map[string]int
}

// beginAwait marks fromID blocked on targets, and announces it.
func (s *Service) beginAwait(fromID string, targets []string) {
	s.moveAwait(fromID, targets, 1)
}

// endAwait drops what beginAwait marked, and announces what is left.
func (s *Service) endAwait(fromID string, targets []string) {
	s.moveAwait(fromID, targets, -1)
}

func (s *Service) moveAwait(fromID string, targets []string, by int) {
	if fromID == "" || len(targets) == 0 {
		return
	}
	a := &s.awaiting
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.on == nil {
		a.on = make(map[string]map[string]int)
	}
	held := a.on[fromID]
	if held == nil {
		held = make(map[string]int)
		a.on[fromID] = held
	}
	for _, t := range targets {
		if held[t] += by; held[t] <= 0 {
			delete(held, t)
		}
	}
	on := make([]string, 0, len(held))
	for t := range held {
		on = append(on, t)
	}
	if len(held) == 0 {
		delete(a.on, fromID)
	}
	slices.Sort(on)
	if s.events != nil {
		events.Send(s.events.Emit, api.SessionAwaitingEvent, AwaitingEvent{ID: fromID, On: on})
	}
}

// openTargetsLocked is the sessions still owing fromID an answer a collect
// can drain, the ones a Collect blocks on, sorted. Called under s.mu.
func (s *Service) openTargetsLocked(fromID string) []string {
	var ids []string
	for _, t := range s.tickets {
		if t.fromID == fromID && !t.private && t.targetID != "" && !slices.Contains(ids, t.targetID) {
			ids = append(ids, t.targetID)
		}
	}
	slices.Sort(ids)
	return ids
}
