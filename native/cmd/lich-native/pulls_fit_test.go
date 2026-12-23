package main

import (
	"encoding/json"
	"image"
	"net/http"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// appTheme is the theme with the window's own faces, which widths are
// measured in.
func appTheme(t *testing.T) *ui.Theme {
	t.Helper()
	mono, err := gioterm.Faces(*flagFont)
	if err != nil {
		t.Fatal(err)
	}
	sans, err := fonts.Faces()
	if err != nil {
		t.Fatal(err)
	}
	faces := append(append(gofont.Collection(), sans...), mono...)
	return &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(faces)), Sans: fonts.Sans, Mono: mono[0].Font.Typeface, Surface: ui.Dark.Sidebar}
}

func fitContext(width int) C {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(width, 800)}}
}

func inEveryLocale(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	defer i18n.SetCurrent(i18n.EN)
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		t.Run(string(l), test)
	}
}

func TestALogRowsDateFitsItsColumn(t *testing.T) {
	th, gtx := appTheme(t), fitContext(1200)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	inEveryLocale(t, func(t *testing.T) {
		for _, at := range []time.Time{time.Date(2025, 12, 28, 12, 0, 0, 0, time.UTC), time.Date(2025, 5, 20, 12, 0, 0, 0, time.UTC)} {
			when := gitWhen(at.Unix(), now)
			if got, room := naturalWidth(gtx, th.Text(ui.TextXS, when).Mono().Layout), gtx.Dp(gitWhenWidth); got > room {
				t.Errorf("%q is %dpx in a %dpx column", when, got, room)
			}
		}
	})
}

func TestAPullsRowsAgeFitsItsColumn(t *testing.T) {
	th, gtx := appTheme(t), fitContext(1200)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	inEveryLocale(t, func(t *testing.T) {
		for _, ago := range []time.Duration{59 * time.Minute, 23 * time.Hour, 6 * day, 57 * 7 * day, 99 * 7 * day} {
			age := shortAge(now.Add(-ago).Format(time.RFC3339), now)
			if got, room := naturalWidth(gtx, th.Text(ui.TextXS, age).Mono().Layout), gtx.Dp(lineWhenWidth); got > room {
				t.Errorf("%q is %dpx in a %dpx column", age, got, room)
			}
		}
	})
}

// The head's skeleton stacks its buttons where the loaded head does, so
// nothing under it moves when the pull request arrives.
func TestThePullHeadSkeletonIsAsTallAsTheLoadedOne(t *testing.T) {
	stub := &rpcStub{answer: func(string, []json.RawMessage) (any, int) { return nil, http.StatusNotFound }}
	p := newPullsScreen(newPullsStore(t.Context(), stub.client(t), newForgeStore(stub.client(t), func() {}), func() {}), new(ui.Root))
	p.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	d := backend.PRDetail{Number: 7, Title: "A title", URL: "https://github.com/o/r/pull/7", State: "OPEN"}
	var v pullView
	v.init()
	th := appTheme(t)
	inEveryLocale(t, func(t *testing.T) {
		for width := 400; width <= 900; width++ {
			// The island is wider than its head by the back button and the insets.
			island := width + 50
			loaded := v.titleRow(fitContext(width), th, p, d, &pullsAction{}, island, nil).Size.Y
			if got := skeletonHeading(fitContext(width), th, island, nil).Size.Y; got != loaded {
				t.Fatalf("%d wide: the skeleton head is %dpx tall, the loaded one %dpx", width, got, loaded)
			}
		}
	})
}

// ⋯ keeps the title's line, at its right end, however narrow the head.
func TestThePullMenuStaysOnTheTitlesLine(t *testing.T) {
	stub := &rpcStub{answer: func(string, []json.RawMessage) (any, int) { return nil, http.StatusNotFound }}
	p := newPullsScreen(newPullsStore(t.Context(), stub.client(t), newForgeStore(stub.client(t), func() {}), func() {}), new(ui.Root))
	p.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	d := backend.PRDetail{Number: 7, Title: "A title", URL: "https://github.com/o/r/pull/7", State: "OPEN", Mergeable: "CONFLICTING"}
	var v pullView
	v.init()
	th := appTheme(t)
	v.pendingOf(d.URL).add("a.go", "3-5", "Rename this.")
	const width = 538
	inEveryLocale(t, func(t *testing.T) {
		r := newFrameRig(image.Pt(width, 200), func(gtx C, _ *ui.Theme) {
			gtx.Constraints.Min = image.Point{}
			v.titleRow(gtx, th, p, d, &pullsAction{}, narrowPullsIsland, nil)
		})
		r.frame()
		corner := image.Rect(width-int(ui.RowHeight), 0, width, int(ui.RowHeight))
		r.smallestClickIn(t, corner)
	})
}
