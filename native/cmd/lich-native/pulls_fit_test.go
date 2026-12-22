package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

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
