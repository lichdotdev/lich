package terminal

import (
	"slices"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// Kiro CLI 3 opens its V3 engine unless the spawn names another, and lich reads
// only the V2 engine's conversations and hooks (docs/ceilings.md). `chat` and
// `acp` spell the choice differently, and 3.0.0 and 3.10.2 take each ahead of
// every other flag lich passes.
var (
	kiroChatV2Args = []string{"--v2"}
	kiroACPV2Args  = []string{"--agent-engine", "v2"}
)

// runsKiro3 tells whether this spawn runs Kiro CLI 3. Before the lock, since it
// may run the CLI.
func (s *Service) runsKiro3(opts api.StartOptions) bool {
	return opts.Kind == providers.Kiro && providers.IsKiro3(resolveBin(opts.Kind, s.store.ProviderBin(opts.Kind, opts.ProjectID)))
}

// kiroEngineArgs puts pin right after the subcommand that leads a Kiro argv.
func kiroEngineArgs(kiro3 bool, pin, args []string) []string {
	if !kiro3 {
		return args
	}
	return slices.Insert(args, 1, pin...)
}
