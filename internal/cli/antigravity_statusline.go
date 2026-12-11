package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/lichdotdev/lich/internal/providers"
)

const (
	statusLineReadLimit = 64 << 10
	statusLineTimeout   = 2 * time.Second
)

type antigravityStatusLineInput struct {
	SessionID      string `json:"session_id"`
	ConversationID string `json:"conversation_id"`
	ContextWindow  *struct {
		Size int `json:"context_window_size"`
	} `json:"context_window"`
	Cost *struct {
		TotalUSD *float64 `json:"total_usd"`
	} `json:"cost"`
}

type antigravityStatusPost struct {
	SessionID      string   `json:"session_id"`
	ConversationID string   `json:"conversation_id,omitempty"`
	Window         int      `json:"window,omitempty"`
	CostUSD        *float64 `json:"cost_usd,omitempty"`
}

// antigravityStatusline is the per-session statusLine command lich passes to
// `agy --settings`. It forwards context_window_size and cost.total_usd to the
// running lich instance and relays any user-configured statusLine command.
// Always exits 0 so Antigravity never disables the statusLine on transient errors.
func (c *client) antigravityStatusline(args []string) error {
	if len(args) != 0 {
		return nil
	}
	raw := c.readStdinBounded(statusLineReadLimit)
	if len(raw) > 0 {
		c.forwardAntigravityStatus(raw)
		if userCmd := c.env(providers.AntigravityUserStatusLineEnv); userCmd != "" {
			c.runUserStatusLine(userCmd, raw)
		}
	}
	return nil
}

func (c *client) readStdinBounded(limit int64) []byte {
	if c.stdin == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(c.stdin, limit))
	if err != nil {
		return nil
	}
	return data
}

func (c *client) forwardAntigravityStatus(raw []byte) {
	port, token, sessionID := c.env("LICH_PORT"), c.env("LICH_TOKEN"), c.env("LICH_SESSION_ID")
	if port == "" || token == "" || sessionID == "" {
		return
	}
	var in antigravityStatusLineInput
	if json.Unmarshal(raw, &in) != nil {
		return
	}
	convID := in.ConversationID
	if convID == "" {
		convID = in.SessionID
	}
	var postBody antigravityStatusPost
	postBody.SessionID = sessionID
	postBody.ConversationID = convID
	if in.ContextWindow != nil && in.ContextWindow.Size > 0 {
		postBody.Window = in.ContextWindow.Size
	}
	if in.Cost != nil && in.Cost.TotalUSD != nil {
		postBody.CostUSD = in.Cost.TotalUSD
	}
	if postBody.Window == 0 && postBody.CostUSD == nil {
		return
	}
	body, err := json.Marshal(postBody)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), statusLineTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%s/antigravity-status", url.PathEscape(port)),
		bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: statusLineTimeout}).Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

func (c *client) runUserStatusLine(command string, raw []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), statusLineTimeout)
	defer cancel()
	cmd := userStatusLineShellCmd(ctx, command)
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return
	}
	_, _ = c.stdout.Write(out)
}
