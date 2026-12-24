package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// pullsState is which pull requests the index lists.
type pullsState string

const (
	pullsOpen   pullsState = "open"
	pullsClosed pullsState = "closed"
	pullsMerged pullsState = "merged"
)

var pullsStates = []pullsState{pullsOpen, pullsClosed, pullsMerged}

// pullNeed is what an open pull request waits on, the one thing its row says;
// needNothing is one that can merge.
type pullNeed int

const (
	needNothing pullNeed = iota
	needFix
	needChanges
	needChecks
	needReviewer
	needReview
	needReady
	// What the forge's list says holds the merge, PRSummary.MergeState.
	needConflict
	needRebase
	needDiscussions
	needPipeline
	needUnblock
	needPipelineEnd
	needWait
)

// mergeNeeds is each MergeState's need. An unknown one is none: the row stays
// where its other facts put it, and rowNeed only takes its check away.
var mergeNeeds = map[string]pullNeed{
	api.MergeConflicting:     needConflict,
	api.MergeBehind:          needRebase,
	api.MergeDiscussions:     needDiscussions,
	api.MergeNeedsPipeline:   needPipeline,
	api.MergeBlocked:         needUnblock,
	api.MergePipelineRunning: needPipelineEnd,
	api.MergeWaiting:         needWait,
}

// needOf is pr's need, what blocks it soonest first. A draft needs to be
// marked ready whatever its checks say.
func needOf(pr backend.PRSummary) pullNeed {
	checks := verdictOf(pr.Checks)
	switch {
	case pr.IsDraft:
		return needReady
	case pr.MergeState == api.MergeConflicting:
		return needConflict
	case checks == verdictFailed:
		return needFix
	case waitsOnReviewer(pr):
		return needReviewer
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		return needChanges
	case checks == verdictPending:
		return needChecks
	case pr.ReviewDecision == "REVIEW_REQUIRED":
		return needReview
	}
	return mergeNeeds[pr.MergeState]
}

// pullsGroup is a section of the open index, in the order it lists them.
type pullsGroup int

const (
	groupReady pullsGroup = iota
	groupWork
	groupReview
	groupDrafts
)

func (n pullNeed) group() pullsGroup {
	switch n {
	case needNothing:
		return groupReady
	case needFix, needChanges, needConflict, needRebase, needDiscussions, needPipeline, needUnblock:
		return groupWork
	case needReady:
		return groupDrafts
	}
	return groupReview
}

func (g pullsGroup) label() string {
	switch g {
	case groupReady:
		return i18n.T("pulls.pullsList.group.ready")
	case groupWork:
		return i18n.T("pulls.pullsList.group.work")
	case groupReview:
		return i18n.T("pulls.pullsList.group.review")
	}
	return i18n.T("pulls.pullsList.group.drafts")
}

// indexItem is one line of the index: a pull request of its rows, or the
// heading of the count that follow it.
type indexItem struct {
	row   int
	group pullsGroup
	count int // 0 for a pull request
}

// indexItems is rows with a heading over each group; a state that is over has
// none.
func indexItems(rows []backend.PRSummary, state pullsState) []indexItem {
	var items []indexItem
	heading := -1
	for i, pr := range rows {
		if g := needOf(pr).group(); state == pullsOpen && (heading < 0 || items[heading].group != g) {
			heading = len(items)
			items = append(items, indexItem{group: g})
		}
		if heading >= 0 {
			items[heading].count++
		}
		items = append(items, indexItem{row: i})
	}
	return items
}

type checkVerdict int

const (
	verdictNone checkVerdict = iota
	verdictPassed
	verdictPending
	verdictFailed
)

func verdictOf(c backend.ChecksRollup) checkVerdict {
	switch {
	case c.Total == 0:
		return verdictNone
	case c.Failed > 0:
		return verdictFailed
	case c.Pending > 0:
		return verdictPending
	}
	return verdictPassed
}

// matchesText matches text against the number with or without its "#", the
// title, the author and the branch.
func matchesText(pr backend.PRSummary, text string) bool {
	needle := strings.ToLower(strings.TrimSpace(text))
	if needle == "" {
		return true
	}
	n := strconv.Itoa(pr.Number)
	for _, field := range []string{"#" + n, "!" + n, n, pr.Title, pr.Author, pr.HeadRefName} {
		if strings.Contains(strings.ToLower(field), needle) {
			return true
		}
	}
	return false
}

// filterPulls is the rows the text keeps in the index's order: by group while
// the pull requests are open, the newest update first.
func filterPulls(list []backend.PRSummary, state pullsState, text string) []backend.PRSummary {
	var rows []backend.PRSummary
	for _, pr := range list {
		if matchesText(pr, text) {
			rows = append(rows, pr)
		}
	}
	slices.SortStableFunc(rows, func(a, b backend.PRSummary) int {
		if state == pullsOpen {
			if c := cmp.Compare(needOf(a).group(), needOf(b).group()); c != 0 {
				return c
			}
		}
		return strings.Compare(b.UpdatedAt, a.UpdatedAt)
	})
	return rows
}

// shortAge is how long ago iso was in one unit, for a narrow column; "" for a
// timestamp gh did not give.
func shortAge(iso string, now time.Time) string {
	at, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return ""
	}
	hours := int(max(now.Sub(at), 0) / time.Hour)
	days := hours / agoHoursPerDay
	switch {
	case hours < agoHoursPerDay:
		return formatAge(max(now.Sub(at), time.Minute))
	case days < agoDaysPerWeek:
		return i18n.T("session.age.day", i18n.Args{"count": days})
	}
	return i18n.T("session.age.week", i18n.Args{"count": days / agoDaysPerWeek})
}

var everyMergeMethod = []string{"squash", "merge", "rebase"}

func mergeMethodLabel(method string) string {
	switch method {
	case "squash":
		return i18n.T("pulls.mergeMessageDialog.squashAndMerge")
	case "merge":
		return i18n.T("pulls.mergeMessageDialog.createMergeCommit")
	}
	return i18n.T("pulls.pullRequestView.rebaseAndMerge")
}

// allowedMergeMethods is what the base's rules name, all three
// when they name none.
func allowedMergeMethods(rules *backend.BranchRules) []string {
	var allowed []string
	for _, m := range everyMergeMethod {
		if rules != nil && slices.Contains(rules.AllowedMergeMethods, m) {
			allowed = append(allowed, m)
		}
	}
	if len(allowed) == 0 {
		return everyMergeMethod
	}
	return allowed
}

func conflictsWithBase(d backend.PRDetail) bool {
	return d.MergeStateStatus == "DIRTY" || d.Mergeable == "CONFLICTING"
}

// mergeBlockedReason is why the merge cannot go, "" when GitHub
// would take it (or a BLOCKED it gives no reason for, which only the merge
// attempt can explain).
func mergeBlockedReason(d backend.PRDetail, forge string) string {
	switch {
	case d.State == "MERGED":
		return i18n.T(forgeKey(forge, "pulls.mergeGate.merged", "pulls.mergeGate.mergedGitLab"))
	case d.State != "OPEN":
		return i18n.T(forgeKey(forge, "pulls.mergeGate.closed", "pulls.mergeGate.closedGitLab"))
	case d.IsDraft:
		return i18n.T(forgeKey(forge, "pulls.mergeGate.draft", "pulls.mergeGate.draftGitLab"))
	case conflictsWithBase(d):
		return i18n.T("pulls.mergeGate.conflicts", i18n.Args{"base": d.BaseRefName})
	case d.MergeStateStatus == "BEHIND":
		return i18n.T("pulls.mergeGate.behind")
	case d.MergeStateStatus != "BLOCKED":
		return ""
	case d.ReviewDecision == "CHANGES_REQUESTED":
		return i18n.T("pulls.mergeGate.changesRequested")
	case d.ReviewDecision == "REVIEW_REQUIRED":
		return i18n.T(forgeKey(forge, "pulls.mergeGate.reviewRequired", "pulls.mergeGate.reviewRequiredGitLab"))
	}
	return ""
}

// canAdminOverride says whether an administrator may merge past BLOCKED or
// BEHIND, never past a conflict.
func canAdminOverride(d backend.PRDetail, rules *backend.BranchRules) bool {
	if rules == nil || !rules.ViewerCanBypass || d.State != "OPEN" || d.IsDraft || d.Mergeable == "CONFLICTING" {
		return false
	}
	return d.MergeStateStatus == "BLOCKED" || d.MergeStateStatus == "BEHIND"
}

// patternClause is "<target> must <verb> <pattern>" in the interface
// language. An operator this build has never seen reads as a match, the
// pattern beside it still saying what is asked.
func patternClause(p backend.CommitPattern) string {
	args := i18n.Args{"target": patternTarget(p.Target), "pattern": strconv.Quote(p.Pattern)}
	switch {
	case p.Operator == "starts_with" && p.Negate:
		return i18n.T("pulls.mergeGate.pattern.notStartWith", args)
	case p.Operator == "starts_with":
		return i18n.T("pulls.mergeGate.pattern.startWith", args)
	case p.Operator == "ends_with" && p.Negate:
		return i18n.T("pulls.mergeGate.pattern.notEndWith", args)
	case p.Operator == "ends_with":
		return i18n.T("pulls.mergeGate.pattern.endWith", args)
	case p.Operator == "contains" && p.Negate:
		return i18n.T("pulls.mergeGate.pattern.notContain", args)
	case p.Operator == "contains":
		return i18n.T("pulls.mergeGate.pattern.contain", args)
	case p.Negate:
		return i18n.T("pulls.mergeGate.pattern.notMatch", args)
	}
	return i18n.T("pulls.mergeGate.pattern.match", args)
}

// patternTarget is the word the backend names a commit field by
// (internal/project.commitPatternTargets), one it does not know left as is.
func patternTarget(target string) string {
	switch target {
	case "message":
		return i18n.T("pulls.mergeGate.target.message")
	case "author email":
		return i18n.T("pulls.mergeGate.target.authorEmail")
	case "committer email":
		return i18n.T("pulls.mergeGate.target.committerEmail")
	}
	return target
}

// mergeRuleNote is, on BLOCKED, the commit patterns the base's
// rules hold every commit to, the one rule nothing else on the PR shows.
func mergeRuleNote(d backend.PRDetail, rules *backend.BranchRules) string {
	if d.MergeStateStatus != "BLOCKED" || rules == nil || len(rules.CommitPatterns) == 0 {
		return ""
	}
	clauses := make([]string, len(rules.CommitPatterns))
	for i, p := range rules.CommitPatterns {
		clauses[i] = patternClause(p)
	}
	return i18n.T("pulls.mergeGate.ruleNote", i18n.Args{"base": d.BaseRefName, "clauses": strings.Join(clauses, "; ")})
}

// mergeHint is what the Merge button's tooltip says: the block, else the rule
// note, else the red checks GitHub would merge over.
func mergeHint(d backend.PRDetail, rules *backend.BranchRules, forge string) string {
	if r := mergeBlockedReason(d, forge); r != "" {
		return r
	}
	if n := mergeRuleNote(d, rules); n != "" {
		return n
	}
	if d.Checks.Failed == 0 {
		return ""
	}
	return i18n.T(forgeKey(forge, "pulls.pullsLogic.failing", "pulls.pullsLogic.failingGitLab"), i18n.Args{"count": d.Checks.Failed})
}

// pullHandoff finds what is wrong with an open PR, conflicts first, as a
// button label and the request that hands it over; ok false when nothing is.
// conflicts is the colliding files, nil while not yet known.
func pullHandoff(d backend.PRDetail, conflicts []string, forge string) (label string, req api.RequestOptions, ok bool) {
	if d.State != "OPEN" {
		return "", api.RequestOptions{}, false
	}
	req = api.RequestOptions{Forge: forge, PR: d.Number, Branch: d.HeadRefName}
	if conflictsWithBase(d) {
		req.Topic, req.Base = api.RequestConflicts, d.BaseRefName
		for _, f := range conflicts {
			req.Items = append(req.Items, api.RequestItem{Path: f})
		}
		return i18n.T("pulls.prHandoff.resolveConflicts"), req, true
	}
	if d.Checks.Failed > 0 {
		req.Topic, req.Failed = api.RequestChecks, d.Checks.Failed
		for _, c := range d.CheckRuns {
			if c.State == "failed" {
				req.Items = append(req.Items, api.RequestItem{Check: c.Name, URL: c.URL})
			}
		}
		return i18n.T("pulls.prHandoff.fixChecks"), req, true
	}
	return "", api.RequestOptions{}, false
}

// checkDuration is how long a check ran, or has run while
// it still does; "" without a start.
func checkDuration(started, completed string, now time.Time) string {
	start, err := time.Parse(time.RFC3339, started)
	if err != nil {
		return ""
	}
	end := now
	if completed != "" {
		if end, err = time.Parse(time.RFC3339, completed); err != nil {
			return ""
		}
	}
	if end.Before(start) {
		return ""
	}
	total := int(end.Sub(start).Round(time.Second) / time.Second)
	switch {
	case total < 60:
		return durationUnit("second", total)
	case total < 3600:
		minutes := durationUnit("minute", total/60)
		if total%60 == 0 {
			return minutes
		}
		return minutes + " " + durationUnit("second", total%60)
	}
	hours := durationUnit("hour", total/3600)
	if m := total / 60 % 60; m != 0 {
		return hours + " " + durationUnit("minute", m)
	}
	return hours
}

// durationUnit is value of unit ("second", "minute" or "hour") in the
// interface language's narrow form.
func durationUnit(unit string, value int) string {
	args := i18n.Args{"value": value}
	switch unit {
	case "second":
		return i18n.T("pulls.pullsLogic.durationSeconds", args)
	case "minute":
		return i18n.T("pulls.pullsLogic.durationMinutes", args)
	}
	return i18n.T("pulls.pullsLogic.durationHours", args)
}
