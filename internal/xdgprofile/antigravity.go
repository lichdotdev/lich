package xdgprofile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/lichdotdev/lich/internal/profilestore"
	"github.com/lichdotdev/lich/internal/providers"
)

// Antigravity is Antigravity CLI's profiles. Its `.gemini/` root holds both its
// conversations (`antigravity-cli/`) and, when `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`
// is set, its OAuth file token — bypassing the OS keyring so every profile
// signs into its own account. `.gemini/config/` (plugins, hooks, MCP servers)
// and `.gemini/skills/` (user and library skills) are linked back to Personal's
// so every profile shares lich's plugin and customizations.
var Antigravity = &Provider{
	ID: providers.Antigravity,
	store: profilestore.Spec{
		Provider:    providers.Antigravity,
		Label:       "Antigravity",
		HomeVar:     antigravityHomeVar,
		PersonalDir: os.UserHomeDir,
		OwnFunc:     antigravityOwnDirs,
		Override:    []string{"GEMINI_API_KEY", "AGY_ACCOUNT", "AGY_LLM_GATEWAY_API_KEY", "AGY_ADC_AUTH"},
		FixedEnv:    [][2]string{{"AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "1"}},
		Sync:        syncAntigravityConfig,
	},
	folder:        filepath.Join(".gemini", "antigravity-cli"),
	personalState: func() (string, error) { return under(os.UserHomeDir, filepath.Join(".gemini", "antigravity-cli")) },
	status:        antigravityStatus,
	login:         "acp --login",
}

func antigravityOwnDirs() []string {
	own := []string{".gemini"}
	home, err := os.UserHomeDir()
	if err != nil {
		return own
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return own
	}
	lichDir := filepath.Join(cfg, "lich")
	rel, err := filepath.Rel(home, lichDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return own
	}
	return append(own, rel)
}

func syncAntigravityConfig(personal, dir string) error {
	geminiDir := filepath.Join(dir, ".gemini")
	if err := os.MkdirAll(geminiDir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", geminiDir, err)
	}
	for _, name := range []string{"config", "skills"} {
		if err := linkSharedGeminiDir(personal, geminiDir, name); err != nil {
			return err
		}
	}
	return nil
}

func linkSharedGeminiDir(personal, geminiDir, name string) error {
	target := filepath.Join(personal, ".gemini", name)
	link := filepath.Join(geminiDir, name)
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		if profilestore.IsLink(link) {
			if rmErr := os.Remove(link); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				return rmErr
			}
		}
		return nil
	}
	if _, err := os.Lstat(link); err == nil {
		return nil
	}
	return profilestore.LinkDir(target, link)
}
