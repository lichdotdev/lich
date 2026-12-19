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

// SetBotGit records which git actions bot sessionID's sessions may run.
func (s *Service) SetBotGit(sessionID string, git api.BotGit) error {
	raw, err := gitOffOf(git)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`UPDATE bots SET git_off = ? WHERE session_id = ?`, raw, sessionID); err != nil {
		return fmt.Errorf("set bot git: %w", err)
	}
	return nil
}

// inheritedGitOff is what a session becoming a bot may not run: what the bot
// it works for may not, so a session a held bot opened cannot free itself by
// taking a role of its own.
func (s *Service) inheritedGitOff(sessionID string) (string, error) {
	_, git, ok, err := s.GitBotOf(sessionID)
	if err != nil || !ok {
		return "", err
	}
	return gitOffOf(git)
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
		return "", api.BotGit{}, false, nil
	}
	if err != nil {
		return "", api.BotGit{}, false, fmt.Errorf("read the bot of %q: %w", sessionID, err)
	}
	git, err = gitOf(off)
	return bot, git, err == nil, err
}
