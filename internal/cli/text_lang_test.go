package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/spawn"
)

// Every text renders in every language with its arguments in place and the
// literals agents match on untouched.
func TestEveryTextRendersInEveryLanguage(t *testing.T) {
	t.Parallel()
	opened := spawn.Session{Label: "docs", Name: "docs-1", Kind: "claude", Project: "p", Path: "/w", Confined: true}
	collected := relay.Collected{
		Results: []relay.Result{
			{Status: relay.StatusAnswered, Target: "a", Ticket: "t1", Answer: "ok"},
			{Status: relay.StatusUnread, Target: "b"},
			{Status: relay.StatusUnanswered, Target: "c"},
			{Status: relay.StatusUndelivered, Target: "d"},
			{Status: relay.StatusStopped, Target: "e"},
			{Status: relay.StatusExpired, Target: "f"},
		},
		Open: []string{"g"},
	}
	large := relay.Result{Status: relay.StatusAnswered, Target: "docs", Answer: "fixed", TargetContext: 451_234}
	for _, lang := range prompt.Langs {
		texts := map[string]string{
			"instructions":  mcpInstructions(lang, prompt.For(lang).MCPSubagentCards),
			"opened":        openedText(lang, opened),
			"opened plain":  openedText(lang, spawn.Session{Label: "docs", Project: "p"}),
			"removed":       closedText(lang, spawn.Closed{Label: "docs", Worktree: "/w", Removed: true}),
			"kept":          closedText(lang, spawn.Closed{Label: "docs", Worktree: "/w", Kept: true}),
			"closed":        closedText(lang, spawn.Closed{Label: "docs"}),
			"project":       closedProjectText(lang, spawn.ClosedProject{Name: "docs", Path: "/w"}),
			"collected":     collectedText(lang, collected),
			"nothing":       collectedText(lang, relay.Collected{}),
			"private":       mcpOutcome(lang, relay.Result{Target: "docs", Ticket: "t1", Private: true}),
			"open":          mcpOutcome(lang, relay.Result{Target: "docs", Ticket: "t1"}),
			"unread":        unreadText(lang, "docs"),
			"undelivered":   undeliveredText(lang, "docs"),
			"unanswered":    unansweredText(lang, "docs"),
			"stopped":       stoppedText(lang, "docs"),
			"expired":       expiredText(lang, "docs"),
			"handover":      handOverFailure(lang, errors.New("boom"), relaySendPrivate),
			"handover open": handOverFailure(lang, errors.New("boom"), relaySend),
			"large target":  sendOutcome(lang, large),
			"large cli":     largeTargetText(prompt.For(lang).LargeTargetCLI, large),
			"posted over":   must(postedOver(lang, "Posted.", api.ChannelPosted{Missed: []api.ChannelMessage{{ID: 7, AuthorLabel: "Review", Text: "#1323 merged"}}, Older: 3})),
		}
		for name, text := range texts {
			if strings.Contains(text, "%!") {
				t.Errorf("%s %s: a format argument is off:\n%s", lang, name, text)
			}
		}
		for name, literal := range map[string]string{"large target": "open_session", "large cli": "`lich open`"} {
			if text := texts[name]; !strings.Contains(text, literal) || !strings.Contains(text, "451k") {
				t.Errorf("%s %s: want %q and the size in thousands:\n%s", lang, name, literal, text)
			}
		}
		if !strings.HasPrefix(texts["large target"], "fixed\n\n") {
			t.Errorf("%s: the answer does not lead the large-target result:\n%s", lang, texts["large target"])
		}
		for _, literal := range []string{
			"open_session", "send_to_session", "wait_for_answer", "close_session",
			"list_worktrees", "no_wait", "private", relay.ToolReply, "lich-notification", "last-message",
		} {
			if !strings.Contains(texts["instructions"], literal) {
				t.Errorf("%s: the instructions lost %q", lang, literal)
			}
		}
		for _, name := range []string{"private", "open"} {
			for _, literal := range []string{"wait_for_answer", `"t1"`} {
				if !strings.Contains(texts[name], literal) {
					t.Errorf("%s %s: lost %q:\n%s", lang, name, literal, texts[name])
				}
			}
		}
		for _, literal := range []string{`"docs"`, `"docs-1"`, "/w"} {
			if !strings.Contains(texts["opened"], literal) {
				t.Errorf("%s: the opened text lost %q", lang, literal)
			}
		}
		if strings.Contains(texts["opened plain"], `""`) {
			t.Errorf("%s: a session with no second name was given an empty one:\n%s", lang, texts["opened plain"])
		}
		if !strings.Contains(texts["handover"], "send_to_session") || !strings.Contains(texts["handover"], "private") {
			t.Errorf("%s: the private hand over lost the tool call:\n%s", lang, texts["handover"])
		}
		for _, literal := range []string{"a", "t1", "ok", "b", "g"} {
			if !strings.Contains(texts["collected"], literal) {
				t.Errorf("%s: the drain lost %q", lang, literal)
			}
		}
	}
}

// The command line and the MCP server run outside lich, so the language comes
// from the variable lich exported when it spawned the session.
func TestTheClientReadsThePromptLanguageFromTheEnvironment(t *testing.T) {
	t.Parallel()
	for tag, want := range map[string]prompt.Lang{
		"":      prompt.English,
		"en":    prompt.English,
		"pt-BR": prompt.PortugueseBR,
		"xx":    prompt.English,
	} {
		c := &client{env: func(key string) string {
			if key == prompt.EnvVar {
				return tag
			}
			return ""
		}}
		if got := c.lang(); got != want {
			t.Errorf("%s=%q: lang = %q, want %q", prompt.EnvVar, tag, got, want)
		}
	}
}

func TestTheHandshakeCarriesTheInstructionsInTheClientsLanguage(t *testing.T) {
	t.Parallel()
	for _, lang := range prompt.Langs {
		got := mcpHandshake(nil, "test", lang, prompt.For(lang).MCPSubagentCards)["instructions"]
		if got != mcpInstructions(lang, prompt.For(lang).MCPSubagentCards) {
			t.Errorf("%s: handshake instructions differ from the catalog's", lang)
		}
	}
}

func TestTheClientReadsSpanishFromTheEnvironment(t *testing.T) {
	t.Parallel()
	c := &client{env: func(key string) string {
		if key == prompt.EnvVar {
			return "es"
		}
		return ""
	}}
	if got := c.lang(); got != prompt.Spanish {
		t.Errorf("%s=es: lang = %q, want %q", prompt.EnvVar, got, prompt.Spanish)
	}
}

func TestTheClientReadsJapaneseFromTheEnvironment(t *testing.T) {
	t.Parallel()
	c := &client{env: func(key string) string {
		if key == prompt.EnvVar {
			return "ja"
		}
		return ""
	}}
	if got := c.lang(); got != prompt.Japanese {
		t.Errorf("%s=ja: lang = %q, want %q", prompt.EnvVar, got, prompt.Japanese)
	}
}

func TestTheClientReadsKoreanFromTheEnvironment(t *testing.T) {
	t.Parallel()
	c := &client{env: func(key string) string {
		if key == prompt.EnvVar {
			return "ko"
		}
		return ""
	}}
	if got := c.lang(); got != prompt.Korean {
		t.Errorf("%s=ko: lang = %q, want %q", prompt.EnvVar, got, prompt.Korean)
	}
}

func TestTheClientReadsRussianFromTheEnvironment(t *testing.T) {
	t.Parallel()
	c := &client{env: func(key string) string {
		if key == prompt.EnvVar {
			return "ru"
		}
		return ""
	}}
	if got := c.lang(); got != prompt.Russian {
		t.Errorf("%s=ru: lang = %q, want %q", prompt.EnvVar, got, prompt.Russian)
	}
}

func must(text string, err error) string {
	if err != nil {
		return "%!" + err.Error()
	}
	return text
}
