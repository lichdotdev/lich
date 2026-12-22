package terminal

import (
	"context"
	"log/slog"
	"os/exec"
	"slices"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/codexhooks"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/winexec"
)

// codexAppServer is the app-server subcommand a Codex terminal session's
// hook check runs on its own, beside the TUI.
var codexAppServerProbe = []string{codexAppServerSubcmd}

// CodexHookChecked is whether a Codex session already read whether Codex
// runs lich-plugin's PreToolUse hook: the check runs once per lich run.
func (s *Service) CodexHookChecked() bool { return s.codexHookChecked.Load() }

// ReportCodexHook files the first hook check's answer, trust being lich's
// PreToolUse hook's status when Codex skips it and "" when it runs, and tells
// the window when it is skipped. Later reports are dropped.
func (s *Service) ReportCodexHook(id, trust string) {
	if !s.codexHookChecked.CompareAndSwap(false, true) || trust == "" {
		return
	}
	events.Send(s.hub.Emit, api.CodexHookUntrustedEvent, api.CodexHookUntrusted{SessionID: id, Trust: trust})
}

// startCodexHookCheck runs checkCodexHook beside session id. The returned stop
// ends the app-server and returns once it has been waited for. It does not wait
// for the report, which goes through the hub and can block on a stalled client.
func (s *Service) startCodexHookCheck(id string, cli ptySpec) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go s.checkCodexHook(ctx, id, cli, ended)
	return func() {
		cancel()
		<-ended
	}
}

// checkCodexHook reads a Codex terminal session's hooks/list through a
// short-lived `codex app-server` on the session's own binary, directory and
// environment (its CODEX_HOME included), outside the sandbox: the TUI offers
// no hooks/list, and nothing here writes the person's trust. Measured on
// 0.170.0: under a second.
func (s *Service) checkCodexHook(ctx context.Context, id string, cli ptySpec, ended chan<- struct{}) {
	list, err := s.probeCodexHooks(ctx, cli)
	close(ended)
	if err != nil {
		slog.Debug("terminal: read Codex hooks", "session", id, "err", err)
		return
	}
	s.ReportCodexHook(id, codexhooks.LichTrust(list))
}

// probeCodexHooks is checkCodexHook's process: gone once it returns.
func (s *Service) probeCodexHooks(ctx context.Context, cli ptySpec) (codexhooks.List, error) {
	if s.CodexHookChecked() {
		return codexhooks.List{}, nil
	}
	path, err := exec.LookPath(cli.bin)
	if err != nil {
		return codexhooks.List{}, err
	}
	argv := wrapArgv(path, codexAppServerProbe)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = cli.dir, slices.Clone(cli.env)
	winexec.Hide(cmd)
	return codexhooks.Probe(ctx, cmd, cli.dir)
}

func (sess *session) endHookCheck() {
	if sess.stopHookCheck != nil {
		sess.stopHookCheck()
	}
}
