package terminal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/winexec"
)

const antigravityForkTimeout = 30 * time.Second

// antigravityForkSpawn branches opts.Resume via `agy acp` (`session/fork`,
// Antigravity 1.5.23+) before spawning the TUI with `--conversation <new-id>`,
// matching opencode2Spawn's pre-spawn fork pattern.
func (s *Service) antigravityForkSpawn(opts *api.StartOptions, profileDir string) error {
	if opts.Kind != providers.Antigravity || !opts.Fork {
		return nil
	}
	bin := resolveBin(opts.Kind, s.store.ProviderBin(opts.Kind, opts.ProjectID))
	env := append([]string{}, s.env...)
	if profileDir != "" {
		env = profileEnv(opts.Kind, env, profileDir)
	}
	id, err := antigravityFork(bin, opts.Cwd, opts.Resume, env)
	if err != nil {
		return err
	}
	opts.Resume, opts.Fork = id, false
	return nil
}

func antigravityFork(bin, dir, parent string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), antigravityForkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "acp")
	cmd.Dir, cmd.Env = dir, env
	winexec.Hide(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("antigravity acp stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("antigravity acp stdout: %w", err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("antigravity could not start acp to fork %s: %w", parent, err)
	}
	defer func() {
		_ = stdin.Close()
		cancel()
		_ = cmd.Wait()
	}()

	reader := bufio.NewReader(stdout)
	if _, err := acpForkCall(stdin, reader, 1, "initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{},
		"clientInfo":         map[string]string{"name": "lich", "version": "1"},
	}); err != nil {
		return "", fmt.Errorf("antigravity acp initialize: %w", err)
	}
	raw, err := acpForkCall(stdin, reader, 2, "session/fork", map[string]any{
		"sessionId":  parent,
		"cwd":        dir,
		"mcpServers": []any{},
	})
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("antigravity could not fork %s: %w (%s)", parent, err, msg)
		}
		return "", fmt.Errorf("antigravity could not fork %s: %w", parent, err)
	}
	var res struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &res); err != nil || res.SessionID == "" {
		return "", errors.New("antigravity answered session/fork without a sessionId")
	}
	return res.SessionID, nil
}

func acpForkCall(w io.Writer, r *bufio.Reader, id int, method string, params any) (json.RawMessage, error) {
	req, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(append(req, '\n')); err != nil {
		return nil, err
	}
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &msg) != nil || len(msg.ID) == 0 {
			continue
		}
		var gotID int
		if json.Unmarshal(msg.ID, &gotID) != nil || gotID != id {
			continue
		}
		if msg.Error != nil {
			return nil, errors.New(msg.Error.Message)
		}
		return msg.Result, nil
	}
}
