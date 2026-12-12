package main

import (
	"context"
	"errors"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A session marked Cut had a turn running when lich ended. Nothing goes on by
// itself: the person continues it, from the card or from the notice at start.

const cutToastID = "cut-turns"

// icCut is the mark of a cut turn in a card's corner slot.
var icCut = icons.Lucide("circle-dashed")

const cutMarkSize = 14

// cutToast is the notice of the sessions whose turn was cut. openLog is for a
// lich that crashed, nil for one that closed.
func cutToast(names []string, resume, openLog func()) ui.Toast {
	label := i18n.T("shell.cutTurns.continueAll")
	if len(names) == 1 {
		label = i18n.T("shell.cutTurns.continue")
	}
	t := ui.Toast{ID: cutToastID, Variant: ui.ToastInfo, Title: i18n.T("shell.cutTurns.title", i18n.Args{"count": len(names)}), Description: cutNames(names),
		Action:   &ui.ToastButton{Label: label, OnClick: resume},
		Cancel:   &ui.ToastButton{Label: i18n.T("shell.uncleanExitGate.dismiss")},
		Duration: ui.ToastForever}
	if openLog != nil {
		t.Secondary = &ui.ToastButton{Label: i18n.T("shell.uncleanExitGate.openLogFolder"), OnClick: openLog}
	}
	return t
}

// cutNames is names on one line: two of them, and how many more.
func cutNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return i18n.T("shell.cutTurns.two", i18n.Args{"first": names[0], "second": names[1]})
	}
	return i18n.T("shell.cutTurns.more", i18n.Args{"first": names[0], "second": names[1], "count": len(names) - 2})
}

// continueTurnEntries lead the menu of a card whose turn was cut.
func continueTurnEntries(sv *sessionView, act *sidebarAction) []ui.MenuEntry {
	if !sv.Cut {
		return nil
	}
	return []ui.MenuEntry{{Label: i18n.T("shell.cutTurns.continue"), Icon: icMenuResume, OnClick: func() { act.resume = sv.ID }}, {Kind: ui.MenuSeparator}}
}

// listCut takes the sessions of this computer whose turn was cut as the ones
// the notice names, and answers what their cards are called, in the projects'
// order. A server's are marked on their cards alone.
func (m *model) listCut() (names []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cutListed = nil
	for _, p := range m.projects {
		for _, s := range p.Sessions {
			if !s.Cut || backend.ServerOf(s.ID) != "" {
				continue
			}
			name := s.Label
			if name == "" {
				name = i18n.T("shell.projectEvents.unlabeledSession")
			}
			m.cutListed, names = append(m.cutListed, s.ID), append(names, name)
		}
	}
	return names
}

// stillCut is the sessions the notice named whose turn is still cut.
func (m *model) stillCut() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	for _, id := range m.cutListed {
		if p, i := m.sessionAt(id); p != nil && p.Sessions[i].Cut {
			ids = append(ids, id)
		}
	}
	return ids
}

// settleCutNotice takes the notice down once none of the sessions it named is
// cut any more, continued or closed.
func (m *model) settleCutNotice() {
	if m.dismissToast != nil && len(m.stillCut()) == 0 {
		m.dismissToast(cutToastID)
	}
}

// cutEvent takes a session's cut mark.
func (m *model) cutEvent(c api.SessionCut) {
	m.editSession(c.ID, func(s *backend.Session) { s.Cut = c.Cut })
	m.settleCutNotice()
}

// continueTurns continues the turns of ids one after the other: each is an
// agent that starts and goes to work.
func (u *window) continueTurns(ids []string) {
	for _, id := range ids {
		u.continueTurn(id)
	}
}

// continueTurn asks session id to go on with the turn lich ended under,
// starting it off screen. One whose checkout or conversation is gone comes up
// on screen instead, where its first view says so.
func (u *window) continueTurn(id string) {
	s, ok := u.model.sessionViewOf(id)
	if !ok || !s.Cut {
		return
	}
	resume, ok := u.gate.resume(u.ctx, s)
	if !ok {
		u.focusSession(s.projectID, id)
		return
	}
	if s.View != api.ViewChat {
		if err := u.terms.start(u.ctx, s, resume, 0, 0); err != nil {
			u.logErr("start session off screen", err)
			u.focusSession(s.projectID, id)
			return
		}
	}
	err := errors.New(i18n.T("sidebar.worktreeDialog.neverPrompted"))
	if u.awaitPrompt(id) {
		// The agent may have opened another conversation than the one asked for,
		// which took the mark: there is nothing to send, and its view says why.
		if now, ok := u.model.sessionViewOf(id); ok && !now.Cut {
			u.focusSession(s.projectID, id)
			return
		}
		err = u.client.For(id).Request(u.ctx, api.RequestOptions{SessionID: id, Topic: api.RequestResume})
	}
	if err != nil {
		t := handoffLostToast(err)
		t.Action = u.openPRButton(s.projectID, id)
		u.toaster.Show(t)
	}
}

// resume releases s's spawn into its conversation with no prompt, the person
// having asked to go on with it, and answers with the conversation. False
// leaves s to its first view: there is nothing to go on with.
func (g *spawnGate) resume(ctx context.Context, s sessionView) (conversation string, ok bool) {
	live, err := g.probe.Live(ctx, s.ID)
	logGateErr("live check", err)
	if !live {
		switch spawnDecision(ctx, g.probe, s.path, s.Session) {
		case spawnPark, spawnFresh:
			return "", false
		}
		if !resumable(s.Session) {
			return "", false
		}
		conversation = s.ProviderSessionID
	}
	g.mu.Lock()
	if g.asking != nil && g.asking.ID == s.ID {
		g.asking = nil
	}
	g.releaseLocked(s.ID, conversation)
	g.mu.Unlock()
	g.invalidate()
	return conversation, true
}
