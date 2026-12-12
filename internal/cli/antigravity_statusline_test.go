package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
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

// The payloads are the statusLine's own, measured on one fresh conversation of
// each version with the ids replaced: same fields, another base.
func TestAntigravityStatuslineForwardsTheCompactionPercent(t *testing.T) {
	t.Parallel()
	payload := func(version, window string) string {
		return `{"conversation_id":"agy-1","version":"` + version + `","context_window":` + window + `}`
	}
	const (
		first = `{"total_input_tokens":15244,"total_output_tokens":23,"context_window_size":1048576,` +
			`"used_percentage":2.97734375,"remaining_percentage":97.02265625,"current_usage":{"input_tokens":10590,` +
			`"output_tokens":23,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
		cached = `{"total_input_tokens":59555,"total_output_tokens":675,"context_window_size":1048576,` +
			`"used_percentage":11.6318359375,"remaining_percentage":88.3681640625,"current_usage":{"input_tokens":16213,` +
			`"output_tokens":13,"cache_creation_input_tokens":0,"cache_read_input_tokens":41391}}`
		beforeTurn = `{"total_input_tokens":0,"total_output_tokens":0,"context_window_size":1048576,` +
			`"used_percentage":0,"remaining_percentage":100,"current_usage":null}`
		wholeWindow = `{"total_input_tokens":15244,"total_output_tokens":2,"context_window_size":1048576,` +
			`"used_percentage":1.4537811279296875,"remaining_percentage":98.54621887207031,"current_usage":{"input_tokens":10592,` +
			`"output_tokens":2,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
	)
	tests := []struct {
		name, payload string
		want          *antigravityContextPost
	}{
		{"first turn", payload("1.5.30", first), &antigravityContextPost{Percent: 2.97734375, Tokens: 10590, Total: 15244, Limit: 512000}},
		{"cached turn", payload("1.5.30", cached), &antigravityContextPost{Percent: 11.6318359375, Tokens: 57604, Total: 59555, Limit: 512000}},
		{"before the first turn", payload("1.5.30", beforeTurn), nil},
		{"null percent", payload("1.5.30", `{"context_window_size":1048576,"used_percentage":null}`), nil},
		{"1.5.29 counts the whole window", payload("1.5.29", wholeWindow), nil},
		{"no version", payload("", first), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var in antigravityStatusLineInput
			if err := json.Unmarshal([]byte(tt.payload), &in); err != nil {
				t.Fatal(err)
			}
			if got := in.compactionContext(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("compactionContext = %+v, want %+v", got, tt.want)
			}
		})
	}
}
