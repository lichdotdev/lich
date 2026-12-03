package quota

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lichdotdev/lich/internal/providers"
)

// flakyRoutes answers every provider's usage route with its own good body,
// except the provider in down, which gets status, and counts the calls each
// one took. A status of 0 drops the connection, and healed ends the outage.
type flakyRoutes struct {
	down   string
	status int
	healed atomic.Bool
	calls  map[string]*atomic.Int32
}

func (f *flakyRoutes) serve(t *testing.T, provider, body string) string {
	t.Helper()
	calls := &atomic.Int32{}
	f.calls[provider] = calls
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if provider != f.down || f.healed.Load() {
			_, _ = w.Write([]byte(body))
			return
		}
		if f.status == 0 {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(f.status)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func flakyService(t *testing.T, down string, status int) (*flakyRoutes, *Service) {
	t.Helper()
	writeCreds(t, claudeCredsJSON, codexCredsJSON)
	writeCursorLogin(t, cursorToken("auth0|user_01", cursorNow.Add(time.Hour)))
	writeOpencodeAuth(t, opencodeGoAuth)
	f := &flakyRoutes{down: down, status: status, calls: map[string]*atomic.Int32{}}
	s := newService(
		f.serve(t, providers.Claude, claudeLimitsBody),
		f.serve(t, providers.Codex, `{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":9,"limit_window_seconds":18000}}}`),
		cursorNow,
	)
	s.cursorURL = f.serve(t, providers.Cursor, cursorSummary)
	s.opencodeURL = f.serve(t, providers.OpenCode, opencodeUsageBody)
	return f, s
}

func statusOf(t *testing.T, plans []Plan, provider string) string {
	t.Helper()
	i := slices.IndexFunc(plans, func(p Plan) bool { return p.Provider == provider })
	if i < 0 {
		t.Fatalf("plans = %+v, want one of %s", plans, provider)
	}
	return plans[i].Status
}

var httpProviders = []string{providers.Claude, providers.Codex, providers.OpenCode, providers.Cursor}

// TestAnUnreachedProviderIsAskedAgainAlone: a network that was not up yet must
// not cost the gauge the whole cache window, nor the other providers a request.
func TestAnUnreachedProviderIsAskedAgainAlone(t *testing.T) {
	for _, provider := range httpProviders {
		for name, status := range map[string]int{"dropped connection": 0, "server error": http.StatusBadGateway} {
			t.Run(provider+" "+name, func(t *testing.T) {
				f, s := flakyService(t, provider, status)
				first := s.plans("")
				if got := statusOf(t, first, provider); got != StatusError {
					t.Fatalf("first reading = %q, want %q", got, StatusError)
				}
				asked := f.calls[provider].Load()
				f.healed.Store(true)

				s.now = func() time.Time { return cursorNow.Add(59 * time.Second) }
				if s.plans(""); f.calls[provider].Load() != asked {
					t.Fatalf("calls = %d inside the retry wait, want %d", f.calls[provider].Load(), asked)
				}

				s.now = func() time.Time { return cursorNow.Add(time.Minute) }
				second := s.plans("")
				if got := statusOf(t, second, provider); got != StatusOK {
					t.Errorf("status = %q a minute later, want %q", got, StatusOK)
				}
				for i, p := range second {
					if p.Provider != first[i].Provider {
						t.Errorf("plan %d = %q, want %q: the order moved", i, p.Provider, first[i].Provider)
					}
					if p.Provider != provider && f.calls[p.Provider].Load() != 1 {
						t.Errorf("%s calls = %d, want 1: its reading was good", p.Provider, f.calls[p.Provider].Load())
					}
				}
			})
		}
	}
}

// TestARateLimitedProviderWaitsOutTheCache: asking sooner is what keeps a rate
// limit in place.
func TestARateLimitedProviderWaitsOutTheCache(t *testing.T) {
	for _, provider := range httpProviders {
		t.Run(provider, func(t *testing.T) {
			f, s := flakyService(t, provider, http.StatusTooManyRequests)
			s.plans("")

			s.now = func() time.Time { return cursorNow.Add(5*time.Minute - time.Second) }
			s.plans("")

			if f.calls[provider].Load() != 1 {
				t.Errorf("calls = %d inside the cache window, want 1", f.calls[provider].Load())
			}
		})
	}
}

// TestAProfileReadingIsRetriedToo covers the per-profile cache entries Settings
// and the sidebar read.
func TestAProfileReadingIsRetriedToo(t *testing.T) {
	f, s := flakyService(t, providers.Claude, http.StatusBadGateway)
	if got := s.accountPlan(providers.Claude, lichEnv(), s.claudePlan); got.Status != StatusError {
		t.Fatalf("first reading = %q, want %q", got.Status, StatusError)
	}
	f.healed.Store(true)

	s.now = func() time.Time { return cursorNow.Add(time.Minute) }

	if got := s.accountPlan(providers.Claude, lichEnv(), s.claudePlan); got.Status != StatusOK {
		t.Errorf("status = %q a minute later, want %q", got.Status, StatusOK)
	}
}
