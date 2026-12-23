package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func TestACommitThatChangedNoLineCountsNone(t *testing.T) {
	r := newFrameRig(image.Pt(600, 400), func(gtx C, th *ui.Theme) {
		gitCommitHead(gtx, th, backend.GitCommitDetail{Hash: "0123456789", Message: "Merge main", Files: []backend.GitCommitFile{{Path: "a.png", Binary: true}}})
	})
	r.frame()
	if !r.shows("Merge main") {
		t.Fatal("the head did not draw its subject")
	}
	if r.shows("+0") {
		t.Error("the head counts +0 -0")
	}
}

func TestALogAloneKeepsItsWayBack(t *testing.T) {
	p, _ := pullsScreenOnAList(t)
	var v pullView
	v.init()
	check := backend.CheckItem{Name: "windows", URL: "https://github.com/o/r/runs/1"}
	v.log.show(check.URL)
	r := newFrameRig(image.Pt(narrowPullsIsland, 600), func(gtx C, th *ui.Theme) {
		v.logLayout(gtx, th, p, backend.PRDetail{Number: 7}, check, &pullsAction{})
	})
	r.frame()
	r.click(t, r.smallestClickIn(t, image.Rect(0, 0, 60, 60)))
	if v.log.url != "" {
		t.Error("nothing at the head's left leads back to the checks")
	}
}

func TestALongFileNameLeavesTheConflictCountWhole(t *testing.T) {
	name := strings.Repeat("very_long_file_name_", 8) + ".go"
	res, err := newConflictResolver("dir/"+name, api.GitConflict{Base: "a\n", Ours: "b\n", Theirs: "c\n"}, "", 12)
	if err != nil {
		t.Fatal(err)
	}
	p := &reviewPanel{root: new(ui.Root)}
	r := newFrameRig(image.Pt(narrowPullsIsland, 80), func(gtx C, th *ui.Theme) {
		layout.N.Layout(gtx, func(gtx C) D { return res.header(gtx, th, p) })
	})
	r.frame()
	// A label's bounds start where it does and run past it, so its own width
	// is measured and held against the first button after it.
	at, next := -1, narrowPullsIsland
	for _, n := range r.nodes() {
		if strings.HasSuffix(n.Desc.Label, " left") {
			at = n.Desc.Bounds.Min.X
			width := naturalWidth(fitContext(narrowPullsIsland), r.theme.Text(ui.TextXS, n.Desc.Label).Weight(font.Medium).Layout)
			defer func() {
				if at+width > next {
					t.Errorf("the count runs to %d, over the button at %d", at+width, next)
				}
			}()
		}
		if at >= 0 && n.Desc.Bounds.Min.X > at && n.Desc.Label == "" {
			next = min(next, n.Desc.Bounds.Min.X)
		}
	}
	if at < 0 {
		t.Error("the header counts no conflict")
	}
}

func TestConversationSkeletonRowsStandWhereTheLoadedOnesDo(t *testing.T) {
	th, gtx := rowMetaTheme(t), fitContext(narrowPullsIsland)
	rows := skeletonTalkRows(th, 2)
	bare := skeletonTalkEntry(gtx, th, 0).Size.Y
	if got := rows[0](gtx).Size.Y - bare; got != gtx.Dp(talkTop) {
		t.Errorf("the first row stands %dpx down, want %d", got, gtx.Dp(talkTop))
	}
	bare = skeletonTalkEntry(gtx, th, 1).Size.Y
	if got := rows[1](gtx).Size.Y - bare; got != gtx.Dp(talkSaidGap) {
		t.Errorf("rows stand %dpx apart, want %d", got, gtx.Dp(talkSaidGap))
	}
}
