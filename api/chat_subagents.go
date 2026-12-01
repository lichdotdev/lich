package api

// A chat session's native subagents: the ones its agent runs inside its own
// process rather than as a lich session (docs/hooks/subagent-cards.md, Types
// kept native). They can outlive the turn that started them.

var (
	// ChatSubagents is a chat session's native subagents, running and ended,
	// in the order they started. A provider that reports none has none.
	ChatSubagents = define[SessionIDOptions, []ChatSubagent]("chat.Subagents")

	// ChatSubagentsEvent carries a chat session's native subagents whole, each
	// time one starts or ends.
	ChatSubagentsEvent = defineEvent[ChatSubagentsUpdate]("chat-subagents")
)

// The states of a native subagent.
const (
	SubagentRunning   = "running"
	SubagentCompleted = "completed"
	SubagentFailed    = "failed"
	SubagentStopped   = "stopped"
)

// ChatSubagent is one native subagent. Type is the subagent type the call
// named, Description the call's short words for the task; Started and Ended
// are in unix milliseconds, Ended 0 while it runs.
type ChatSubagent struct {
	ID          string `json:"id"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
	State       string `json:"state"`
	Started     int64  `json:"started"`
	Ended       int64  `json:"ended,omitempty"`
}

// ChatSubagentsUpdate is the payload of ChatSubagentsEvent.
type ChatSubagentsUpdate struct {
	SessionID string         `json:"sessionId"`
	Subagents []ChatSubagent `json:"subagents"`
}
