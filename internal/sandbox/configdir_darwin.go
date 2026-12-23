package sandbox

import "path/filepath"

// lichConfigDirs is where lich may keep its own directory, the one it uses
// first: os.UserConfigDir's, which on macOS ignores XDG_CONFIG_HOME, as
// internal/store, internal/singleton and the profiles read it. The XDG one stays
// hidden too, since ~/.config is mounted.
func lichConfigDirs(home string) []string {
	return []string{
		filepath.Join(home, "Library", "Application Support", "lich"),
		filepath.Join(configHome(home), "lich"),
	}
}
