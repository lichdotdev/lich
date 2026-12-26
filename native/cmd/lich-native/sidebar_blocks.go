package main

import (
	"cmp"
	"context"
	"errors"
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
	project              string // the shown project's id
	blocks               []blockView
	matched              bool
	notice               string // the empty filter's sentence, "" while something matched
	counts               map[sessionPhase]int
	sessionHits, botHits int
	folders              []string // every folder of the project, filter or not
	// bots says this is the Bots list, with the project's channels beside its
	// blocks and order the keys of both, the latest active first.
	bots     bool
	channels []channelView
	order    []string
	// named is every channel of the project, filter or not: the names a
	// rename may not take.
	named []api.Channel
}

// foldKey is a block's entry in m.folds: the project id is hex, so the
// separator cannot collide.
func foldKey(projectID, blockKey string) string { return projectID + ":" + blockKey }

// sidebarBlocks derives the rows of the shown project's list, Sessions or
// Bots: filter the stored sessions, group the survivors and dress each block.
func (m *model) sidebarBlocks(f sidebarFilter) sidebarView {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.searchLocked(f, m.listBotsLocked())
}

// sidebarBlocksOf is sidebarBlocks for the list bots picks, whatever is on
// the stage: the one out from the rail.
func (m *model) sidebarBlocksOf(f sidebarFilter, bots bool) sidebarView {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.searchLocked(f, bots)
}

// searchLocked is the list bots picks under f, or both lists' hits once f
// narrows. Callers hold m.mu.
func (m *model) searchLocked(f sidebarFilter, bots bool) sidebarView {
	if !f.narrows() {
		return m.listLocked(f, bots)
	}
	sessions := m.listLocked(f, false)
	agents := m.listLocked(f, true)
	sessions.sessionHits = f.hits(sessions.counts)
	sessions.botHits = f.hits(agents.counts) + len(agents.channels)
	sessions.blocks = append(sessions.blocks, agents.blocks...)
	sessions.channels, sessions.named, sessions.order = agents.channels, agents.named, agents.order
	for phase, n := range agents.counts {
		sessions.counts[phase] += n
	}
	if agents.matched {
		sessions.matched = true
		sessions.notice = ""
	}
	return sessions
}

// listLocked is sidebarBlocks for the list bots picks. Callers hold m.mu.
func (m *model) listLocked(f sidebarFilter, bots bool) sidebarView {
	shown := m.shownProject()
	if shown == nil {
		return sidebarView{}
	}
	p := *shown
	seats := m.seats()
	owners := m.botOwners(shown.Sessions)
	// A member's seat in a channel is opened from the channel, and a routine's
	// own session from its bot: neither is listed. Each session is listed in
	// one of the two lists.
	p.Sessions = slices.DeleteFunc(slices.Clone(p.Sessions), func(s backend.Session) bool { return seats[s.ID] || (owners[s.ID] != "") != bots })
	visible, matched := filterSessions(p.Sessions, f.query, p.Path, f.phases, m.phaseOfSession)
	if bots && f.narrows() {
		visible = withBotParents(p.Sessions, visible, owners)
	}
	group := sessionBlocks
	if bots {
		group = func(sessions []backend.Session) []sessionBlock { return botBlocks(sessions, owners) }
	}
	blocks := group(visible)
	v := sidebarView{
		project: p.ID,
		bots:    bots,
		matched: matched,
		counts:  phaseCounts(p.Sessions, f.query, p.Path, m.phaseOfSession),
		folders: foldersOf(p.Sessions),
	}
	if bots {
		v.channels, v.named = channelsShown(m.channelViews(p.ID), f), m.channels.of(p.ID)
		v.matched = matched || len(v.channels) > 0
		v.order = m.botsOrder(blocks, v.channels)
		slices.SortStableFunc(blocks, func(a, b sessionBlock) int {
			return cmp.Compare(slices.Index(v.order, a.key), slices.Index(v.order, b.key))
		})
	}
	if !v.matched {
		v.notice = noMatchNotice(f.query, f.phases)
	}
	pending := m.status.pending()
	now := time.Now()
	for _, b := range blocks {
		v.blocks = append(v.blocks, m.dressBlock(p, b, pending, now))
	}
	m.hangEditors(v.blocks)
	m.hangSeatPages(*shown, v.blocks, now)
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
			sv := m.viewOf(p, s, now)
			pages[member.SessionID] = append(pages[member.SessionID], seatPage{sv: &sv, from: c.Name, title: title})
		} else if r, ok := m.bots.ofRoutineSeat(s.ID); ok {
			sv := m.viewOf(p, s, now)
			pages[r.SessionID] = append(pages[r.SessionID], seatPage{sv: &sv, from: r.Name, title: r.Name})
		}
	}
	for _, b := range blocks {
		for i := range b.sessions {
			b.sessions[i].seatPages = pages[b.sessions[i].ID]
		}
	}
}

// dressBlock reads one block into its view. Callers hold m.mu.
func (m *model) dressBlock(p backend.Project, b sessionBlock, pending []pendingStatus, now time.Time) blockView {
	collapsed := m.folds[foldKey(p.ID, b.key)]
	v := blockView{key: b.key, kind: b.kind, folder: b.folder, path: b.path, collapsed: collapsed}
	ids := make([]string, 0, len(b.sessions))
	v.sessions = make([]sessionView, 0, len(b.sessions))
	for _, s := range b.sessions {
		ids = append(ids, s.ID)
		sv := m.viewOf(p, s, now)
		sv.ofBot = b.kind == blockBots
		v.sessions = append(v.sessions, sv)
	}
	// Once, here: the rows and the menu's descendants have to read the same tree.
	if b.kind == blockBots {
		hangUnder(v.sessions, strings.TrimPrefix(b.key, botBlockPrefix))
	}
	if collapsed {
		v.mark = collapsedMark(pending, ids)
	}
	v.motherFolds = map[string]bool{}
	for _, sv := range v.sessions {
		// Nothing folds in the Bots list: a fold stored for one of its rows is
		// not read.
		if b.kind != blockBots && m.folds[foldKey(p.ID, motherKey(sv.ID))] {
			v.motherFolds[sv.ID] = true
		}
	}
	switch b.kind {
	case blockPinned:
		v.title = i18n.T("sidebar.sessionGroup.pinned")
	case blockFolder:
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
	var keys []string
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
