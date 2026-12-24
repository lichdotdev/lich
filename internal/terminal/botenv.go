package terminal

import (
	"crypto/sha256"
	"os/exec"
	"slices"
	"strings"
)

// EnvSum tells one set of a bot's variables from another without holding a
// value; the zero one is none.
type EnvSum [sha256.Size]byte

// SumEnv is the sum of entries, NAME=value each: no value holds the NUL between them.
func SumEnv(entries []string) EnvSum {
	if len(entries) == 0 {
		return EnvSum{}
	}
	return sha256.Sum256([]byte(strings.Join(entries, "\x00")))
}

// BotEnvGiven is what of its bot's variables session id's process was started
// with, false for a session with none running.
func (s *Service) BotEnvGiven(id string) (EnvSum, bool) {
	started := s.spawnOf(id)
	return started.botEnv, started.kind != ""
}

// withBotEnv is env with the bot's variables over what the person's shell set
// under the same names, matched as the platform matches them: exec.Cmd keeps
// the last of two.
func withBotEnv(env, bot []string) []string {
	if len(bot) == 0 {
		return env
	}
	return (&exec.Cmd{Env: slices.Concat(env, bot)}).Environ()
}
