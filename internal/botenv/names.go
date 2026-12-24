package botenv

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

// nameShape is POSIX's name (XBD 3.216), what a shell reads after a $.
var nameShape = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// reservedPrefixes are the names of lich, of the agents (their config
// directories, profiles and switches, which a spawn sets or drops) and of the
// loaders that would act on the sandbox's own process.
var reservedPrefixes = []string{
	"LICH_", "CLAUDE_", "CODEX_", "AGY_", "ANTIGRAVITY_", "OPENCODE_", "OMP_", "PI_CODING_AGENT_", "CRUSH_", "CURSOR_", "KIRO_",
	"XDG_", "LD_", "DYLD_",
}

// reserved are the other names the system, the terminal or a spawn sets, the
// logins a profile drops (profilestore.Spec.Override) among them.
var reserved = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "PWD", "OLDPWD", "TMPDIR", "LANG", "TERM", "TERM_PROGRAM", "ZDOTDIR",
	"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DESKTOP_SESSION", "DBUS_SESSION_BUS_ADDRESS", "SSH_AUTH_SOCK",
	"EDITOR", "VISUAL", "BROWSER",
	"USERPROFILE", "HOMEDRIVE", "HOMEPATH", "USERNAME", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "SYSTEMROOT", "SYSTEMDRIVE",
	"WINDIR", "COMSPEC", "PATHEXT", "TEMP", "TMP", "PROCESSOR_ARCHITECTURE",
	"GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GH_CONFIG_DIR",
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "OPENAI_API_KEY", "GEMINI_API_KEY",
}

// Reserved is whether name is one the person cannot set, in any case.
func Reserved(name string) bool {
	name = strings.ToUpper(name)
	return slices.Contains(reserved, name) ||
		slices.ContainsFunc(reservedPrefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}

// validate refuses what cannot be a variable. A name that is no name is not
// repeated in the error, which is logged: it may be a key pasted in its place.
func validate(name, description, value string) error {
	switch {
	case !nameShape.MatchString(name):
		return errors.New("a variable's name takes letters, digits and _, and does not start with a digit")
	case len(name) > api.BotEnvNameMax:
		return fmt.Errorf("a variable's name takes at most %d characters", api.BotEnvNameMax)
	case Reserved(name):
		return fmt.Errorf("%s is set by lich, the system or the agent itself: use another name", name)
	case utf8.RuneCountInString(description) > api.BotEnvDescriptionMax:
		return fmt.Errorf("a variable's description takes at most %d characters", api.BotEnvDescriptionMax)
	case strings.ContainsFunc(description, unicode.IsControl):
		return errors.New("a variable's description is one line")
	case len(value) > api.BotEnvValueMax:
		return fmt.Errorf("a variable's value takes at most %d bytes", api.BotEnvValueMax)
	case strings.ContainsRune(value, 0):
		return errors.New("a variable's value cannot hold a NUL byte")
	}
	return nil
}
