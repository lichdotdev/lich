package terminal

import (
	"os/exec"
	"slices"
)

// withBotEnv is env with the bot's variables over what the person's shell set
// under the same names, matched as the platform matches them: exec.Cmd keeps
// the last of two.
func withBotEnv(env, bot []string) []string {
	if len(bot) == 0 {
		return env
	}
	return (&exec.Cmd{Env: slices.Concat(env, bot)}).Environ()
}
