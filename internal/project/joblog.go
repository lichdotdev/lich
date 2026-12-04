package project

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
)

var (
	// githubJobPage and gitlabJobPage take the repository and the job from a
	// check's URL. Only these characters reach the endpoint built from them.
	githubJobPage = regexp.MustCompile(`^https://[^/]+/([\w.-]+/[\w.-]+)/actions/runs/\d+/job/(\d+)`)
	gitlabJobPage = regexp.MustCompile(`^https?://[^/]+/([\w./-]+)/-/jobs/(\d+)`)
)

// stepOpeners are what the runner's first line of a step reads: a step of the
// workflow, an action's cleanup, and the job's own end.
var stepOpeners = []string{stepMarker, "Post job cleanup.", "Cleaning up orphan processes"}

// JobLog reads the whole log of one finished job, the check at opts.URL.
func (s *Service) JobLog(_ context.Context, opts api.JobLogOptions) (api.JobLog, error) {
	return s.forgeOf(opts.Path).jobLog(opts.Path, opts.URL)
}

type githubJobStep struct {
	Name        string    `json:"name"`
	Conclusion  string    `json:"conclusion"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
}

func (g githubForge) jobLog(path, page string) (api.JobLog, error) {
	m := githubJobPage.FindStringSubmatch(page)
	if m == nil {
		return api.JobLog{}, fmt.Errorf("%q is not a GitHub Actions job", page)
	}
	endpoint := "repos/" + m[1] + "/actions/jobs/" + m[2]
	out, err := g.s.gh(prReadTimeout, path, "api", endpoint)
	if err != nil {
		return api.JobLog{}, err
	}
	var job struct {
		Steps []githubJobStep `json:"steps"`
	}
	if err := json.Unmarshal(out, &job); err != nil {
		return api.JobLog{}, errUnreadableAnswer(err)
	}
	raw, err := g.rawJobLog(path, endpoint+"/logs")
	if err != nil {
		return api.JobLog{}, err
	}
	return api.JobLog{Steps: splitJobLog(raw, job.Steps)}, nil
}

// rawJobLog downloads a job's log from the API, which serves it as soon as the
// job ends, where `gh run view --log` waits for its whole run. gh 2.102 refuses
// a response holding terminal escapes unless told to let it through, and an
// older gh does not know that flag; the escapes are dropped in splitJobLog.
func (g githubForge) rawJobLog(path, endpoint string) ([]byte, error) {
	out, err := g.s.gh(checkLogTimeout, path, "api", "--allow-escape-sequences", endpoint)
	if err != nil && strings.Contains(err.Error(), "unknown flag") {
		return g.s.gh(checkLogTimeout, path, "api", endpoint)
	}
	return out, err
}

// splitJobLog hands each line of a job's log to the step that wrote it. The log
// names no step, and a step's start is told to the second, so a line opens the
// next step when it is later than that second, or in it and reads as an opening.
func splitJobLog(raw []byte, steps []githubJobStep) []api.JobStep {
	var out []api.JobStep
	var starts []time.Time
	for _, st := range steps {
		if st.Conclusion == "skipped" {
			continue
		}
		out = append(out, api.JobStep{Name: st.Name, State: stepState(st.Conclusion),
			StartedAt: st.StartedAt.Format(time.RFC3339), CompletedAt: st.CompletedAt.Format(time.RFC3339)})
		starts = append(starts, st.StartedAt)
	}
	if len(out) == 0 {
		out, starts = []api.JobStep{{}}, []time.Time{{}}
	}
	at := 0
	for line := range strings.SplitSeq(strings.TrimRight(string(raw), "\n"), "\n") {
		stamp, text := splitStamp(line)
		for at+1 < len(out) && opensStep(stamp, text, starts[at+1]) {
			at++
		}
		if text != "##[endgroup]" {
			out[at].Lines = append(out[at].Lines, text)
		}
	}
	return out
}

func opensStep(stamp time.Time, text string, start time.Time) bool {
	if stamp.IsZero() {
		return false
	}
	second := stamp.Truncate(time.Second)
	if second.After(start) {
		return true
	}
	if second.Before(start) {
		return false
	}
	for _, opener := range stepOpeners {
		if strings.HasPrefix(text, opener) {
			return true
		}
	}
	return false
}

// splitStamp reads a raw log line into its time, zero for a line that carries
// none, and its text.
func splitStamp(line string) (time.Time, string) {
	line = strings.TrimPrefix(line, "\uFEFF")
	stamp, text, _ := strings.Cut(line, " ")
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSuffix(stamp, "\r"))
	if err != nil {
		return time.Time{}, printed(line)
	}
	return at, printed(text)
}

// printed is a line as a terminal leaves it: no escapes, and of a line a
// progress bar redrew over itself, the last drawing.
func printed(line string) string {
	line = strings.TrimRight(terminalCode.ReplaceAllString(line, ""), "\r")
	return line[strings.LastIndexByte(line, '\r')+1:]
}

func stepState(conclusion string) string {
	if isFailureConclusion(strings.ToUpper(conclusion)) {
		return checkFailed
	}
	return checkPassed
}

// jobLog is the job's trace with no steps: GitLab tells a job's sections apart
// only by the runner's own names for them.
func (g gitlabForge) jobLog(path, page string) (api.JobLog, error) {
	m := gitlabJobPage.FindStringSubmatch(page)
	if m == nil {
		return api.JobLog{}, fmt.Errorf("%q is not a GitLab job", page)
	}
	raw, err := g.run(checkLogTimeout, path, "api", "projects/"+url.PathEscape(m[1])+"/jobs/"+m[2]+"/trace")
	if err != nil {
		return api.JobLog{}, err
	}
	step := api.JobStep{}
	for line := range strings.SplitSeq(strings.TrimRight(string(raw), "\n"), "\n") {
		text, marked := traceLine(line)
		if text != "" || !marked {
			step.Lines = append(step.Lines, printed(text))
		}
	}
	return api.JobLog{Steps: []api.JobStep{step}}, nil
}
