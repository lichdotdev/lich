package bots

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/gitutil"
)

// seenDir holds, beside the bots' homes, the copy of each bot's files the
// person last opened: outside the home, which the bot writes from its sandbox.
const seenDir = "bots-seen"

// watchedGlobs are the files of a home whose changes the window shows: the
// memory, the channel notes and the skills, slash-separated from the home.
var watchedGlobs = []string{memoryFile, "CHANNEL-*.md", skillsDir + "/*/" + skillFile}

// seenPath is where bot's last-opened copies live, keyed by its home so a move
// to a new session keeps them.
func (s *Service) seenPath(bot api.Bot) string {
	home := s.homePath(bot)
	if home == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.root), seenDir, filepath.Base(filepath.Dir(home)), bot.Home)
}

// MemoryDiff is what the bot's notes and skills changed since the person last
// opened each. The first call for a bot takes what its home holds as the
// starting point, so nothing shows as changed until the bot writes.
func (s *Service) MemoryDiff(_ context.Context, o api.SessionIDOptions) (api.BotMemoryDiff, error) {
	home, seen, err := s.memoryDirs(o.ID)
	if err != nil {
		return api.BotMemoryDiff{}, err
	}
	out := api.BotMemoryDiff{Files: []api.BotFileDiff{}}
	for _, rel := range watched(home, seen) {
		d, ok, err := diffFile(home, seen, rel)
		if err != nil {
			return api.BotMemoryDiff{}, err
		}
		if ok {
			out.Files = append(out.Files, d)
		}
	}
	return out, nil
}

// MarkMemorySeen takes the file the person opened as the new starting point of
// its diff.
func (s *Service) MarkMemorySeen(_ context.Context, o api.MarkBotMemorySeenOptions) (api.None, error) {
	if !isWatched(o.Path) {
		return api.None{}, fmt.Errorf("%q is no memory, channel note or skill of a bot", o.Path)
	}
	home, seen, err := s.memoryDirs(o.SessionID)
	if err != nil {
		return api.None{}, err
	}
	data, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(o.Path)))
	dst := filepath.Join(seen, filepath.FromSlash(o.Path))
	switch {
	case errors.Is(err, os.ErrNotExist):
		err = os.Remove(dst)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	case err == nil:
		err = writeSeen(dst, data)
	}
	if err != nil {
		return api.None{}, fmt.Errorf("record the opened %s: %w", o.Path, err)
	}
	s.noteMemory(o.SessionID)
	return api.None{}, nil
}

// memoryDirs are bot id's home and its last-opened copies, the copies taken
// from the home when it has none yet.
func (s *Service) memoryDirs(id string) (home, seen string, err error) {
	bot, ok, err := s.store.Bot(id)
	if err != nil {
		return "", "", err
	}
	home, seen = s.homePath(bot), s.seenPath(bot)
	if !ok || home == "" {
		return "", "", fmt.Errorf("session %q is no bot", id)
	}
	if _, err := os.Stat(seen); err == nil || !errors.Is(err, os.ErrNotExist) {
		return home, seen, err
	}
	for _, rel := range watched(home) {
		data, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(rel)))
		if err != nil {
			return "", "", fmt.Errorf("read %s: %w", rel, err)
		}
		if err := writeSeen(filepath.Join(seen, filepath.FromSlash(rel)), data); err != nil {
			return "", "", err
		}
	}
	return home, seen, os.MkdirAll(seen, 0o700)
}

func writeSeen(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// watched are the watched files in any of dirs, slash-separated and sorted.
func watched(dirs ...string) []string {
	var out []string
	for _, dir := range dirs {
		for _, g := range watchedGlobs {
			matches, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(g)))
			for _, m := range matches {
				if rel, err := filepath.Rel(dir, m); err == nil {
					out = append(out, filepath.ToSlash(rel))
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func isWatched(rel string) bool {
	if rel != path.Clean(rel) || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
		return false
	}
	return slices.ContainsFunc(watchedGlobs, func(g string) bool {
		ok, _ := path.Match(g, rel)
		return ok
	})
}

// readNormalized reads a file with CRLF line ends read as LF, nil when absent.
func readNormalized(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), true, nil
}

// diffFile compares rel in home against its last-opened copy; false when they
// hold the same text.
func diffFile(home, seen, rel string) (api.BotFileDiff, bool, error) {
	now, inHome, err := readNormalized(filepath.Join(home, filepath.FromSlash(rel)))
	if err != nil {
		return api.BotFileDiff{}, false, err
	}
	was, inSeen, err := readNormalized(filepath.Join(seen, filepath.FromSlash(rel)))
	if err != nil || bytes.Equal(now, was) && inHome == inSeen {
		return api.BotFileDiff{}, false, err
	}
	d := api.BotFileDiff{Path: rel, Status: api.BotFileChanged}
	switch {
	case !inSeen:
		d.Status = api.BotFileAdded
	case !inHome:
		d.Status = api.BotFileRemoved
	}
	d.Diff, err = unifiedDiff(rel, was, now)
	for line := range strings.SplitSeq(d.Diff, "\n") {
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
		case strings.HasPrefix(line, "+"):
			d.Added++
		case strings.HasPrefix(line, "-"):
			d.Removed++
		}
	}
	return d, true, err
}

// unifiedDiff is git's diff of was against now, both named rel: git exits 1
// when they differ, which is the answer, not a failure.
func unifiedDiff(rel string, was, now []byte) (string, error) {
	dir, err := os.MkdirTemp("", "lich-bot-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	// Slash paths: git quotes a Windows backslash path in the headers it prints.
	a, b := path.Join("a", rel), path.Join("b", rel)
	for name, data := range map[string][]byte{a: was, b: now} {
		if err := writeSeen(filepath.Join(dir, filepath.FromSlash(name)), data); err != nil {
			return "", err
		}
	}
	cmd := exec.Command("git", "diff", "--no-index", "--no-color", "--no-ext-diff", "--no-prefix", "--", a, b)
	cmd.Dir = dir
	cmd.Env = gitutil.NoPrompt(os.Environ())
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil
	}
	if err != nil {
		return "", fmt.Errorf("diff %s: %w", rel, err)
	}
	return string(out), nil
}

// noteMemory emits BotMemoryEvent when the bot session id works for has files
// that differ from what the person last opened in another way than the last
// time it looked: a turn that leaves them as they were emits nothing.
func (s *Service) noteMemory(id string) {
	b, _, ok, err := s.store.BotFor(id)
	if err != nil || !ok {
		return
	}
	home, seen, err := s.memoryDirs(b.SessionID)
	if err != nil {
		slog.Warn("bots: read a bot's memory", "bot", b.SessionID, "err", err)
		return
	}
	changed, sum := []string{}, sha256.New()
	for _, rel := range watched(home, seen) {
		d, ok, err := diffContent(home, seen, rel)
		if err != nil {
			slog.Warn("bots: compare a bot's file", "file", rel, "err", err)
			return
		}
		if ok {
			changed = append(changed, rel)
			fmt.Fprintf(sum, "%s\x00%s\x00", rel, d)
		}
	}
	digest := ""
	if len(changed) > 0 {
		digest = hex.EncodeToString(sum.Sum(nil))
	}
	s.mu.Lock()
	same := s.memory[home] == digest
	s.memory[home] = digest
	s.mu.Unlock()
	if !same {
		events.Send(s.window.Emit, api.BotMemoryEvent, api.BotMemoryChanged{SessionID: b.SessionID, Changed: changed})
	}
}

// diffContent is the digest of rel as the home holds it, and whether that
// differs from its last-opened copy.
func diffContent(home, seen, rel string) (string, bool, error) {
	now, inHome, err := readNormalized(filepath.Join(home, filepath.FromSlash(rel)))
	if err != nil {
		return "", false, err
	}
	was, inSeen, err := readNormalized(filepath.Join(seen, filepath.FromSlash(rel)))
	if err != nil {
		return "", false, err
	}
	sum := sha256.Sum256(now)
	return fmt.Sprintf("%t:%x", inHome, sum), inHome != inSeen || !bytes.Equal(now, was), nil
}
