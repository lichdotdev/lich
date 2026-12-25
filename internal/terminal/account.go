package terminal

// SessionAccount reports what a session says about the account its provider
// spends: the environment of the process running in its PTY, or in its chat,
// and whether that environment could be read at all.
//
// It exists for the quota reader (internal/quota), which asks it before
// deciding which login to measure. read is false for a session with no live
// process as well as for a platform that exposes no environment
// (env_other.go), and a reading is withheld rather than taken against the
// machine-wide login lich happens to see.
//
// Not routed over /rpc/ (internal/routes): the environment it returns carries
// that session's own credentials.
func (s *Service) SessionAccount(id string) (env map[string]string, read bool) {
	if !envReadable {
		return nil, false
	}
	pid, running := s.processOf(id)
	if !running {
		return nil, false
	}
	env = readEnv(pid)
	return env, env != nil
}

// processOf is the pid of the provider session id runs, in its terminal or in
// its chat, never both (StartChat).
func (s *Service) processOf(id string) (int, bool) {
	if p := s.ptyOf(id); p != nil {
		return p.Pid(), true
	}
	v, ok := s.chatProcs.Load(id)
	if !ok {
		return 0, false
	}
	p := v.(*ChatProcess)
	select {
	case <-p.done:
		return 0, false
	default:
		return p.cmd.Process.Pid, true
	}
}
