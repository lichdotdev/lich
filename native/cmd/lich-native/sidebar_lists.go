package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
)

// The rail's two lists. A project's Bots list holds its bots, its channels and
// every session working for a bot; Sessions holds the rest.

const botBlockPrefix = "__bot__:"

// stageSeen is the thing on the stage as the sidebar last followed it.
type stageSeen struct {
	project, id string
	bots        bool
}

// listBotsLocked is which list the sidebar shows: the one of what is on the
// stage, or the one picked in the rail while that has nothing to put there.
// Callers hold m.mu.
func (m *model) listBotsLocked() bool {
	p := m.shownProject()
	if p == nil {
		return false
	}
	seen := stageSeen{project: p.ID}
	switch {
	case m.servicesOn && m.channelsOn:
		seen.id, seen.bots = m.channel, true
	case !m.servicesOn && m.active != "":
		seen.id = m.active
		seen.bots = m.botOwners(p.Sessions)[m.active] != ""
	}
	if seen.id != "" && seen != m.followed {
		m.followed, m.listBots, m.listEmpty = seen, seen.bots, false
		if m.lastOn == nil {
			m.lastOn = map[stageSeen]string{}
		}
		m.lastOn[stageSeen{project: p.ID, bots: seen.bots}] = seen.id
	}
	return m.listBots
}

// botsListShown is whether the sidebar shows the Bots list.
func (m *model) botsListShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listBotsLocked()
}

// botsEmptyShown is whether the stage stands for a Bots list with nothing in
// it: the rail picked it and there is no bot or channel to put there.
func (m *model) botsEmptyShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listBotsLocked() && m.listEmpty && m.active == ""
}

// botOwners is, for every session of sessions that works for a bot, that bot's
// session: the bot itself, or the nearest bot up its chain of origins, at any
// depth, a channel seat or routine session standing for its bot. A session
// whose bot has no session in sessions is left out, and so is the chat a bot
// moved out of (api.Bot.Former), which stays a plain one. Callers hold m.mu.
func (m *model) botOwners(sessions []backend.Session) map[string]string {
	byID := make(map[string]backend.Session, len(sessions))
	for _, s := range sessions {
		byID[s.ID] = s
	}
	resolve := func(id string) string {
		if id == "" {
			return ""
		}
		if _, ok := m.bots.of(id); ok {
			return id
		}
		if b, ok := m.bots.leftBy(id); ok {
			return b.SessionID
		}
		if _, member, ok := m.channels.seatOf(id); ok {
			return member.SessionID
		}
		if r, ok := m.bots.ofRoutineSeat(id); ok {
			return r.SessionID
		}
		return ""
	}
	owners := map[string]string{}
	for _, s := range sessions {
		if _, ok := m.bots.of(s.ID); ok {
			owners[s.ID] = s.ID
			continue
		}
		if _, moved := m.bots.leftBy(s.ID); moved {
			continue
		}
		// A seat stands for its bot; any other session follows its openers.
		bot := resolve(s.ID)
		for up, seen := s.OriginSessionID, map[string]bool{s.ID: true}; bot == "" && up != "" && !seen[up]; up = byID[up].OriginSessionID {
			seen[up] = true
			bot = resolve(up)
		}
		// GitBot keeps the chain past an opener whose row is gone.
		bot = cmp.Or(bot, resolve(s.GitBot))
		if _, listed := byID[bot]; listed {
			owners[s.ID] = bot
		}
	}
	return owners
}

// botBlocks is a block per bot, its own session and the ones working for it,
// in stored order.
func botBlocks(sessions []backend.Session, owners map[string]string) []sessionBlock {
	var blocks []sessionBlock
	at := map[string]int{}
	for _, s := range sessions {
		bot := owners[s.ID]
		if bot == "" {
			continue
		}
		i, ok := at[bot]
		if !ok {
			i = len(blocks)
			at[bot] = i
			blocks = append(blocks, sessionBlock{key: botBlockPrefix + bot, kind: blockBots})
		}
		blocks[i].sessions = append(blocks[i].sessions, s)
	}
	return blocks
}

// botsOrder is the Bots list's keys, bot blocks and channel rows together, the
// latest active first.
func (m *model) botsOrder(blocks []sessionBlock, channels []channelView) []string {
	type row struct {
		key, name string
		at        int64
	}
	var rows []row
	for _, b := range blocks {
		bot, _ := m.bots.of(b.key[len(botBlockPrefix):])
		rows = append(rows, row{key: b.key, name: bot.Label, at: bot.LastAt})
	}
	for _, c := range channels {
		rows = append(rows, row{key: channelRowPrefix + c.ID, name: c.Name, at: c.LastAt})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Or(cmp.Compare(b.at, a.at), cmp.Compare(a.name, b.name)) })
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.key
	}
	return keys
}

// heldOrder is order as a list held still draws it: what it already showed
// stays where it was, and what is new waits at the foot, so nothing moves under
// the pointer.
func heldOrder(held, order []string) []string {
	var out []string
	for _, key := range held {
		if slices.Contains(order, key) {
			out = append(out, key)
		}
	}
	for _, key := range order {
		if !slices.Contains(held, key) {
			out = append(out, key)
		}
	}
	return out
}

// waitingLists is which of the two lists has someone waiting on the person.
func (m *model) waitingLists() (sessions, bots bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return false, false
	}
	owners := m.botOwners(p.Sessions)
	for _, s := range p.Sessions {
		if m.status.status(s.ID) != statusWaiting {
			continue
		}
		if owners[s.ID] != "" {
			bots = true
		} else {
			sessions = true
		}
	}
	return sessions, bots
}

// switchList shows the rail's Sessions or Bots list and picks what to put on
// the stage: what that list had there last, else its first row. It returns a
// channel or a session to open, both "" for a list with nothing in it, which
// leaves the stage empty.
func (m *model) switchList(bots bool) (channel, session string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listBotsLocked()
	p := m.shownProject()
	if p == nil {
		return "", ""
	}
	m.listBots, m.listEmpty = bots, false
	view := m.listLocked(sidebarFilter{}, bots)
	var ids, channels []string
	for _, b := range view.blocks {
		for _, sv := range b.sessions {
			ids = append(ids, sv.ID)
		}
	}
	for _, c := range view.channels {
		channels = append(channels, c.ID)
	}
	pick := m.lastOn[stageSeen{project: p.ID, bots: bots}]
	if !slices.Contains(ids, pick) && !slices.Contains(channels, pick) {
		pick = ""
		if len(view.order) > 0 {
			pick = strings.TrimPrefix(strings.TrimPrefix(view.order[0], botBlockPrefix), channelRowPrefix)
		} else if len(ids) > 0 {
			pick = ids[0]
		}
	}
	switch {
	case slices.Contains(channels, pick):
		return pick, ""
	case pick == "":
		m.listEmpty = true
		m.active, m.shownLayout, m.editorOn = "", "", ""
		m.servicesOn, m.channelsOn = false, false
	}
	return "", pick
}

// showList is the rail's Sessions or Bots.
func (u *window) showList(bots bool) {
	u.uncoverStage()
	if u.model.servicesShown() && !u.model.channelsShown() {
		u.model.closeServices()
	}
	if u.model.botsListShown() != bots {
		switch channel, session := u.model.switchList(bots); {
		case channel != "":
			u.openChannel(channel)
		case session != "":
			u.apply(sidebarAction{activate: session})
		}
	}
	u.model.invalidate()
}
