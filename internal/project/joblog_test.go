package project

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

const jobPage = "https://github.com/o/r/actions/runs/1/job/11"

// jobAnswer and jobLogText are a failed job as GitHub's API serves it: steps
// told to the second, and a log that names none of them.
const (
	jobAnswer = `{"steps":[
  {"name":"Set up job","conclusion":"success","started_at":"2026-12-04T00:01:09Z","completed_at":"2026-12-04T00:01:11Z"},
  {"name":"Set up Go","conclusion":"success","started_at":"2026-12-04T00:01:11Z","completed_at":"2026-12-04T00:02:21Z"},
  {"name":"Backend tests","conclusion":"failure","started_at":"2026-12-04T00:02:21Z","completed_at":"2026-12-04T00:05:52Z"},
  {"name":"Publish","conclusion":"skipped","started_at":"2026-12-04T00:05:52Z","completed_at":"2026-12-04T00:05:52Z"},
  {"name":"Post Set up Go","conclusion":"success","started_at":"2026-12-04T00:05:52Z","completed_at":"2026-12-04T00:05:54Z"}]}`
	jobLogText = "\uFEFF2026-12-04T00:01:09.2489700Z Current runner version: '2.337.0'\n" +
		"2026-12-04T00:01:11.0100000Z Complete job name: test\n" +
		"2026-12-04T00:01:11.5698460Z ##[group]Run actions/setup-go@v7\n" +
		"2026-12-04T00:01:11.6000000Z ##[endgroup]\n" +
		"2026-12-04T00:02:21.0230480Z go env\n" +
		"2026-12-04T00:02:21.1510320Z ##[group]Run go test ./...\n" +
		"2026-12-04T00:02:30.0000000Z \x1b[31mFAIL\x1b[0m\tx\r\n" +
		"a line of its own, with no stamp\n" +
		"2026-12-04T00:05:52.6083170Z ##[error]Process completed with exit code 1.\n" +
		"2026-12-04T00:05:52.7704800Z Post job cleanup.\n"
)

func jobLogGH(log string, refuseFlag bool) ghRunner {
	return func(_ time.Duration, _, _ string, args ...string) ([]byte, error) {
		if slices.Contains(args, "--allow-escape-sequences") && refuseFlag {
			return nil, errors.New("unknown flag: --allow-escape-sequences")
		}
		switch args[len(args)-1] {
		case "repos/o/r/actions/jobs/11":
			return []byte(jobAnswer), nil
		case "repos/o/r/actions/jobs/11/logs":
			if log == "" {
				return nil, errors.New("HTTP 410")
			}
			return []byte(log), nil
		}
		return nil, errors.New("unexpected call")
	}
}

func TestJobLogHandsEachLineToItsStep(t *testing.T) {
	t.Parallel()
	want := []api.JobStep{
		{Name: "Set up job", State: checkPassed, Lines: []string{"Current runner version: '2.337.0'", "Complete job name: test"}},
		{Name: "Set up Go", State: checkPassed, Lines: []string{"##[group]Run actions/setup-go@v7", "go env"}},
		{Name: "Backend tests", State: checkFailed, Lines: []string{"##[group]Run go test ./...", "FAIL\tx",
			"a line of its own, with no stamp", "##[error]Process completed with exit code 1."}},
		{Name: "Post Set up Go", State: checkPassed, Lines: []string{"Post job cleanup."}},
	}
	for _, refuse := range []bool{false, true} {
		log, err := (&Service{runner: jobLogGH(jobLogText, refuse)}).JobLog(t.Context(), api.JobLogOptions{Path: t.TempDir(), URL: jobPage})
		if err != nil {
			t.Fatal(err)
		}
		if len(log.Steps) != len(want) {
			t.Fatalf("steps = %+v, want %d", log.Steps, len(want))
		}
		for i, w := range want {
			got := log.Steps[i]
			if got.Name != w.Name || got.State != w.State || !slices.Equal(got.Lines, w.Lines) {
				t.Errorf("step %d = %+v, want %+v", i, got, w)
			}
		}
		if s := log.Steps[2]; s.StartedAt != "2026-12-04T00:02:21Z" || s.CompletedAt != "2026-12-04T00:05:52Z" {
			t.Errorf("the failed step ran %s to %s", s.StartedAt, s.CompletedAt)
		}
	}
}

func TestJobLogFailures(t *testing.T) {
	t.Parallel()
	s := &Service{runner: jobLogGH("", false)}
	for _, page := range []string{"https://ci.example.com/7", "https://github.com/o/r/../x/actions/runs/1/job/11", ""} {
		if _, err := s.JobLog(t.Context(), api.JobLogOptions{Path: t.TempDir(), URL: page}); err == nil {
			t.Errorf("%q read a log", page)
		}
	}
	if _, err := s.JobLog(t.Context(), api.JobLogOptions{Path: t.TempDir(), URL: jobPage}); err == nil {
		t.Error("an expired log is not an error")
	}
	if steps := splitJobLog([]byte("one\ntwo\n"), nil); len(steps) != 1 || len(steps[0].Lines) != 2 {
		t.Errorf("a job with no steps = %+v, want its lines whole", steps)
	}
}

func TestGitLabJobLogIsTheWholeTrace(t *testing.T) {
	t.Parallel()
	var asked string
	g := gitlabForge{run: func(_ time.Duration, _ string, args ...string) ([]byte, error) {
		asked = args[len(args)-1]
		return fixture(t, "trace_failed.txt"), nil
	}}
	log, err := g.jobLog(".", "https://gitlab.com/group/sub/proj/-/jobs/42")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "projects/group%2Fsub%2Fproj/jobs/42/trace" {
		t.Errorf("asked for %q", asked)
	}
	text := strings.Join(log.Steps[0].Lines, "\n")
	if len(log.Steps) != 1 || !strings.Contains(text, "DONE 33 tests, 1 failure") || !strings.Contains(text, "Uploading artifacts") {
		t.Errorf("the trace is not whole:\n%s", text)
	}
	if strings.ContainsAny(text, "\x1b\r") || strings.Contains(text, "section_") {
		t.Errorf("the trace keeps markers or escapes:\n%q", text)
	}
	if _, err := g.jobLog(".", jobPage); err == nil {
		t.Error("a GitHub job read as a GitLab one")
	}
}

func TestOnlyAFinishedJobHasALog(t *testing.T) {
	t.Parallel()
	items := toCheckItems([]checkItem{
		{Name: "failed", Status: "COMPLETED", Conclusion: "FAILURE", DetailsURL: jobPage},
		{Name: "running", Status: "IN_PROGRESS", DetailsURL: jobPage},
		{Name: "skipped", Status: "COMPLETED", Conclusion: "SKIPPED", DetailsURL: jobPage},
		{Context: "ci/legacy", State: "ERROR", TargetURL: "https://ci.example.com/7"},
	})
	for _, it := range items {
		if it.HasLog != (it.Name == "failed") {
			t.Errorf("%s: HasLog = %v", it.Name, it.HasLog)
		}
	}
	_, jobs := jobChecks([]glabJob{
		{Name: "done", Status: "success", StartedAt: "2026-12-04T00:00:00Z", WebURL: "https://gitlab.com/g/p/-/jobs/1"},
		{Name: "never ran", Status: "skipped", WebURL: "https://gitlab.com/g/p/-/jobs/2"},
		{Name: "running", Status: "running", StartedAt: "2026-12-04T00:00:00Z", WebURL: "https://gitlab.com/g/p/-/jobs/3"},
	})
	for _, it := range jobs {
		if it.HasLog != (it.Name == "done") {
			t.Errorf("GitLab %s: HasLog = %v", it.Name, it.HasLog)
		}
	}
}
