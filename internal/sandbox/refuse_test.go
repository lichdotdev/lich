//go:build linux || darwin

package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestACheckoutInsideLichsConfigDirectoryIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		// cwd and common are under the home; link, when set, is a link there
		// to the directory it names.
		cwd, common string
		link        [2]string
		oneXDG      bool
		refused     bool
	}{
		{name: "the directory itself", cwd: ".config/lich", refused: true},
		{name: "a directory in it", cwd: ".config/lich/browser", refused: true},
		{name: "a link to it", cwd: "src/repo/wt", link: [2]string{"src/repo/wt", ".config/lich/browser"}, refused: true},
		{name: "a directory behind a link", cwd: "src/repo/conf/browser", link: [2]string{"src/repo/conf", ".config/lich"}, refused: true},
		{name: "a common git directory in it", cwd: "src/repo", common: ".config/lich/browser", refused: true},
		{name: "a link to it as the common git directory", cwd: "src/repo", common: "src/git", link: [2]string{"src/git", ".config/lich/browser"}, refused: true},
		{name: "lich's directory behind a link", cwd: "dots/lich/browser", link: [2]string{".config", "dots"}, refused: true},
		{name: "a repository", cwd: "src/repo", common: "src/repo/.git"},
		{name: "the directory that holds it", cwd: ".config"},
		{name: "a directory beside it", cwd: ".config/lich-old"},
		{name: "a worktree of lich's", cwd: ".local/share/lich/worktrees/p/wt", common: "src/repo/.git"},
		{name: "a checkout that is gone", cwd: "src/gone"},
		{name: "a worktree of lich's, one directory for config and data", cwd: "xdg/lich/worktrees/p/wt", oneXDG: true},
		{name: "a bot's, one directory for config and data", cwd: "xdg/lich/bots/p/b", oneXDG: true},
		{name: "the logins, one directory for config and data", cwd: "xdg/lich/browser", oneXDG: true, refused: true},
		{name: "every worktree, one directory for config and data", cwd: "xdg/lich/worktrees", oneXDG: true, refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			at := func(path string) string {
				if path == "" {
					return ""
				}
				return filepath.Join(home, path)
			}
			xdg := ""
			if tc.oneXDG {
				xdg = at("xdg")
			}
			t.Setenv("XDG_CONFIG_HOME", xdg)
			t.Setenv("XDG_DATA_HOME", xdg)
			config := ".config"
			if tc.link[0] == config {
				config = tc.link[1]
			}
			for _, dir := range []string{
				config + "/lich/browser", config + "/lich-old", "src/repo/.git", ".local/share/lich/worktrees/p/wt",
				"xdg/lich/browser", "xdg/lich/worktrees/p/wt", "xdg/lich/bots/p/b",
			} {
				if err := os.MkdirAll(at(dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.link[0] != "" {
				if err := os.Symlink(at(tc.link[1]), at(tc.link[0])); err != nil {
					t.Fatal(err)
				}
			}
			err := Spec{Home: home, Cwd: at(tc.cwd), GitCommon: at(tc.common)}.refuse()
			if errors.Is(err, ErrLichDir) != tc.refused || (err != nil && !tc.refused) {
				t.Fatalf("refuse = %v, want refused %v", err, tc.refused)
			}
		})
	}
}
