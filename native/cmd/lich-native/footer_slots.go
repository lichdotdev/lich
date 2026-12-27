package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// footerInput is everything FooterBar reads about what is on screen: the
// active session, or with none the project's own checkout.
type footerInput struct {
	sessionID string // "" with no active session
	provider  string // the agent live in the PTY, else the session's kind
	path      string // the session's live cwd, else its checkout
	checkout  string // where the session was spawned, which a cd does not move
	sandboxed bool
	host      string // where the shell went that the backend cannot see into
	git       backend.DiffStats
	isGit     bool // path is a git checkout git answered for
	usage     sessionUsage
	hasUsage  bool
	handsOn   int64
	// handsOnErr is why the hands-on figure could not be read.
	handsOnErr error
	cost       bool    // the cost readout is turned on
	budget     float64 // the spend ceiling, 0 for none
	now        time.Time
	// delegates counts the sessions the active one opened, while it is in no
	// layout: in one, its pane header offers them instead.
	delegates int
	// placed is every extension surface of the dock and the panels, and
	// extItems their footer items with the text for the active checkout.
	placed   []placedSurface
	extItems []footerExtItem
}

// footerExtItem is a placed surface's footer item.
type footerExtItem struct {
	placedSurface
	id, text string
}

// extItem is the item with id, false for one no extension draws now.
func (in footerInput) extItem(id string) (footerExtItem, bool) {
	for _, it := range in.extItems {
		if it.id == id {
			return it, true
		}
	}
	return footerExtItem{}, false
}

// contextPath is the checkout the placed surfaces follow, as activeContext
// reads it.
func (in footerInput) contextPath() string {
	if in.sessionID != "" {
		return in.checkout
	}
	return in.path
}

// footerSlot is one item the strip draws, with what it shows; an item whose
// data is missing gets no slot, as FooterBar renders it null.
type footerSlot struct {
	ID   string
	Text string // checkout, path, model, clock
	// Hint is the tooltip of checkout, path and model.
	Hint string
	// Sync is checkout's commits to push and pull, "↑2 ↓1", "" when even.
	Sync    string
	Readout footerReadout // context, plan, cost, handsOn
	Plan    backend.QuotaPlan
	// Pane names the chat pane an item is drawn in when it is not the one the
	// footer follows: its widgets are its own and take no click.
	Pane string
}

// footerSlots is the side's items that have something to show, in order.
func footerSlots(ids []string, in footerInput) []footerSlot {
	var out []footerSlot
	for _, id := range ids {
		// With no session the start screen's line already names the checkout,
		// and nothing takes a file: the changes stand alone at its foot.
		if in.sessionID == "" && id != "changes" {
			continue
		}
		if s, ok := footerSlotOf(id, in); ok {
			out = append(out, s)
		}
	}
	return out
}

// inRepository is whether path is in a repository. isGit alone is not it: the
// status poll answers a plain folder too, with nothing in the answer.
func (in footerInput) inRepository() bool {
	return in.isGit && (in.git.Branch != "" || in.git.Head != "")
}

func footerSlotOf(id string, in footerInput) (footerSlot, bool) {
	s := footerSlot{ID: id}
	if _, ok := extensionItemKey(id); ok {
		it, ok := in.extItem(id)
		s.Text, s.Hint = it.text, it.label()
		return s, ok
	}
	switch id {
	case "attach":
		return s, true
	case "files":
		return s, in.path != ""
	case "changes":
		return s, in.isGit
	case "artifacts":
		return s, in.sessionID != ""
	case "checkout":
		s.Text = branchText(in.path, in.git.Branch)
		if in.git.Merging != "" {
			s.Text = i18n.T("git.merge.footer", i18n.Args{"branch": s.Text, "source": in.git.Merging})
		}
		s.Hint, s.Sync = s.Text, gitSyncText(in.git)
		return s, in.path != ""
	}
	return sessionSlot(s, in)
}

// gitSyncText is what a branch has to push and pull, each left out at zero.
func gitSyncText(git backend.DiffStats) string {
	var parts []string
	if git.Ahead > 0 {
		parts = append(parts, "↑"+strconv.Itoa(git.Ahead))
	}
	if git.Behind > 0 {
		parts = append(parts, "↓"+strconv.Itoa(git.Behind))
	}
	return strings.Join(parts, " ")
}

// sessionSlot is FooterSession: the readings of the active session's
// provider, each absent until the backend has reported it.
func sessionSlot(s footerSlot, in footerInput) (footerSlot, bool) {
	var ok bool
	switch s.ID {
	case "model":
		if !in.hasUsage || in.provider == "" {
			return s, false
		}
		s.Text, s.Hint, ok = sessionModelText(in.usage)
	case "context":
		if !in.hasUsage {
			return s, false
		}
		s.Readout, ok = contextReadout(in.usage)
	case "cost":
		if !in.cost || !in.hasUsage {
			return s, false
		}
		s.Readout, ok = costReadout(in.usage, in.budget)
	case "handsOn":
		if in.sessionID == "" {
			return s, false
		}
		s.Readout, ok = handsOnReadout(in.handsOn, in.handsOnErr)
	}
	return s, ok
}

// branchText is FooterCheckout's branch display: the branch, else the
// folder's name, else the whole path.
func branchText(path, branch string) string {
	if branch != "" {
		return branch
	}
	if name := baseName(path); name != "" {
		return name
	}
	return displayPath(path)
}
