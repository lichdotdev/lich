package api

import (
	"strings"
	"testing"
)

func TestBotEnvNameRefusal(t *testing.T) {
	vars := []BotEnvVar{{Name: "API_TOKEN"}}
	for name, want := range map[string]string{
		"OTHER": "", "_x1": "", strings.Repeat("A", BotEnvNameMax): "",
		// The person's own to set (docs/bots.md).
		"NODE_OPTIONS": "", "ANTHROPIC_BASE_URL": "", "HTTPS_PROXY": "",
		"": BotEnvNameInvalid, "1A": BotEnvNameInvalid, "A-B": BotEnvNameInvalid, "A=B": BotEnvNameInvalid, "A\n": BotEnvNameInvalid, "É": BotEnvNameInvalid,
		strings.Repeat("A", BotEnvNameMax+1): BotEnvNameInvalid,
		"PATH":                               BotEnvNameReserved, "Path": BotEnvNameReserved, "LICH_X": BotEnvNameReserved, "ld_preload": BotEnvNameReserved,
		"DYLD_X": BotEnvNameReserved, "OPENAI_API_KEY": BotEnvNameReserved,
		"API_TOKEN": BotEnvNameTaken, "api_token": BotEnvNameTaken,
	} {
		if got := BotEnvNameRefusal(name, vars); got != want {
			t.Errorf("BotEnvNameRefusal(%q) = %q, want %q", name, got, want)
		}
	}
}
