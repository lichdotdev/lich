package bots

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
)

// A bot's home is <root>/<project id>/<its dir>: its instructions, memory,
// channel notes and skills, kept apart from any session's artifacts so they
// outlive the session and the role. Removing a role leaves the home on disk,
// and a role given back under the same name finds it again. A bot born by
// SetUp or CreateOwn takes none that is there already.

const (
	skillsDir  = "skills"
	skillFile  = "SKILL.md"
	homeDirMax = 40
	// skillListLimit is how many of its skills a notice names, one line each;
	// the rest are counted.
	skillListLimit = 12
)

// homeSlug is a directory name for label: lowercase letters, digits and
// dashes, "bot" when nothing of it survives.
func homeSlug(label string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > homeDirMax {
		slug = strings.Trim(slug[:homeDirMax], "-")
	}
	return cmp.Or(slug, "bot")
}

// uniqueHome is base, or base-2, base-3… when another bot of the project
// holds it.
func uniqueHome(base string, taken []string) string {
	name := base
	for n := 2; slices.Contains(taken, name); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

// pickHome names the home of a session given a role: after its label, once.
func (s *Service) pickHome(sessionID string) error {
	return s.nameHome(sessionID, func(string) ([]string, error) { return nil, nil })
}

// pickNewHome is pickHome for a bot being born, which is nobody's heir: a
// folder left on disk under its name stays whoever's it was.
func (s *Service) pickNewHome(sessionID string) error {
	return s.nameHome(sessionID, s.foldersOnDisk)
}

// nameHome gives the bot sessionID a home no other bot of its project holds
// and that is not among also's, unless it has one.
func (s *Service) nameHome(sessionID string, also func(project string) ([]string, error)) error {
	// Two bots born at once under one name would both find it free.
	s.homeMu.Lock()
	defer s.homeMu.Unlock()
	bot, ok, err := s.store.Bot(sessionID)
	if err != nil || !ok || bot.Home != "" {
		return err
	}
	project, _ := s.store.SessionProject(sessionID)
	taken, err := s.store.BotHomes(project)
	if err != nil {
		return err
	}
	more, err := also(project)
	if err != nil {
		return err
	}
	return s.store.SetBotHome(sessionID, uniqueHome(homeSlug(s.store.SessionLabel(sessionID)), append(taken, more...)))
}

// foldersOnDisk are the names under the project's homes and under the copies
// last opened of them (seenPath), in lower case: Windows and macOS read Merlin
// and merlin as one folder.
func (s *Service) foldersOnDisk(project string) ([]string, error) {
	if s.root == "" {
		return nil, nil
	}
	var names []string
	for _, root := range []string{s.root, filepath.Join(filepath.Dir(s.root), seenDir)} {
		entries, err := os.ReadDir(filepath.Join(root, project))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read the bots' homes: %w", err)
		}
		for _, e := range entries {
			names = append(names, strings.ToLower(e.Name()))
		}
	}
	return names, nil
}

// homeOf is the bot sessionID's home, "" for a session that is no bot.
func (s *Service) homeOf(sessionID string) string {
	bot, ok, err := s.store.Bot(sessionID)
	if err != nil || !ok {
		return ""
	}
	return s.homePath(bot)
}

// notesDir is where member keeps its instructions, memory and channel notes:
// its home, or its artifacts folder while it has none.
func (s *Service) notesDir(member string) string {
	if home := s.homeOf(member); home != "" {
		return home
	}
	return s.files(member)
}

func (s *Service) homePath(bot api.Bot) string {
	project, ok := s.store.SessionProject(bot.SessionID)
	if s.root == "" || bot.Home == "" || !ok {
		return ""
	}
	return filepath.Join(s.root, project, bot.Home)
}

// SpawnOf is what a session spawning now gets from the bot it works for
// (store.BotFor): the home it must be able to write, its own as a bot or its
// member's as a channel seat or routine session, which shares the member's
// files key from before its agent starts (internal/spawn, OpenSeat), and the
// library servers the bot switched on. The home exists once it returns, since
// a sandbox binds no missing path. Nothing for a session of no bot.
func (s *Service) SpawnOf(sessionID string) (home string, mcp []string) {
	b, ok, err := s.store.BotFor(sessionID)
	if err != nil {
		slog.Warn("bots: read the bot of a spawn", "err", err)
	}
	if !ok {
		return "", nil
	}
	home = s.homePath(b.Bot)
	if home == "" {
		return "", b.MCP
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		slog.Warn("bots: create a bot home", "home", home, "err", err)
		return "", b.MCP
	}
	return home, b.MCP
}

// Files is what a bot's home holds: its notes, then its skills.
func (s *Service) Files(_ context.Context, o api.SessionIDOptions) (api.BotFiles, error) {
	home := s.homeOf(o.ID)
	if home == "" {
		return api.BotFiles{}, fmt.Errorf("session %q is no bot", o.ID)
	}
	entries, err := os.ReadDir(home)
	if err != nil && !os.IsNotExist(err) {
		return api.BotFiles{}, fmt.Errorf("read the bot's home: %w", err)
	}
	out := api.BotFiles{Home: home, Files: []api.Artifact{}, Skills: readSkills(home)}
	s.botMCP(o.ID, &out)
	for _, e := range entries {
		info, err := e.Info()
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || err != nil {
			continue
		}
		out.Files = append(out.Files, api.Artifact{Name: e.Name(), Path: filepath.Join(home, e.Name()), Modified: info.ModTime().UnixMilli()})
	}
	slices.SortStableFunc(out.Files, func(a, b api.Artifact) int { return cmp.Compare(fileRank(a.Name), fileRank(b.Name)) })
	return out, nil
}

// fileRank puts the instructions first and the memory second, the channel
// notes after them in name order.
func fileRank(name string) int {
	switch name {
	case instructionsFile:
		return 0
	case memoryFile:
		return 1
	}
	return 2
}

// readSkills are the skills under home, in name order; a skill whose
// SKILL.md names none goes by its directory.
func readSkills(home string) []api.BotSkill {
	dirs, _ := os.ReadDir(filepath.Join(home, skillsDir))
	out := []api.BotSkill{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		path := filepath.Join(home, skillsDir, d.Name(), skillFile)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		name, desc := frontMatter(string(raw))
		out = append(out, api.BotSkill{Name: cmp.Or(name, d.Name()), Description: desc, Path: path})
	}
	return out
}

// frontMatter reads name and description from the --- block a SKILL.md
// opens with, the shape Claude Code's own skills take.
func frontMatter(doc string) (name, desc string) {
	lines := strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", ""
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		key, value, _ := strings.Cut(line, ":")
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch strings.TrimSpace(key) {
		case "name":
			name = value
		case "description":
			desc = value
		}
	}
	return name, desc
}

// conductNote goes in every bot notice and the first wake of a seat's
// conversation, so a new way to wake one carries it too.
func conductNote(lang prompt.Lang) string {
	return fmt.Sprintf(prompt.For(lang).BotConduct, ToolChannelPost, ToolChannelHandoff, relay.ToolSend)
}

// skillsNote tells a bot where its skills are and which it has: one line
// each up to skillListLimit, the rest counted.
func skillsNote(home string, lang prompt.Lang) string {
	if home == "" {
		return ""
	}
	text, dir := prompt.For(lang), filepath.Join(home, skillsDir)
	skills := readSkills(home)
	if len(skills) == 0 {
		return fmt.Sprintf(text.BotNoSkills, dir)
	}
	var b strings.Builder
	for _, sk := range skills[:min(len(skills), skillListLimit)] {
		b.WriteString("\n- " + sk.Name)
		if sk.Description != "" {
			b.WriteString(": " + sk.Description)
		}
	}
	if more := len(skills) - skillListLimit; more > 0 {
		b.WriteString("\n" + fmt.Sprintf(text.BotMoreSkills, more))
	}
	return fmt.Sprintf(text.BotSkills, dir) + b.String()
}

// overCeiling asks the bot to prune each of paths over noteCeiling, one
// sentence each after a space; "" when none is. lich never edits them itself.
// A relative path is a bot with no home (homeOf ""), which Stat would resolve
// against the backend's working directory.
func overCeiling(lang prompt.Lang, paths ...string) string {
	var b strings.Builder
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		info, err := os.Stat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("bots: read the size of a bot file", "path", path, "err", err)
		}
		if err != nil || info.Size() <= noteCeiling {
			continue
		}
		b.WriteString(" " + fmt.Sprintf(prompt.For(lang).NoteOverCeiling, path, info.Size()-noteCeiling, noteCeiling))
	}
	return b.String()
}
