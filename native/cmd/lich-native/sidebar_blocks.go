package main

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// sidebarFilter is the lens over the shown project's cards. It is never
// persisted: a window that boots showing two of nine sessions is
// a bug report, not a restored setting.
type sidebarFilter struct {
	query  string
	phases map[sessionPhase]bool
}

func (f sidebarFilter) narrows() bool {
	return strings.TrimSpace(f.query) != "" || len(f.phases) > 0
}

// blockView is one sidebar block as the UI draws it.
type blockView struct {
	key    string
	kind   blockKind
	title  string // folder name, "Pinned", or the checkout's label
	folder string
	path   string // checkout, "" for the project root and gathered blocks
	color  string // a folder's shared card color, "" for none
	// look is the look of the bot that opened most of this folder's sessions,
	// more than the sessions no bot opened (botOpenedIn): it leads the header
	// in place of the folder glyph. "" for none.
	look string
	// checkouts is where a folder's + opens a session, titled like their
	// blocks; nil for every other kind.
	checkouts []launchCheckout
	sessions  []sessionView
	collapsed bool   // the stored fold, what the chevron shows
	mark      string // markWait / markDone while collapsed, else markNone
	// motherFolds are the mothers of the block folded over their children.
	motherFolds map[string]bool
	// ofLayout is a project's sessions in a layout's own sidebar: its rows
	// fold and file nothing and open no session, those being the project's.
	ofLayout bool
	// carried is the session whose card is in the air, "" for none.
	carried string
	// editors are the open files the block hangs under its sessions, by
	// session (hangEditors).
	editors map[string][]editorNode
	// move is a checkout block or a folder coming in or leaving by the tree's
	// motion, and head its header's share of it this frame; nil at rest.
	move *blockMove
	head *rowMotion
}

// sidebarView is the shown project's sidebar under a filter.
type sidebarView struct {
	project string // the shown project's id
	blocks  []blockView
	matched bool
	notice  string // the empty filter's sentence, "" while something matched
	counts  map[sessionPhase]int
	folders []string // every folder of the project, filter or not
	// channels are the project's channels, in a section of their own over
	// the blocks.
	channels []channelView
	// channelsFolded and sessionsFolded are those sections folded under their
	// heading; the bots' block folds as any block does.
	channelsFolded, sessionsFolded bool
	// sessionsMark is the folded sessions section's mark (collapsedMark).
	sessionsMark string
}

// The keys of the sections that fold as a whole, stored as a block's fold is.
const (
	channelsSectionKey = "__section__:channels"
	sessionsSectionKey = "__section__:sessions"
)

// foldKey is a block's entry in m.folds: the project id is hex, so the
// separator cannot collide.
func foldKey(projectID, blockKey string) string { return projectID + ":" + blockKey }

// sidebarBlocks derives the shown project's blocks:
// filter the stored list, group the survivors, and dress each block.
func (m *model) sidebarBlocks(f sidebarFilter) sidebarView {
	m.mu.Lock()
	defer m.mu.Unlock()
	shown := m.shownProject()
	if shown == nil {
		return sidebarView{}
	}
	p := *shown
	seats := m.channels.seats()
	maps.Copy(seats, m.bots.routineSeats())
	// A member's seat in a channel is opened from the channel, and a routine's
	// own session from its bot: neither is listed.
	p.Sessions = slices.DeleteFunc(slices.Clone(p.Sessions), func(s backend.Session) bool { return seats[s.ID] })
	visible, matched := filterSessions(p.Sessions, f.query, p.Path, m.active, f.phases, m.phaseOfSession)
	bots, rest := splitBots(visible, func(id string) bool { _, ok := m.bots.of(id); return ok })
	blocks := sessionBlocks(rest)
	// A folder's face reads the whole folder, so a search or a phase filter
	// does not flip it; unfiltered, the blocks are the folder.
	whole := map[string][]backend.Session{}
	if f.narrows() {
		_, allRest := splitBots(p.Sessions, func(id string) bool { _, ok := m.bots.of(id); return ok })
		for _, b := range sessionBlocks(allRest) {
			whole[b.key] = b.sessions
		}
	}
	// The chain a worker's origin walks runs through a seat, which the list
	// above no longer holds.
	origin := make(map[string]string, len(shown.Sessions))
	for _, s := range shown.Sessions {
		origin[s.ID] = s.OriginSessionID
	}
	if len(bots) > 0 {
		blocks = append([]sessionBlock{{key: botsBlockKey, kind: blockBots, sessions: bots}}, blocks...)
	}
	v := sidebarView{
		project: p.ID,
		matched: matched,
		counts:  phaseCounts(p.Sessions, f.query, p.Path, m.phaseOfSession),
		folders: foldersOf(p.Sessions),
	}
	if !matched {
		v.notice = noMatchNotice(f.query, f.phases)
	}
	pending := m.status.pending()
	now := time.Now()
	for _, b := range blocks {
		members, ok := whole[b.key]
		if !ok {
			members = b.sessions
		}
		v.blocks = append(v.blocks, m.dressBlock(p, b, members, origin, pending, now))
	}
	m.hangEditors(v.blocks)
	m.hangSeatPages(*shown, v.blocks, now)
	v.channels = channelsShown(m.channelViews(p.ID), f)
	v.channelsFolded = m.folds[foldKey(p.ID, channelsSectionKey)]
	v.sessionsFolded = m.folds[foldKey(p.ID, sessionsSectionKey)]
	if v.sessionsFolded {
		var ids []string
		for _, s := range rest {
			ids = append(ids, s.ID)
		}
		v.sessionsMark = collapsedMark(pending, ids)
	}
	return v
}

// hangEditors hangs each checkout's open files under one session of that
// checkout: the active one when it runs there, else the first drawn. Callers
// hold m.mu.
// shortcut: the editor still belongs to its checkout, so it follows whichever
// session runs there; give it the session that opened the file once the
// editor store keeps that.
func (m *model) hangEditors(blocks []blockView) {
	owner := map[string]string{}
	for _, b := range blocks {
		for _, sv := range b.sessions {
			if _, ok := owner[sv.path]; !ok || sv.ID == m.active {
				owner[sv.path] = sv.ID
			}
		}
	}
	for i := range blocks {
		b := &blocks[i]
		for _, sv := range b.sessions {
			nodes := m.editorsOf(sv.path)
			if len(nodes) == 0 || owner[sv.path] != sv.ID {
				continue
			}
			if b.editors == nil {
				b.editors = map[string][]editorNode{}
			}
			b.editors[sv.ID] = nodes
		}
	}
}

// hangSeatPages hangs the browser of each channel seat and routine session of
// p, which the sidebar lists nowhere, under the member or bot it works for.
// Callers hold m.mu.
func (m *model) hangSeatPages(p backend.Project, blocks []blockView, now time.Time) {
	pages := map[string][]seatPage{}
	for _, s := range p.Sessions {
		if !m.browsers.states[s.ID].Open {
			continue
		}
		if c, member, ok := m.channels.seatOf(s.ID); ok {
			title := i18n.T("bots.channels.seatTitle", i18n.Args{"name": member.Label, "channel": c.Name})
			pages[member.SessionID] = append(pages[member.SessionID], seatPage{sv: m.viewOf(p, s, now), from: "#" + c.Name, title: title})
		} else if r, ok := m.bots.ofRoutineSeat(s.ID); ok {
			pages[r.SessionID] = append(pages[r.SessionID], seatPage{sv: m.viewOf(p, s, now), from: r.Name, title: r.Name})
		}
	}
	for _, b := range blocks {
		for i := range b.sessions {
			b.sessions[i].seatPages = pages[b.sessions[i].ID]
		}
	}
}

// dressBlock reads one block into its view. Callers hold m.mu.
func (m *model) dressBlock(p backend.Project, b sessionBlock, members []backend.Session, origin map[string]string, pending []pendingStatus, now time.Time) blockView {
	collapsed := m.folds[foldKey(p.ID, b.key)]
	v := blockView{key: b.key, kind: b.kind, folder: b.folder, path: b.path, collapsed: collapsed}
	ids := make([]string, 0, len(b.sessions))
	for _, s := range b.sessions {
		ids = append(ids, s.ID)
		v.sessions = append(v.sessions, m.viewOf(p, s, now))
	}
	if collapsed {
		v.mark = collapsedMark(pending, ids)
	}
	v.motherFolds = map[string]bool{}
	for _, sv := range v.sessions {
		if m.folds[foldKey(p.ID, motherKey(sv.ID))] {
			v.motherFolds[sv.ID] = true
		}
	}
	switch b.kind {
	case blockPinned:
		v.title = i18n.T("sidebar.sessionGroup.pinned")
	case blockBots:
		v.title = i18n.T("bots.channels.botsSection")
	case blockFolder:
		v.look = m.botOpenedIn(members, origin)
		v.title, v.color = b.folder, sharedColor(slices.DeleteFunc(slices.Clone(b.sessions), func(s backend.Session) bool { return s.Folder == "" }))
		// A child drawn here by her mother is not filed here, so nothing
		// painted her: she wears the folder's color unless she has her own.
		for i := range v.sessions {
			if sv := &v.sessions[i]; sv.Color == "" && sv.Folder == "" {
				sv.Color = v.color
			}
		}
		for _, path := range checkoutsOf(b.sessions) {
			v.checkouts = append(v.checkouts, launchCheckout{path: path, label: checkoutLabel(path, p.Path, p.ID)})
		}
	default:
		v.title = checkoutLabel(b.path, p.Path, p.ID)
	}
	return v
}

// botOpenedIn is the look of the bot that opened most of members, "" when none
// opened more than the sessions no bot opened: a folder mixing openers leads
// with the likeliest owner, the first drawn among bots tied. A session is its
// bot's when the bot is the nearest ancestor on its origin chain, so a subagent
// card a worker opened counts for the bot. A bot moved to a new session by a
// runtime change still owns what its former session opened, the last one only
// (api.Bot.Former), and that old chat, left open, counts for nobody. origin is
// every session's origin, seats included, which the chain walks; a worker
// closed mid-chain breaks it, its cards then count as nobody's. Callers hold m.mu.
func (m *model) botOpenedIn(members []backend.Session, origin map[string]string) string {
	owners := make([]api.Bot, len(members))
	count := map[string]int{}
	unowned, best := 0, 0
	for i, s := range members {
		if _, moved := m.bots.leftBy(s.ID); moved {
			continue
		}
		bot, ok := m.botAbove(s.OriginSessionID, origin)
		if !ok {
			unowned++
			continue
		}
		owners[i] = bot
		count[bot.SessionID]++
		best = max(best, count[bot.SessionID])
	}
	if best <= unowned {
		return ""
	}
	for _, bot := range owners {
		if bot.SessionID != "" && count[bot.SessionID] == best {
			return bot.Look
		}
	}
	return ""
}

// botAbove is the first bot on the origin chain from id upward. Callers hold m.mu.
func (m *model) botAbove(id string, origin map[string]string) (api.Bot, bool) {
	for seen := map[string]bool{}; id != "" && !seen[id]; id = origin[id] {
		seen[id] = true
		if bot, ok := m.bots.of(id); ok {
			return bot, true
		}
		if bot, ok := m.bots.leftBy(id); ok {
			return bot, true
		}
	}
	return api.Bot{}, false
}

// phaseOfSession looks up a session's phase. Callers hold m.mu.
func (m *model) phaseOfSession(id string) sessionPhase {
	return phaseOf(m.status.status(id), m.status.unread(id))
}

// loadFolds reads the stored fold of every block of the shown project not
// read yet. The UI calls it off the frame, after a reload or a project switch.
func (m *model) loadFolds(ctx context.Context) error {
	m.mu.Lock()
	shown := m.shownProject()
	if shown == nil {
		m.mu.Unlock()
		return nil
	}
	projectID := shown.ID
	var unread []string
	keys := []string{botsBlockKey, channelsSectionKey, sessionsSectionKey}
	for _, b := range sessionBlocks(shown.Sessions) {
		// Up to 0.93 this key's block had a header and could be folded; with no
		// header now, that stored fold would hide its sessions for good.
		if b.kind != blockLoose {
			keys = append(keys, b.key)
		}
	}
	for _, s := range shown.Sessions {
		if s.OriginSessionID != "" {
			keys = append(keys, motherKey(s.OriginSessionID))
		}
	}
	for _, key := range keys {
		if _, ok := m.folds[foldKey(projectID, key)]; !ok && !slices.Contains(unread, key) {
			unread = append(unread, key)
		}
	}
	m.mu.Unlock()
	for _, key := range unread {
		collapsed, err := loadCollapsed(ctx, m.client, projectID, key)
		if err != nil {
			return err
		}
		m.mu.Lock()
		m.folds[foldKey(projectID, key)] = collapsed
		m.mu.Unlock()
	}
	return nil
}

// toggleFold folds or unfolds a block of the shown project and stores it.
func (m *model) toggleFold(ctx context.Context, blockKey string) error {
	m.mu.Lock()
	shown := m.shownProject()
	if shown == nil {
		m.mu.Unlock()
		return errors.New("toggle fold: no project open")
	}
	projectID := shown.ID
	key := foldKey(projectID, blockKey)
	m.folds[key] = !m.folds[key]
	collapsed := m.folds[key]
	m.mu.Unlock()
	return saveCollapsed(ctx, m.client, projectID, blockKey, collapsed)
}
