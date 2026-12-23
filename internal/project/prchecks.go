package project

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/lichdotdev/lich/api"
)

// gh reports a pull request's CI as a mixed array of two unrelated shapes. This
// file is the whole translation from that array into the two things the screen
// wants — a header count and a ranked list — and nothing else in the package
// needs to know either shape exists.

type ChecksRollup = api.ChecksRollup

type CheckItem = api.CheckItem

// checkItem is one statusCheckRollup entry. gh emits two shapes: a CheckRun
// (Actions/apps) carries name/status/conclusion/detailsUrl; a StatusContext
// (legacy commit statuses) carries context/state/targetUrl. checkState reads
// whichever is populated, and toCheckItems flattens the pair.
type checkItem struct {
	Status     string `json:"status"`     // CheckRun: QUEUED|IN_PROGRESS|COMPLETED|…
	Conclusion string `json:"conclusion"` // CheckRun: SUCCESS|FAILURE|NEUTRAL|SKIPPED|…
	State      string `json:"state"`      // StatusContext: SUCCESS|FAILURE|PENDING|ERROR

	Name         string `json:"name"`    // CheckRun
	Context      string `json:"context"` // StatusContext
	WorkflowName string `json:"workflowName"`
	Description  string `json:"description"` // StatusContext
	DetailsURL   string `json:"detailsUrl"`  // CheckRun
	TargetURL    string `json:"targetUrl"`   // StatusContext
	StartedAt    string `json:"startedAt"`
	CompletedAt  string `json:"completedAt"`
}

// The verdict of one check, shared by the rollup counts and the Checks tab.
const (
	checkPassed  = "passed"
	checkFailed  = "failed"
	checkPending = "pending"
)

// checkState reads gh's mixed CheckRun/StatusContext shapes into one verdict. A
// CheckRun is pending until its status is COMPLETED, then passes unless the
// conclusion is a failure; a StatusContext maps its state directly. Anything
// unrecognised is pending, so an in-flight check never reads as passed.
func checkState(it checkItem) string {
	switch {
	case it.Status != "" && it.Status != "COMPLETED":
		return checkPending
	case it.Conclusion != "":
		if isFailureConclusion(it.Conclusion) {
			return checkFailed
		}
		return checkPassed
	case it.State == "SUCCESS":
		return checkPassed
	case it.State == "FAILURE" || it.State == "ERROR":
		return checkFailed
	default:
		return checkPending
	}
}

func isFailureConclusion(c string) bool {
	switch c {
	case "FAILURE", "TIMED_OUT", "CANCELLED", "ACTION_REQUIRED", "STARTUP_FAILURE", "STALE":
		return true
	}
	return false
}

// reduceChecks collapses the rollup into the counts the header shows.
func reduceChecks(items []checkItem) ChecksRollup {
	r := ChecksRollup{Total: len(items)}
	for _, it := range items {
		switch checkState(it) {
		case checkPassed:
			r.Passed++
		case checkFailed:
			r.Failed++
		default:
			r.Pending++
		}
	}
	return r
}

// checkOrder ranks the states for the Checks tab: what broke first, what is
// still running next, what already passed last.
var checkOrder = map[string]int{checkFailed: 0, checkPending: 1, checkPassed: 2}

// toCheckItems flattens the rollup into the list the Checks tab renders, worst
// state first and otherwise in gh's own order. Returns nil for no checks, so the
// tab can tell "none reported" from a list.
func toCheckItems(items []checkItem) []CheckItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]CheckItem, 0, len(items))
	for _, it := range items {
		state, page := checkState(it), firstNonEmpty(it.DetailsURL, it.TargetURL)
		out = append(out, CheckItem{
			Name:        firstNonEmpty(it.Name, it.Context),
			State:       state,
			Description: firstNonEmpty(it.WorkflowName, it.Description),
			URL:         page,
			StartedAt:   it.StartedAt,
			CompletedAt: it.CompletedAt,
			HasLog:      state != checkPending && it.Conclusion != "SKIPPED" && githubJobPage.MatchString(page),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return checkOrder[out[i].State] < checkOrder[out[j].State]
	})
	return out
}

// requiredChecksQuery asks GitHub which of the head commit's checks gate this
// pull request's merge. gh's `pr view --json statusCheckRollup` does not carry
// isRequired, which takes the pull request as an argument. The aliases fold a
// StatusContext into a CheckRun's field names.
// ponytail: first 100 checks only; a check past that never reads Required.
// The author's picture rides along, exact for bots and enterprise instances.
const requiredChecksQuery = `query($owner:String!,$repo:String!,$number:Int!){
  repository(owner:$owner,name:$repo){
    pullRequest(number:$number){
      author{avatarUrl(size:96)}
      commits(last:1){nodes{commit{statusCheckRollup{contexts(first:100){nodes{
        ... on CheckRun{name detailsUrl isRequired(pullRequestNumber:$number)}
        ... on StatusContext{name:context detailsUrl:targetUrl isRequired(pullRequestNumber:$number)}
      }}}}}}
    }
  }
}`

// readRequiredChecks flags the checks that gate the merge of d, and takes the
// author's picture from the same answer. Checks are matched by name and URL: a
// name alone repeats across workflows ("test" in two of them), and the URL
// names the run.
func (s *Service) readRequiredChecks(path string, d *PRDetail) error {
	out, err := s.gh(prReadTimeout, path, "api", "graphql",
		"-F", "owner={owner}", "-F", "repo={repo}",
		"-F", fmt.Sprintf("number=%d", d.Number),
		"-f", "query="+requiredChecksQuery)
	if err != nil {
		return err
	}
	required, avatar, err := parseRequiredChecks(out)
	if err != nil {
		return err
	}
	for i := range d.CheckRuns {
		d.CheckRuns[i].Required = required[checkKey(d.CheckRuns[i].Name, d.CheckRuns[i].URL)]
	}
	d.Avatar = firstNonEmpty(avatar, d.Avatar)
	return nil
}

func checkKey(name, url string) string { return name + "\n" + url }

func parseRequiredChecks(out []byte) (map[string]bool, string, error) {
	var payload struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					Author  ghActor `json:"author"`
					Commits struct {
						Nodes []struct {
							Commit struct {
								StatusCheckRollup *struct {
									Contexts struct {
										Nodes []struct {
											Name       string `json:"name"`
											DetailsURL string `json:"detailsUrl"`
											IsRequired bool   `json:"isRequired"`
										} `json:"nodes"`
									} `json:"contexts"`
								} `json:"statusCheckRollup"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"commits"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, "", errUnreadableAnswer(err)
	}
	required := map[string]bool{}
	for _, c := range payload.Data.Repository.PullRequest.Commits.Nodes {
		if c.Commit.StatusCheckRollup == nil {
			continue
		}
		for _, n := range c.Commit.StatusCheckRollup.Contexts.Nodes {
			if n.IsRequired {
				required[checkKey(n.Name, n.DetailsURL)] = true
			}
		}
	}
	return required, payload.Data.Repository.PullRequest.Author.AvatarURL, nil
}
