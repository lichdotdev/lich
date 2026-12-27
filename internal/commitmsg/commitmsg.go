// Package commitmsg has an agent write a commit message for what a checkout's
// index holds, by running a provider's CLI once outside any session.
package commitmsg

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
)

const (
	// subjectCount is how many recent subjects show the agent the repository's
	// style: enough to see a convention, not so many the prompt is mostly log.
	subjectCount = 10
	// maxDiffBytes caps the staged diff the agent reads. The prompt goes in on
	// stdin, so this bounds the call's cost and wait, not a command line.
	maxDiffBytes = 48 << 10
	// callTimeout bounds the one call: a model that has not answered by then
	// is not going to be waited for in front of a dialog.
	callTimeout = 90 * time.Second
)

// printArgs is each provider's print mode with the prompt on stdin, measured
// to read it there: nothing kept, no tools, on the cheapest model the CLI
// lets lich name. Codex names none: its catalog is the account's, and a model
// one account has, another refuses. opencode's title agent runs no tool on
// its small model, and its run saves a session that reply deletes.
var printArgs = map[string][]string{
	providers.Claude: {"-p", "--model", "haiku", "--effort", "low", "--no-session-persistence", "--tools", "",
		"--strict-mcp-config", "--disable-slash-commands"},
	providers.Codex:    {"exec", "--ephemeral", "--skip-git-repo-check", "-s", "read-only", "-c", "model_reasoning_effort=low", "-"},
	providers.OMP:      {"-p", "--no-session", "--no-tools", "--thinking", "low", "--no-title", "--model", "@smol"},
	providers.OpenCode: {"run", "--format", "json", "--agent", "title"},
}

// printer runs a provider's CLI once (terminal.Service.PrintCommand).
type printer interface {
	PrintCommand(ctx context.Context, sessionID, kind, projectID, cwd string, args ...string) (*exec.Cmd, error)
}

// settings is the store this package reads.
type settings interface {
	SessionKind(sessionID string) string
}

// Service writes commit messages.
type Service struct {
	run   printer
	store settings
	lang  func() prompt.Lang
	// branchWork reads what a branch holds over a base (project.BranchWork).
	branchWork func(dir, base string) (log, diff, template string, err error)
}

// SetBranchWork wires what GitWritePullRequest writes from.
func (s *Service) SetBranchWork(read func(dir, base string) (log, diff, template string, err error)) {
	s.branchWork = read
}

func New(run printer, store settings, lang func() prompt.Lang) *Service {
	return &Service{run: run, store: store, lang: lang}
}

// GitWriteMessage asks the provider of session opts.SessionID, or the
// default one with none, for a message for what the index holds.
func (s *Service) GitWriteMessage(ctx context.Context, opts api.GitWriteMessageOptions) (api.GitWrittenMessage, error) {
	kind := s.kind(opts)
	args, ok := printArgs[kind]
	if !ok {
		return api.GitWrittenMessage{}, fmt.Errorf("%s can't write commit messages.", providerName(kind))
	}
	diff, subjects, err := project.StagedDiff(opts.Path, subjectCount)
	if err != nil {
		return api.GitWrittenMessage{}, err
	}
	if strings.TrimSpace(diff) == "" {
		return api.GitWrittenMessage{}, errors.New("Nothing is staged to write a message for.")
	}
	shown, read, total := clipDiff(diff)
	text := fmt.Sprintf(prompt.For(s.lang()).CommitMessagePrompt, strings.Join(subjects, "\n"), shown)
	reply, err := s.call(ctx, opts.SessionID, opts.ProjectID, opts.Path, kind, args, text)
	if err != nil {
		return api.GitWrittenMessage{}, fmt.Errorf("%s could not write the message: %w", providerName(kind), err)
	}
	message := cleanMessage(reply)
	if message == "" {
		return api.GitWrittenMessage{}, fmt.Errorf("%s wrote no message.", providerName(kind))
	}
	return api.GitWrittenMessage{Message: message, Read: read, Total: total}, nil
}

// kind is the session's provider, else the one the window asked for, else
// Claude Code, the default a fresh install has.
func (s *Service) kind(opts api.GitWriteMessageOptions) string {
	if opts.SessionID != "" {
		if kind := s.store.SessionKind(opts.SessionID); kind != "" {
			return kind
		}
	}
	if opts.Kind != "" {
		return opts.Kind
	}
	return providers.Claude
}

// Ask runs the CLI of session sessionID's provider once, in print mode on its
// cheapest model with no tool at all, with text on stdin and in cwd, and
// answers its reply. The text may carry what a web page said, so a call that
// could act on it is never made: only Claude Code's print mode is measured to
// run with no tool and no MCP server (--tools "" and --strict-mcp-config,
// 2.1.337). Codex's keeps its shell under -s read-only and the person's MCP
// servers, opencode's title agent allows every permission (`opencode debug
// agent title`, 1.19.4) and oh-my-pi's --no-tools leaves extensions loaded.
// It also loads no user settings (askArgs): measured on 2.1.337, a plain -p
// runs the account's SessionStart, UserPromptSubmit and Stop hooks, its
// plugins' hooks and its global CLAUDE.md, which cost tokens, can sway the
// answer and record a session that never was. An error for any other
// provider and for a call that failed: a channel's triage then wakes everyone.
func (s *Service) Ask(ctx context.Context, sessionID, projectID, cwd, text string) (string, error) {
	kind := s.store.SessionKind(sessionID)
	if kind != providers.Claude {
		return "", fmt.Errorf("%s has no print mode lich runs without tools", providerName(kind))
	}
	return s.call(ctx, sessionID, projectID, cwd, kind, askArgs, text)
}

// askArgs is Claude Code's print mode with no setting source but the
// project's, which in an empty folder is nothing: no user hooks, plugins or
// CLAUDE.md. Its sign-in is not a setting and still applies, unlike --bare,
// which reads no OAuth.
var askArgs = append(slices.Clone(printArgs[providers.Claude]), "--setting-sources", "project")

// call runs the CLI with text on stdin and answers its reply.
func (s *Service) call(ctx context.Context, sessionID, projectID, path, kind string, args []string, text string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cmd, err := s.run.PrintCommand(ctx, sessionID, kind, projectID, path, args...)
	if err != nil {
		return "", err
	}
	cmd.Stdin = strings.NewReader(text)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	reply := string(out)
	if kind == providers.OpenCode {
		var session string
		reply, session = openCodeReply(out)
		// Even after a failure: the call may have saved its session first.
		if session != "" {
			s.forgetOpenCode(sessionID, projectID, path, session)
		}
	}
	if runErr != nil {
		slog.Warn("commitmsg: a print-mode call failed", "kind", kind, "err", runErr, "stderr", strings.TrimSpace(stderr.String()))
		return "", errors.New(failureLine(stderr.String(), runErr))
	}
	return reply, nil
}

// failureLine is the last non-empty line of a CLI's stderr, where print modes
// leave the error, or the process error with nothing there.
func failureLine(stderr string, runErr error) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return runErr.Error()
}

// openCodeReply reads the reply out of opencode's JSON events, one per line,
// and the id of the session the run saved.
func openCodeReply(out []byte) (reply, session string) {
	var text strings.Builder
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var e struct {
			Type      string `json:"type"`
			SessionID string `json:"sessionID"`
			Part      struct {
				Text string `json:"text"`
			} `json:"part"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.SessionID != "" {
			session = e.SessionID
		}
		if e.Type == "text" {
			text.WriteString(e.Part.Text)
		}
	}
	return text.String(), session
}

// forgetOpenCode deletes the session a run saved, on a timeout of its own:
// the call it follows may have been killed by its timeout.
func (s *Service) forgetOpenCode(sessionID, projectID, path, session string) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	cmd, err := s.run.PrintCommand(ctx, sessionID, providers.OpenCode, projectID, path, "session", "delete", session)
	if err == nil {
		err = cmd.Run()
	}
	if err != nil {
		slog.Warn("commitmsg: delete opencode's session", "session", session, "err", err)
	}
}

// clipDiff cuts diff at the last whole line within maxDiffBytes, and counts
// the lines kept and the lines there were.
func clipDiff(diff string) (shown string, read, total int) {
	total = strings.Count(diff, "\n")
	if !strings.HasSuffix(diff, "\n") {
		total++
	}
	if len(diff) <= maxDiffBytes {
		return diff, total, total
	}
	cut := strings.LastIndexByte(diff[:maxDiffBytes], '\n') + 1
	if cut == 0 {
		cut = maxDiffBytes
	}
	shown = diff[:cut]
	return shown, strings.Count(shown, "\n"), total
}

// cleanMessage is a model's reply as a commit message: out of a code fence
// and quotes, each line without trailing space.
func cleanMessage(reply string) string {
	text := strings.TrimSpace(reply)
	if strings.HasPrefix(text, "```") {
		_, text, _ = strings.Cut(text, "\n")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	// The subject alone quoted, or the whole message.
	lines[0] = strings.Trim(lines[0], quotes)
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	return strings.TrimSpace(strings.Trim(strings.Join(lines, "\n"), quotes))
}

const quotes = "\"'`“”‘’"

func providerName(kind string) string {
	for _, p := range providers.Registry {
		if p.ID == kind {
			return p.Name
		}
	}
	return kind
}
