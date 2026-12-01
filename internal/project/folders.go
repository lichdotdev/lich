package project

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// Folders lists the folders in opts.Path, read on this machine. "~" opens the
// path as the home directory, and a path that is not absolute is taken under
// it, so an empty one is home itself. Hidden folders are listed too.
func (s *Service) Folders(_ context.Context, opts api.PathOptions) (api.Folders, error) {
	dir, err := underHome(opts.Path)
	if err != nil {
		return api.Folders{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return api.Folders{}, fmt.Errorf("list folders: %w", err)
	}
	folders := []string{}
	for _, e := range entries {
		if isFolder(dir, e) {
			folders = append(folders, e.Name())
		}
	}
	return api.Folders{Project: *newProject(dir), Folders: folders}, nil
}

// underHome is path made absolute against the home directory.
func underHome(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	rest := path
	if rest == "~" || strings.HasPrefix(rest, "~/") {
		rest = strings.TrimPrefix(rest[1:], "/")
	}
	return filepath.Join(home, rest), nil
}

// isFolder is whether e, in dir, is a folder or a link to one.
func isFolder(dir string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&os.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && info.IsDir()
}
