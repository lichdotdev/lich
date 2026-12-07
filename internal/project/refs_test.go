package project

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestReferenceStates(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, payload string
		pull          bool
		want          string
	}{
		{"open issue", `{"number":5,"state":"open"}`, false, api.RefOpen},
		{"issue closed as done", `{"number":5,"state":"closed","state_reason":"completed"}`, false, api.RefDone},
		{"issue closed as not planned", `{"number":5,"state":"closed","state_reason":"not_planned"}`, false, api.RefNotPlanned},
		{"open pull request", `{"number":5,"state":"open","pull_request":{"merged_at":null}}`, true, api.RefOpen},
		{"draft pull request", `{"number":5,"state":"open","draft":true,"pull_request":{"merged_at":null}}`, true, api.RefDraft},
		{"merged pull request", `{"number":5,"state":"closed","pull_request":{"merged_at":"2026-12-07T10:00:00Z"}}`, true, api.RefMerged},
		{"closed pull request", `{"number":5,"state":"closed","pull_request":{"merged_at":null}}`, true, api.RefClosed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gh := &fakeGH{out: []byte(tc.payload)}
			ref, err := withGH(gh).Reference(t.Context(), api.NumberOptions{Path: "/repo", Number: 5})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ref.State != tc.want || ref.Pull != tc.pull {
				t.Errorf("got state %q pull %v, want %q %v", ref.State, ref.Pull, tc.want, tc.pull)
			}
			if got := strings.Join(gh.args, " "); got != "api repos/{owner}/{repo}/issues/5" {
				t.Errorf("gh args = %q", got)
			}
		})
	}
}

func TestReferenceRefusesANonNumber(t *testing.T) {
	t.Parallel()
	gh := &fakeGH{}
	if _, err := withGH(gh).Reference(t.Context(), api.NumberOptions{Path: "/repo", Number: 0}); err == nil {
		t.Fatal("want an error for #0")
	}
	if gh.calls != 0 {
		t.Errorf("gh ran %d times for #0", gh.calls)
	}
}

func TestReferencesListGitHub(t *testing.T) {
	t.Parallel()
	gh := &fakeGH{out: []byte(`[{"number":9,"title":"t","state":"open","html_url":"u","user":{"login":"a"},"updated_at":"2026-12-07T10:00:00Z"},{"number":8,"state":"closed","pull_request":{"merged_at":"x"}}]`)}
	refs, err := withGH(gh).References(t.Context(), api.PathOptions{Path: "/repo"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []api.Ref{
		{Number: 9, Title: "t", State: api.RefOpen, URL: "u", Author: "a", UpdatedAt: "2026-12-07T10:00:00Z"},
		{Number: 8, Pull: true, State: api.RefMerged},
	}
	if len(refs) != len(want) || refs[0] != want[0] || refs[1] != want[1] {
		t.Errorf("refs = %+v, want %+v", refs, want)
	}
	if got := strings.Join(gh.args, " "); got != "api repos/{owner}/{repo}/issues?state=all&sort=updated&per_page=100" {
		t.Errorf("gh args = %q", got)
	}
}

func TestReferenceUnreadableAnswer(t *testing.T) {
	t.Parallel()
	if _, err := withGH(&fakeGH{out: []byte(`{`)}).Reference(t.Context(), api.NumberOptions{Path: "/repo", Number: 1}); err == nil {
		t.Error("want an error for a broken payload")
	}
	if _, err := withGH(&fakeGH{out: []byte(`{`)}).References(t.Context(), api.PathOptions{Path: "/repo"}); err == nil {
		t.Error("want an error for a broken list")
	}
}

func TestReferenceGitLab(t *testing.T) {
	t.Parallel()
	glab := newFakeGLab().
		on("issue view 12 -F json", []byte(`{"iid":12,"title":"t","state":"closed","web_url":"u","author":{"username":"a"}}`)).
		on("issue list --all --order updated_at --per-page 100 -F json", []byte(`[{"iid":13,"state":"opened"}]`))
	f := gitlabForge{run: glab.run}
	ref, err := f.ref("/w", 12)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (api.Ref{Number: 12, Title: "t", State: api.RefDone, URL: "u", Author: "a"}); ref != want {
		t.Errorf("ref = %+v, want %+v", ref, want)
	}
	refs, err := f.refs("/w")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(refs) != 1 || refs[0].Number != 13 || refs[0].State != api.RefOpen || refs[0].Pull {
		t.Errorf("refs = %+v", refs)
	}
	bad := gitlabForge{run: newFakeGLab().on("issue view 1 -F json", []byte(`{`)).run}
	if _, err := bad.ref("/w", 1); err == nil {
		t.Error("want an error for a broken payload")
	}
}
