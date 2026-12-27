package commitmsg

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
)

func pullRequestService(t *testing.T, reply, template string, env ...string) (*Service, *fakePrinter) {
	t.Helper()
	p := &fakePrinter{t: t, log: t.TempDir() + "/log", env: append([]string{fakeReplyEnv + "=" + reply}, env...)}
	s := New(p, fakeStore{kinds: map[string]string{"s1": providers.Crush}}, func() prompt.Lang { return prompt.Lang("en") })
	s.SetBranchWork(func(string, string) (string, string, string, error) {
		return "- add a", "+a\n", template, nil
	})
	return s, p
}

func TestWritePullRequest(t *testing.T) {
	for _, kind := range slices.Sorted(maps.Keys(printArgs)) {
		s, p := pullRequestService(t, "```\n# \"Add a\"\n\nwhy `a`\n```", "## What")
		got, err := s.GitWritePullRequest(t.Context(), api.GitWritePullRequestOptions{Path: t.TempDir(), Base: "main", Kind: kind})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if got.Title != "Add a" || got.Body != "why `a`" || got.Read != 1 || got.Total != 1 {
			t.Errorf("%s: %+v", kind, got)
		}
		logged := p.logged()
		for _, want := range []string{"ARGS " + strings.Join(printArgs[kind], " "), "- add a", "+a", "## What"} {
			if !strings.Contains(logged, want) {
				t.Errorf("%s: the call lacks %q:\n%s", kind, want, logged)
			}
		}
	}
}

func TestWritePullRequestFailures(t *testing.T) {
	s, _ := pullRequestService(t, "x", "", fakeFailEnv+"=1")
	_, err := s.GitWritePullRequest(t.Context(), api.GitWritePullRequestOptions{Path: t.TempDir(), Kind: providers.Claude})
	if err == nil || !strings.Contains(err.Error(), "usage limit reached") {
		t.Errorf("a failed call: %v", err)
	}
	s, p := pullRequestService(t, "x", "")
	// A session of a provider with no print mode.
	_, err = s.GitWritePullRequest(t.Context(), api.GitWritePullRequestOptions{Path: t.TempDir(), SessionID: "s1"})
	if err == nil || p.logged() != "" {
		t.Errorf("err %v, called %q", err, p.logged())
	}
}

// The window hides the sparkle from the list in api.
func TestPrintProvidersAreTheOnesWithPrintArgs(t *testing.T) {
	want := slices.Sorted(slices.Values(api.PrintProviders))
	if got := slices.Sorted(maps.Keys(printArgs)); !slices.Equal(got, want) {
		t.Fatalf("printArgs %v, api.PrintProviders %v", got, want)
	}
}
