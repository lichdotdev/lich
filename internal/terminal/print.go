package terminal

import (
	"context"
	"os/exec"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/internal/winexec"
)

// PrintCommand is kind's CLI run once with args in cwd, outside any session:
// the binary a spawn in projectID would run, on session sessionID's profile
// ("" for Personal). Its environment is the base every session inherits
// without the variables the hooks read (docs/hooks/README.md), so a hook the
// call fires does not take it for a session.
func (s *Service) PrintCommand(ctx context.Context, sessionID, kind, projectID, cwd string, args ...string) (*exec.Cmd, error) {
	path, err := exec.LookPath(resolveCommand(kind, s.store.ProviderBin(kind, projectID), userShell()))
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	env := slices.DeleteFunc(slices.Clone(s.env), hookVariable)
	s.mu.Unlock()
	if sessionID != "" {
		dir, err := s.profileDir(sessionID, kind, "")
		if err != nil {
			return nil, err
		}
		if dir != "" {
			env = profileEnv(kind, env, dir)
		}
	}
	argv := wrapArgv(path, args)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = cwd, env
	winexec.Hide(cmd)
	return cmd, nil
}

// hookVariable is whether kv sets one of the variables a hook reads to find
// the session it runs in.
func hookVariable(kv string) bool {
	for _, name := range []string{"LICH_PORT=", "LICH_TOKEN=", "LICH_SESSION_ID="} {
		if strings.HasPrefix(kv, name) {
			return true
		}
	}
	return false
}
