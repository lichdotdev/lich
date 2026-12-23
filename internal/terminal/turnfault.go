package terminal

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/lichdotdev/lich/internal/providers"
)

// TurnFault is how a session's last turn failed, the zero one for a turn that
// did not. A provider reports the end of a failed turn as it does any other
// (docs/hooks/session-state.md), so this is read off its chat or transcript.
type TurnFault struct {
	Failed bool
	// Reason is the failure in the provider's words, "" where it gave none.
	Reason string
	// Login is a turn refused for want of a login.
	Login bool
	// ResetsAt is when the usage limit that ended the turn lifts, in unix
	// seconds, 0 for another failure or a limit that names no reset.
	ResetsAt int64
	// Cut is a turn whose chat process ended under it, lich quitting included:
	// neither finished nor failed.
	Cut bool
}

const (
	claudeAuthError  = "authentication_failed"
	claudeLimitError = "rate_limit"
)

// TurnFault is how session id's last turn failed. settled is false while the
// transcript does not hold that turn's end yet: Claude Code writes it after
// its hook ran (turnEndFlushLag), and a caller that needs the answer asks again.
//
// A chat's driver knows every failure. In a terminal only Claude Code and Codex
// record one in a shape lich reads (docs/ceilings.md).
func (s *Service) TurnFault(id string) (fault TurnFault, settled bool) {
	sink := s.chatSink(id)
	if sink != nil {
		fault = sink.TurnFault(id)
		if !fault.Failed || fault.Cut {
			return fault, true
		}
	}
	src, ok := s.transcriptSource(id)
	if !ok {
		return fault, true
	}
	recorded, settled := recordedFault(src)
	if sink == nil {
		return recorded, settled
	}
	fault.ResetsAt = recorded.ResetsAt
	return fault, settled
}

func recordedFault(src usageSource) (fault TurnFault, settled bool) {
	switch src.kind {
	case providers.Claude:
		tail, ok := readTail(src.path, usageTailBytes)
		if !ok {
			return TurnFault{}, true
		}
		return claudeFault(tail)
	case providers.Codex:
		limit, ok := scanCodexUsageLimit(src.path)
		if !ok {
			return TurnFault{}, true
		}
		return TurnFault{Failed: true, ResetsAt: limit.resetsAt}, true
	}
	return TurnFault{}, true
}

// claudeFault reads how the last turn of a Claude transcript tail failed. An
// API error ends a turn on an assistant line of Claude Code's own, its error
// named beside the message (measured on 2.1.293 and 2.1.334); a finished turn
// ends on what the agent said. Anything else newest, the prompt or a tool's
// result, is a turn whose last line is still to come.
func claudeFault(tail []byte) (fault TurnFault, settled bool) {
	for _, line := range slices.Backward(bytes.Split(tail, []byte("\n"))) {
		var entry struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			IsMeta      bool   `json:"isMeta"`
			Error       string `json:"error"`
			QuotaLimits struct {
				ResetsAt int64 `json:"resetsAt"`
			} `json:"quotaLimits"`
		}
		if json.Unmarshal(bytes.TrimSpace(line), &entry) != nil || entry.IsSidechain || entry.IsMeta {
			continue
		}
		switch entry.Type {
		case roleUser:
			return TurnFault{}, false
		case roleAssistant:
			said, spoke := claudeTurn(line)
			if entry.Error == "" {
				return TurnFault{}, spoke
			}
			fault := TurnFault{Failed: true, Reason: said.text, Login: entry.Error == claudeAuthError}
			if entry.Error == claudeLimitError {
				fault.ResetsAt = entry.QuotaLimits.ResetsAt
			}
			return fault, true
		}
	}
	return TurnFault{}, false
}
