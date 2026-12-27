package project

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// eventListLimit is how many of the newest pull requests or issues one look
// at the forge reads: an event routine looks every few minutes, so more than
// this many new ones in between is not a case worth a second page.
const eventListLimit = 30

// prEventFields is what a pull request event reads off gh's list.
const prEventFields = "number,title,url,author,baseRefName,labels,isDraft"

// finishedRunsPath is GitHub's list of finished runs, read through gh api
// because gh run list carries no workflow file, the name a filter matches.
const finishedRunsPath = "repos/{owner}/{repo}/actions/runs?status=completed&per_page="

// Events lists what an event routine looks at on path's forge, newest first;
// which of it is new is the routine's to tell.
func (s *Service) Events(path, event string) ([]api.ForgeNews, error) {
	return s.forgeOf(path).events(path, event)
}

// failedJobsShown caps the jobs one run's line names; the rest are counted.
const failedJobsShown = 10

// runSucceeded is a run's conclusion when it passed, and jobSkipped a job's
// that never ran, on both forges.
const (
	runSucceeded = "success"
	jobSkipped   = "skipped"
)

// Detailed adds what a look leaves out to the news a routine is about to wake
// its bot on: a run that did not succeed names its jobs that did not either. One call per
// such run, and only for news that wakes a bot; a run whose jobs cannot be
// read wakes it without them.
func (s *Service) Detailed(path, event string, news []api.ForgeNews) []api.ForgeNews {
	if event != api.EventRunFinished {
		return news
	}
	f := s.forgeOf(path)
	out := slices.Clone(news)
	for i, n := range out {
		if n.Conclusion == "" || n.Conclusion == runSucceeded {
			continue
		}
		jobs, err := f.failedJobs(path, n.Key)
		if err != nil {
			slog.Warn("project: read a finished run's failed jobs", "run", n.URL, "err", err)
			continue
		}
		out[i].Detail += failedJobsLine(jobs)
	}
	return out
}

// failedJob is a job that did not succeed, skipped ones included, with the
// conclusion it ended on.
type failedJob struct{ name, conclusion string }

// failedJobsLine names the first failedJobsShown jobs grouped by conclusion,
// in the order they come, and counts the rest.
func failedJobsLine(jobs []failedJob) string {
	if len(jobs) == 0 {
		return ""
	}
	var order []string
	names := map[string][]string{}
	for _, j := range jobs[:min(len(jobs), failedJobsShown)] {
		if _, ok := names[j.conclusion]; !ok {
			order = append(order, j.conclusion)
		}
		names[j.conclusion] = append(names[j.conclusion], j.name)
	}
	groups := make([]string, 0, len(order))
	for _, c := range order {
		groups = append(groups, c+": "+strings.Join(names[c], ", "))
	}
	line := strings.Join(groups, "; ")
	if extra := len(jobs) - failedJobsShown; extra > 0 {
		line += fmt.Sprintf(" +%d", extra)
	}
	return " (" + line + ")"
}

// EventSupported refuses an event path's forge cannot be asked for.
func (s *Service) EventSupported(path, event string) error {
	if s.forgeOf(path).kind() == api.ForgeGitLab && !gitlabEvents[event] {
		return fmt.Errorf("GitLab has no %q event in lich: only new merge requests, merged ones, review requests, new issues and finished pipelines", event)
	}
	return nil
}

type ghLogin struct {
	Login string `json:"login"`
}

type ghLabel struct {
	Name string `json:"name"`
}

type ghEventItem struct {
	Number      int         `json:"number"`
	Title       string      `json:"title"`
	URL         string      `json:"url"`
	Author      ghLogin     `json:"author"`
	BaseRefName string      `json:"baseRefName"`
	Labels      []ghLabel   `json:"labels"`
	IsDraft     bool        `json:"isDraft"`
	HeadRefOid  string      `json:"headRefOid"`
	Checks      []checkItem `json:"statusCheckRollup"`
	Comments    []struct {
		ID     string  `json:"id"`
		Author ghLogin `json:"author"`
		Body   string  `json:"body"`
		URL    string  `json:"url"`
		Mine   bool    `json:"viewerDidAuthor"`
	} `json:"comments"`
	Reviews []struct {
		Author      ghLogin `json:"author"`
		State       string  `json:"state"`
		SubmittedAt string  `json:"submittedAt"`
	} `json:"latestReviews"`
}

func (it ghEventItem) event() api.ForgeNews {
	labels := make([]string, 0, len(it.Labels))
	for _, l := range it.Labels {
		labels = append(labels, l.Name)
	}
	return api.ForgeNews{Key: strconv.Itoa(it.Number), Number: it.Number, Title: it.Title, URL: it.URL,
		Author: it.Author.Login, Base: it.BaseRefName, Labels: labels, Draft: it.IsDraft}
}

func (g githubForge) events(path, event string) ([]api.ForgeNews, error) {
	limit := []string{"--limit", strconv.Itoa(eventListLimit), "--json"}
	switch event {
	case api.EventPROpened:
		return g.eventList(path, ghEventItem.whole, append([]string{"pr", "list", "--state", "open"}, append(limit, prEventFields)...)...)
	case api.EventPRMerged:
		return g.eventList(path, ghEventItem.whole, append([]string{"pr", "list", "--state", "merged"}, append(limit, prEventFields)...)...)
	case api.EventReviewRequested:
		return g.eventList(path, ghEventItem.atHead, append([]string{"pr", "list", "--state", "open", "--search", "review-requested:@me"}, append(limit, prEventFields+",headRefOid")...)...)
	case api.EventIssueOpened:
		return g.eventList(path, ghEventItem.whole, append([]string{"issue", "list", "--state", "open"}, append(limit, "number,title,url,author,labels")...)...)
	case api.EventChecksFailed:
		return g.eventList(path, ghEventItem.failedChecks, append([]string{"pr", "list", "--state", "open"}, append(limit, prEventFields+",headRefOid,statusCheckRollup")...)...)
	case api.EventPRComment:
		return g.eventList(path, ghEventItem.comments, append([]string{"pr", "list", "--state", "open"}, append(limit, prEventFields+",comments")...)...)
	case api.EventMyPRReviewed:
		return g.eventList(path, ghEventItem.reviews, append([]string{"pr", "list", "--state", "open", "--author", "@me"}, append(limit, prEventFields+",latestReviews")...)...)
	case api.EventRunFinished:
		return g.finishedRuns(path)
	}
	return nil, fmt.Errorf("unknown routine event %q", event)
}

// eventList runs one gh list and reads each item into the events it holds.
func (g githubForge) eventList(path string, read func(ghEventItem) []api.ForgeNews, args ...string) ([]api.ForgeNews, error) {
	out, err := g.s.gh(prReadTimeout, path, args...)
	if err != nil {
		return nil, err
	}
	var items []ghEventItem
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, errUnreadableAnswer(err)
	}
	var events []api.ForgeNews
	for _, it := range items {
		events = append(events, read(it)...)
	}
	return events, nil
}

func (it ghEventItem) whole() []api.ForgeNews { return []api.ForgeNews{it.event()} }

// atHead is the pull request at its head: a push that asks for review again
// is a new event, the same head asked again is not.
func (it ghEventItem) atHead() []api.ForgeNews {
	e := it.event()
	e.Key = fmt.Sprintf("%d:%s", it.Number, it.HeadRefOid)
	return []api.ForgeNews{e}
}

type ghRun struct {
	ID         int64  `json:"id"`
	Attempt    int    `json:"run_attempt"`
	Number     int    `json:"run_number"`
	Title      string `json:"display_title"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
	HeadBranch string `json:"head_branch"`
	HeadSHA    string `json:"head_sha"`
	// Actor is who the run is for; a re-run names who asked for it apart
	// (triggering_actor), which says nothing of whose code it runs.
	Actor    ghLogin `json:"actor"`
	Repo     ghRepo  `json:"repository"`
	HeadRepo ghRepo  `json:"head_repository"`
}

// ghRepo is null, so empty, for a fork deleted since.
type ghRepo struct {
	FullName string  `json:"full_name"`
	Owner    ghLogin `json:"owner"`
}

// starter is the fork's owner for a run on a fork: its actor is whoever caused
// the run, a maintainer who labelled a stranger's pull request included.
func (r ghRun) starter() string {
	if r.fork() {
		return r.HeadRepo.Owner.Login
	}
	return r.Actor.Login
}

func (r ghRun) fork() bool { return r.HeadRepo.FullName != r.Repo.FullName }

// finishedRuns keys a run by its id and attempt, so a re-run that finishes
// is news again.
func (g githubForge) finishedRuns(path string) ([]api.ForgeNews, error) {
	out, err := g.s.gh(prReadTimeout, path, "api", finishedRunsPath+strconv.Itoa(eventListLimit))
	if err != nil {
		return nil, err
	}
	var page struct {
		Runs []ghRun `json:"workflow_runs"`
	}
	if err := json.Unmarshal(out, &page); err != nil {
		return nil, errUnreadableAnswer(err)
	}
	events := make([]api.ForgeNews, 0, len(page.Runs))
	for _, r := range page.Runs {
		n := runNews(fmt.Sprintf("%d:%d", r.ID, r.Attempt), r.Number, r.Title, r.URL, r.Conclusion,
			r.Name, r.Path[strings.LastIndex(r.Path, "/")+1:])
		n.HeadBranch, n.HeadSHA, n.Starter, n.Fork = r.HeadBranch, r.HeadSHA, r.starter(), r.fork()
		events = append(events, n)
	}
	return events, nil
}

// failedJobs reads the jobs of the run attempt key names ("id:attempt").
func (g githubForge) failedJobs(path, key string) ([]failedJob, error) {
	id, attempt, _ := strings.Cut(key, ":")
	out, err := g.s.gh(prReadTimeout, path, "run", "view", id, "--attempt", attempt, "--json", "jobs")
	if err != nil {
		return nil, err
	}
	var run struct {
		Jobs []struct {
			Name       string            `json:"name"`
			Conclusion string            `json:"conclusion"`
			Steps      []json.RawMessage `json:"steps"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(out, &run); err != nil {
		return nil, errUnreadableAnswer(err)
	}
	var failed []failedJob
	for _, j := range run.Jobs {
		if j.Conclusion == runSucceeded || j.Conclusion == "" {
			continue
		}
		name := j.Name
		// A job cancelled before a runner took it ran no step; one that failed did.
		if len(j.Steps) == 0 && j.Conclusion != jobSkipped {
			name += " (0 steps)"
		}
		failed = append(failed, failedJob{name, j.Conclusion})
	}
	return failed, nil
}

// runNews is a finished run; its labels are the names a filter matches it by,
// the workflow's name and, on GitHub, its file.
func runNews(key string, number int, title, url, conclusion string, workflows ...string) api.ForgeNews {
	detail := strings.TrimSpace(firstNonEmpty(workflows...) + " " + conclusion)
	labels := slices.DeleteFunc(workflows, func(w string) bool { return w == "" })
	return api.ForgeNews{Key: key, Number: number, Title: title, URL: url, Labels: labels, Conclusion: conclusion, Detail: detail}
}

// failedChecks is a check that failed on the pull request's head; a new push
// that fails the same check again is a new event.
func (it ghEventItem) failedChecks() []api.ForgeNews {
	var out []api.ForgeNews
	for _, c := range it.Checks {
		if checkState(c) != checkFailed {
			continue
		}
		name := firstNonEmpty(c.Name, c.Context)
		e := it.event()
		e.Key = fmt.Sprintf("%d:%s:%s", it.Number, it.HeadRefOid, name)
		e.Detail = strings.TrimSpace(name + " " + firstNonEmpty(c.DetailsURL, c.TargetURL))
		out = append(out, e)
	}
	return out
}

// comments leaves out the ones the account itself wrote: a bot answering on
// a pull request would otherwise wake on its own answer.
func (it ghEventItem) comments() []api.ForgeNews {
	var out []api.ForgeNews
	for _, c := range it.Comments {
		if c.Mine {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimSpace(c.Body), "\n")
		e := it.event()
		e.Key = fmt.Sprintf("%d:%s", it.Number, c.ID)
		e.URL, e.Author, e.Detail = firstNonEmpty(c.URL, it.URL), c.Author.Login, first
		out = append(out, e)
	}
	return out
}

// reviews are the verdicts on the account's own pull requests: an approval
// or a request for changes, not a bare comment.
func (it ghEventItem) reviews() []api.ForgeNews {
	var out []api.ForgeNews
	for _, r := range it.Reviews {
		if r.State != "APPROVED" && r.State != "CHANGES_REQUESTED" {
			continue
		}
		e := it.event()
		e.Key = fmt.Sprintf("%d:%s:%s:%s", it.Number, r.Author.Login, r.State, r.SubmittedAt)
		e.Author, e.Detail = r.Author.Login, r.State
		out = append(out, e)
	}
	return out
}

// gitlabEvents are the events glab answers from one list call. A failed
// pipeline, a comment and a review verdict each need a call per merge request
// (measured, glab 1.131), which is not a look every few minutes.
var gitlabEvents = map[string]bool{
	api.EventPROpened: true, api.EventPRMerged: true, api.EventReviewRequested: true, api.EventIssueOpened: true,
	api.EventRunFinished: true,
}

type glabEventItem struct {
	IID          int      `json:"iid"`
	Title        string   `json:"title"`
	URL          string   `json:"web_url"`
	Author       glabUser `json:"author"`
	TargetBranch string   `json:"target_branch"`
	Labels       []string `json:"labels"`
	Draft        bool     `json:"draft"`
	SHA          string   `json:"sha"`
}

// glabFinished is a pipeline as glab's ci list answers it; GitLab names a
// pipeline only when its config does, so the name is often "".
type glabFinished struct {
	ID     int64  `json:"id"`
	IID    int    `json:"iid"`
	Name   string `json:"name"`
	Ref    string `json:"ref"`
	SHA    string `json:"sha"`
	Status string `json:"status"`
	URL    string `json:"web_url"`
}

func (g gitlabForge) events(path, event string) ([]api.ForgeNews, error) {
	list := []string{"--per-page", strconv.Itoa(eventListLimit), "-F", "json"}
	var args []string
	switch event {
	case api.EventPROpened:
		args = append([]string{"mr", "list"}, list...)
	case api.EventPRMerged:
		args = append(append([]string{"mr", "list"}, list...), "--merged")
	case api.EventReviewRequested:
		args = append(append([]string{"mr", "list"}, list...), "--reviewer=@me")
	case api.EventIssueOpened:
		args = append([]string{"issue", "list"}, list...)
	case api.EventRunFinished:
		return g.finishedPipelines(path, append(append([]string{"ci", "list"}, list...), "--scope", "finished"))
	default:
		return nil, fmt.Errorf("GitLab has no %q event in lich", event)
	}
	out, err := g.run(prReadTimeout, path, args...)
	if err != nil {
		return nil, err
	}
	var items []glabEventItem
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, errUnreadableGitLab(err)
	}
	events := make([]api.ForgeNews, 0, len(items))
	for _, it := range items {
		key := strconv.Itoa(it.IID)
		if event == api.EventReviewRequested {
			key += ":" + it.SHA
		}
		events = append(events, api.ForgeNews{Key: key, Number: it.IID, Title: it.Title, URL: it.URL,
			Author: firstNonEmpty(it.Author.Username, it.Author.Name), Base: it.TargetBranch, Labels: it.Labels, Draft: it.Draft})
	}
	return events, nil
}

// failedJobs reads the jobs of the pipeline key names ("id:status") that
// failed and were not allowed to, or were skipped; the first 100 jobs, one
// page. GitLab lists no steps, so none is marked as having run none.
func (g gitlabForge) failedJobs(path, key string) ([]failedJob, error) {
	id, _, _ := strings.Cut(key, ":")
	out, err := g.run(prReadTimeout, path, "api", "projects/:id/pipelines/"+id+"/jobs?per_page=100")
	if err != nil {
		return nil, err
	}
	var jobs []glabJob
	if err := json.Unmarshal(out, &jobs); err != nil {
		return nil, errUnreadableGitLab(err)
	}
	var failed []failedJob
	for _, j := range jobs {
		if jobVerdict(j) == checkFailed || j.Status == jobSkipped {
			failed = append(failed, failedJob{j.Name, j.Status})
		}
	}
	return failed, nil
}

// finishedPipelines keys a pipeline by its id and status: a retry runs in the
// same pipeline, so only one that ends another way is news again.
func (g gitlabForge) finishedPipelines(path string, args []string) ([]api.ForgeNews, error) {
	out, err := g.run(prReadTimeout, path, args...)
	if err != nil {
		return nil, err
	}
	var pipelines []glabFinished
	if err := json.Unmarshal(out, &pipelines); err != nil {
		return nil, errUnreadableGitLab(err)
	}
	events := make([]api.ForgeNews, 0, len(pipelines))
	for _, p := range pipelines {
		n := runNews(fmt.Sprintf("%d:%s", p.ID, p.Status), p.IID, firstNonEmpty(p.Name, p.Ref), p.URL, p.Status, p.Name)
		n.HeadBranch, n.HeadSHA = p.Ref, p.SHA
		events = append(events, n)
	}
	return events, nil
}
