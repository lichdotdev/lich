package main

import (
	"image"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/grimoire"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// eachLanguage runs f in every language the pickers offer, drawn in Go's faces
// with the system's behind them, and again in Onest.
func eachLanguage(t *testing.T, f func(t *testing.T, th *ui.Theme)) {
	t.Helper()
	sans, err := fonts.Faces()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, face := range []string{"system", "onest"} {
		th := &ui.Theme{Palette: ui.Dark, Surface: ui.Dark.Popover,
			Shaper: text.NewShaper(text.WithCollection(append(gofont.Collection(), sans...)))}
		if face == "onest" {
			th.Sans = fonts.Sans
		}
		for _, l := range i18n.Locales {
			i18n.SetCurrent(l)
			t.Run(face+"/"+string(l), func(t *testing.T) { f(t, th) })
		}
	}
}

// drawn is the size w takes with room for width.
func drawn(w layout.Widget, width int) image.Point {
	return w(C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(width, 1000)}}).Size
}

// The file hint too long for one line wraps in the Install from panel, never
// cut.
func TestImportThemeHintWrapsInsteadOfBeingCut(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		const room = 200
		row := func(description string) layout.Widget {
			return func(gtx C) D {
				return installSource{description: description, control: func(C) D { return D{} }}.layout(gtx, th)
			}
		}
		text := i18n.T("settings.importThemeDialog.fileHint")
		hint := drawn(th.Text(ui.TextXS, text).Layout, 5000)
		if got := drawn(row(text), room).Y - drawn(row(""), room).Y; hint.X > room && got <= 0 {
			t.Errorf("a hint %dpx wide in %dpx stayed on one line", hint.X, room)
		}
	})
}

// Every action a cell offers fits beside its book at the narrowest cell.
func TestWelcomeActionsFitTheNarrowestCell(t *testing.T) {
	room := int(welcomeCellMinWidth - 2*welcomeCellPadX - grimoire.Cols*welcomeBookPixel - ui.Space(welcomeGapUnits))
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		verbs := map[string]string{
			"install page": welcomeVerb(providerInfo{}, tomeNotInstalled),
			"install":      welcomeVerb(providerInfo{installable: true}, tomeNotInstalled),
			"retry":        welcomeVerb(providerInfo{}, tomeFailed),
			"sign in":      welcomeVerb(providerInfo{}, tomeSignedOut),
		}
		for name, verb := range verbs {
			b := th.Button(new(ui.Clickable), verb)
			b.Size = ui.SizeXS
			if got := drawn(b.Layout, 5000).X; got > room {
				t.Errorf("%s: %q is %dpx wide in a %dpx column", name, verb, got, room)
			}
		}
	})
}

// A line of the shortcuts overlay is a list row.
func TestAShortcutsLineIsAListRow(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		got := drawn(func(gtx C) D {
			return shortcutLine(gtx, th, shortcutRow{"New session", "Ctrl+Shift+N"}, shortcutsRowPadY)
		}, 400)
		if got.Y != int(ui.RowHeight) {
			t.Errorf("a line is %d tall, want %d", got.Y, int(ui.RowHeight))
		}
	})
}

// The new-version notices say what they are with the info glyph.
func TestTheVersionNoticesWearTheInfoGlyph(t *testing.T) {
	u := &window{}
	app := u.appUpdateToast(backend.AppUpdateStatus{LatestVersion: "1.4.0"})
	ext := u.extensionUpdateToast([]backend.Extension{{ID: "notes", Latest: "1.4.0"}})
	theme := themeUpdateToast([]themePackUpdate{{pack: "Nord", version: "1.4.0"}}, nil, nil, nil)
	if app.Variant != ui.ToastInfo || ext.Variant != ui.ToastInfo || theme.Variant != ui.ToastInfo {
		t.Errorf("variants %v, %v and %v, want info", app.Variant, ext.Variant, theme.Variant)
	}
}
