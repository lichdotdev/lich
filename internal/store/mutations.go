package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"

	"github.com/lichdotdev/lich/internal/events"
)

// now is time.Now, replaced in tests: a close stamps the row with it, and a
// test about the order that stamp produces cannot wait out a real second.
var now = time.Now

// nextSessionPosition is the position a newly inserted session takes: after the
// project's last one, so a new card appends to the list even once the user has
// dragged the others around. A subquery rather than a read-then-write, so the
// order can never be decided against a stale count.
const nextSessionPosition = `(SELECT COALESCE(MAX(position), -1) + 1 FROM sessions WHERE project_id = ?)`

// folderColor is the color the cards a folder draws share, "" when they differ:
// a folder has no color of its own, so a session born in one without it would
// take it off the folder.
const folderColor = `(SELECT CASE WHEN COUNT(DISTINCT color) = 1 THEN MAX(color) ELSE '' END FROM sessions
	WHERE project_id = ? AND folder = ? AND folder <> '' AND is_open = 1 AND pinned = 0)`

// setActiveSessionSQL is shared by the transactional helper below and the
// standalone SetActiveSession, so the two can never drift apart.
const setActiveSessionSQL = `UPDATE projects SET active_session_id = ? WHERE id = ?`

// setActiveSession points a project at the session that should hold focus. Every
// mutation that adds, parks or removes a session ends by calling it inside the
// same transaction: the active id and the session set have to move together, or
// a reload restores a project focused on a session that is no longer there.
func setActiveSession(tx *sql.Tx, projectID, sessionID string) error {
	if _, err := tx.Exec(setActiveSessionSQL, sessionID, projectID); err != nil {
		return fmt.Errorf("set active session of %q: %w", projectID, err)
	}
	return nil
}

// AddProject persists a newly opened project and marks it open. Reopening a
// previously closed project keeps its stored sessions, name, path and tab
// position intact — only is_open flips back to 1. A brand-new project takes the
// position after the last one, so it opens as the rightmost tab.
func (s *Service) AddProject(_ context.Context, opts api.AddProjectOptions) (api.None, error) {
	_, err := s.db.Exec(
		`INSERT INTO projects (id, name, path, is_open, position)
		 VALUES (?, ?, ?, 1, (SELECT COALESCE(MAX(position), -1) + 1 FROM projects))
		 ON CONFLICT(id) DO UPDATE SET is_open = 1, name = excluded.name, path = excluded.path`,
		opts.ID, opts.Name, opts.Path,
	)
	if err != nil {
		return api.None{}, fmt.Errorf("add project %q: %w", opts.ID, err)
	}
	events.Send(s.projectHasChanged, api.ProjectAddedEvent, ProjectAdded{ID: opts.ID, Name: opts.Name, Path: opts.Path})
	return api.None{}, nil
}

// CloseProject marks a project closed without deleting it or its sessions, so it
// can be reopened later with its session state restored. closed_seq is what
// orders the reopen menu; a counter rather than a timestamp, so two closes in
// the same second still order.
func (s *Service) CloseProject(_ context.Context, opts api.ProjectIDOptions) (api.None, error) {
	res, err := s.db.Exec(
		`UPDATE projects
		    SET is_open = 0,
		        closed_seq = (SELECT COALESCE(MAX(closed_seq), 0) + 1 FROM projects)
		  WHERE id = ?`,
		opts.ID,
	)
	if err != nil {
		return api.None{}, fmt.Errorf("close project %q: %w", opts.ID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		events.Send(s.projectHasChanged, api.ProjectClosedEvent, ProjectClosed{ID: opts.ID})
	}
	return api.None{}, nil
}

// DeleteProject removes a project and, through ON DELETE CASCADE, its sessions.
// Closing keeps a project for a later reopen; this is for the row that outlived
// the directory it points at, which nothing can reopen anymore.
//
// Its settings go by hand, because the settings table carries no foreign key and
// a project id is derived from its path: a directory recreated where a deleted
// one stood would otherwise inherit that project's provider, gh account and
// binary overrides with nothing in the UI saying where they came from. An empty
// id is refused for the same reason — it is the global scope, and deleting a
// project must never take every global setting with it.
//
// Both deletes are one transaction: the settings are only orphaned once the
// project they belong to is gone, so a failure between them would leave the row
// standing with its provider, gh account and binary overrides silently wiped.
func (s *Service) DeleteProject(id string) error {
	if id == globalScope {
		return fmt.Errorf("delete project: empty id")
	}
	s.noteForfeitedSchedules(`project_id = ?`, id)
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM settings WHERE project_id = ?`, id); err != nil {
			return fmt.Errorf("delete project settings %q: %w", id, err)
		}
		if _, err := tx.Exec(`DELETE FROM projects WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete project %q: %w", id, err)
		}
		return nil
	})
}

// AddSession inserts a session, makes it the project's active one and records the
// project's next label counter, all atomically.
// Kind selects what the session's PTY runs (a provider id or "shell"); empty
// defaults to "claude", which is the schema's own default and the answer for a
// caller that reached this over RPC without one. Path is the session's working
// directory when it lives in a git worktree; empty means the project's.
// The session takes the position after the project's last one, so it appends to
// the card list even once the user has dragged the others around.
// opts.Sandbox is whether this session runs confined ("on"/"off", empty to follow the
// provider's rung). It is written with the row rather than after it because the
// PTY reads it on the very first spawn: a second call would race the card the
// insert is about to put on screen, and lose that race silently — the session
// would open unconfined and stay that way until something respawned it.
func (s *Service) AddSession(_ context.Context, opts api.AddSessionOptions) (api.None, error) {
	return api.None{}, s.addSession(opts.ProjectID, opts.SessionID, opts.Label, opts.Kind, opts.Path, opts.NextSeq, "", "", opts.Sandbox, "", birthPick{})
}

// AddSessionInFolder is AddSession for a session opened into a folder (a
// folder's +). The folder is written with the row rather than after it: filing
// is an UPDATE, and a lich that died between the two would bring the session
// back unfiled.
func (s *Service) AddSessionInFolder(_ context.Context, opts api.AddSessionInFolderOptions) (api.None, error) {
	return api.None{}, s.addSession(opts.ProjectID, opts.SessionID, opts.Label, opts.Kind, opts.Path, opts.NextSeq, "", "", opts.Sandbox, opts.Folder, birthPick{opts.Model, opts.Effort})
}

// AddSessionFrom is AddSession for a session opened by delegation: opts.OriginID is
// the session that asked for it and opts.OriginLabel what that session was called at
// the time. Both are written with the row rather than after it, so a card can
// never exist without the origin it was created with; opts.Folder, "" for none, is
// written with it for AddSessionInFolder's reason.
//
// It is a second entry point rather than two more arguments on AddSession
// because the window — the only caller reaching this over RPC — never has an
// origin to pass. Only internal/spawn does.
func (s *Service) AddSessionFrom(_ context.Context, opts api.AddSessionFromOptions) (api.None, error) {
	// No sandbox answer: a delegated session is opened by another session, which
	// has nobody to ask, so it follows the provider's rung like every other
	// caller that cannot put the question on screen.
	return api.None{}, s.addSession(opts.ProjectID, opts.SessionID, opts.Label, opts.Kind, opts.Path, opts.NextSeq, opts.OriginID, opts.OriginLabel, "", opts.Folder, birthPick{})
}

// birthPick is a model and effort chosen for one session, "" for the
// preference.
type birthPick struct{ model, effort string }

// addSession is the one insert behind every entry point.
func (s *Service) addSession(
	projectID, sessionID, label, kind, path string, nextSeq int, originID, originLabel, sandbox, folder string, pick birthPick,
) error {
	if kind == "" {
		kind = providers.Claude
	}
	if err := s.SessionRefused(kind); err != nil {
		return err
	}
	if sandbox != SessionConfined && sandbox != SessionUnconfined {
		sandbox = ""
	}
	// The profile is a birth value like the model: the project's setting moving
	// later does not move a session that already has a conversation.
	profile := s.bornProfile(kind, projectID)
	// With the row for the sandbox's reason: the first spawn reads it, a chat's
	// or a terminal's.
	view := s.bornView(kind, projectID)
	// A chat is born on the model and effort preferred for its project and
	// profile; a terminal is left to the provider's own configuration, which the user set there.
	model, effort := "", ""
	if view == api.ViewChat && providers.Known(kind) {
		model = cmp.Or(pick.model, s.ProviderModel(kind, projectID, profile))
		effort = cmp.Or(pick.effort, s.ProviderEffort(kind, projectID, profile))
	}
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			`INSERT INTO sessions (id, project_id, label, kind, path, origin_session_id, origin_label, sandbox, folder, profile, model, effort, view, color, position)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, `+folderColor+`, `+nextSessionPosition+`)`,
			sessionID, projectID, label, kind, path, originID, originLabel, sandbox, folder, profile, model, effort, view, projectID, folder, projectID,
		); err != nil {
			return fmt.Errorf("insert session %q: %w", sessionID, err)
		}
		// Not setActiveSession: the label counter moves with the insert too, and
		// one statement is what keeps the pair atomic.
		if _, err := tx.Exec(
			`UPDATE projects SET active_session_id = ?, next_seq = ? WHERE id = ?`,
			sessionID, nextSeq, projectID,
		); err != nil {
			return fmt.Errorf("update project %q counters: %w", projectID, err)
		}
		return nil
	})
}

// DeleteSession removes a session for good and sets the project's active session
// to activeID (the neighbor the window picked, or "" when none remain).
func (s *Service) DeleteSession(projectID, sessionID, activeID string) error {
	s.noteForfeitedSchedules(`id = ?`, sessionID)
	gone := s.filesKeysWhere(`id = ?`, sessionID)
	followed := s.followedSessions(`id = ?`, sessionID)
	if err := s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM sessions WHERE id = ?`, sessionID); err != nil {
			return fmt.Errorf("delete session %q: %w", sessionID, err)
		}
		return setActiveSession(tx, projectID, activeID)
	}); err != nil {
		return err
	}
	s.sessionIsGone(gone...)
	s.tellSessionsShut(followed)
	return nil
}

// CloseSession parks a session instead of deleting it: is_open flips to 0, which
// hides it from LoadState while keeping its row — and its provider session id —
// intact for a later resume. The project's active session moves to opts.ActiveID (the
// neighbor the window picked).
//
// Every close lands here. DeleteSession is what the checkout's own removal uses,
// where the row must not outlive the directory it points at.
//
// closed_at is stamped in the same statement rather than after it: it is what
// orders the history the parked row exists to appear in, and a row parked
// without one sorts as if it had been closed before everything else. The branch
// is stamped with it, and this is the only place it ever is — the history search
// runs in SQL, so a branch nothing wrote down cannot be typed to find the row
// showing it.
//
// The conversation is indexed here too, and this is the only place it ever is:
// a parked session's transcript is read once, bounded, and written into the FTS
// index the history search matches on (transcripts.go). Doing it at the close is
// what keeps a search off the disk entirely: the alternative is reading every
// parked session's transcript on every character typed.
//
// git and the transcript are both asked before the transaction opens: the store
// holds a single connection, and a subprocess or a 32 MB read under the write
// lock stalls every other caller for as long as it takes.
func (s *Service) CloseSession(_ context.Context, opts api.ParkSessionOptions) (api.None, error) {
	branch := s.SessionBranch(opts.SessionID)
	s.indexTranscript(opts.SessionID)
	followed := s.followedSessions(`id = ?`, opts.SessionID)
	err := s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			`UPDATE sessions SET is_open = 0, closed_at = ?, parked_branch = ? WHERE id = ?`,
			now().Unix(), branch, opts.SessionID,
		); err != nil {
			return fmt.Errorf("close session %q: %w", opts.SessionID, err)
		}
		return setActiveSession(tx, opts.ProjectID, opts.ActiveID)
	})
	if err == nil {
		s.tellSessionsShut(followed)
	}
	return api.None{}, err
}

// SessionBranch names the branch of the checkout a session is running in: for
// the row about to be parked, and for the report a subagent sends home
// (internal/relay). A session with no path of its own runs in its
// project's directory, which is then the checkout to ask about.
//
// Every failure answers "": a store without the wiring, a session id nothing
// matches, a directory git cannot name a branch for. None of them is worth
// refusing a close over — the row loses the branch as a search term and keeps
// everything else.
func (s *Service) SessionBranch(sessionID string) string {
	if s.branchOf == nil {
		return ""
	}
	var path string
	if err := s.db.QueryRow(
		`SELECT CASE WHEN s.path <> '' THEN s.path ELSE p.path END
		   FROM sessions s JOIN projects p ON p.id = s.project_id
		  WHERE s.id = ?`,
		sessionID,
	).Scan(&path); err != nil || path == "" {
		return ""
	}
	return s.branchOf(path)
}

// ForgetSession deletes one parked session for good, with every other parked
// copy of its conversation: the history lists a conversation once
// (ClosedSessions), so a copy left behind would take the forgotten row's place.
// It is the way out for the row whose checkout was removed behind lich's back:
// nothing can resume it, and PurgeWorktreeSessions never ran for it because the
// removal never went through the app.
//
// is_open = 0 is the whole guard: a session on screen is closed, never
// forgotten, so an id belonging to a live card matches nothing here. A row that
// was already gone is not an error, and only the rows a delete actually removed
// are reported gone.
func (s *Service) ForgetSession(_ context.Context, opts api.SessionIDOptions) (api.None, error) {
	const parkedCopies = `is_open = 0 AND (id = ? OR (provider_session_id <> '' AND provider_session_id =
		(SELECT provider_session_id FROM sessions WHERE id = ? AND is_open = 0)))`
	s.noteForfeitedSchedules(parkedCopies, opts.ID, opts.ID)
	gone := s.filesKeysWhere(parkedCopies, opts.ID, opts.ID)
	if _, err := s.db.Exec(`DELETE FROM sessions WHERE `+parkedCopies, opts.ID, opts.ID); err != nil {
		return api.None{}, fmt.Errorf("forget session %q: %w", opts.ID, err)
	}
	s.sessionIsGone(gone...)
	return api.None{}, nil
}

// ReopenWorktreeSession resumes the session parked for the worktree at opts.Path,
// the last one closed there. Returns nil when nothing is parked at opts.Path — the
// caller then opens a brand-new session.
//
// An empty opts.Path is refused, and that guard is load-bearing for the same reason
// PurgeWorktreeSessions carries one: a project's own sessions are stored with no
// path, so an unguarded lookup would answer the worktree picker with a parked
// session that never lived in a worktree at all.
func (s *Service) ReopenWorktreeSession(_ context.Context, opts api.ReopenWorktreeSessionOptions) (*Session, error) {
	if opts.Path == "" {
		return nil, nil
	}
	return s.reopen(opts.NewSessionID,
		`WHERE project_id = ? AND path = ? AND is_open = 0 ORDER BY rowid DESC LIMIT 1`,
		opts.ProjectID, opts.Path)
}

// ReopenSession resumes one parked session by its own id — the history list's
// door, where the row was picked rather than looked up. Returns nil when no
// parked session has that id, which is what a row already resumed in another
// window looks like.
//
// Deliberately not scoped to a project: the row names its own, and that is the
// only answer that stays right for a session parked in a project the caller is
// not looking at — which is most of the history.
func (s *Service) ReopenSession(_ context.Context, opts api.ReopenSessionOptions) (*Session, error) {
	return s.reopen(opts.NewSessionID, `WHERE id = ? AND is_open = 0`, opts.SessionID)
}

// reopen is the resume behind both doors: it finds one parked session with the
// given WHERE clause and re-adds it to the workspace under a fresh id
// (newSessionID), carrying over the old label, kind, path, provider session id,
// label_auto flag, model, effort, ultracode, subagent depth, sandbox, profile, pin, origin and scheduled prompt.
// The fresh id is deliberate: it makes the window treat the card as
// never-spawned, so its resume prompt fires and the provider conversation
// continues instead of starting cold.
//
// A parked row whose conversation an open session already runs is left parked,
// and that open session is returned instead: the caller finds the id already
// on screen and focuses it, where a second card would write into the same
// transcript as the first.
func (s *Service) reopen(newSessionID, where string, args ...any) (*Session, error) {
	var restored *Session
	var holderProject, holderID, movedBot string
	var movedDeliveries bool
	err := s.tx(func(tx *sql.Tx) error {
		var old Session
		// label_auto rides along so a user rename survives the park/resume
		// cycle — reinserting without it would reset to 1 and let the ai-title
		// stomp the chosen name, breaking SetSessionTitle's contract.
		//
		// model, effort, ultracode and the subagent depth ride along for the same reason, one rung lower:
		// they are what the session was born with, and a resumed card that the
		// user restarts as a new conversation starts on them again.
		//
		// The scheduled prompt rides along because the row is the only copy of
		// what the user parked there: parking a session is not cancelling its
		// reminder, and a resume that dropped it forfeited the prompt with
		// nothing anywhere saying so. One that came due while the session was
		// parked is typed on the resumed card's first free prompt, exactly like
		// one that came due while lich was closed (internal/relay, deliverDue).
		//
		// The fork cost offset rides along with the ledgers it nets: the copied
		// history is still in this session's transcript after a resume, so a row
		// that came back without it would bill the fork for its parent again.
		//
		// project_id is read rather than passed: reopening by id knows only the
		// session, and the row is what says where it belongs.
		//
		// The files key rides along because the paths of the session's dropped
		// copies and artifacts are in the conversation it resumes: a fresh key
		// would leave every one of them naming a directory no row holds.
		var labelAuto int
		var projectID, model, effort, sandbox, folder, color, profile, filesID, view, chatMode, gitBot, gitKept string
		var ultracode, lean bool
		var subagent int
		var forkOffset float64
		row := tx.QueryRow(
			`SELECT id, project_id, label, kind, path, provider_session_id, label_auto,
			        model, effort, ultracode, subagent, sandbox, pinned, folder, color, origin_session_id, origin_label,
			        forked, scheduled_at, scheduled_prompt, scheduled_by, fork_cost_offset, profile,
			        watch_on, watch_prompt, watch_by, watch_runs, watch_pr, watch_seen,
			        CASE files_id WHEN '' THEN id ELSE files_id END, view, chat_mode, lean, git_bot, git_kept
			   FROM sessions `+where,
			args...,
		)
		if err := row.Scan(
			&old.ID, &projectID, &old.Label, &old.Kind, &old.Path, &old.ProviderSessionID,
			&labelAuto, &model, &effort, &ultracode, &subagent, &sandbox, &old.Pinned, &folder, &color,
			&old.OriginSessionID, &old.OriginLabel, &old.Forked,
			&old.ScheduledAt, &old.ScheduledPrompt, &old.ScheduledBy, &forkOffset, &profile,
			&old.Watch.On, &old.Watch.Prompt, &old.Watch.By, &old.Watch.Runs, &old.Watch.PR, &old.Watch.Seen,
			&filesID, &view, &chatMode, &lean, &gitBot, &gitKept,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil // nothing parked; caller creates a new session
			}
			return fmt.Errorf("find parked session: %w", err)
		}
		if old.ProviderSessionID != "" {
			err := tx.QueryRow(
				`SELECT project_id, id FROM sessions WHERE provider_session_id = ? AND is_open = 1 LIMIT 1`,
				old.ProviderSessionID,
			).Scan(&holderProject, &holderID)
			if err == nil {
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("find the session holding %q: %w", old.ProviderSessionID, err)
			}
		}
		// The cost ledgers are read out before the row goes, because deleting it
		// cascades them away — and a resumed session that forgot what it spent
		// would restate its total from zero over the same conversation.
		ledgers, err := costLedgers(tx, old.ID)
		if err != nil {
			return err
		}
		billed, err := costResponses(tx, old.ID)
		if err != nil {
			return err
		}
		// Hands-on time rides along for the same reason, one row over: the work
		// this session was worked through is the user's, and a resume that
		// dropped it would restart the clock on a session they have been at all
		// day.
		handsOn, err := handsOnOf(tx, old.ID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE session_pull_requests SET session_id = ? WHERE session_id = ?`, newSessionID, old.ID); err != nil {
			return fmt.Errorf("move the pull requests of %q: %w", old.ID, err)
		}
		if movedDeliveries, err = moveDeliveries(tx, old.ID, newSessionID); err != nil {
			return err
		}
		moved, err := moveBotRows(tx, old.ID, newSessionID)
		if err != nil {
			return err
		}
		if moved {
			movedBot = old.ID
		}
		if _, err := tx.Exec(`DELETE FROM sessions WHERE id = ?`, old.ID); err != nil {
			return fmt.Errorf("drop parked session %q: %w", old.ID, err)
		}
		// closed_at is left to its default: the reinserted row is open again, and
		// a resume that carried the old stamp over would date the next close
		// before it happened.
		// pinned rides along too: the pin holds "until it is unpinned" (Session),
		// and a park by `lich close` — the one close the sidebar's withheld
		// affordance does not stop — is not that. The folder rides along for the
		// same reason: where the user filed a session is not something closing it
		// undoes, and a resume that dropped it would land the card back among the
		// checkout's own, which is exactly the pile the folder was made to break up.
		if _, err := tx.Exec(
			`INSERT INTO sessions
			   (id, project_id, label, kind, path, provider_session_id, label_auto,
			    model, effort, ultracode, subagent, sandbox, pinned, folder, color, origin_session_id, origin_label,
			    forked, scheduled_at, scheduled_prompt, scheduled_by, fork_cost_offset, profile,
			    watch_on, watch_prompt, watch_by, watch_runs, watch_pr, watch_seen, files_id, view, chat_mode, lean, git_bot, git_kept, position)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, `+nextSessionPosition+`)`,
			newSessionID, projectID, old.Label, old.Kind, old.Path, old.ProviderSessionID, labelAuto,
			model, effort, ultracode, subagent, sandbox, old.Pinned, folder, color, old.OriginSessionID, old.OriginLabel,
			old.Forked, old.ScheduledAt, old.ScheduledPrompt, old.ScheduledBy, forkOffset, profile,
			old.Watch.On, old.Watch.Prompt, old.Watch.By, old.Watch.Runs, old.Watch.PR, old.Watch.Seen, filesID, view, chatMode, lean, gitBot, gitKept, projectID,
		); err != nil {
			return fmt.Errorf("reinsert session %q: %w", newSessionID, err)
		}
		if err := restoreCostLedgers(tx, newSessionID, ledgers); err != nil {
			return err
		}
		if err := restoreCostResponses(tx, newSessionID, billed); err != nil {
			return err
		}
		if err := restoreHandsOn(tx, newSessionID, handsOn); err != nil {
			return err
		}
		for _, table := range []string{"usage_daily", "usage_fork_pending", "usage_owed", "usage_recount", "usage_covered"} {
			if _, err := tx.Exec(`UPDATE `+table+` SET session_id = ? WHERE session_id = ?`, newSessionID, old.ID); err != nil {
				return fmt.Errorf("move the usage of %q: %w", old.ID, err)
			}
		}
		if err := setActiveSession(tx, projectID, newSessionID); err != nil {
			return err
		}
		restored = &Session{
			ID:                newSessionID,
			Label:             old.Label,
			Kind:              old.Kind,
			Path:              old.Path,
			ProviderSessionID: old.ProviderSessionID,
			Sandbox:           sandbox,
			Pinned:            old.Pinned,
			Folder:            folder,
			Color:             color,
			Profile:           profile,
			OriginSessionID:   old.OriginSessionID,
			OriginLabel:       old.OriginLabel,
			Forked:            old.Forked,
			ScheduledAt:       old.ScheduledAt,
			ScheduledPrompt:   old.ScheduledPrompt,
			ScheduledBy:       old.ScheduledBy,
			Watch:             old.Watch,
			View:              view,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if holderID != "" {
		return s.openSession(holderProject, holderID)
	}
	if movedDeliveries && s.deliveriesMoved != nil {
		s.deliveriesMoved()
	}
	if movedBot != "" && s.botMoved != nil {
		s.botMoved(movedBot, newSessionID)
	}
	return restored, nil
}

// openSession is the open session id of projectID, as LoadState reads it.
func (s *Service) openSession(projectID, id string) (*Session, error) {
	sessions, err := s.sessionsOf(projectID)
	if err != nil {
		return nil, err
	}
	for i := range sessions {
		if sessions[i].ID == id {
			return &sessions[i], nil
		}
	}
	return nil, fmt.Errorf("session %q is no longer open", id)
}

// PurgeWorktreeSessions deletes every session row for the worktree at opts.Path in a
// project — the live one and any parked leftovers alike — so removing a worktree
// never strands a hidden row that a later resume could resurrect against a
// checkout that no longer exists. The empty-path guard is load-bearing: a
// project's own sessions carry no path, so an unguarded delete would wipe them
// all. Idempotent — no matching rows is not an error.
func (s *Service) PurgeWorktreeSessions(_ context.Context, opts api.WorktreeSessionsOptions) (api.None, error) {
	if opts.Path == "" {
		return api.None{}, nil
	}
	s.noteForfeitedSchedules(`project_id = ? AND path = ?`, opts.ProjectID, opts.Path)
	// Read before the delete, because what hangs off a session outside the
	// database is keyed by its files key and the rows are about to be gone.
	gone := s.filesKeysWhere(`project_id = ? AND path = ?`, opts.ProjectID, opts.Path)
	followed := s.followedSessions(`project_id = ? AND path = ?`, opts.ProjectID, opts.Path)
	if _, err := s.db.Exec(
		`DELETE FROM sessions WHERE project_id = ? AND path = ?`, opts.ProjectID, opts.Path,
	); err != nil {
		return api.None{}, fmt.Errorf("purge worktree sessions for %q: %w", opts.Path, err)
	}
	s.sessionIsGone(gone...)
	s.tellSessionsShut(followed)
	return api.None{}, nil
}

// filesKeysWhere lists the files keys of the sessions a delete with the same
// WHERE is about to remove. Only asked when something is listening for deleted
// sessions, so a store without that wiring runs the query it always ran. A
// failed read costs the cleanup, never the delete.
func (s *Service) filesKeysWhere(where string, args ...any) []string {
	if s.sessionGone == nil {
		return nil
	}
	rows, err := s.db.Query(`SELECT CASE files_id WHEN '' THEN id ELSE files_id END FROM sessions WHERE `+where, args...)
	if err != nil {
		slog.Warn("list sessions to delete", "err", err)
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			slog.Warn("scan session id to delete", "err", err)
			return ids
		}
		ids = append(ids, id)
	}
	return ids
}

// RenameSession updates a session's display label from an explicit user rename.
// It clears label_auto so the automatic ai-title (SetSessionTitle) never stomps
// a name the user chose.
func (s *Service) RenameSession(_ context.Context, opts api.LabelSessionOptions) (api.None, error) {
	if _, err := s.db.Exec(
		`UPDATE sessions SET label = ?, label_auto = 0 WHERE id = ?`,
		opts.Label, opts.SessionID,
	); err != nil {
		return api.None{}, fmt.Errorf("rename session %q: %w", opts.SessionID, err)
	}
	if s.sessionRenamed != nil {
		s.sessionRenamed(opts.SessionID, opts.Label)
	}
	return api.None{}, nil
}

// SetSessionPinned pins or unpins a session — the flag the sidebar reads to
// hoist a card to the head of the list, and to withhold its close affordances.
// It leaves position untouched, so an unpinned session falls back to the slot
// the last drag gave it rather than landing wherever the pinned block ended.
func (s *Service) SetSessionPinned(_ context.Context, opts api.SessionPinnedOptions) (api.None, error) {
	if _, err := s.db.Exec(
		`UPDATE sessions SET pinned = ? WHERE id = ?`, opts.Pinned, opts.SessionID,
	); err != nil {
		return api.None{}, fmt.Errorf("set session %q pinned: %w", opts.SessionID, err)
	}
	return api.None{}, nil
}

// SetSessionFolder files a session under a folder, or takes it out of one with
// an empty name — the sidebar block the user groups by assignment rather than
// by checkout. A session is in at most one folder, so this is a write, never an
// append.
//
// The name is not looked up anywhere: a folder is the set of sessions carrying
// its name, so filing the first session under a name is what creates it and
// taking the last one out is what ends it. Nothing here trims or folds case —
// the window hands over a name the user picked from its own list of them, and a
// second name differing by a space is a second folder they can see and rename.
func (s *Service) SetSessionFolder(_ context.Context, opts api.SessionFolderOptions) (api.None, error) {
	if _, err := s.db.Exec(
		`UPDATE sessions SET folder = ? WHERE id = ?`, opts.Folder, opts.SessionID,
	); err != nil {
		return api.None{}, fmt.Errorf("set session %q folder: %w", opts.SessionID, err)
	}
	return api.None{}, nil
}

// SetSessionColor paints a session's card with a palette colour, or hands it
// back to the theme with an empty name. The name is stored as given: the
// palette lives in the window, which draws a name it does not know as no colour
// at all.
func (s *Service) SetSessionColor(_ context.Context, opts api.SessionColorOptions) (api.None, error) {
	if _, err := s.db.Exec(
		`UPDATE sessions SET color = ? WHERE id = ?`, opts.Color, opts.SessionID,
	); err != nil {
		return api.None{}, fmt.Errorf("set session %q color: %w", opts.SessionID, err)
	}
	return api.None{}, nil
}

// ColorFolder paints every session filed under one project's folder, as the
// window's folder "Color" does card by card, and returns the ids it painted.
// A folder has no colour of its own: it shows the one its cards share.
func (s *Service) ColorFolder(projectID, folder, color string) ([]string, error) {
	if folder == "" {
		return nil, fmt.Errorf("color folder: no folder named")
	}
	painted, err := s.updatedIDs(
		`UPDATE sessions SET color = ? WHERE project_id = ? AND folder = ? RETURNING id`,
		color, projectID, folder,
	)
	if err != nil {
		return nil, fmt.Errorf("color folder %q in %q: %w", folder, projectID, err)
	}
	return painted, nil
}

// RenameFolder renames one project's folder, and takes it apart when `opts.To` is
// empty — ungrouping every session filed under it in one write.
//
// Scoped to a project because the name is the identity: two projects can both
// hold an "Apps" folder, and renaming one must not reach into the other. Parked
// sessions are rewritten along with the open ones (no is_open clause): a
// resumed session comes back into the folder it was filed under, which has to
// be the folder's name now rather than the one it wore at the close.
//
// An empty `opts.From` is refused, or the call would sweep every unfiled session in
// the project into a folder nobody asked for.
//
// It returns the ids of every row it rewrote, parked ones included. They come
// from the write itself rather than a read before it: a session filed under
// `opts.From` in between is moved too, and a caller announcing the move from its own
// earlier read would leave that card behind.
func (s *Service) RenameFolder(_ context.Context, opts api.RenameProjectFolderOptions) ([]string, error) {
	if opts.From == "" {
		return nil, fmt.Errorf("rename folder: no folder named")
	}
	moved, err := s.updatedIDs(
		`UPDATE sessions SET folder = ? WHERE project_id = ? AND folder = ? RETURNING id`,
		opts.To, opts.ProjectID, opts.From,
	)
	if err != nil {
		return nil, fmt.Errorf("rename folder %q in %q: %w", opts.From, opts.ProjectID, err)
	}
	return moved, nil
}

// updatedIDs runs an UPDATE ending in RETURNING id and collects the ids it
// rewrote: what a folder-wide write reports, rather than a read taken before
// it, so a card filed in between is answered for too.
func (s *Service) updatedIDs(query string, args ...any) ([]string, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetSessionUnread records whether a session's last finished turn is still
// waiting to be read: the mark behind the card's solid ring. Two writers, one
// edge each. The terminal service sets it on a turn's own boundaries, so a turn
// that ends with no window attached is still news when one opens; the window
// clears it when the card is read, which is the only side that knows what the
// user looked at.
//
// A session whose row is gone matches nothing, which is not an error: a card
// closed between a turn ending and this write has no mark left to carry. Nor
// does one whose turn was cut: the lich a restart replaces still reports its
// chats' ends after its successor marked them, and a cut turn never finished.
func (s *Service) SetSessionUnread(_ context.Context, opts api.SessionUnreadOptions) (api.None, error) {
	if _, err := s.db.Exec(
		`UPDATE sessions SET unread = ? WHERE id = ? AND NOT (? AND turn = 'cut')`, opts.Unread, opts.SessionID, opts.Unread,
	); err != nil {
		return api.None{}, fmt.Errorf("set session %q unread: %w", opts.SessionID, err)
	}
	return api.None{}, nil
}

// UnreadSessions is the set of sessions whose last finished turn nobody has
// read yet, the mark SetSessionUnread writes.
func (s *Service) UnreadSessions() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT id FROM sessions WHERE unread = 1`)
	if err != nil {
		return nil, fmt.Errorf("read unread sessions: %w", err)
	}
	defer rows.Close()
	unread := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read unread sessions: %w", err)
		}
		unread[id] = true
	}
	return unread, rows.Err()
}

// SetSessionTitle sets a session's label from the provider's ai-title reported
// by the Stop hook, but only while the label is still automatic: a prior
// RenameSession clears label_auto and makes this a no-op, so a user's own name
// is never overwritten. Reports whether the label actually changed, so the
// caller only pushes a UI update when it did.
//
// The label it already carries is excluded in SQL rather than compared here:
// SQLite counts a row it processed even when the write changes nothing, and a
// provider whose title is derived once and re-reported on every turn would
// otherwise take the write lock and emit a title event per turn.
func (s *Service) SetSessionTitle(sessionID, title string) (bool, error) {
	res, err := s.db.Exec(
		`UPDATE sessions SET label = ? WHERE id = ? AND label_auto = 1 AND label != ?`,
		title, sessionID, title,
	)
	if err != nil {
		return false, fmt.Errorf("set session %q title: %w", sessionID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set session %q title rows: %w", sessionID, err)
	}
	return n > 0, nil
}

// SetSessionModel records the model a session runs on, so every spawn that
// starts a new conversation for it (the first view, a restart) repeats the
// flag. A resume does not: the conversation's own model is the provider's to
// restore (terminal.modelArgs).
//
// It is written right after the row is created, and again when the person
// picks another model in the session's chat (internal/chat). A session whose
// row is gone matches nothing and is not an error.
func (s *Service) SetSessionModel(sessionID, model string) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET model = ? WHERE id = ?`, model, sessionID,
	); err != nil {
		return fmt.Errorf("set model on %q: %w", sessionID, err)
	}
	return nil
}

// SessionModel returns the model recorded for a session, or "" for none — which
// is what leaves the provider on its own default. A read failure answers "" for
// the same reason: the model is an override, and the provider's default is the
// safe thing to fall back to.
func (s *Service) SessionModel(sessionID string) string {
	var model sql.NullString
	if err := s.db.QueryRow(
		`SELECT model FROM sessions WHERE id = ?`, sessionID,
	).Scan(&model); err != nil {
		return ""
	}
	return model.String
}

// SetSessionEffort records the reasoning effort a session's provider was asked
// to run at, at birth or in its chat, read back the way SetSessionModel's is.
func (s *Service) SetSessionEffort(sessionID, effort string) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET effort = ? WHERE id = ?`, effort, sessionID,
	); err != nil {
		return fmt.Errorf("set effort on %q: %w", sessionID, err)
	}
	return nil
}

// SessionEffort returns the effort recorded for a session, or "" for none or on
// a read failure, which leaves the provider on its own default as SessionModel does.
func (s *Service) SessionEffort(sessionID string) string {
	var effort string
	if err := s.db.QueryRow(
		`SELECT effort FROM sessions WHERE id = ?`, sessionID,
	).Scan(&effort); err != nil {
		return ""
	}
	return effort
}

// SetSessionUltracode records that a session was opened with ultracode on, so
// every later spawn of it asks for ultracode again.
func (s *Service) SetSessionUltracode(sessionID string) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET ultracode = 1 WHERE id = ?`, sessionID,
	); err != nil {
		return fmt.Errorf("set ultracode on %q: %w", sessionID, err)
	}
	return nil
}

// SessionUltracode reports whether a session was opened with ultracode on. A
// read failure answers false, the provider's own default, as SessionModel does.
func (s *Service) SessionUltracode(sessionID string) bool {
	var on bool
	if err := s.db.QueryRow(
		`SELECT ultracode FROM sessions WHERE id = ?`, sessionID,
	).Scan(&on); err != nil {
		return false
	}
	return on
}

// SetSessionLean marks a session as one lich starts with only what it hands
// it: a channel seat or a routine's session (internal/spawn, OpenLeanSeat),
// which every spawn of it reads (internal/terminal).
func (s *Service) SetSessionLean(sessionID string) error {
	if _, err := s.db.Exec(`UPDATE sessions SET lean = 1 WHERE id = ?`, sessionID); err != nil {
		return fmt.Errorf("set lean on %q: %w", sessionID, err)
	}
	return nil
}

// SessionLean reports whether a session was marked by SetSessionLean. A read
// failure answers false: the session starts as any other.
func (s *Service) SessionLean(sessionID string) bool {
	var on bool
	if err := s.db.QueryRow(`SELECT lean FROM sessions WHERE id = ?`, sessionID).Scan(&on); err != nil {
		return false
	}
	return on
}

// SetSessionSubagentDepth records that a session was opened as another
// session's subagent, depth levels below a session nobody opened as one
// (internal/spawn, OpenSubagent), so every spawn of it, a resume included,
// knows how deep it runs. The subagent column holds the depth; 0 is a session
// nobody opened as a subagent, which is every row written before nesting.
func (s *Service) SetSessionSubagentDepth(sessionID string, depth int) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET subagent = ? WHERE id = ?`, depth, sessionID,
	); err != nil {
		return fmt.Errorf("mark %q as a subagent %d deep: %w", sessionID, depth, err)
	}
	return nil
}

// SessionSubagentDepth is how many subagent levels below a session nobody
// opened as one this session runs, 0 for such a session. A read failure answers
// 0, which leaves the user's setting in charge.
func (s *Service) SessionSubagentDepth(sessionID string) int {
	var depth int
	if err := s.db.QueryRow(
		`SELECT subagent FROM sessions WHERE id = ?`, sessionID,
	).Scan(&depth); err != nil {
		return 0
	}
	return depth
}

// SessionWorker is whether another session opened this one, or it runs as a
// subagent card. A read failure answers false.
func (s *Service) SessionWorker(sessionID string) bool {
	var worker bool
	if err := s.db.QueryRow(
		`SELECT origin_session_id <> '' OR subagent > 0 FROM sessions WHERE id = ?`, sessionID,
	).Scan(&worker); err != nil {
		return false
	}
	return worker
}

// InheritSubagent gives a fork the subagent depth of the session that ran the
// conversation it branches, forkedFrom, when that one was a subagent. The
// fork's row is a fresh insert, so without this a copy of a worker would open
// cards a worker that deep does not.
func (s *Service) InheritSubagent(sessionID, forkedFrom string) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET subagent =
		   (SELECT MAX(subagent) FROM sessions WHERE provider_session_id = ?)
		 WHERE id = ? AND EXISTS
		   (SELECT 1 FROM sessions WHERE provider_session_id = ? AND subagent > 0)`,
		forkedFrom, sessionID, forkedFrom,
	); err != nil {
		return fmt.Errorf("inherit the subagent mark on %q: %w", sessionID, err)
	}
	return nil
}

// MarkForked records that opts.ID was born branching its origin's
// conversation, written by the window that opens the fork along with the row.
// A fork is drawn as its terminal whatever SessionViewKey says: its first start
// branches the conversation, which only the terminal's resume flag does.
func (s *Service) MarkForked(_ context.Context, opts api.SessionIDOptions) (api.None, error) {
	if _, err := s.db.Exec(`UPDATE sessions SET forked = 1, view = '' WHERE id = ?`, opts.ID); err != nil {
		return api.None{}, fmt.Errorf("mark %q forked: %w", opts.ID, err)
	}
	return api.None{}, nil
}

// InheritUltracode turns ultracode on for a fork when the session that ran the
// conversation it branches, forkedFrom, has it on. The fork's row is a fresh
// insert that knows nothing of its parent, and Claude Code drops ultracode on
// --resume, fork included, so without this the copy would run without it.
func (s *Service) InheritUltracode(sessionID, forkedFrom string) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET ultracode = 1 WHERE id = ? AND EXISTS
		   (SELECT 1 FROM sessions WHERE provider_session_id = ? AND ultracode = 1)`,
		sessionID, forkedFrom,
	); err != nil {
		return fmt.Errorf("inherit ultracode on %q: %w", sessionID, err)
	}
	return nil
}

// Session sandbox answers, the row's own spelling. Empty is not one of them: it
// is the absence of an answer, and it means the provider's rung decides.
const (
	// SessionConfined runs this session in the sandbox whatever the rung says.
	SessionConfined = "on"
	// SessionUnconfined runs it on the machine whatever the rung says.
	SessionUnconfined = "off"
)

// SetSessionSandbox records whether one session runs confined, overriding the
// provider's rung for that session alone. It is written when a session is
// opened — the dialog's answer — and read on every later spawn, so a respawn
// after a reload and the resume of a parked worktree session are confined the
// same way the user opened them.
//
// Anything that is not one of the two answers clears the override rather than
// parking an unreadable value: a row that says neither is a row that follows
// the setting, which is the state every session starts in.
func (s *Service) SetSessionSandbox(sessionID, sandbox string) error {
	if sandbox != SessionConfined && sandbox != SessionUnconfined {
		sandbox = ""
	}
	if _, err := s.db.Exec(
		`UPDATE sessions SET sandbox = ? WHERE id = ?`, sandbox, sessionID,
	); err != nil {
		return fmt.Errorf("set sandbox on %q: %w", sessionID, err)
	}
	return nil
}

// SessionSandbox returns the answer recorded for a session, or "" when nobody
// decided for this one and the provider's rung stands. A read failure answers
// "": the row is an override, and deferring to the setting is the honest
// fallback.
func (s *Service) SessionSandbox(sessionID string) string {
	var sandbox sql.NullString
	if err := s.db.QueryRow(
		`SELECT sandbox FROM sessions WHERE id = ?`, sessionID,
	).Scan(&sandbox); err != nil {
		return ""
	}
	return sandbox.String
}

// SessionSpawn is where session sessionID runs: its project, its provider and
// its checkout, the project's own when the row names none.
func (s *Service) SessionSpawn(sessionID string) (projectID, kind, cwd string, err error) {
	err = s.db.QueryRow(
		`SELECT s.project_id, s.kind, CASE s.path WHEN '' THEN p.path ELSE s.path END
		   FROM sessions s JOIN projects p ON p.id = s.project_id WHERE s.id = ?`, sessionID,
	).Scan(&projectID, &kind, &cwd)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", fmt.Errorf("session %q not found", sessionID)
	}
	return projectID, kind, cwd, err
}

// SetSessionView records how session sessionID is drawn, api.ViewChat or
// api.ViewTerminal.
func (s *Service) SetSessionView(sessionID, view string) error {
	if _, err := s.db.Exec(`UPDATE sessions SET view = ? WHERE id = ?`, view, sessionID); err != nil {
		return fmt.Errorf("set session view: %w", err)
	}
	return nil
}

// SetSessionChatMode records the mode the person picked in session sessionID's
// chat (api.OptionMode), which every later chat of it opens on: Claude Code
// resumes on the mode of the last turn, not one picked after it, oh-my-pi on
// its default, and a plan dropped by a silent respawn would let the agent edit.
func (s *Service) SetSessionChatMode(sessionID, mode string) error {
	if _, err := s.db.Exec(`UPDATE sessions SET chat_mode = ? WHERE id = ?`, mode, sessionID); err != nil {
		return fmt.Errorf("set session chat mode: %w", err)
	}
	return nil
}

// SessionChatMode is the mode SetSessionChatMode recorded, "" for none.
func (s *Service) SessionChatMode(sessionID string) string {
	var mode string
	err := s.db.QueryRow(`SELECT chat_mode FROM sessions WHERE id = ?`, sessionID).Scan(&mode)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("session chat mode", "session", sessionID, "err", err)
	}
	return mode
}

// SessionView is how session sessionID is drawn, "" for the terminal.
func (s *Service) SessionView(sessionID string) string {
	var view string
	err := s.db.QueryRow(`SELECT view FROM sessions WHERE id = ?`, sessionID).Scan(&view)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("session view", "session", sessionID, "err", err)
	}
	return view
}

// SessionFilesKey names the directories that hang off a session on disk, its
// dropped-file copies (internal/drop) and its artifacts (internal/artifact).
// It is the session's own id until a resume reinserts the row under a fresh one
// (reopen), which carries the key over.
func (s *Service) SessionFilesKey(sessionID string) string {
	var key string
	err := s.db.QueryRow(`SELECT files_id FROM sessions WHERE id = ?`, sessionID).Scan(&key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("session files key", "session", sessionID, "err", err)
	}
	if key == "" {
		return sessionID
	}
	return key
}

// SetSessionFilesKey makes session id share key's files: a channel seat shares
// its member's artifacts, and through the key finds the member's bot home.
func (s *Service) SetSessionFilesKey(sessionID, key string) error {
	if _, err := s.db.Exec(`UPDATE sessions SET files_id = ? WHERE id = ?`, key, sessionID); err != nil {
		return fmt.Errorf("set session files key: %w", err)
	}
	return nil
}

// OpenFilesKeys maps every open session to its files key (SessionFilesKey).
func (s *Service) OpenFilesKeys() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT id, CASE files_id WHEN '' THEN id ELSE files_id END FROM sessions WHERE is_open = 1`)
	if err != nil {
		return nil, fmt.Errorf("list open sessions: %w", err)
	}
	defer rows.Close()
	keys := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, fmt.Errorf("scan open session: %w", err)
		}
		keys[id] = key
	}
	return keys, rows.Err()
}

// SessionLabel is the name a session's card shows, "" for an unknown one.
func (s *Service) SessionLabel(sessionID string) string {
	var label string
	err := s.db.QueryRow(`SELECT label FROM sessions WHERE id = ?`, sessionID).Scan(&label)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("session label", "session", sessionID, "err", err)
	}
	return label
}

// FilesKeyInUse reports whether a row, open or parked, still holds key: what
// keeps a cleanup off the directories of a session that is still around. A
// failed read answers true, since deleting on a guess loses the files.
func (s *Service) FilesKeyInUse(key string) bool {
	var held bool
	if err := s.db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE files_id = ? OR (files_id = '' AND id = ?))`, key, key,
	).Scan(&held); err != nil {
		slog.Warn("files key in use", "key", key, "err", err)
		return true
	}
	return held
}

// SetProviderSession records the provider conversation id running inside a lich
// session's PTY, reported by the provider's session-start hook. A session whose
// row does not exist yet (the hook racing session persistence) matches nothing
// and is not an error — the id is simply dropped, which is acceptable for the
// features it backs. Re-reporting (e.g. after a resume) overwrites with the
// latest id.
func (s *Service) SetProviderSession(sessionID, providerSessionID string) error {
	if _, err := s.db.Exec(
		`UPDATE sessions SET provider_session_id = ? WHERE id = ?`,
		providerSessionID, sessionID,
	); err != nil {
		return fmt.Errorf("set provider session on %q: %w", sessionID, err)
	}
	return nil
}

// ConversationHolder is the open session other than sessionID that runs
// providerSessionID, or "" when no other card has it open. Parked rows are not
// asked: they run nothing until reopened, and reopen hands back the open card
// instead (reopen).
func (s *Service) ConversationHolder(providerSessionID, sessionID string) (string, error) {
	var holder string
	err := s.db.QueryRow(
		`SELECT id FROM sessions WHERE provider_session_id = ? AND is_open = 1 AND id <> ? LIMIT 1`,
		providerSessionID, sessionID,
	).Scan(&holder)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find the session holding %q: %w", providerSessionID, err)
	}
	return holder, nil
}

// ProviderSession returns the provider conversation id recorded for a lich
// session, or "" when none has been reported yet (or the session is gone — a
// missing row is not an error). Pairs with SetProviderSession: the context-usage
// read locates a transcript by this id.
func (s *Service) ProviderSession(sessionID string) (string, error) {
	var id sql.NullString
	err := s.db.QueryRow(
		`SELECT provider_session_id FROM sessions WHERE id = ?`, sessionID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read provider session on %q: %w", sessionID, err)
	}
	return id.String, nil
}

// ReorderProjects records the tab order after a drag. It writes every project's
// position from the full list the window rendered, so the stored order is
// rewritten as a whole rather than patched around the moved tab.
func (s *Service) ReorderProjects(_ context.Context, opts api.ReorderProjectsOptions) (api.None, error) {
	err := s.tx(func(tx *sql.Tx) error {
		for position, id := range opts.IDs {
			if _, err := tx.Exec(
				`UPDATE projects SET position = ? WHERE id = ?`, position, id,
			); err != nil {
				return fmt.Errorf("reorder projects: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return api.None{}, err
	}
	events.Send(s.projectHasChanged, api.ProjectsReorderedEvent, ProjectsReordered{IDs: opts.IDs})
	return api.None{}, nil
}

// ReorderSessions records a project's card order after a drag, writing every
// position from the full list. Scoped to the project so an id belonging to
// another project's list can never take a position in this one.
func (s *Service) ReorderSessions(_ context.Context, opts api.ReorderSessionsOptions) (api.None, error) {
	return api.None{}, s.tx(func(tx *sql.Tx) error {
		for position, id := range opts.IDs {
			if _, err := tx.Exec(
				`UPDATE sessions SET position = ? WHERE id = ? AND project_id = ?`,
				position, id, opts.ProjectID,
			); err != nil {
				return fmt.Errorf("reorder sessions: %w", err)
			}
		}
		return nil
	})
}

// SetActiveSession records which session is focused within a project.
func (s *Service) SetActiveSession(_ context.Context, opts api.ActiveSessionOptions) (api.None, error) {
	if _, err := s.db.Exec(setActiveSessionSQL, opts.SessionID, opts.ProjectID); err != nil {
		return api.None{}, fmt.Errorf("set active session %q on %q: %w", opts.SessionID, opts.ProjectID, err)
	}
	return api.None{}, nil
}

// tx runs fn inside a transaction, committing on success and rolling back on any
// error.
func (s *Service) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
