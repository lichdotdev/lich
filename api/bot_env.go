package api

import (
	"regexp"
	"slices"
	"strings"
)

// Why a new variable's name is refused (BotEnvNameRefusal).
const (
	BotEnvNameInvalid  = "invalid"
	BotEnvNameReserved = "reserved"
	BotEnvNameTaken    = "taken"
)

// botEnvName is POSIX's name (XBD 3.216), what a shell reads after a $.
var botEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// botEnvReservedPrefixes are the names of lich, of the agents (their config
// directories, profiles and switches, which a spawn sets or drops) and of the
// loaders that would act on the sandbox's own process.
var botEnvReservedPrefixes = []string{
	"LICH_", "CLAUDE_", "CODEX_", "AGY_", "ANTIGRAVITY_", "OPENCODE_", "OMP_", "PI_CODING_AGENT_", "CRUSH_", "CURSOR_", "KIRO_",
	"XDG_", "LD_", "DYLD_",
}

// botEnvReserved are the other names the system, the terminal or a spawn sets, the
// logins a profile drops (profilestore.Spec.Override) among them.
var botEnvReserved = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "PWD", "OLDPWD", "TMPDIR", "LANG", "TERM", "TERM_PROGRAM", "ZDOTDIR",
	"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DESKTOP_SESSION", "DBUS_SESSION_BUS_ADDRESS", "SSH_AUTH_SOCK",
	"EDITOR", "VISUAL", "BROWSER",
	"USERPROFILE", "HOMEDRIVE", "HOMEPATH", "USERNAME", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "SYSTEMROOT", "SYSTEMDRIVE",
	"WINDIR", "COMSPEC", "PATHEXT", "TEMP", "TMP", "PROCESSOR_ARCHITECTURE",
	"GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GH_CONFIG_DIR",
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "OPENAI_API_KEY", "GEMINI_API_KEY",
}

// BotEnvReserved is whether name is one the person cannot set, in any case.
func BotEnvReserved(name string) bool {
	name = strings.ToUpper(name)
	return slices.Contains(botEnvReserved, name) ||
		slices.ContainsFunc(botEnvReservedPrefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}

// BotEnvNameRefusal is why name cannot be a new variable of a bot that has
// vars, one of the BotEnvName reasons, "" when it can. The window asks before it
// saves; the backend refuses the first two itself, and writes over a variable
// the bot already has. Windows reads names ignoring case, so two that differ
// only in it are one.
func BotEnvNameRefusal(name string, vars []BotEnvVar) string {
	switch {
	case !botEnvName.MatchString(name) || len(name) > BotEnvNameMax:
		return BotEnvNameInvalid
	case BotEnvReserved(name):
		return BotEnvNameReserved
	case slices.ContainsFunc(vars, func(v BotEnvVar) bool { return strings.EqualFold(v.Name, name) }):
		return BotEnvNameTaken
	}
	return ""
}
