package xdgprofile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/profilestore"
)

func TestAntigravityProfileIsolatesGeminiAndLinksSharedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LICH_DEV", "")

	for _, f := range []string{
		".ssh/known_hosts",
		".config/gh/hosts.yml",
		".gemini/config/plugins/lich/hooks.json",
		".gemini/skills/my-skill/SKILL.md",
		".gemini/antigravity-cli/settings.json",
		".gemini/oauth_creds.json",
	} {
		path := filepath.Join(home, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("personal"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	p, err := Antigravity.Create("Work")
	if err != nil {
		t.Fatal(err)
	}
	if !profilestore.IsLink(filepath.Join(p.Dir, ".ssh")) {
		t.Error(".ssh is not linked in Antigravity profile")
	}
	// On Linux ~/.config holds lich's own config dir so .config/gh is linked
	// individually; on macOS and Windows .config itself is linked.
	if !profilestore.IsLink(filepath.Join(p.Dir, ".config", "gh")) && !profilestore.IsLink(filepath.Join(p.Dir, ".config")) {
		t.Error(".config/gh is not linked in Antigravity profile")
	}
	if _, err := os.Stat(filepath.Join(p.Dir, ".config", "gh", "hosts.yml")); err != nil {
		t.Errorf(".config/gh/hosts.yml unreachable in Antigravity profile: %v", err)
	}
	if !profilestore.IsLink(filepath.Join(p.Dir, ".gemini", "config")) {
		t.Error(".gemini/config is not linked in Antigravity profile")
	}
	if !profilestore.IsLink(filepath.Join(p.Dir, ".gemini", "skills")) {
		t.Error(".gemini/skills is not linked in Antigravity profile")
	}
	if _, err := os.Lstat(filepath.Join(p.Dir, ".gemini", "oauth_creds.json")); err == nil {
		t.Error("Personal oauth_creds.json leaked into Antigravity profile")
	}
	if _, err := os.Lstat(filepath.Join(p.Dir, ".gemini", "antigravity-cli")); err == nil {
		t.Error("Personal antigravity-cli leaked into Antigravity profile")
	}

	env := Antigravity.Env([]string{"GEMINI_API_KEY=leak", "PATH=/bin"}, p.Dir)
	if slices.Contains(env, "GEMINI_API_KEY=leak") {
		t.Errorf("GEMINI_API_KEY leaked: %v", env)
	}
	if !slices.Contains(env, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1") {
		t.Errorf("Env missing AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1: %v", env)
	}
	if !slices.Contains(env, antigravityHomeVar+"="+p.Dir) {
		t.Errorf("Env missing %s=%s: %v", antigravityHomeVar, p.Dir, env)
	}
}

func TestAntigravityMoveConversationCarriesDBAndBrain(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LICH_DEV", "")

	work, err := Antigravity.Create("Work")
	if err != nil {
		t.Fatal(err)
	}
	const convID = "conv-agy-1"
	db := filepath.Join(home, ".gemini", "antigravity-cli", "conversations", convID+".db")
	brain := filepath.Join(home, ".gemini", "antigravity-cli", "brain", convID, ".system_generated", "logs", "transcript.jsonl")
	for _, f := range []string{db, brain} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := Antigravity.MoveConversation(convID, work.Slug); err != nil {
		t.Fatalf("MoveConversation to work: %v", err)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("original db still at %s", db)
	}
	workDB := filepath.Join(work.Dir, ".gemini", "antigravity-cli", "conversations", convID+".db")
	workBrain := filepath.Join(work.Dir, ".gemini", "antigravity-cli", "brain", convID, ".system_generated", "logs", "transcript.jsonl")
	for _, f := range []string{workDB, workBrain} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("moved file missing at %s: %v", f, err)
		}
	}

	s := New(Antigravity, antigravityFakeBins{}, func(string, any) {})
	line, err := s.LoginCommand(t.Context(), api.ProfileSlugOptions{Slug: work.Slug})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE") || !strings.Contains(line, "acp --login") {
		t.Errorf("LoginCommand = %q", line)
	}
}

type antigravityFakeBins struct{}

func (antigravityFakeBins) ProviderBin(_, _ string) string { return os.Args[0] }
