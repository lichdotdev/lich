package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

const botAccessBody = `{"session_id":"s1","tool":"Bash","command":"git push","cwd":"/repo"}`

// The decision wired is the 200 body, and the release the hook named is the
// session's, which the bots read to tell where a switch does not hold.
func TestBotAccessAnswersTheDecision(t *testing.T) {
	tr := subagentTransport(t)
	tr.decideBotAccess = func(_ context.Context, req api.BotAccessRequest) api.BotAccessAnswer {
		if req.Command != "git push" || req.Cwd != "/repo" {
			t.Errorf("decided on %+v", req)
		}
		return api.BotAccessAnswer{Decision: api.BotAccessDeny, Reason: "no", Locked: true}
	}
	req := httptest.NewRequest(http.MethodPost, "/bot-access?token="+tr.token, strings.NewReader(botAccessBody))
	req.Header.Set(pluginVersionHeader, "0.25.0")
	rec := httptest.NewRecorder()
	tr.botAccessHook(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"decision":"deny","reason":"no","locked":true`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
	if got := tr.plugins.of("s1"); got != "0.25.0" {
		t.Errorf("release noted = %q", got)
	}
}

func TestBotAccessWithNoDeciderAllows(t *testing.T) {
	tr := subagentTransport(t)
	rec := httptest.NewRecorder()
	tr.botAccessHook(rec, httptest.NewRequest(http.MethodPost, "/bot-access?token="+tr.token, strings.NewReader(botAccessBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"decision":"allow","locked":false`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
}

func TestBotAccessRefuses(t *testing.T) {
	tr := subagentTransport(t)
	for name, req := range map[string]*http.Request{
		"get":       httptest.NewRequest(http.MethodGet, "/bot-access?token="+tr.token, nil),
		"bad token": httptest.NewRequest(http.MethodPost, "/bot-access?token=nope", strings.NewReader(botAccessBody)),
	} {
		rec := httptest.NewRecorder()
		tr.botAccessHook(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("%s answered 200", name)
		}
	}
}
