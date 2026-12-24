package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui/icons"
)

func TestARowThatCannotMergeIsNotReady(t *testing.T) {
	for _, state := range []string{api.MergeConflicting, api.MergeBehind, api.MergeDiscussions,
		api.MergeNeedsPipeline, api.MergeBlocked, api.MergePipelineRunning, api.MergeWaiting} {
		if got := needOf(backend.PRSummary{MergeState: state}).group(); got == groupReady {
			t.Errorf("%s stands in Ready to merge", state)
		}
	}
}

// One row per state a list can report: GitHub's tells a conflict and an unknown
// apart, GitLab's all of them.
func TestARowSaysWhatHoldsItsMerge(t *testing.T) {
	th := rowMetaTheme(t)
	for _, c := range []struct {
		state  string
		need   pullNeed
		group  pullsGroup
		glyph  *icons.Icon
		reason string
	}{
		{"", needNothing, groupReady, icPullCheck, ""},
		{api.MergeUnknown, needNothing, groupReady, icPullDashed, ""},
		{api.MergeConflicting, needConflict, groupWork, icPullX, "Conflicts with main"},
		{api.MergeBehind, needRebase, groupWork, icPullX, "Needs a rebase"},
		{api.MergeDiscussions, needDiscussions, groupWork, icPullX, "Open discussions"},
		{api.MergeNeedsPipeline, needPipeline, groupWork, icPullX, "Pipeline must pass"},
		{api.MergeBlocked, needUnblock, groupWork, icPullX, "Merge blocked"},
		{api.MergePipelineRunning, needPipelineEnd, groupReview, icPullDashed, "Pipeline running"},
		{api.MergeWaiting, needWait, groupReview, icPullDashed, "Can't merge yet"},
	} {
		pr := backend.PRSummary{State: "OPEN", MergeState: c.state, BaseRefName: "main"}
		ic, _, reason := rowNeed(th, pr)
		if need := needOf(pr); need != c.need || need.group() != c.group || ic != c.glyph || reason != c.reason {
			t.Errorf("%q: need %v in %v, reason %q, want %v in %v, %q (glyph ok: %v)",
				c.state, need, need.group(), reason, c.need, c.group, c.reason, ic == c.glyph)
		}
	}
}

// The lines must not jump when the forge finishes working a merge out.
func TestAComputingRowKeepsItsGroup(t *testing.T) {
	th := rowMetaTheme(t)
	for name, pr := range map[string]backend.PRSummary{
		"nothing else":    {},
		"review required": {ReviewDecision: "REVIEW_REQUIRED"},
		"changes asked":   {ReviewDecision: "CHANGES_REQUESTED"},
		"checks running":  {Checks: backend.ChecksRollup{Total: 1, Pending: 1}},
		"checks failed":   {Checks: backend.ChecksRollup{Total: 1, Failed: 1}},
		"draft":           {IsDraft: true},
	} {
		computing := pr
		computing.MergeState = api.MergeUnknown
		if before, after := needOf(computing).group(), needOf(pr).group(); before != after {
			t.Errorf("%s: group %v while computing, %v after", name, before, after)
		}
		if ic, _, _ := rowNeed(th, computing); ic == icPullCheck {
			t.Errorf("%s: a computing row draws the ready check", name)
		}
	}
}

func TestAConflictOutranksWhatElseARowWaitsOn(t *testing.T) {
	pr := backend.PRSummary{MergeState: api.MergeConflicting, ReviewDecision: "REVIEW_REQUIRED",
		Checks: backend.ChecksRollup{Total: 1, Pending: 1}}
	if got := needOf(pr); got != needConflict {
		t.Errorf("need = %v, want the conflict", got)
	}
	pr.IsDraft = true
	if got := needOf(pr).group(); got != groupDrafts {
		t.Errorf("a conflicting draft stands in %v, want Drafts", got)
	}
}

// The glyph's label is all a screen reader hears of the state: a computing row
// in Ready to merge must not be read as ready.
func TestAComputingRowIsNotReadAsReady(t *testing.T) {
	th := rowMetaTheme(t)
	labels := func(pr backend.PRSummary, forge string) []string {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(rowMetaWidth, rowMetaHeight)}}
		rowContent(gtx, th, pr, forge, false)
		var router input.Router
		router.Frame(gtx.Ops)
		var out []string
		for _, n := range router.AppendSemantics(nil) {
			out = append(out, n.Desc.Label)
		}
		return out
	}
	for _, forge := range []string{api.ForgeGitHub, api.ForgeGitLab} {
		if got := labels(backend.PRSummary{State: "OPEN"}, forge); !slices.Contains(got, "Ready to merge") {
			t.Fatalf("%s: a ready row reads %q", forge, got)
		}
		got := labels(backend.PRSummary{State: "OPEN", MergeState: api.MergeUnknown}, forge)
		if slices.Contains(got, "Ready to merge") {
			t.Errorf("%s: a computing row reads %q", forge, got)
		}
	}
}
