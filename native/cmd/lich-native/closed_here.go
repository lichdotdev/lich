package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
)

// closedHereKey holds the server projects whose tab was closed and whose
// server has not closed them (yet): the close is still on its way, failed, or
// was never sent because the server was away. These stay open there, sessions
// and all: a close delivered later could end sessions nobody confirmed ending,
// so the window only stops showing them until they are reopened from Recent.
// A session card closed on a server is kept the same way, from the click, as
// an entry whose path names its project: the window delivers the close once
// the server is attached, and until then Undo drops the entry.
const closedHereKey = "window.closedHere"

const sessionEntryPrefix = "session:"

func isSessionEntry(r backend.RecentProject) bool {
	return strings.HasPrefix(r.Path, sessionEntryPrefix)
}

func loadClosedHere(ctx context.Context, c *backend.Client) (map[string]backend.RecentProject, error) {
	raw, err := c.GetSetting(ctx, closedHereKey, "")
	if err != nil {
		return nil, err
	}
	closed := map[string]backend.RecentProject{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &closed); err != nil {
			return nil, err
		}
	}
	return closed, nil
}

func (m *model) persistClosedHere(ctx context.Context) error {
	m.closedHereWriteMu.Lock()
	defer m.closedHereWriteMu.Unlock()
	m.mu.Lock()
	data, err := json.Marshal(m.closedHere)
	m.mu.Unlock()
	if err != nil {
		return err
	}
	return m.client.SetSetting(ctx, closedHereKey, "", string(data))
}

// awayFrom reports whether id is a server project whose server the window
// has no way to right now.
func (m *model) awayFrom(id string) bool {
	server := backend.ServerOf(id)
	if server == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, _, away := m.serverTab(server)
	return away
}

// cannotReach reports whether a close of id failed on the way to its server,
// not by the server's refusal.
func cannotReach(id string, err error) bool {
	_, refused := errors.AsType[*backend.RemoteError](err)
	return backend.ServerOf(id) != "" && !refused
}

// closeHere drops a server project from the strip and keeps it closed here.
func (m *model) closeHere(id string) (closedProject, bool) {
	m.mu.Lock()
	i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == id })
	if i >= 0 {
		p := m.projects[i]
		if m.closedHere == nil {
			m.closedHere = map[string]backend.RecentProject{}
		}
		m.closedHere[id] = backend.RecentProject{ID: p.ID, Name: p.Name, Path: p.Path}
	}
	m.mu.Unlock()
	return m.closeProject(id)
}

// closeSessionHere keeps a server's session card closed here until its server
// has the close.
func (m *model) closeSessionHere(id, label, projectID string) {
	m.mu.Lock()
	if m.closedHere == nil {
		m.closedHere = map[string]backend.RecentProject{}
	}
	m.closedHere[id] = backend.RecentProject{ID: id, Name: label, Path: sessionEntryPrefix + projectID}
	m.mu.Unlock()
}

// reopenHere lets go of a project closed here, reporting whether it was.
func (m *model) reopenHere(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, held := m.closedHere[id]
	delete(m.closedHere, id)
	return held
}

// closedThere lets go of a project closed here once its server closed it too,
// whose own Recent offers it from then on.
func (m *model) closedThere(ctx context.Context, id string) {
	if !m.reopenHere(id) {
		return
	}
	go func() {
		if err := m.persistClosedHere(ctx); err != nil {
			log.Printf("save the projects closed here: %v", err)
		}
	}()
}

// withoutClosedHere is server's open projects ps less the projects and the
// session cards closed here. An entry of server's that ps no longer holds was
// closed on the server itself, whose own Recent lists it now, and is let go:
// pruned reports that. The caller holds m.mu.
func (m *model) withoutClosedHere(server string, ps []backend.Project) (kept []backend.Project, pruned bool) {
	for id, r := range m.closedHere {
		if backend.ServerOf(id) == server && !listed(ps, id, isSessionEntry(r)) {
			delete(m.closedHere, id)
			pruned = true
		}
	}
	for i := range ps {
		ps[i].Sessions = slices.DeleteFunc(ps[i].Sessions, func(s backend.Session) bool { _, closed := m.closedHere[s.ID]; return closed })
	}
	return slices.DeleteFunc(ps, func(p backend.Project) bool { _, closed := m.closedHere[p.ID]; return closed }), pruned
}

// listed reports whether ps holds the project id, or the session id.
func listed(ps []backend.Project, id string, session bool) bool {
	return slices.ContainsFunc(ps, func(p backend.Project) bool {
		return p.ID == id || session && slices.ContainsFunc(p.Sessions, func(s backend.Session) bool { return s.ID == id })
	})
}

// closedHereMatching is what Recent offers of the projects closed here: those
// of a server the window holds, whose name or path holds term.
func (m *model) closedHereMatching(term string) []backend.RecentProject {
	m.mu.Lock()
	defer m.mu.Unlock()
	term = strings.ToLower(term)
	var rows []backend.RecentProject
	for id, r := range m.closedHere {
		if isSessionEntry(r) || m.servers[backend.ServerOf(id)] == nil {
			continue
		}
		if strings.Contains(strings.ToLower(r.Name), term) || strings.Contains(strings.ToLower(backend.IDOf(r.Path)), term) {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b backend.RecentProject) int { return strings.Compare(a.Name, b.Name) })
	return rows
}

// heldCards are server's session closes not delivered yet, by session id with
// the project each was in.
func (m *model) heldCards(server string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	held := map[string]string{}
	for id, r := range m.closedHere {
		if project, ok := strings.CutPrefix(r.Path, sessionEntryPrefix); ok && backend.ServerOf(id) == server {
			held[id] = project
		}
	}
	return held
}

// deliverClosedCards tells client's server of the cards closed here while it
// was away, and lets go of each entry the server has.
func (u *window) deliverClosedCards(client *backend.Client) {
	for id, project := range u.model.heldCards(client.Server()) {
		go u.deliverClosedCard(client, project, id)
	}
}

func (u *window) deliverClosedCard(client *backend.Client, project, id string) {
	if !u.model.stillHeld(id) {
		return
	}
	if err := client.CloseSession(u.ctx, project, id, u.model.activeOf(project)); err != nil {
		u.logErr("deliver the close of a card", err)
		return
	}
	u.logErr("close terminal", client.CloseTerminal(u.ctx, id))
	u.model.closedThere(u.ctx, id)
}

func (m *model) stillHeld(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, held := m.closedHere[id]
	return held
}

// activeOf is the session the project shows as its active one, "" for none.
func (m *model) activeOf(projectID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == projectID }); i >= 0 {
		return m.projects[i].ActiveSessionID
	}
	return ""
}
