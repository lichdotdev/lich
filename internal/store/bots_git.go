package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/lichdotdev/lich/api"
)

// gitOf reads the git_off column: every action allowed unless named.
func gitOf(raw string) (api.BotGit, error) {
	var off []string
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &off); err != nil {
			return api.BotGit{}, fmt.Errorf("read bot git: %w", err)
		}
	}
	return api.BotGit{
		Push:  !slices.Contains(off, api.GitPush),
		Tag:   !slices.Contains(off, api.GitTag),
		Merge: !slices.Contains(off, api.GitMerge),
	}, nil
}

// gitOffOf is the git_off column for git.
func gitOffOf(git api.BotGit) (string, error) {
	off := []string{}
	for action, on := range map[string]bool{api.GitMerge: git.Merge, api.GitPush: git.Push, api.GitTag: git.Tag} {
		if !on {
			off = append(off, action)
		}
	}
	if len(off) == 0 {
		return "", nil
	}
	slices.Sort(off)
	raw, err := json.Marshal(off)
	if err != nil {
		return "", fmt.Errorf("encode bot git: %w", err)
	}
	return string(raw), nil
}

// SetBotGit records which git actions bot sessionID's sessions may run; the
// switches it kept when its agent last dropped the role go with the change.
func (s *Service) SetBotGit(sessionID string, git api.BotGit) error {
	raw, err := gitOffOf(git)
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE bots SET git_off = ? WHERE session_id = ?`, raw, sessionID); err != nil {
			return fmt.Errorf("set bot git: %w", err)
		}
		if _, err := tx.Exec(`UPDATE sessions SET git_kept = '' WHERE id = ?`, sessionID); err != nil {
			return fmt.Errorf("forget the kept git of %q: %w", sessionID, err)
		}
		return nil
	})
}

// newBotGitOff is what a new bot may not run: none of the three until the
// person turns one on in its Access tab.
const newBotGitOff = `["merge","push","tag"]`

// inheritedGitOff is what a session becoming a bot may not run: the switches
// it kept when its agent dropped the role (KeepBotGit), else newBotGitOff,
// which no bot's switches go past, so a session a held bot opened cannot free
// itself by taking a role of its own.
func (s *Service) inheritedGitOff(sessionID string) (string, error) {
	var kept string
	err := s.db.QueryRow(`SELECT git_kept FROM sessions WHERE id = ?`, sessionID).Scan(&kept)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read the kept git of %q: %w", sessionID, err)
	}
	if kept == "" {
		return newBotGitOff, nil
	}
	return kept, nil
}

// SetSessionGitBot records, on session sessionID that an agent of session from
// opened, the bot whose git switches it answers to from now on: the one from
// works for, if any.
func (s *Service) SetSessionGitBot(sessionID, from string) error {
	bot, _, ok, err := s.GitBotOf(from)
	if err != nil || !ok {
		return err
	}
	if _, err := s.db.Exec(`UPDATE sessions SET git_bot = ? WHERE id = ?`, bot, sessionID); err != nil {
		return fmt.Errorf("record the bot of %q: %w", sessionID, err)
	}
	return nil
}

// KeepBotGit keeps bot sessionID's switches on its session, for when its role
// goes: an agent that removes its own role stays held, until the person
// gives it the role back and changes them, or never.
func (s *Service) KeepBotGit(sessionID string) error {
	if _, err := s.db.Exec(`UPDATE sessions SET git_kept = (SELECT git_off FROM bots WHERE session_id = ?1) WHERE id = ?1 AND EXISTS (SELECT 1 FROM bots WHERE session_id = ?1)`, sessionID); err != nil {
		return fmt.Errorf("keep the git switches of %q: %w", sessionID, err)
	}
	return nil
}

// ForgetBotGit drops the switches session sessionID kept when its agent
// dropped its role, which frees it and the sessions it opened: the person
// removing the role.
func (s *Service) ForgetBotGit(sessionID string) error {
	if _, err := s.db.Exec(`UPDATE sessions SET git_kept = '' WHERE id = ?`, sessionID); err != nil {
		return fmt.Errorf("forget the kept git of %q: %w", sessionID, err)
	}
	return nil
}

// GitBotOf is the bot whose git switches hold for session sessionID: the bot
// itself, a channel seat or routine session of it, or a session one of those
// opened, at any depth, as recorded at its spawn (SetSessionGitBot); false for
// a session that works for no bot.
func (s *Service) GitBotOf(sessionID string) (bot string, git api.BotGit, ok bool, err error) {
	var off string
	err = s.db.QueryRow(
		`SELECT b.session_id, b.git_off FROM bots b
		  WHERE b.session_id = ?1
		     OR EXISTS (SELECT 1 FROM channel_members m WHERE m.session_id = b.session_id AND m.seat = ?1)
		     OR EXISTS (SELECT 1 FROM routines r WHERE r.session_id = b.session_id AND r.seat = ?1)
		     OR b.session_id = (SELECT git_bot FROM sessions WHERE id = ?1)
		  ORDER BY b.session_id = ?1 DESC LIMIT 1`, sessionID).Scan(&bot, &off)
	if errors.Is(err, sql.ErrNoRows) {
		return s.keptGit(sessionID)
	}
	if err != nil {
		return "", api.BotGit{}, false, fmt.Errorf("read the bot of %q: %w", sessionID, err)
	}
	git, err = gitOf(off)
	return bot, git, err == nil, err
}

// keptGit is the switches a session kept when its agent removed its role
// (KeepBotGit), or the one that opened it kept, that session standing for the
// bot it was.
func (s *Service) keptGit(sessionID string) (string, api.BotGit, bool, error) {
	var bot, kept string
	err := s.db.QueryRow(
		`SELECT k.id, k.git_kept FROM sessions me JOIN sessions k ON k.id IN (me.id, me.git_bot)
		  WHERE me.id = ? AND k.git_kept != '' ORDER BY k.id = me.id DESC LIMIT 1`, sessionID).Scan(&bot, &kept)
	if errors.Is(err, sql.ErrNoRows) {
		return "", api.BotGit{}, false, nil
	}
	if err != nil {
		return "", api.BotGit{}, false, fmt.Errorf("read the kept git of %q: %w", sessionID, err)
	}
	git, err := gitOf(kept)
	return bot, git, err == nil, err
}
