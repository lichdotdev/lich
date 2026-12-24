package project

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
)

const (
	checksRunning = `[{"status":"IN_PROGRESS"},{"status":"COMPLETED","conclusion":"SUCCESS"}]`
	checksFailed  = `[{"status":"COMPLETED","conclusion":"FAILURE"},{"status":"IN_PROGRESS"}]`
	checksPassed  = `[{"status":"COMPLETED","conclusion":"SUCCESS"},{"state":"SUCCESS"}]`
)

func badge(state, rollup string) string {
	return `{"number":42,"url":"u","title":"t","state":"` + state + `","statusCheckRollup":` + rollup + `}`
}

// The badge's read carries the head commit's CI on the same gh call, and a pull
// request with none reports zeroes, never a pass.
func TestBranchPullRequestCarriesItsChecks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		out  string
		want ChecksRollup
	}{
		"running": {badge("OPEN", checksRunning), ChecksRollup{Passed: 1, Pending: 1, Total: 2}},
		"failed":  {badge("OPEN", checksFailed), ChecksRollup{Failed: 1, Pending: 1, Total: 2}},
		"passed":  {badge("OPEN", checksPassed), ChecksRollup{Passed: 2, Total: 2}},
		"none":    {badge("OPEN", `[]`), ChecksRollup{}},
		"absent":  {featOpen, ChecksRollup{}},
		"merged":  {badge("MERGED", checksPassed), ChecksRollup{Passed: 2, Total: 2}},
	} {
		gh := &fakeGH{out: []byte(tc.out)}
		pr, err := withGH(gh).BranchPullRequest("/repo")
		if err != nil || pr == nil {
			t.Fatalf("%s: BranchPullRequest = %+v, %v", name, pr, err)
		}
		if pr.Checks != tc.want {
			t.Errorf("%s: checks = %+v, want %+v", name, pr.Checks, tc.want)
		}
		if gh.calls != 1 {
			t.Errorf("%s: %d gh calls, want 1", name, gh.calls)
		}
	}
}

// A token that cannot read check runs fails the whole read: the badge is read
// again without them, so it does not vanish.
func TestBranchPullRequestKeepsItsBadgeWithoutChecks(t *testing.T) {
	t.Parallel()
	refused := ghFailure(nil, "GraphQL: Resource not accessible by personal access token (statusCheckRollup)", errTest, nil)
	gh := &fakeGH{outs: [][]byte{nil, []byte(featOpen)}, errs: []error{refused, nil}}
	pr, err := withGH(gh).BranchPullRequest("/repo")
	if err != nil || pr == nil || pr.Number != 42 || pr.Checks != (ChecksRollup{}) {
		t.Fatalf("BranchPullRequest = %+v, %v, want #42 without checks", pr, err)
	}
	if want := []string{"pr", "view", "--json", prBadgeFields}; len(gh.history) != 2 || !slices.Equal(gh.history[1], want) {
		t.Errorf("calls = %v, want a second one with %v", gh.history, want)
	}
}

// CI that ends with nothing else changed is still a read the windows hear.
func TestAChangeOfChecksAloneReachesTheWindows(t *testing.T) {
	t.Parallel()
	forge := &forgePRs{out: map[string]string{"/repo": badge("OPEN", checksRunning)}, reads: map[string]int{}}
	w := newWatching(forge)
	w.readBranchPR("/repo")
	forge.set("/repo", badge("OPEN", checksFailed))
	w.readBranchPR("/repo")
	if len(w.events) != 2 || w.events[1].PR.Checks.Failed != 1 {
		t.Errorf("events = %+v, want the second read's failed check", w.events)
	}
}

// A linked pull request's reread is compared with the last one, checks included.
func TestAChangeOfChecksAloneRewritesALinkedPullRequest(t *testing.T) {
	t.Parallel()
	gh := &fakeGH{out: []byte(badge("OPEN", checksRunning))}
	s, links, emitted := linking(gh)
	s.SetSessionCheckout(func(string) string { return "/repo" })
	_ = links.SaveSessionPullRequest(api.SessionPullRequest{Session: "s1", URL: "https://github.com/o/r/pull/42", Linked: true,
		PR: &PullRequest{Number: 42, URL: "u", Title: "t", State: prOpen, Checks: ChecksRollup{Pending: 2, Total: 2}}})
	s.refreshLinkedPRs()
	got, _ := links.SessionPullRequests()
	if *emitted != 1 || got[0].PR.Checks != (ChecksRollup{Passed: 1, Pending: 1, Total: 2}) {
		t.Errorf("emitted %d, checks %+v, want the new read announced", *emitted, got[0].PR.Checks)
	}
}

// GitLab's listed merge request carries no pipeline: the badge asks nothing
// more, and reports no checks.
func TestGitLabBadgeCarriesNoChecks(t *testing.T) {
	t.Parallel()
	repo, _ := repoWithRemote(t, "origin", "https://gitlab.com/gitlab-org/cli.git")
	g := newFakeGLab().on(branchList, listRows(t, []int{4514}, map[int]map[string]any{4514: {"head_pipeline": map[string]any{"id": 1, "status": "failed"}}}))
	pr, err := (&Service{glab: g.run}).BranchPullRequest(repo)
	if err != nil || pr == nil || pr.Checks != (ChecksRollup{}) {
		t.Fatalf("BranchPullRequest = %+v, %v, want one without checks", pr, err)
	}
	if len(g.calls) != 1 {
		t.Errorf("glab calls = %v, want the list alone", g.calls)
	}
}
