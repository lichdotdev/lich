package main

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
)

// rowMetaWidth and rowMetaHeight are a line of the index at 1x, its author
// shown.
const (
	rowMetaWidth  = 900
	rowMetaHeight = 34
)

var rowMetaNow = time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

func rowMetaTheme(t *testing.T) *ui.Theme {
	t.Helper()
	faces, err := fonts.Faces()
	if err != nil {
		t.Fatal(err)
	}
	return &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(append(faces, gofont.Collection()...))), Sans: fonts.Sans, Mono: "Go Mono", Surface: ui.Dark.Sidebar}
}

// inkWidth draws w at a row's width and measures across how many columns a
// pixel close to fg landed.
func inkWidth(t *testing.T, w layout.Widget, fg color.NRGBA) int {
	t.Helper()
	win, err := headless.NewWindow(rowMetaWidth, rowMetaHeight)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(rowMetaWidth, rowMetaHeight)}}
	w(gtx)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, rowMetaWidth, rowMetaHeight))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) < 24 }
	ink := image.Rectangle{Min: image.Pt(rowMetaWidth, rowMetaHeight)}
	for y := range rowMetaHeight {
		for x := range rowMetaWidth {
			if c := img.RGBAAt(x, y); near(c.R, fg.R) && near(c.G, fg.G) && near(c.B, fg.B) {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return ink.Dx()
}

func requested(author string, threads backend.ThreadTally) backend.PRSummary {
	return backend.PRSummary{Author: author, ReviewDecision: "CHANGES_REQUESTED", Threads: threads,
		UpdatedAt: rowMetaNow.Add(-59 * time.Minute).Format(time.RFC3339)}
}

// drawnRow is pr's line as the index draws it.
func drawnRow(th *ui.Theme, pr backend.PRSummary) layout.Widget {
	return func(gtx C) D {
		return pullsLine(gtx, th, new(ui.Clickable), false, func(gtx C, th *ui.Theme) D {
			return rowContent(gtx, th, pr, api.ForgeGitHub, rowMetaNow, func(gtx C, w layout.Widget) D { return w(gtx) })
		})
	}
}

// What a pull request needs is the one thing its line says, so what blocks it
// first wins, and a draft waits on its author whatever its checks say. GitHub
// keeps CHANGES_REQUESTED after every thread is resolved; the line then waits
// on the reviewer.
func TestNeedOfIsWhatBlocksFirst(t *testing.T) {
	failed, running, passed := backend.ChecksRollup{Total: 2, Failed: 1}, backend.ChecksRollup{Total: 2, Pending: 1}, backend.ChecksRollup{Total: 2, Passed: 2}
	open, settled := backend.ThreadTally{Open: 1, Total: 3}, backend.ThreadTally{Total: 3}
	cases := []struct {
		name  string
		pr    backend.PRSummary
		want  pullNeed
		group pullsGroup
	}{
		{"nothing asked of it", backend.PRSummary{}, needNothing, groupReady},
		{"approved and green", backend.PRSummary{Checks: passed, ReviewDecision: "APPROVED"}, needNothing, groupReady},
		{"approved and red", backend.PRSummary{Checks: failed, ReviewDecision: "APPROVED"}, needFix, groupWork},
		{"changes asked", backend.PRSummary{Checks: running, ReviewDecision: "CHANGES_REQUESTED", Threads: open}, needChanges, groupWork},
		{"changes asked with no thread", backend.PRSummary{ReviewDecision: "CHANGES_REQUESTED"}, needChanges, groupWork},
		{"every thread resolved", backend.PRSummary{ReviewDecision: "CHANGES_REQUESTED", Threads: settled}, needReviewer, groupReview},
		{"resolved but red", backend.PRSummary{Checks: failed, ReviewDecision: "CHANGES_REQUESTED", Threads: settled}, needFix, groupWork},
		{"running before the review it needs", backend.PRSummary{Checks: running, ReviewDecision: "REVIEW_REQUIRED"}, needChecks, groupReview},
		{"a review asked for", backend.PRSummary{Checks: passed, ReviewDecision: "REVIEW_REQUIRED"}, needReview, groupReview},
		{"a red draft", backend.PRSummary{Checks: failed, IsDraft: true}, needReady, groupDrafts},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := needOf(c.pr); got != c.want || got.group() != c.group {
				t.Errorf("need %v in group %v, want %v in %v", got, got.group(), c.want, c.group)
			}
		})
	}
}

// Amber on a line is a wait that will end by itself or on its reviewer; red is
// the author's move, and a draft is neither.
func TestRowColorSaysWhoseMoveItIs(t *testing.T) {
	th := rowMetaTheme(t)
	cases := []struct {
		name       string
		pr         backend.PRSummary
		red, amber bool
	}{
		{"an open thread is the author's", requested("ana", backend.ThreadTally{Open: 1, Total: 3}), true, false},
		{"every thread resolved is the reviewer's", requested("ana", backend.ThreadTally{Total: 3}), false, true},
		{"a draft is nobody's", backend.PRSummary{Author: "ana", IsDraft: true}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			row := drawnRow(th, c.pr)
			if red, amber := inkWidth(t, row, th.Destructive) > 0, inkWidth(t, row, th.ToneWait) > 0; red != c.red || amber != c.amber {
				t.Errorf("red %v amber %v, want %v and %v", red, amber, c.red, c.amber)
			}
		})
	}
}

// The last facts go before the title is cut, and the first one never goes.
func TestLineTextDropsItsLastFactsFirst(t *testing.T) {
	box := func(w int, drawn *int) layout.Widget {
		return func(gtx C) D {
			*drawn = min(w, gtx.Constraints.Max.X)
			return D{Size: image.Pt(*drawn, 10)}
		}
	}
	cases := []struct {
		room                int
		title, first, other int
	}{
		{200, 100, 30, 40},
		{150, 100, 30, 0},
		{100, 62, 30, 0},
	}
	for _, c := range cases {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(c.room, 20)}}
		var title, first, other int
		d := lineText(gtx, 100, box(100, &title), box(30, &first), box(40, &other))
		if title != c.title || first != c.first || d.Size.X > c.room {
			t.Errorf("in %dpx the title took %d and the first fact %d of %d, want %d and %d", c.room, title, first, d.Size.X, c.title, c.first)
		}
		if want := c.title + 8 + c.first + min(c.other, 1)*(8+c.other); d.Size.X != want {
			t.Errorf("in %dpx the line is %dpx, want %d", c.room, d.Size.X, want)
		}
	}
}

func TestIndexItemsHeadEachGroupWithItsCount(t *testing.T) {
	list := []backend.PRSummary{
		{Number: 1, UpdatedAt: "2026-01-01T00:00:00Z"},
		{Number: 2, UpdatedAt: "2026-01-04T00:00:00Z", IsDraft: true},
		{Number: 3, UpdatedAt: "2026-01-02T00:00:00Z", Checks: backend.ChecksRollup{Total: 1, Failed: 1}},
		{Number: 4, UpdatedAt: "2026-01-03T00:00:00Z"},
	}
	rows := filterPulls(list, pullsOpen, "")
	if got := numbers(rows); !slices.Equal(got, []int{4, 1, 3, 2}) {
		t.Fatalf("open rows = %v, want them by group and newest first", got)
	}
	want := []indexItem{{group: groupReady, count: 2}, {row: 0}, {row: 1}, {group: groupWork, count: 1}, {row: 2}, {group: groupDrafts, count: 1}, {row: 3}}
	if got := indexItems(rows, pullsOpen); !slices.Equal(got, want) {
		t.Errorf("items = %+v, want %+v", got, want)
	}
	if got := indexItems(rows, pullsMerged); len(got) != len(rows) {
		t.Errorf("merged ones have headings: %+v", got)
	}
}

func TestShortAgeIsOneUnit(t *testing.T) {
	for ago, want := range map[time.Duration]string{
		10 * time.Second: "1m", 59 * time.Minute: "59m", 5 * time.Hour: "5h", 49 * time.Hour: "2d", 15 * 24 * time.Hour: "2w",
	} {
		if got := shortAge(rowMetaNow.Add(-ago).Format(time.RFC3339), rowMetaNow); got != want {
			t.Errorf("%v ago = %q, want %q", ago, got, want)
		}
	}
	if got := shortAge("", rowMetaNow); got != "" {
		t.Errorf("no date = %q", got)
	}
}

func TestStepAlongHoldsAtTheEnds(t *testing.T) {
	rows := []backend.PRSummary{{Number: 9}, {Number: 7}, {Number: 4}}
	cases := []struct {
		name         string
		n, delta, to int
	}{
		{"down a row", 9, 1, 7},
		{"up a row", 4, -1, 7},
		{"held at the last", 4, 1, 4},
		{"held at the first", 9, -1, 9},
		{"from a row it does not show, the first", 12, 1, 9},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := stepAlong(rows, c.n, c.delta); got != c.to {
				t.Errorf("stepAlong(%d, %+d) = %d, want %d", c.n, c.delta, got, c.to)
			}
		})
	}
	if got := stepAlong(nil, 7, 1); got != 0 {
		t.Errorf("no rows stepped to %d", got)
	}
}

// The skeleton's row takes the loaded row's room, so nothing moves when the
// index arrives.
func TestListSkeletonRowIsALoadedRowsHeight(t *testing.T) {
	th := rowMetaTheme(t)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(1200, 800)}}
	pr := backend.PRSummary{Number: 1003, Title: "feat: a title", Author: "ana", HeadRefName: "feat/x",
		UpdatedAt: rowMetaNow.Format(time.RFC3339), Checks: backend.ChecksRollup{Total: 7}}
	loaded := drawnRow(th, pr)(gtx).Size.Y
	if got := skeletonLine(gtx, th, 0.5).Size.Y; got != loaded {
		t.Errorf("skeleton row is %dpx tall, a loaded row %dpx", got, loaded)
	}
}
