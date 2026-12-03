package quota

import (
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

const (
	// claudeUsageURL asks for the reset grants (cedar_ember) beside the windows.
	// It does not send skip_spend=1: measured live, that parameter removes the
	// extra_usage block from the payload altogether.
	claudeUsageURL = "https://api.anthropic.com/api/oauth/usage?cedar_ember=1"
	// claudeBetaHeader opts the OAuth token into the usage route.
	claudeBetaHeader = "oauth-2025-04-20"
	// claudeUserAgent is what the endpoint expects from the client holding this
	// token. Sent as anything else it rate-limits within a few requests; the
	// patch version is not checked, so a recent one stays good.
	claudeUserAgent = "claude-code/2.1.183"
	// claudeFallbackVersion is the CLI version the usage agent claims when the
	// installed one cannot be read. The agent is what the CLI itself sends to
	// the usage route, and the only spelling for which the server offers reset
	// grants: another one answers eligible=false (ineligible_reason "surface"),
	// and a version older than the server's floor answers "cli_version" (2.1.183
	// does).
	claudeFallbackVersion = "2.1.328"
	// claudeAPIVersion is the dated API contract the probe request is written
	// against; the usage route above needs none.
	claudeAPIVersion = "2023-06-01"
	// claudeProfileURL names the account a login belongs to. It is a second
	// request, taken beside the usage one and cached with it, because the access
	// token itself is opaque (`sk-ant-oat01-`, no claims to read) — unlike the
	// OIDC id tokens the other providers write beside theirs.
	claudeProfileURL = "https://api.anthropic.com/api/oauth/profile"
)

// The environment variables a session's own process names its Claude login
// with: a long-lived OAuth token, which wins over everything on disk, and the
// config directory holding the credentials file when there is no token.
const (
	claudeTokenVar     = "CLAUDE_CODE_OAUTH_TOKEN"
	claudeDirVar       = "CLAUDE_CONFIG_DIR"
	claudeSecureDirVar = "CLAUDE_SECURESTORAGE_CONFIG_DIR"
)

// The quota probe: what lich sends when a session's login is a long-lived
// OAuth token rather than a credentials file. Such a token carries the
// `user:inference` scope alone — the usage route above answers it 403, since
// that one wants `user:profile` — so the account is measured the way Claude
// Code measures it for itself: send the smallest possible message and read the
// rate-limit headers off the response.
const (
	claudeProbeURL = "https://api.anthropic.com/v1/messages"
	// claudeProbeBody is one token of output on the cheapest model. The system
	// prompt is not decoration: the API rejects an OAuth token that arrives
	// without Claude Code's own, which is the same coupling as the user agent
	// above.
	claudeProbeBody = `{"model":"claude-haiku-4-5-20251001","max_tokens":1,` +
		`"messages":[{"role":"user","content":"quota"}],` +
		`"system":[{"type":"text","text":"You are Claude Code, Anthropic's official CLI for Claude."}]}`
	// claudeClaimPrefix is what every unified rate-limit header starts with.
	claudeClaimPrefix = "anthropic-ratelimit-unified-"
)

// claudeCredentials is the part of ~/.claude/.credentials.json lich reads. The
// refresh token in the same file is deliberately not among these fields: lich
// has no business spending it (see the package doc).
type claudeCredentials struct {
	OAuth struct {
		AccessToken      string `json:"accessToken"`
		SubscriptionType string `json:"subscriptionType"`
		RateLimitTier    string `json:"rateLimitTier"`
	} `json:"claudeAiOauth"`
}

// planLabel is the subscription as a person names it: the tier from the
// credentials, plus the multiplier the rate-limit tier spells out ("Max 5x").
func (c claudeCredentials) planLabel() string {
	name := title(c.OAuth.SubscriptionType)
	if name == "" {
		return ""
	}
	for _, multiplier := range []string{"20x", "5x"} {
		if strings.Contains(c.OAuth.RateLimitTier, multiplier) {
			return name + " " + multiplier
		}
	}
	return name
}

// claudeProfile is the part of the OAuth profile route lich reads: the email of
// the account this login spends. The organization and the two uuids beside it
// are of no use to a gauge that has one line to name an account on.
type claudeProfile struct {
	Account struct {
		Email string `json:"email"`
	} `json:"account"`
}

// claudeUsage is the response of the OAuth usage route. Every field is optional:
// the route is undocumented, its shape varies by plan, and it has already grown
// one representation of the same windows (limits) beside the original pair.
type claudeUsage struct {
	FiveHour *claudeWindow `json:"five_hour"`
	SevenDay *claudeWindow `json:"seven_day"`
	Limits   []claudeLimit `json:"limits"`
	Extra    *claudeExtra  `json:"extra_usage"`
	Grants   *claudeGrants `json:"cedar_ember"`
}

// claudeGrants is the reset-grant block of the usage route.
type claudeGrants struct {
	Eligible bool          `json:"eligible"`
	Grants   []claudeGrant `json:"grants"`
}

type claudeGrant struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Left      int      `json:"resets_left"`
	EndsAt    string   `json:"ends_at"`
	Clears    []string `json:"clears"`
	Paused    bool     `json:"paused"`
	UsableNow bool     `json:"usable_now"`
}

// The windows a grant says it clears, as the wire spells them.
const (
	clearsSession     = "five_hour"
	clearsWeekly      = "seven_day"
	clearsModelWeekly = "seven_day_overage_included"
)

// resets projects the grants still good at now: an account the server does not
// offer them to, a grant with none left and one that has lapsed are not
// returned. A grant names itself by what it clears: the weekly window is "full",
// the model-scoped one is named for the model of the plan's scoped weekly cap,
// and any other keeps the server's own label.
func (u claudeUsage) resets(now time.Time) []api.QuotaReset {
	if u.Grants == nil || !u.Grants.Eligible {
		return nil
	}
	var out []api.QuotaReset
	for _, g := range u.Grants.Grants {
		if ends, err := time.Parse(time.RFC3339, g.EndsAt); g.Left <= 0 || err != nil || !ends.After(now) {
			continue
		}
		r := api.QuotaReset{ID: g.ID, Clears: g.clears(), Left: g.Left, EndsAt: g.EndsAt, Held: g.Paused || !g.UsableNow}
		switch {
		case slices.Contains(g.Clears, clearsWeekly):
			r.Kind = api.QuotaResetFull
		case slices.Contains(g.Clears, clearsModelWeekly) && u.scopedModel() != "":
			r.Label = u.scopedModel()
		default:
			r.Label = g.Label
		}
		out = append(out, r)
	}
	return out
}

// clears names the limits the grant resets, in lich's own words.
func (g claudeGrant) clears() []string {
	var out []string
	for wire, name := range map[string]string{clearsSession: api.QuotaClearsSession, clearsWeekly: api.QuotaClearsWeekly, clearsModelWeekly: api.QuotaClearsModel} {
		if slices.Contains(g.Clears, wire) {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return slices.Index(clearsOrder, a) - slices.Index(clearsOrder, b) })
	return out
}

var clearsOrder = []string{api.QuotaClearsSession, api.QuotaClearsWeekly, api.QuotaClearsModel}

// scopedModel is the model the plan's weekly cap is scoped to, "" when there is
// none.
func (u claudeUsage) scopedModel() string {
	for _, l := range u.Limits {
		if l.Kind == "weekly_scoped" && l.Scope != nil && l.Scope.Model != nil {
			return l.Scope.Model.DisplayName
		}
	}
	return ""
}

// claudeExtra is the pay-as-you-go block beside the windows. The amounts are in
// minor units and numbers of either spelling (14157 or 14157.0), null when the
// account has no cap (MonthlyLimit) or has spent nothing yet (UsedCredits).
type claudeExtra struct {
	IsEnabled     bool     `json:"is_enabled"`
	MonthlyLimit  *float64 `json:"monthly_limit"`
	UsedCredits   *float64 `json:"used_credits"`
	Currency      string   `json:"currency"`
	DecimalPlaces *float64 `json:"decimal_places"`
}

const (
	// extraDecimals is the minor-unit exponent assumed when the payload names
	// none: cents.
	extraDecimals = 2
	// maxExtraDecimals bounds the exponent a reader divides by.
	maxExtraDecimals = 4
)

// extra projects the block onto the neutral shape: nil unless the account has
// extra usage switched on, since a disabled block reports every amount null.
func (u claudeUsage) extra() *api.QuotaExtra {
	e := u.Extra
	if e == nil || !e.IsEnabled {
		return nil
	}
	out := &api.QuotaExtra{Currency: e.Currency, Decimals: extraDecimals}
	if e.DecimalPlaces != nil {
		out.Decimals = min(max(int(*e.DecimalPlaces), 0), maxExtraDecimals)
	}
	if e.UsedCredits != nil {
		out.Used = max(int64(math.Round(*e.UsedCredits)), 0)
	}
	if e.MonthlyLimit != nil {
		limit := int64(math.Round(*e.MonthlyLimit))
		out.Limit = &limit
	}
	return out
}

type claudeWindow struct {
	Utilization  float64 `json:"utilization"`
	ResetsAt     string  `json:"resets_at"`
	LockedReason string  `json:"locked_reason"`
}

type claudeLimit struct {
	Kind     string   `json:"kind"`
	Percent  *float64 `json:"percent"`
	ResetsAt string   `json:"resets_at"`
	IsActive bool     `json:"is_active"`
	Scope    *struct {
		Model *struct {
			DisplayName string `json:"display_name"`
		} `json:"model"`
	} `json:"scope"`
}

// claudePlan reads Claude Code's quota for the account a session spends: the
// token its own environment names, else the login its CLI wrote under the
// config directory that environment points at.
func (s *Service) claudePlan(a Account) Plan {
	p := plan(providers.Claude)
	if a.hidden() || a.elsewhere() {
		return unknown(p)
	}
	if token := a.lookup(claudeTokenVar); token != "" {
		if reported, ok := s.reportedReading(a); ok {
			return reported
		}
		return s.claudeProbe(p, token)
	}
	creds, status := s.claudeLogin(a)
	if status != StatusOK {
		p.Status = status
		return p
	}
	p.Plan = creds.planLabel()

	var usage claudeUsage
	authOK, err := s.readJSON(s.claudeURL, creds.OAuth.AccessToken, map[string]string{
		"anthropic-beta": claudeBetaHeader,
		"User-Agent":     s.usageAgent(),
	}, &usage)
	if !authOK {
		return signedOut(p)
	}
	if err != nil {
		return s.failed(p, err)
	}
	p.Windows = usage.windows()
	if len(p.Windows) == 0 {
		return s.failed(p, errNoWindows)
	}
	p.Extra = usage.extra()
	p.Resets = usage.resets(s.now())
	p.Account = s.claudeAccount(creds.OAuth.AccessToken)
	return p
}

// claudeAccount names the account a credentials login spends. Every failure is
// an unnamed account rather than a failed reading: the gauge is the answer the
// user asked for and the name is the label on it, so a route that changed shape
// or refused the token must not take the numbers down with it.
//
// It is only reached on the credentials path. A `claude setup-token` login
// carries `user:inference` alone, which this route refuses exactly as the usage
// one does, so asking would spend a round trip per cache window on a 403 that
// is already known (docs/ceilings.md).
func (s *Service) claudeAccount(token string) string {
	var profile claudeProfile
	if _, err := s.readJSON(s.profileURL, token, map[string]string{
		"anthropic-beta": claudeBetaHeader,
		"User-Agent":     claudeUserAgent,
	}, &profile); err != nil {
		return ""
	}
	return profile.Account.Email
}

// claudeProbe measures a token that can only infer: it sends the probe request
// and reads the windows off the response headers. The plan name and the account
// both stay empty — the headers carry the spend, never the subscription it is
// spent against nor whose it is. The reading says which of those it is, so the
// gauge can name the absence rather than draw the blank a provider that names
// nobody draws.
func (s *Service) claudeProbe(p Plan, token string) Plan {
	resp, authOK, err := s.send(http.MethodPost, s.probeURL, token, claudeProbeBody, map[string]string{
		"anthropic-beta":    claudeBetaHeader,
		"anthropic-version": claudeAPIVersion,
		"content-type":      "application/json",
		"User-Agent":        claudeUserAgent,
	})
	if !authOK {
		return signedOut(p)
	}
	if err != nil {
		return s.failed(p, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// The answer is in the headers; draining the body is what lets the
	// connection be reused for the next reading.
	_, _ = io.Copy(io.Discard, resp.Body)
	p.Windows = probeWindows(resp.Header)
	if len(p.Windows) == 0 {
		return s.failed(p, errNoWindows)
	}
	p.NoAccount = NoAccountTokenLogin
	return p
}

// probeWindows reads the unified rate-limit headers every message response
// carries: the share of each window this account has spent (0–1), and the Unix
// second it turns over. A claim the response does not report is skipped, which
// is how an account metered on one window alone reads right.
func probeWindows(h http.Header) []Window {
	out := make([]Window, 0, 2)
	for _, claim := range []struct {
		abbrev  string
		kind    string
		seconds int
	}{
		{"5h", api.QuotaWindowSession, sessionWindow},
		{"7d", api.QuotaWindowWeekly, weeklyWindow},
	} {
		used, err := strconv.ParseFloat(h.Get(claudeClaimPrefix+claim.abbrev+"-utilization"), 64)
		if err != nil {
			continue
		}
		reset, _ := strconv.ParseInt(h.Get(claudeClaimPrefix+claim.abbrev+"-reset"), 10, 64)
		out = append(out, Window{
			Kind:     claim.kind,
			Seconds:  claim.seconds,
			Percent:  percent(used * 100),
			ResetsAt: unixTimestamp(reset),
		})
	}
	return out
}

// windows projects the response onto the neutral shape, preferring the limits
// array: it is the representation that carries model-scoped weekly caps, which
// have no field of their own. A payload without it — an older account, or the
// array dropped again — falls back to the original pair so the two windows
// everyone has keep reporting.
func (u claudeUsage) windows() []Window {
	out := make([]Window, 0, len(u.Limits))
	for _, limit := range u.Limits {
		if limit.Percent == nil {
			continue
		}
		w, ok := limit.window()
		if !ok {
			continue
		}
		w.Percent = percent(*limit.Percent)
		w.ResetsAt = timestamp(limit.ResetsAt)
		w.Active = limit.IsActive
		w.LockedReason = u.lockedReason(limit.Kind)
		out = append(out, w)
	}
	if len(out) > 0 {
		return out
	}
	for _, w := range []struct {
		window  *claudeWindow
		kind    string
		seconds int
	}{
		{u.FiveHour, api.QuotaWindowSession, sessionWindow},
		{u.SevenDay, api.QuotaWindowWeekly, weeklyWindow},
	} {
		if w.window == nil {
			continue
		}
		out = append(out, Window{
			Kind:         w.kind,
			Seconds:      w.seconds,
			Percent:      percent(w.window.Utilization),
			ResetsAt:     timestamp(w.window.ResetsAt),
			LockedReason: w.window.LockedReason,
		})
	}
	return out
}

// lockedReason answers the top-level pair for a limits[] entry's kind:
// locked_reason lives only on five_hour/seven_day, never on limits[] itself —
// session mirrors five_hour and weekly_all mirrors seven_day. A model-scoped
// weekly cap has no pair of its own and never reports a lock.
func (u claudeUsage) lockedReason(kind string) string {
	switch kind {
	case "session":
		if u.FiveHour != nil {
			return u.FiveHour.LockedReason
		}
	case "weekly_all":
		if u.SevenDay != nil {
			return u.SevenDay.LockedReason
		}
	}
	return ""
}

// window names one limit entry and gives its length. False is an entry lich
// does not draw: a kind it has no name for, or a model-scoped cap the API did
// not name. A new kind is therefore silently skipped rather than rendered as its
// wire spelling.
func (l claudeLimit) window() (Window, bool) {
	switch l.Kind {
	case "session":
		return Window{Kind: api.QuotaWindowSession, Seconds: sessionWindow}, true
	case "weekly_all":
		return Window{Kind: api.QuotaWindowWeekly, Seconds: weeklyWindow}, true
	case "weekly_scoped":
		if l.Scope == nil || l.Scope.Model == nil || l.Scope.Model.DisplayName == "" {
			return Window{}, false
		}
		return Window{Label: l.Scope.Model.DisplayName, Seconds: weeklyWindow}, true
	default:
		return Window{}, false
	}
}

// timestamp passes through a reset time the window can parse, and drops
// anything else: a gauge with no reset reads better than one counting down to
// an unparseable date.
func timestamp(s string) string {
	if s == "" {
		return ""
	}
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		return ""
	}
	return s
}
