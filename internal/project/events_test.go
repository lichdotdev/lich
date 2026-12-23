package project

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestGitHubEvents(t *testing.T) {
	t.Parallel()
	prs := `[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true}]`
	for _, c := range []struct {
		event, call, out string
		want             api.ForgeNews
	}{
		{api.EventPROpened, "pr list --state open --limit 30 --json " + prEventFields, prs,
			api.ForgeNews{Key: "7", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true}},
		{api.EventPRMerged, "pr list --state merged --limit 30 --json " + prEventFields, prs,
			api.ForgeNews{Key: "7", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true}},
		{api.EventReviewRequested, "pr list --state open --search review-requested:@me --limit 30 --json " + prEventFields + ",headRefOid",
			`[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true,"headRefOid":"abc"}]`,
			api.ForgeNews{Key: "7:abc", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true}},
		{api.EventRunFinished, "api repos/{owner}/{repo}/actions/runs?status=completed&per_page=30",
			`{"workflow_runs":[{"id":487,"run_attempt":2,"run_number":12,"display_title":"v1.2.0","name":"release","path":".github/workflows/release.yml",
			  "conclusion":"failure","head_branch":"v1.2.0","head_sha":"e3f1","html_url":"r487"}]}`,
			api.ForgeNews{Key: "487:2", Number: 12, Title: "v1.2.0", URL: "r487", Labels: []string{"release", "release.yml"}, Conclusion: "failure",
				HeadBranch: "v1.2.0", HeadSHA: "e3f1", Detail: "release failure"}},
		{api.EventIssueOpened, "issue list --state open --limit 30 --json number,title,url,author,labels",
			`[{"number":3,"title":"Crash","url":"u3","author":{"login":"bo"},"labels":[{"name":"p1"}]}]`,
			api.ForgeNews{Key: "3", Number: 3, Title: "Crash", URL: "u3", Author: "bo", Labels: []string{"p1"}}},
		{api.EventChecksFailed, "pr list --state open --limit 30 --json " + prEventFields + ",headRefOid,statusCheckRollup",
			`[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true,"headRefOid":"abc",
			  "statusCheckRollup":[{"name":"test","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"j1"},{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}]}]`,
			api.ForgeNews{Key: "7:abc:test", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true, Detail: "test j1"}},
		{api.EventPRComment, "pr list --state open --limit 30 --json " + prEventFields + ",comments",
			`[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true,"comments":[{"id":"c1","author":{"login":"bo"},"body":"why?\nmore","url":"cu"},
			  {"id":"c2","author":{"login":"me"},"body":"mine","viewerDidAuthor":true}]}]`,
			api.ForgeNews{Key: "7:c1", Number: 7, Title: "Add login", URL: "cu", Author: "bo", Base: "main", Labels: []string{"bug"}, Draft: true, Detail: "why?"}},
		{api.EventMyPRReviewed, "pr list --state open --author @me --limit 30 --json " + prEventFields + ",latestReviews",
			`[{"number":7,"title":"Add login","url":"u7","author":{"login":"me"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true,"latestReviews":[{"author":{"login":"bo"},"state":"CHANGES_REQUESTED","submittedAt":"t1"},
			  {"author":{"login":"cy"},"state":"COMMENTED","submittedAt":"t2"}]}]`,
			api.ForgeNews{Key: "7:bo:CHANGES_REQUESTED:t1", Number: 7, Title: "Add login", URL: "u7", Author: "bo", Base: "main", Labels: []string{"bug"}, Draft: true, Detail: "CHANGES_REQUESTED"}},
	} {
		gh := &fakeGH{out: []byte(c.out)}
		got, err := githubForge{s: withGH(gh)}.events("/w", c.event)
		if err != nil {
			t.Fatalf("%s: %v", c.event, err)
		}
		if call := strings.Join(gh.args, " "); call != c.call {
			t.Errorf("%s: gh %q, want %q", c.event, call, c.call)
		}
		if len(got) != 1 || !eventEqual(got[0], c.want) {
			t.Errorf("%s: events %+v, want [%+v]", c.event, got, c.want)
		}
	}
}

// glabFinishedPipelines is `glab ci list -F json` as glab 1.131 prints it:
// client-go's []PipelineInfo (gitlab.com/gitlab-org/api/client-go,
// pipelines.go), passed to PrintJSON by internal/commands/ci/list/list.go.
// Field for field that struct; the values are made up.
const glabFinishedPipelines = `[{"id":88,"iid":5,"project_id":278964,"status":"failed","source":"push","ref":"main",
  "sha":"a91957a858320c0e17f3a0eca7cfacbff50ea29a","name":"","web_url":"https://gitlab.com/group/proj/-/pipelines/88",
  "updated_at":"2026-12-11T11:32:35.169Z","created_at":"2026-12-11T11:28:34.085Z"}]`

func TestGitLabEvents(t *testing.T) {
	t.Parallel()
	mrs := `[{"iid":4,"title":"Fix","web_url":"w4","author":{"username":"ada"},"target_branch":"main","labels":["bug"],"draft":false,"sha":"abc"}]`
	glab := newFakeGLab().
		on("mr list --per-page 30 -F json", []byte(mrs)).
		on("mr list --per-page 30 -F json --merged", []byte(mrs)).
		on("mr list --per-page 30 -F json --reviewer=@me", []byte(mrs)).
		on("issue list --per-page 30 -F json", []byte(`[{"iid":9,"title":"Bug","web_url":"w9","author":{"username":"bo"},"labels":["p1"]}]`)).
		on("ci list --per-page 30 -F json --scope finished", []byte(glabFinishedPipelines))
	f := gitlabForge{run: glab.run}
	mr := api.ForgeNews{Key: "4", Number: 4, Title: "Fix", URL: "w4", Author: "ada", Base: "main", Labels: []string{"bug"}}
	reviewed := mr
	reviewed.Key = "4:abc"
	for event, want := range map[string]api.ForgeNews{
		api.EventPROpened: mr, api.EventPRMerged: mr, api.EventReviewRequested: reviewed,
		api.EventIssueOpened: {Key: "9", Number: 9, Title: "Bug", URL: "w9", Author: "bo", Labels: []string{"p1"}},
		api.EventRunFinished: {Key: "88:failed", Number: 5, Title: "main", URL: "https://gitlab.com/group/proj/-/pipelines/88", Conclusion: "failed",
			HeadBranch: "main", HeadSHA: "a91957a858320c0e17f3a0eca7cfacbff50ea29a", Detail: "failed"},
	} {
		got, err := f.events("/w", event)
		if err != nil || len(got) != 1 || !eventEqual(got[0], want) {
			t.Errorf("%s: %+v, %v; want [%+v]", event, got, err, want)
		}
	}
	for _, event := range []string{api.EventChecksFailed, api.EventPRComment, api.EventMyPRReviewed, "nope"} {
		if _, err := f.events("/w", event); err == nil {
			t.Errorf("%s: GitLab answered an event lich cannot read there", event)
		}
	}
}

func eventEqual(a, b api.ForgeNews) bool {
	return slices.Equal(a.Labels, b.Labels) && a.Key == b.Key && a.Number == b.Number && a.Title == b.Title &&
		a.URL == b.URL && a.Author == b.Author && a.Base == b.Base && a.Draft == b.Draft && a.Detail == b.Detail && a.Conclusion == b.Conclusion &&
		a.HeadBranch == b.HeadBranch && a.HeadSHA == b.HeadSHA
}

func TestFinishedRunsUnreadable(t *testing.T) {
	t.Parallel()
	for name, gh := range map[string]*fakeGH{"gh fails": {err: errTest}, "not json": {out: []byte(`not json`)}} {
		if _, err := (githubForge{s: withGH(gh)}).events("/w", api.EventRunFinished); err == nil {
			t.Errorf("gh: %s read as runs", name)
		}
	}
	glab := newFakeGLab().on("ci list --per-page 30 -F json --scope finished", []byte(`not json`))
	if _, err := (gitlabForge{run: glab.run}).events("/w", api.EventRunFinished); err == nil {
		t.Error("glab: not json read as pipelines")
	}
}

func TestDetailedNamesFailedJobsOfFailedRunsOnly(t *testing.T) {
	t.Parallel()
	jobs := `{"jobs":[{"name":"lint","conclusion":"success","steps":[{}]},{"name":"test","conclusion":"failure","steps":[{},{}]},
	  {"name":"mac","conclusion":"cancelled","steps":[]},{"name":"win","conclusion":"cancelled","steps":[{}]},
	  {"name":"brew","conclusion":"skipped","steps":[]},{"name":"aur","conclusion":"skipped"},{"name":"b","conclusion":"timed_out","steps":[{}]},
	  {"name":"c","conclusion":"failure","steps":[{}]},{"name":"d","conclusion":"failure","steps":[{}]},{"name":"e","conclusion":"failure","steps":[{}]},
	  {"name":"f","conclusion":"failure","steps":[{}]},{"name":"g","conclusion":"failure","steps":[{}]}]}`
	gh := &fakeGH{out: []byte(jobs)}
	news := []api.ForgeNews{
		runNews("1:1", 1, "ok", "r1", "success", "release"),
		runNews("2:3", 2, "bad", "r2", "failure", "release"),
	}
	got := withGH(gh).Detailed("/w", api.EventRunFinished, news)
	if gh.calls != 1 || strings.Join(gh.args, " ") != "run view 2 --attempt 3 --json jobs" {
		t.Fatalf("gh calls %d, last %q; want one jobs read, for the failed run", gh.calls, gh.args)
	}
	if got[0].Detail != "release success" {
		t.Errorf("success detail %q", got[0].Detail)
	}
	if want := "release failure (failure: test, c, d, e, f; cancelled: mac (0 steps), win; skipped: brew, aur; timed_out: b +1)"; got[1].Detail != want {
		t.Errorf("failure detail %q, want %q", got[1].Detail, want)
	}
	if news[1].Detail != "release failure" {
		t.Error("Detailed changed the caller's news")
	}
}

func TestDetailedLeavesOtherEventsAndUnreadableJobs(t *testing.T) {
	t.Parallel()
	gh := &fakeGH{err: errTest}
	failed := []api.ForgeNews{runNews("2:1", 2, "bad", "r2", "failure", "release")}
	if got := withGH(gh).Detailed("/w", api.EventRunFinished, failed); got[0].Detail != "release failure" {
		t.Errorf("unreadable jobs: detail %q, want the run without them", got[0].Detail)
	}
	if got := withGH(&fakeGH{out: []byte(`not json`)}).Detailed("/w", api.EventRunFinished, failed); got[0].Detail != "release failure" {
		t.Errorf("not json: detail %q", got[0].Detail)
	}
	gh = &fakeGH{}
	withGH(gh).Detailed("/w", api.EventChecksFailed, []api.ForgeNews{{Key: "7:abc:test", Conclusion: "failure"}})
	if gh.calls != 0 {
		t.Errorf("checks_failed read %d run's jobs", gh.calls)
	}
}

func TestGitLabFailedJobs(t *testing.T) {
	t.Parallel()
	glab := newFakeGLab().on("api projects/:id/pipelines/88/jobs?per_page=100",
		[]byte(`[{"name":"build","status":"success"},{"name":"test","status":"failed"},{"name":"mac","status":"canceled"},{"name":"flaky","status":"failed","allow_failure":true},{"name":"deploy","status":"skipped"}]`))
	got, err := gitlabForge{run: glab.run}.failedJobs("/w", "88:failed")
	if want := []failedJob{{"test", "failed"}, {"mac", "canceled"}, {"deploy", "skipped"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("failed jobs %v, %v; want %v, a job allowed to fail left out", got, err, want)
	}
	if _, err := (gitlabForge{run: newFakeGLab().on("api projects/:id/pipelines/9/jobs?per_page=100", []byte(`x`)).run}).failedJobs("/w", "9:failed"); err == nil {
		t.Error("not json read as jobs")
	}
}
