//go:build !darwin

package sandbox

import "path/filepath"

// lichConfigDirs is lich's own directory under the config home, where
// internal/store, internal/singleton and the profiles keep theirs. Spelled
// here as well because the sandbox has to name what it hides, and resolved the
// way os.UserConfigDir resolves it on Linux and the providers' config homes are.
func lichConfigDirs(home string) []string {
	return []string{filepath.Join(configHome(home), "lich")}
}
