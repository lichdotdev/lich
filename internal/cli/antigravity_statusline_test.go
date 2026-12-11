package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAntigravityStatuslineCommandForwardsAndKeepsZeroExit(t *testing.T) {
	var got antigravityStatusPost
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	var out, errOut bytes.Buffer
	env := map[string]string{
		"LICH_PORT":                u.Port(),
		"LICH_TOKEN":               "tok-1",
		"LICH_SESSION_ID":          "sess-1",
		"LICH_AGY_USER_STATUSLINE": "printf 'USER_BAR'",
	}
	payload := `{"conversation_id":"agy-1","context_window":{"context_window_size":1048576},"cost":{"total_usd":0.125}}`
	code := dispatch([]string{"antigravity-statusline"}, &client{
		env:    func(k string) string { return env[k] },
		stdin:  strings.NewReader(payload),
		stdout: &out,
		stderr: &errOut,
	})
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if gotAuth != "Bearer tok-1" || got.SessionID != "sess-1" || got.ConversationID != "agy-1" || got.Window != 1048576 || got.CostUSD == nil || *got.CostUSD != 0.125 {
		t.Fatalf("forwarded = (%q, %+v)", gotAuth, got)
	}
	if out.String() != "USER_BAR" {
		t.Fatalf("stdout = %q, want USER_BAR", out.String())
	}
}
