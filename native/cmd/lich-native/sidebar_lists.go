package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// The rail's two lists. A project's Bots list holds its bots, its channels and
// every session working for a bot; Sessions holds the rest.

const botBlockPrefix = "__bot__:"

// sidebarList is one of the two lists of a project.
type sidebarList struct {
	project string
	bots    bool
}

// listBotsLocked is which list the sidebar shows: the one of what is on the
// stage, else the one it showed last in this project, else Sessions. Callers
// hold m.mu.
func (m *model) listBotsLocked() bool {
	p := m.shownProject()
	if p == nil {
		return false
	}
	var id string
	var bots bool
	switch {
	case m.servicesOn && m.channelsOn:
		id, bots = m.channel, true
	case !m.servicesOn && m.active != "":
		id, bots = m.active, m.botOwners(p.Sessions)[m.active] != ""
	}
	if id == "" {
		return m.list == sidebarList{project: p.ID, bots: true}
	}
	m.list = sidebarList{project: p.ID, bots: bots}
	if m.lastOn == nil {
		m.lastOn = map[sidebarList]string{}
	}
	if m.layouts.of(id) < 0 {
		m.lastOn[m.list] = id
	}
	return bots
}

// botsListShown is whether the sidebar shows the Bots list.
func (m *model) botsListShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listBotsLocked()
}

// botsEmptyShown is whether the stage stands for a Bots list with nothing in
// it.
func (m *model) botsEmptyShown() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listBotsLocked() && m.active == "" && !m.servicesOn && len(m.listLocked(sidebarFilter{}, true).order) == 0
}

// otherListStoredLocked is whether the stage is empty and putting back the
// session stored for p would switch lists: it is of the other one, or a pane,
// which aloneLocked trades for the first loose session of either.
func (m *model) otherListStoredLocked(p *backend.Project) bool {
	return m.active == "" && m.list.project == p.ID &&
		(m.layouts.of(p.ActiveSessionID) >= 0 || (m.botOwners(p.Sessions)[p.ActiveSessionID] != "") != m.list.bots)
}

// neighborLocked is the session that takes the stage from the closed id, which
// stood at slot i of sessions, now without it: the one filling the slot, else
// the ones before it, of id's own list while there is one.
func (m *model) neighborLocked(sessions []backend.Session, i int, id string, owners map[string]string) string {
	before := slices.Clone(sessions[:i])
	slices.Reverse(before)
	near := append(slices.Clone(sessions[i:]), before...)
	seats := m.seats()
	same := slices.IndexFunc(near, func(s backend.Session) bool {
		return !seats[s.ID] && (owners[s.ID] != "") == (owners[id] != "")
	})
	switch {
	case same >= 0:
		return near[same].ID
	case i < len(sessions):
		return sessions[i].ID
	case i > 0:
		return sessions[i-1].ID
	}
	return ""
}

// botOwners is, for every session of sessions that works for a bot, that bot's
// session: the bot itself, or the nearest bot up its chain of origins, at any
// depth, a channel seat or routine session standing for its bot. A session
// whose bot has no session in sessions is left out, and so is the chat a bot
// moved out of (api.Bot.Former), which stays a plain one. Callers hold m.mu and
// only read the answer, which stands until what it was read from changes.
func (m *model) botOwners(sessions []backend.Session) map[string]string {
	// Read before the owners are: a list replaced meanwhile fails the next match.
	bots, channels := m.bots.all(), m.channels.all()
	if !m.crew.holds(sessions, bots, channels) {
		m.crew = botCrew{links: linksOf(sessions), bots: bots, channels: channels, owners: m.readBotOwners(sessions)}
	}
	return m.crew.owners
}

// seats are the sessions with no row of their own: a member's in a channel and
// a routine's.
func (m *model) seats() map[string]bool {
	seats := m.channels.seats()
	maps.Copy(seats, m.bots.routineSeats())
	return seats
}

// botCrew is the owners read from a project's sessions, the bots and the
// channels.
type botCrew struct {
	links    []sessionLink
	bots     []api.Bot
	channels []api.Channel
	owners   map[string]string
}

// sessionLink is what botOwners reads of a session.
type sessionLink struct{ id, origin, gitBot string }

func linkOf(s backend.Session) sessionLink {
	return sessionLink{s.ID, s.OriginSessionID, s.GitBot}
}

func linksOf(sessions []backend.Session) []sessionLink {
	links := make([]sessionLink, len(sessions))
	for i, s := range sessions {
		links[i] = linkOf(s)
	}
	return links
}

func (c *botCrew) holds(sessions []backend.Session, bots []api.Bot, channels []api.Channel) bool {
	return c.owners != nil && sameList(c.bots, bots) && sameList(c.channels, channels) &&
		slices.EqualFunc(c.links, sessions, func(l sessionLink, s backend.Session) bool { return l == linkOf(s) })
}

// sameList is whether a and b are one list, for a store that replaces its list
// whole.
func sameList[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (m *model) readBotOwners(sessions []backend.Session) map[string]string {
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

// otherList is the list the sidebar does not show, under the same filter.
func (m *model) otherList(f sidebarFilter) sidebarView {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listLocked(f, !m.listBotsLocked())
}

// listMark is what a list's rail button has to say: someone in it waits on the
// person, and something in it was not seen yet.
type listMark struct{ waits, news bool }

// listMarks are the two lists' marks. A turn that ended unseen is news only on
// a session with a row, which showing it reads: a channel's seat or a routine's
// session would hold the mark for good. rowed are the sessions with a row on
// screen already, which say their news there.
func (m *model) listMarks(rowed map[string]bool) (sessions, bots listMark) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return listMark{}, listMark{}
	}
	owners := m.botOwners(p.Sessions)
	seats := m.seats()
	for _, s := range p.Sessions {
		list := &sessions
		if owners[s.ID] != "" {
			list = &bots
		}
		status := m.status.status(s.ID)
		list.waits = list.waits || status == statusWaiting
		list.news = list.news || !seats[s.ID] && !rowed[s.ID] && status == statusDone && m.status.unread(s.ID)
	}
	for _, c := range m.channels.of(p.ID) {
		bots.news = bots.news || c.Unread > 0
		bots.waits = bots.waits || slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool { return m.WaitingOnPerson })
	}
	return sessions, bots
}

// switchList shows the rail's Sessions or Bots list and picks what to put on
// the stage: what that list had there last, else its first row, a layout's
// panes apart. It returns a channel or a session to open, both "" for a list
// with nothing to put there, which leaves the stage empty.
func (m *model) switchList(bots bool) (channel, session string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listBotsLocked()
	p := m.shownProject()
	if p == nil {
		return "", ""
	}
	m.list = sidebarList{project: p.ID, bots: bots}
	view := m.listLocked(sidebarFilter{}, bots)
	// A layout's pane would put the layout's sidebar where the list goes.
	loose := func(id string) bool { return m.layouts.of(id) < 0 }
	var ids, channels []string
	for _, b := range view.blocks {
		for _, sv := range b.sessions {
			if loose(sv.ID) {
				ids = append(ids, sv.ID)
			}
		}
	}
	for _, c := range view.channels {
		channels = append(channels, c.ID)
	}
	pick := m.lastOn[m.list]
	// A channel's seat and a routine's session have no row and are still a
	// bot's, so Bots brings one back.
	seat := bots && m.botOwners(p.Sessions)[pick] != ""
	if !loose(pick) || !slices.Contains(ids, pick) && !slices.Contains(channels, pick) && !seat {
		pick = ""
		for _, key := range view.order {
			if id := strings.TrimPrefix(strings.TrimPrefix(key, botBlockPrefix), channelRowPrefix); loose(id) {
				pick = id
				break
			}
		}
		if pick == "" && len(ids) > 0 {
			pick = ids[0]
		}
	}
	switch {
	case slices.Contains(channels, pick):
		return pick, ""
	case pick == "":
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
	// A layout's sidebar stands where the lists do, so under one the button
	// shows its list even when the focused pane is already of it.
	_, _, _, layout := u.model.splitSidebar(time.Now())
	if layout || u.model.botsListShown() != bots {
		switch channel, session := u.model.switchList(bots); {
		case channel != "":
			u.openChannel(channel)
		case session != "":
			u.apply(sidebarAction{activate: session})
		}
	}
	u.model.invalidate()
}

// keepList follows a list kept open from the rail to its screen. A layout's
// sidebar is the same under either button, so it stays.
func (u *window) keepList(bots bool) {
	if _, _, _, layout := u.model.splitSidebar(time.Now()); !layout && u.model.botsListShown() != bots {
		u.showList(bots)
	}
}

// listOnScreen is whether the stage shows the screen of the list bots picks:
// no layout, and nothing covering the sessions.
func (u *window) listOnScreen(bots bool) bool {
	_, _, _, layout := u.model.splitSidebar(time.Now())
	services := u.model.servicesShown() && !u.model.channelsShown()
	return !layout && !u.stageCovered() && !services && u.model.botsListShown() == bots
}
