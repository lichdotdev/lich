package codexprofile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// loginTimeout bounds a login lich started: a browser tab the user walked away
// from must not leave a CLI waiting for good.
const loginTimeout = 10 * time.Minute

// loginArgs is Codex's device flow: the CLI prints an address and a one-time
// code and polls until the code is entered there, so the browser can be on any
// machine. Its other login waits for the page to call back on 127.0.0.1:1455,
// which a browser away from the CLI's machine cannot reach.
const loginArgs = "login --device-auth"

var (
	// loginURL and deviceCode find the address and the code in what the CLI
	// prints, measured on 0.144.5: "Open this link in your browser" over
	// https://auth.openai.com/codex/device, "Enter this one-time code" over
	// EFYD-IL8WI.
	loginURL   = regexp.MustCompile(`https://\S+`)
	deviceCode = regexp.MustCompile(`\b[A-Z0-9]{4}-[A-Z0-9]{4,}\b`)
	// ansiEscape is a CSI sequence: the CLI colors the address and the code.
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
)

type LoginEvent = api.ProfileLogin

type login struct {
	cancel context.CancelFunc
}

// Login runs Codex's device login as a profile; what it prints, the address and
// the code included, arrives as LoginEvent output. When the CLI exits,
// `codex login status` decides whether the login took. It returns once the CLI
// is started.
func (s *Service) Login(_ context.Context, opts api.ProfileSlugOptions) (api.None, error) {
	dir, err := ConfigDir(opts.Slug)
	if err != nil {
		return api.None{}, err
	}
	p := Profile{Slug: opts.Slug, Dir: dir, Personal: IsPersonal(opts.Slug)}
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	cmd := s.command(ctx, p, strings.Fields(loginArgs)...)
	out, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, running := s.logins[opts.Slug]; running {
		cancel()
		return api.None{}, fmt.Errorf("profile %q is already logging in", opts.Slug)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return api.None{}, fmt.Errorf("start %s login: %w", s.bin(), err)
	}
	run := &login{cancel: cancel}
	s.logins[opts.Slug] = run
	relayed := make(chan struct{})
	go func() {
		s.relayOutput(opts.Slug, out)
		close(relayed)
	}()
	go func() {
		err := cmd.Wait()
		_ = w.Close()
		<-relayed
		s.finishLogin(ctx, p, run, err)
	}()
	return api.None{}, nil
}

func (s *Service) relayOutput(slug string, out io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := out.Read(buf)
		if n > 0 {
			text := ansiEscape.ReplaceAllString(string(buf[:n]), "")
			events.Send(s.emit, api.CodexProfileLoginEvent, LoginEvent{Profile: slug, Output: text, URL: loginURL.FindString(text), Code: deviceCode.FindString(text)})
		}
		if err != nil {
			return
		}
	}
}

func (s *Service) finishLogin(ctx context.Context, p Profile, run *login, waitErr error) {
	s.mu.Lock()
	if s.logins[p.Slug] == run {
		delete(s.logins, p.Slug)
	}
	s.mu.Unlock()
	ended := ctx.Err()
	run.cancel()
	done := LoginEvent{Profile: p.Slug, Done: true}
	switch {
	case errors.Is(ended, context.Canceled):
		done.Cancelled = true
		done.Error = "login cancelled"
		events.Send(s.emit, api.CodexProfileLoginEvent, done)
		return
	case errors.Is(ended, context.DeadlineExceeded):
		done.Error = fmt.Sprintf("login timed out after %s", loginTimeout)
		events.Send(s.emit, api.CodexProfileLoginEvent, done)
		return
	}
	events.Send(s.emit, api.CodexProfileLoginEvent, LoginEvent{Profile: p.Slug, Authenticating: true})
	loggedIn, err := s.loggedIn(p)
	switch {
	case err != nil:
		done.Error = err.Error()
	case !loggedIn && waitErr != nil:
		done.Error = fmt.Sprintf("%s login: %v", s.bin(), waitErr)
	}
	done.LoggedIn = err == nil && loggedIn
	if done.LoggedIn && s.installLich != nil {
		if err := s.installLich(p.Slug); err != nil {
			done.PluginError = err.Error()
		}
	}
	events.Send(s.emit, api.CodexProfileLoginEvent, done)
}

// CancelLogin answers cancelLogin over RPC.
func (s *Service) CancelLogin(_ context.Context, opts api.ProfileSlugOptions) (api.None, error) {
	s.cancelLogin(opts.Slug)
	return api.None{}, nil
}

// cancelLogin ends a login lich started; its last event says it was cancelled.
// Nothing running for that profile is nothing to do.
func (s *Service) cancelLogin(slug string) {
	s.mu.Lock()
	run, ok := s.logins[slug]
	s.mu.Unlock()
	if ok {
		run.cancel()
	}
}

// LoginCommand is the command line that logs a profile in from a terminal, for
// a user who would rather run it in a shell card than through Login.
func (s *Service) LoginCommand(_ context.Context, opts api.ProfileSlugOptions) (string, error) {
	dir, err := ConfigDir(opts.Slug)
	if err != nil {
		return "", err
	}
	if IsPersonal(opts.Slug) {
		dir = ""
	}
	return store.LoginLine(s.bin(), loginArgs, dir), nil
}
