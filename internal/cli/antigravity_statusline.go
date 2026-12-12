package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"time"

	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/semver"
)

const (
	statusLineReadLimit = 64 << 10
	statusLineTimeout   = 2 * time.Second
	// antigravityCompactionPercent is the release whose used_percentage is over
	// the auto-compaction limit. 1.5.29 sends the same fields with a percent of
	// the whole window, and on a model whose limit is its window the two read
	// alike, so only the version tells them apart.
	antigravityCompactionPercent = "1.5.30"
)

type antigravityStatusLineInput struct {
	SessionID      string `json:"session_id"`
	ConversationID string `json:"conversation_id"`
	Version        string `json:"version"`
	ContextWindow  *struct {
		Size         int     `json:"context_window_size"`
		TotalInput   int     `json:"total_input_tokens"`
		UsedPercent  float64 `json:"used_percentage"`
		CurrentUsage struct {
			Input     int `json:"input_tokens"`
			CacheRead int `json:"cache_read_input_tokens"`
		} `json:"current_usage"`
	} `json:"context_window"`
	Cost *struct {
		TotalUSD *float64 `json:"total_usd"`
	} `json:"cost"`
}

type antigravityStatusPost struct {
	SessionID      string                  `json:"session_id"`
	ConversationID string                  `json:"conversation_id,omitempty"`
	Window         int                     `json:"window,omitempty"`
	Context        *antigravityContextPost `json:"context,omitempty"`
	CostUSD        *float64                `json:"cost_usd,omitempty"`
}

// antigravityContextPost is the percent Antigravity shows, the input tokens of
// the answer it was measured on, the total it counted there and the compaction
// limit that total is over.
type antigravityContextPost struct {
	Percent float64 `json:"percent"`
	Tokens  int     `json:"tokens"`
	Total   int     `json:"total"`
	Limit   int     `json:"limit"`
}

// compactionContext is nil before the conversation's first answer. The payload
// names no limit, so it is worked out from the total the percent was taken on,
// which counts more than the answer's input does.
func (in antigravityStatusLineInput) compactionContext() *antigravityContextPost {
	cw := in.ContextWindow
	if cw == nil || cw.UsedPercent <= 0 || cw.TotalInput <= 0 || semver.Less(in.Version, antigravityCompactionPercent) {
		return nil
	}
	return &antigravityContextPost{
		Percent: cw.UsedPercent,
		Tokens:  cw.CurrentUsage.Input + cw.CurrentUsage.CacheRead,
		Total:   cw.TotalInput,
		Limit:   int(math.Round(float64(cw.TotalInput) * 100 / cw.UsedPercent)),
	}
}

// antigravityStatusline is the per-session statusLine command lich passes to
// `agy --settings`. It forwards the context window, its percent and
// cost.total_usd to the running lich instance and relays any user-configured
// statusLine command.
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
		postBody.Context = in.compactionContext()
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
