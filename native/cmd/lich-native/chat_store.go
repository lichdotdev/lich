package main

import (
	"context"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// chatStore is every chat session's conversation as ChatHistory and the chat
// events left it, and the providers that can be drawn as a chat. switching is
// the window's own half: a view switch it asked for and has not heard land.
type chatStore struct {
	mu    sync.Mutex
	kinds []string
	items map[string][]backend.ChatItem
	// lent are the sessions whose items of handed out since they were last
	// copied.
	lent      map[string]bool
	running   map[string]bool
	ends      map[string]map[int]api.ChatTurn
	options   map[string][]backend.ChatOption
	commands  map[string][]backend.ChatCommand
	shells    map[string][]backend.ChatShell
	workflows map[string][]backend.ChatWorkflow
	subagents map[string][]backend.ChatSubagent
	switching map[string]string
	// queue is each session's messages written while its turn ran, sent
	// together once it ends (chatQueue).
	queue map[string][]chatMessage
	// held is each session's message waiting to go (chatHold), or gone and
	// not yet heard back.
	held map[string]*chatHeld
	// suggestion is each session's likely next message, drawn in its idle
	// box (chat_suggest.go).
	suggestion map[string]string
	// withdrawn is each session's message its stopped turn handed back, for
	// its box to take on the next frame that draws it.
	withdrawn map[string]chatMessage
	// loading is each session whose history is being read off the event
	// loop, with the items heard meanwhile, laid on top once it lands.
	loading map[string][]api.ChatItemUpdate
	// failed is each session whose last history read failed. The screen asks
	// for its chat every frame, so only a change to the session asks again
	// (retry), or a chat whose agent cannot start is read ten times a second.
	failed map[string]bool

	// rewindKinds is the providers whose chat goes back to an earlier
	// message, by server id, "" for the window's own backend.
	rewindKinds map[string][]string
	// rewindNotes is what each session's last Edit from here left undone,
	// the last row of its conversation until a turn starts.
	rewindNotes map[string]string

	// serverKinds is each server's kinds, by id, as kinds is the window's own
	// backend's.
	serverKinds map[string][]string
}

func (s *chatStore) loadKinds(ctx context.Context, client *backend.Client) error {
	kinds, err := client.ChatKinds(ctx)
	if err != nil {
		return err
	}
	s.setKinds(client.Server(), kinds)
	rewinds, err := client.ChatRewindKinds(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rewindKinds == nil {
		s.rewindKinds = map[string][]string{}
	}
	s.rewindKinds[client.Server()] = rewinds
	return nil
}

func (s *chatStore) setKinds(server string, kinds []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if server == "" {
		s.kinds = kinds
		return
	}
	if s.serverKinds == nil {
		s.serverKinds = map[string][]string{}
	}
	s.serverKinds[server] = kinds
}

// offers reports whether session, of provider kind, can be drawn as a chat:
// its backend lists the kind. A plain terminal never is, whatever the backend
// lists.
func (s *chatStore) offers(session, kind string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	kinds := s.kinds
	if server := backend.ServerOf(session); server != "" {
		kinds = s.serverKinds[server]
	}
	return kind != "shell" && slices.Contains(kinds, kind)
}

// forgetKinds drops server's providers.
func (s *chatStore) forgetKinds(server string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.serverKinds, server)
	delete(s.rewindKinds, server)
	for id := range s.failed {
		if backend.ServerOf(id) == server {
			delete(s.failed, id)
		}
	}
}

// history takes session id's conversation whole: what was heard before it is
// older and goes, and what was heard while beginLoad's read ran lands on top,
// each item's last update being at least as new as the read.
func (s *chatStore) history(id string, items []backend.ChatItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = map[string][]backend.ChatItem{}
	}
	s.items[id] = slices.Clone(items)
	for i := range s.items[id] {
		s.items[id][i] = withoutQuietMarker(s.items[id][i])
	}
	for _, u := range s.loading[id] {
		s.put(u)
	}
	delete(s.loading, id)
	delete(s.failed, id)
	s.forgetSent(id)
	delete(s.suggestion, id)
	// The turns' numbers are the conversation's own, and a history read back
	// may number them anew: an end kept from before would close another turn.
	delete(s.ends, id)
	if s.rewindNotes[id] != "" {
		s.putRewindNote(id)
	}
}

// apply replaces the item with the update's id, or appends it.
func (s *chatStore) apply(u api.ChatItemUpdate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = map[string][]backend.ChatItem{}
	}
	s.heard(u.SessionID, u.Item)
	if pending, ok := s.loading[u.SessionID]; ok {
		s.loading[u.SessionID] = append(pending, u)
		return
	}
	s.put(u)
}

// withoutQuietMarker is an agent's text without the last line that ends a
// routine run quietly (api.QuietMarker): it is a word to lich, which reads it
// off the turn's end, not something the person reads.
func withoutQuietMarker(it backend.ChatItem) backend.ChatItem {
	if it.Kind != api.ItemAgent {
		return it
	}
	body := strings.TrimRight(it.Text, " \t\r\n")
	i := strings.LastIndexByte(body, '\n')
	if strings.TrimSpace(body[i+1:]) != api.QuietMarker {
		return it
	}
	it.Text = strings.TrimRight(body[:max(i, 0)], " \t\r\n")
	return it
}

// put replaces the item with the update's id, or appends it. s.mu is held.
func (s *chatStore) put(u api.ChatItemUpdate) {
	u.Item = withoutQuietMarker(u.Item)
	list := s.items[u.SessionID]
	// From the end: what changes is nearly always the item being written.
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].ID != u.Item.ID {
			continue
		}
		if s.lent[u.SessionID] {
			list = slices.Clone(list)
			s.items[u.SessionID] = list
			delete(s.lent, u.SessionID)
		}
		list[i] = u.Item
		return
	}
	s.items[u.SessionID] = append(list, u.Item)
}

// beginLoad claims the read of session id's history, false when the store
// holds it, a read runs already, or the last one failed.
func (s *chatStore) beginLoad(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[id]; ok || s.failed[id] {
		return false
	}
	if _, ok := s.loading[id]; ok {
		return false
	}
	if s.loading == nil {
		s.loading = map[string][]api.ChatItemUpdate{}
	}
	s.loading[id] = nil
	return true
}

// failLoad gives up session id's read until retry.
func (s *chatStore) failLoad(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.loading, id)
	if s.failed == nil {
		s.failed = map[string]bool{}
	}
	s.failed[id] = true
}

// retry lets session id's failed read be asked again.
func (s *chatStore) retry(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failed, id)
}

func (s *chatStore) turn(t api.ChatTurn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == nil {
		s.running = map[string]bool{}
	}
	s.running[t.SessionID] = t.Running
	if t.Running {
		if s.rewindNotes[t.SessionID] != "" {
			delete(s.rewindNotes, t.SessionID)
			s.putRewindNote(t.SessionID)
		}
		return
	}
	s.forgetSent(t.SessionID)
	if t.Withdrawn != nil {
		s.withdraw(t.SessionID, *t.Withdrawn)
		return
	}
	// The event does not name its turn: it is the last one the conversation
	// holds, whose items were all heard before the end.
	list := s.items[t.SessionID]
	if len(list) == 0 {
		return
	}
	if s.ends == nil {
		s.ends = map[string]map[int]api.ChatTurn{}
	}
	if s.ends[t.SessionID] == nil {
		s.ends[t.SessionID] = map[int]api.ChatTurn{}
	}
	s.ends[t.SessionID][list[len(list)-1].Turn] = t
}

// resync takes the turns the backend says run as the running ones among the
// sessions owned names, a window that missed an end or a start having
// nothing else to learn it from. s.running of the others stays.
func (s *chatStore) resync(running []string, owned func(id string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.running {
		if owned(id) {
			delete(s.running, id)
		}
	}
	for _, id := range running {
		if s.running == nil {
			s.running = map[string]bool{}
		}
		s.running[id] = true
	}
}

// withdraw takes item out of session id's conversation and keeps it for the
// box. s.mu is held.
func (s *chatStore) withdraw(id string, item backend.ChatItem) {
	s.items[id] = slices.DeleteFunc(slices.Clone(s.items[id]), func(it backend.ChatItem) bool { return it.ID == item.ID })
	delete(s.lent, id)
	if s.withdrawn == nil {
		s.withdrawn = map[string]chatMessage{}
	}
	m := chatMessage{text: item.Text}
	for _, path := range item.Files {
		m.files = append(m.files, backend.Attachment{Path: path})
	}
	s.withdrawn[id] = m
}

// takeWithdrawn is session id's message handed back, now taken.
func (s *chatStore) takeWithdrawn(id string) (chatMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.withdrawn[id]
	delete(s.withdrawn, id)
	return m, ok
}

// endOf is how session id's turn ended, as the event said it, false for a turn
// read back with the history, whose end nobody reported to this window.
func (s *chatStore) endOf(id string, turn int) (api.ChatTurn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.ends[id][turn]
	return t, ok
}

// setOptions takes session id's options whole, as ChatOptions or the options
// event left them.
func (s *chatStore) setOptions(id string, options []backend.ChatOption) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.options == nil {
		s.options = map[string][]backend.ChatOption{}
	}
	s.options[id] = slices.Clone(options)
}

// setCommands takes session id's commands whole, as ChatCommands or the
// commands event left them.
func (s *chatStore) setCommands(id string, commands []backend.ChatCommand) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.commands == nil {
		s.commands = map[string][]backend.ChatCommand{}
	}
	s.commands[id] = slices.Clone(commands)
}

// setShells takes session id's background shells whole, as ChatShells or
// the shells event left them.
func (s *chatStore) setShells(id string, shells []backend.ChatShell) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shells == nil {
		s.shells = map[string][]backend.ChatShell{}
	}
	s.shells[id] = slices.Clone(shells)
}

// shellsOf is session id's background shells, in the order they started.
func (s *chatStore) shellsOf(id string) []backend.ChatShell {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shells[id]
}

// setWorkflows takes session id's workflows whole, as ChatWorkflows or the
// workflows event left them.
func (s *chatStore) setWorkflows(id string, workflows []backend.ChatWorkflow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workflows == nil {
		s.workflows = map[string][]backend.ChatWorkflow{}
	}
	s.workflows[id] = slices.Clone(workflows)
}

// workflowsOf is session id's workflows, in the order they started.
func (s *chatStore) workflowsOf(id string) []backend.ChatWorkflow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workflows[id]
}

// setSubagents takes session id's native subagents whole, as ChatSubagents or
// the subagents event left them.
func (s *chatStore) setSubagents(id string, subagents []backend.ChatSubagent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subagents == nil {
		s.subagents = map[string][]backend.ChatSubagent{}
	}
	s.subagents[id] = slices.Clone(subagents)
}

// subagentsOf is session id's native subagents, in the order they started.
func (s *chatStore) subagentsOf(id string) []backend.ChatSubagent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subagents[id]
}

// commandsOf is what session id's provider takes typed at its prompt.
func (s *chatStore) commandsOf(id string) []backend.ChatCommand {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commands[id]
}

// optionOf is the option of session id in category that offers a choice,
// false when its provider offers none.
func (s *chatStore) optionOf(id, category string) (backend.ChatOption, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.options[id], func(o backend.ChatOption) bool { return o.Category == category && len(o.Choices) > 0 })
	if i < 0 {
		return backend.ChatOption{}, false
	}
	return s.options[id][i], true
}

// holds reports whether session id's conversation was read or heard.
func (s *chatStore) holds(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.items[id]
	return ok
}

// of is session id's conversation, never written to once handed out: put
// replaces an item in a copy, so the same slice back is the same content
// (sameItems), and what is worked out from it can be kept.
func (s *chatStore) of(id string) []backend.ChatItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lent == nil {
		s.lent = map[string]bool{}
	}
	s.lent[id] = true
	return s.withHeld(id, slices.Clip(s.items[id]))
}

// sameItems is whether a and b are one slice of's answers share.
func sameItems(a, b []backend.ChatItem) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// isRunning is whether session id's turn runs, a message waiting to go
// counting as its start.
func (s *chatStore) isRunning(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[id] || s.held[id] != nil
}

// beginSwitch marks a switch of session id to view asked for, false when
// one already is.
func (s *chatStore) beginSwitch(id, view string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.switching[id] != "" {
		return false
	}
	if s.switching == nil {
		s.switching = map[string]string{}
	}
	s.switching[id] = view
	return true
}

// switchingTo is the view session id's switch in flight goes to, "" for none.
func (s *chatStore) switchingTo(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.switching[id]
}

func (s *chatStore) isSwitching(id string) bool { return s.switchingTo(id) != "" }

// switched ends session id's switch, landed or refused. The process it moved
// from is gone, and its turn with it.
func (s *chatStore) switched(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.switching, id)
	delete(s.running, id)
	delete(s.suggestion, id)
}

// chatEvent applies the chat events and a session's view landing.
func (m *model) chatEvent(ctx context.Context, ev backend.Event) {
	switch ev.Name {
	case api.ChatItemEvent.Name:
		if u, err := backend.Decode(ev, api.ChatItemEvent); err == nil {
			m.chat.retry(u.SessionID)
			m.ensureChat(ctx, u.SessionID)
			m.chat.apply(u)
			m.steerQueue(ctx, u)
		}
	case api.ChatTurnEvent.Name:
		if t, err := backend.Decode(ev, api.ChatTurnEvent); err == nil {
			m.chat.turn(t)
			m.flushQueue(ctx, t)
		}
	case api.ChatOptionsEvent.Name:
		if u, err := backend.Decode(ev, api.ChatOptionsEvent); err == nil {
			m.chat.setOptions(u.SessionID, u.Options)
			m.setRunsOn(u.SessionID, u.Options)
		}
	case api.ChatCommandsEvent.Name:
		if u, err := backend.Decode(ev, api.ChatCommandsEvent); err == nil {
			m.chat.setCommands(u.SessionID, u.Commands)
		}
	case api.ChatShellsEvent.Name:
		if u, err := backend.Decode(ev, api.ChatShellsEvent); err == nil {
			m.chat.setShells(u.SessionID, u.Shells)
		}
	case api.ChatWorkflowsEvent.Name:
		if u, err := backend.Decode(ev, api.ChatWorkflowsEvent); err == nil {
			m.chat.setWorkflows(u.SessionID, u.Workflows)
		}
	case api.ChatSubagentsEvent.Name:
		if u, err := backend.Decode(ev, api.ChatSubagentsEvent); err == nil {
			m.chat.setSubagents(u.SessionID, u.Subagents)
		}
	case api.ChatSuggestionEvent.Name:
		if u, err := backend.Decode(ev, api.ChatSuggestionEvent); err == nil {
			m.chat.suggest(u)
		}
	case api.SessionViewEvent.Name:
		if v, err := backend.Decode(ev, api.SessionViewEvent); err == nil {
			m.applyView(ctx, v)
		}
	}
}

// setRunsOn records the model and effort session id's chat now runs on, which
// the Bot tab's picker opens on; one the chat does not offer keeps its birth's,
// as the backend's row does.
func (m *model) setRunsOn(id string, opts []api.ChatOption) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, i := m.sessionAt(id)
	if p == nil {
		return
	}
	for _, o := range opts {
		switch {
		case o.Current == "":
		case o.Category == api.OptionModel:
			p.Sessions[i].Model = o.Current
		case o.Category == api.OptionEffort:
			p.Sessions[i].Effort = o.Current
		}
	}
}

// applyView records session v.ID's new view. Leaving the chat, the window
// readies the terminal's resume before the store flips, so no frame starts
// it without one; reaching it, the conversation so far is read first.
func (m *model) applyView(ctx context.Context, v api.SessionView) {
	if v.View != api.ViewChat && m.toTerminal != nil {
		m.toTerminal(ctx, v.ID)
	}
	if v.View == api.ViewChat {
		m.loadChat(ctx, v.ID)
	}
	m.mu.Lock()
	if p, i := m.sessionAt(v.ID); p != nil {
		p.Sessions[i].View = v.View
	}
	m.mu.Unlock()
	m.chat.switched(v.ID)
	if v.View == api.ViewChat && m.toChat != nil {
		m.toChat(v.ID)
	}
}

// ensureChat reads session id's conversation the first time it is shown or
// heard from, off the event loop: ChatHistory starts the agent, which a chat
// nobody looked at since launch does not run yet.
func (m *model) ensureChat(ctx context.Context, id string) {
	if m.client == nil || !m.chat.beginLoad(id) {
		return
	}
	go func() {
		m.loadChat(ctx, id)
		m.invalidate()
	}()
}

// readChat reads session id's conversation now when it is drawn as a chat the
// store does not hold.
func (m *model) readChat(ctx context.Context, id string) {
	m.mu.Lock()
	p, i := m.sessionAt(id)
	chat := p != nil && p.Sessions[i].View == api.ViewChat
	m.mu.Unlock()
	m.chat.retry(id)
	if !chat || m.client == nil || !m.chat.beginLoad(id) {
		return
	}
	m.loadChat(ctx, id)
}

func (m *model) loadChat(ctx context.Context, id string) {
	if m.client == nil {
		return
	}
	items, err := m.client.For(id).ChatHistory(ctx, id)
	if err != nil {
		m.chat.failLoad(id)
		log.Printf("chat history of %s: %v", id, err)
		return
	}
	m.chat.history(id, items)
	m.invalidate()
	// Each RPC from here waits out the agent's handshake, which the history
	// of a Claude Code transcript did not.
	options, err := m.client.For(id).ChatOptions(ctx, id)
	if err != nil {
		log.Printf("chat options of %s: %v", id, err)
		return
	}
	m.chat.setOptions(id, options)
	commands, err := m.client.For(id).ChatCommands(ctx, id)
	if err != nil {
		log.Printf("chat commands of %s: %v", id, err)
		return
	}
	m.chat.setCommands(id, commands)
	shells, err := m.client.For(id).ChatShells(ctx, id)
	if err != nil {
		log.Printf("chat shells of %s: %v", id, err)
		return
	}
	m.chat.setShells(id, shells)
	workflows, err := m.client.For(id).ChatWorkflows(ctx, id)
	if err != nil {
		log.Printf("chat workflows of %s: %v", id, err)
		return
	}
	m.chat.setWorkflows(id, workflows)
	subagents, err := m.client.For(id).ChatSubagents(ctx, id)
	if err != nil {
		log.Printf("chat subagents of %s: %v", id, err)
		return
	}
	m.chat.setSubagents(id, subagents)
}
