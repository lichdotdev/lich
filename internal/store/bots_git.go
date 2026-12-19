package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/lichdotdev/lich/api"
)

// newBotGitOff is what a new bot may not run: none of the three until the
// person turns one on.
const newBotGitOff = `["merge","push","tag"]`

// originHops bounds the walk up the sessions that opened one another
// (GitBotOf), deeper than any chain of delegation and short of a cycle.
const originHops = 8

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

// SetBotGit records which git actions bot sessionID's sessions may run.
func (s *Service) SetBotGit(sessionID string, git api.BotGit) error {
	off := []string{}
	for action, on := range map[string]bool{api.GitMerge: git.Merge, api.GitPush: git.Push, api.GitTag: git.Tag} {
		if !on {
			off = append(off, action)
		}
	}
	slices.Sort(off)
	raw, err := json.Marshal(off)
	if err != nil {
		return fmt.Errorf("encode bot git: %w", err)
	}
	if _, err := s.db.Exec(`UPDATE bots SET git_off = ? WHERE session_id = ?`, string(raw), sessionID); err != nil {
		return fmt.Errorf("set bot git: %w", err)
	}
	return nil
}

// GitBotOf is the bot whose git switches hold for session sessionID: the bot
// itself, a channel seat or routine session of it, or a session any of those
// opened, at any depth; false for a session that works for no bot.
func (s *Service) GitBotOf(sessionID string) (bot string, git api.BotGit, ok bool, err error) {
	id := sessionID
	for range originHops {
		var off string
		err = s.db.QueryRow(
			`SELECT b.session_id, b.git_off FROM bots b
			  WHERE b.session_id = ?1
			     OR EXISTS (SELECT 1 FROM channel_members m WHERE m.session_id = b.session_id AND m.seat = ?1)
			     OR EXISTS (SELECT 1 FROM routines r WHERE r.session_id = b.session_id AND r.seat = ?1)
			  ORDER BY b.session_id = ?1 DESC LIMIT 1`, id).Scan(&bot, &off)
		if err == nil {
			git, err = gitOf(off)
			return bot, git, err == nil, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", api.BotGit{}, false, fmt.Errorf("read the bot of %q: %w", id, err)
		}
		var origin string
		err = s.db.QueryRow(`SELECT origin_session_id FROM sessions WHERE id = ?`, id).Scan(&origin)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (origin == "" || origin == sessionID)) {
			return "", api.BotGit{}, false, nil
		}
		if err != nil {
			return "", api.BotGit{}, false, fmt.Errorf("read the opener of %q: %w", id, err)
		}
		id = origin
	}
	return "", api.BotGit{}, false, nil
}
