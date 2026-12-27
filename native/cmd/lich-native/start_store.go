package main

import (
	"slices"
	"strings"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A project with no session shows the composer before one exists: nothing of
// it reaches the backend until Send, which opens the session and sends the
// message. What is picked and typed there is kept per project, its composer a
// chatPane under startKey, which no session has.

// startKeyMark leads the id of a project's composer on its own backend.
const startKeyMark = "start:"

func startKey(projectID string) string {
	return backend.Key(backend.ServerOf(projectID), startKeyMark+backend.IDOf(projectID))
}

func isStartKey(id string) bool { return strings.HasPrefix(backend.IDOf(id), startKeyMark) }

// startFacts is what the backend says of the session a project would open
// with one agent.
type startFacts struct {
	view           string
	model, effort  string
	models, levels []api.ChatChoice
	recent         []api.ChatRecentConversation
}

// startDraft is one project's start screen between visits.
type startDraft struct {
	// kind, model and effort are what was picked, "" for the default.
	kind, model, effort string
	// sessions is how many the project had when last looked at.
	sessions int
	// asked is the agent facts were read for, "" to read them again, and
	// drawn whether the last frame drew the screen.
	asked string
	drawn bool

	// mu guards what a birth and a read answer off the frame.
	mu sync.Mutex
	// born is the id of the session being opened, "" with none.
	born string
	// failed is the message of a birth the backend refused, for the box to
	// take back, and reason why the last one taken back was, kept until the
	// next Send.
	failed *startFailure
	// taken is a birth that took the picks, for the screen to drop them.
	taken    bool
	reason   string
	facts    startFacts
	factsFor string
	resuming bool
}

func (d *startDraft) birth() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.born
}

// read is the facts read for kind, false while there is none.
func (d *startDraft) read(kind string) (startFacts, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.facts, d.factsFor == kind
}

// startScreen is the window's state of the start screens.
type startScreen struct {
	// mark is where the canvas paints the logo and calms down.
	mark   chatStart
	drafts map[string]*startDraft
	// pasted is the folder of images pasted before a session exists.
	pasted struct {
		sync.Mutex
		dir string
	}
	agent                       ui.MenuState
	install, setUp, open, shell ui.Clickable
}

func (s *startScreen) draft(projectID string) *startDraft {
	d := s.drafts[projectID]
	if d == nil {
		if s.drafts == nil {
			s.drafts = map[string]*startDraft{}
		}
		d = &startDraft{}
		s.drafts[projectID] = d
	}
	return d
}

// frame is the start of a window frame. A screen the last one did not draw
// reads its facts again when it comes back: a setting or a session closed
// since would leave them old.
func (s *startScreen) frame() {
	for _, d := range s.drafts {
		if !d.drawn {
			d.asked = ""
		}
		d.drawn = false
	}
}

// readStartFacts reads, off the frame, what d draws for kind in project p.
// What it cannot read stays at its default.
func (u *window) readStartFacts(d *startDraft, projectID, kind string) {
	if d.asked == kind {
		return
	}
	d.asked = kind
	book := u.model.providersOn(backend.ServerOf(projectID))
	profile := book.projectProfile(kind, projectID).shown
	if profile == personalProfile {
		profile = ""
	}
	go func() {
		c := u.client.For(projectID)
		get := func(key, scope string) string {
			v, err := c.GetSetting(u.ctx, key, scope)
			u.logErr("start screen", err)
			return v
		}
		preferred := func(category string) string {
			key := providerPrefKey(kind, category)
			if v := get(key, projectID); v != "" {
				return v
			}
			if profile != "" {
				key += "@" + profile
			}
			return get(key, "")
		}
		f := startFacts{
			view:   sessionViewOf(get(sessionViewKey, "")),
			model:  preferred(api.OptionModel),
			effort: preferred(api.OptionEffort),
			models: chatPrefChoices(get(providerChoicesKey(kind, api.OptionModel), "")),
			levels: chatPrefChoices(get(providerChoicesKey(kind, api.OptionEffort), "")),
		}
		// An older server refuses the call, and its screen lists nothing.
		if recent, err := c.ChatRecentFor(u.ctx, projectID, kind); err == nil {
			for _, r := range recent {
				if r.SessionID != "" {
					r.SessionID = backend.Key(backend.ServerOf(projectID), r.SessionID)
					f.recent = append(f.recent, r)
				}
			}
		}
		d.mu.Lock()
		d.facts, d.factsFor, d.resuming = f, kind, false
		d.mu.Unlock()
		u.model.invalidate()
	}()
}

// picks are the model and effort the composer offers over what the agent's
// last chat listed: the person's pick, else the preference.
func (d *startDraft) picks(f startFacts) chatPicks {
	option := func(category, picked, preferred string, choices []api.ChatChoice) *backend.ChatOption {
		if len(choices) == 0 {
			return nil
		}
		current := picked
		if current == "" && slices.ContainsFunc(choices, func(c api.ChatChoice) bool { return c.ID == preferred }) {
			current = preferred
		}
		return &backend.ChatOption{ID: category, Category: category, Current: current, Choices: choices}
	}
	return chatPicks{
		model:  option(api.OptionModel, d.model, f.model, f.models),
		effort: option(api.OptionEffort, d.effort, f.effort, f.levels),
	}
}

// launchKind is the agent d's session would run: the one picked while a launch
// menu still offers it, else the default.
func (u *window) launchKind(d *startDraft, projectID string) string {
	if d.kind != "" && slices.ContainsFunc(u.model.providersOn(backend.ServerOf(projectID)).launchProviders(), func(p launchProvider) bool { return p.id == d.kind }) {
		return d.kind
	}
	return u.model.sessionKindIn(projectID)
}

// pathAttachments are dropped paths as cards, resolved once a session exists.
func pathAttachments(paths []string) []backend.Attachment {
	files := make([]backend.Attachment, len(paths))
	for i, p := range paths {
		files[i] = backend.Attachment{Path: p}
	}
	return files
}
