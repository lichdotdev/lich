package terminal

import (
	"math"
	"regexp"
	"sync"

	"github.com/lichdotdev/lich/internal/quota"
)

// ChatUsage is what a Claude Code chat's stream-json says about its own
// conversation: the context window its model runs with, the conversation's
// whole cost so far, and the account's rate limits. Window and CostUSD belong
// to Conversation and are applied to no other; a report without one carries
// rate limits alone. Zero and nil mean not said. Model is the one Window was
// measured on, named by a terminal session's hooks alone (setWindow): a chat's
// window is already picked for the model it runs. Context is the percent the CLI
// shows, which Antigravity's statusLine alone reports.
type ChatUsage struct {
	Conversation string
	Model        string
	Window       int
	Context      *reportedContext
	CostUSD      *float64
	RateLimits   []quota.ReportedLimit
}

// reportedContext is a context percent the CLI measured: on Tokens, the input of
// the conversation's newest answer, and over Limit, where it compacts by itself.
// Total is what the CLI counts against Limit, more than the answer's input.
type reportedContext struct {
	Percent float64 `json:"percent"`
	Tokens  int     `json:"tokens"`
	Total   int     `json:"total"`
	Limit   int     `json:"limit"`
}

// ReportChatUsage keeps a chat's figures for the footer's readout, passes its
// rate limits on to the plan gauge and pushes the readout again.
func (s *Service) ReportChatUsage(id string, u ChatUsage) {
	if u.Conversation != "" {
		s.usageReports.set(id, u)
	}
	s.rateLimitsMu.Lock()
	fn := s.rateLimitReports
	s.rateLimitsMu.Unlock()
	if fn != nil && len(u.RateLimits) > 0 {
		fn(id, u.RateLimits)
	}
	go s.emitUsage(id)
}

// usageReports is the latest report of each session. A session keeps one: a
// report carries the conversation's whole figures, never a delta.
type usageReports struct {
	mu   sync.Mutex
	byID map[string]ChatUsage
}

func (u *usageReports) set(id string, r ChatUsage) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.byID == nil {
		u.byID = map[string]ChatUsage{}
	}
	u.byID[id] = r
}

// setWindow keeps the window a session's hooks measured for model. The cost a
// chat reported for the same conversation stays: the hooks say nothing of it.
func (u *usageReports) setWindow(id, conversation, model string, window int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := ChatUsage{Conversation: conversation, Model: model, Window: window}
	if last := u.byID[id]; last.Conversation == conversation {
		r.CostUSD = last.CostUSD
	}
	if u.byID == nil {
		u.byID = map[string]ChatUsage{}
	}
	u.byID[id] = r
}

// of is session id's latest report, if it is about conversation.
func (u *usageReports) of(id, conversation string) (ChatUsage, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	r, ok := u.byID[id]
	return r, ok && r.Conversation == conversation
}

func (u *usageReports) forget(id string) {
	u.mu.Lock()
	delete(u.byID, id)
	u.mu.Unlock()
}

// SetRateLimitReports wires where the rate limits a session reports go: the
// plan gauge's reader. Startup wiring, called once before any session reports.
func (s *Service) SetRateLimitReports(fn func(sessionID string, limits []quota.ReportedLimit)) {
	s.rateLimitsMu.Lock()
	s.rateLimitReports = fn
	s.rateLimitsMu.Unlock()
}

// modelVariant matches what names one Claude model two ways: the release date a
// transcript may pin ("claude-haiku-4-5-20251001") and the mark a hook may leave
// on a 1M variant ("claude-sonnet-4-6[1m]").
var modelVariant = regexp.MustCompile(`(-\d{8})?(\[\w+\])?$`)

func sameModel(a, b string) bool {
	return modelVariant.ReplaceAllString(a, "") == modelVariant.ReplaceAllString(b, "")
}

// reportedContextUsage reads what the transcript says about a conversation's
// context against the window its CLI reported, which no Claude transcript
// records. The tokens stay the transcript's, which moves mid-turn. A window
// measured on another model than the transcript's last line names is left out,
// and so is one the tokens no longer fit: it was measured before a switch to a
// larger variant of the same model. A report with a Context keeps its window
// there: its CLI posts again on every model switch, so tokens past it are a
// conversation over a smaller model's limit. One whose limit is below the window
// also gives the tokens, which are then the CLI's total.
func reportedContextUsage(u contextUsage, r ChatUsage) contextUsage {
	outgrown := r.Context == nil && u.tokens > r.Window
	if r.Window <= 0 || outgrown || r.Model != "" && !sameModel(r.Model, u.model) {
		return u
	}
	u.window = r.Window
	u.percent = min(u.tokens*100/u.window, 100)
	if r.Context != nil && r.Context.Limit > 0 && !u.compacted {
		u.percent = r.Context.percentOf(u.tokens)
		if r.Context.Limit < r.Window {
			u.compactsAt = r.Context.Limit
			u.tokens = r.Context.countOf(u.tokens)
		}
	}
	return u
}

// countOf is the count percentOf is the percent of: the CLI's total, or tokens
// while the transcript is an answer ahead of it.
func (c reportedContext) countOf(tokens int) int {
	if tokens != c.Tokens || c.Total <= 0 {
		return tokens
	}
	return c.Total
}

// percentOf is the percent the CLI shows for a conversation whose newest answer
// read tokens, rounded as it rounds. The transcript gets an answer some 300 ms
// before the CLI reports it, and until then the tokens are read against the
// limit, so the readout neither holds the last answer's percent nor falls back
// to the whole window's.
func (c reportedContext) percentOf(tokens int) int {
	percent := c.Percent
	if tokens != c.Tokens {
		percent = float64(tokens) * 100 / float64(c.Limit)
	}
	return min(int(math.Round(percent)), 100)
}
