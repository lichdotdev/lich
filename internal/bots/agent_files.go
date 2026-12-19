package bots

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/lichdotdev/lich/internal/relpath"
)

// MaxAgentFiles bounds the files one agent post carries: a few screenshots are
// the use, and a longer list is a loop rather than a message.
const MaxAgentFiles = 10

// agentFiles copies the files the session from, speaking for member, posts
// with into channelID's folder, the paths its message keeps. A refused file
// takes the copies made before it back out.
func (s *Service) agentFiles(from, member, channelID string, paths []string) ([]string, error) {
	if len(paths) > MaxAgentFiles {
		return nil, fmt.Errorf("a channel message carries at most %d files", MaxAgentFiles)
	}
	if len(paths) > 0 && s.drops == nil {
		return nil, errors.New("this lich keeps no channel attachments")
	}
	copies := make([]string, 0, len(paths))
	for _, path := range paths {
		copied, err := s.agentFile(from, member, channelID, path)
		if err != nil {
			removeCopies(copies)
			return nil, err
		}
		copies = append(copies, copied)
	}
	return copies, nil
}

// agentFile copies one file an agent posts with, refusing lich's own files
// (agentSourceRefused) wherever a link in its folders points.
func (s *Service) agentFile(from, member, channelID, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%q is not an absolute path to a file", path)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	real := filepath.Join(dir, filepath.Base(path))
	if err := s.agentSourceRefused(from, member, real); err != nil {
		return "", err
	}
	return s.drops.CopyToChannel(channelID, real)
}

// agentSourceRefused keeps lich's own files out of a channel: a copy reaches
// every member it wakes, confined seats included, so an agent posting lich's
// database, a token, a provider login or another bot's notes would hand them
// into a sandbox. The bot's own home and the session's own artifacts folder,
// where its screenshots and mockups live, are the exceptions.
func (s *Service) agentSourceRefused(from, member, real string) error {
	own := []string{s.homeOf(member), s.files(from)}
	for _, root := range []string{s.drops.ConfigRoot(), s.root} {
		if inside(root, real) && !slices.ContainsFunc(own, func(dir string) bool { return inside(dir, real) }) {
			return fmt.Errorf("%s is one of lich's own files; attach from your checkout, your bot's folder or your artifacts folder", real)
		}
	}
	return nil
}

// inside reports whether real, a path whose folders are resolved, lies in
// root, resolved the same way. An empty root holds nothing.
func inside(root, real string) bool {
	if root == "" {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	rel, err := filepath.Rel(root, real)
	return err == nil && !relpath.Escapes(rel)
}

// removeCopies deletes the channel copies of a post that was not made.
func removeCopies(paths []string) {
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			slog.Warn("bots: remove a refused post's copy", "path", path, "err", err)
		}
	}
}
