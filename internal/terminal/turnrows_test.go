package terminal

import (
	"slices"
	"sync"
	"testing"
)

// turnStore is hookStore that records every turn mark written, in order.
type turnStore struct {
	hookStore
	mu    sync.Mutex
	marks []bool
}

func (s *turnStore) MarkTurn(_ string, open bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.marks = append(s.marks, open)
	return false, nil
}

// A session's row says its turn is open from the first busy to the report
// that ends it, written once each way. A CLI killed under its turn and a
// chat whose process died leave it open: the next start reads that as cut.
func TestATurnsRowFollowsItsReports(t *testing.T) {
	t.Parallel()
	report := func(state string) func(*Service) {
		return func(s *Service) { s.ReportChatState("s1", state, "", "") }
	}
	busy, done := report(statusBusy), report(statusDone)
	for name, tc := range map[string]struct {
		steps []func(*Service)
		want  []bool
	}{
		"a turn that ends":              {[]func(*Service){busy, busy, busy, done}, []bool{true, false}},
		"blocked on the person":         {[]func(*Service){busy, report(statusWaiting)}, []bool{true}},
		"a done with no turn":           {[]func(*Service){done}, nil},
		"the person interrupts":         {[]func(*Service){busy, func(s *Service) { s.noteInterrupt("s1") }}, []bool{true, false}},
		"the person closes the card":    {[]func(*Service){busy, func(s *Service) { _ = s.endProcess("s1", "") }}, []bool{true, false}},
		"the CLI is killed":             {[]func(*Service){busy, report(statusIdle)}, []bool{true}},
		"the chat's process dies":       {[]func(*Service){busy, func(s *Service) { s.ReportChatCut("s1") }}, []bool{true}},
		"a turn after the process died": {[]func(*Service){busy, func(s *Service) { s.ReportChatCut("s1") }, busy, done}, []bool{true, false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hub, _ := newProbeHub(t)
			rows := &turnStore{}
			svc := New(rows, nil, hub)
			for _, step := range tc.steps {
				step(svc)
			}
			rows.mu.Lock()
			defer rows.mu.Unlock()
			if !slices.Equal(rows.marks, tc.want) {
				t.Errorf("marks written = %v, want %v", rows.marks, tc.want)
			}
		})
	}
}
