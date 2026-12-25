package main

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// drawnControlH and drawnSelectW are the Settings redesign's own numbers,
// written out so a constant that moves fails here.
const (
	// headerBand is the header's line and the 8 over and under it.
	headerBand    = 44
	drawnControlH = 28
	drawnSelectW  = 224
	drawnDescW    = 520
)

func TestASettingsRowIsItsControlAndEightOverAndUnder(t *testing.T) {
	th := shapingTheme()
	control := func(gtx C, _ *ui.Theme) D { return D{Size: image.Pt(drawnSelectW, drawnControlH)} }
	got := drawn(func(gtx C) D { return settingRow{title: "Profile"}.layout(gtx, th, true, control) }, 760).Y
	if want := 8 + drawnControlH + 8; got != want {
		t.Errorf("row height %d, want %d", got, want)
	}
}

func TestASettingsRowsDescriptionStopsAtItsColumn(t *testing.T) {
	th := shapingTheme()
	r := settingRow{title: "Profile", description: strings.Repeat("which login new sessions use ", 20)}
	if got := drawn(func(gtx C) D { return r.text(gtx, th) }, 1000).X; got > drawnDescW {
		t.Errorf("description %d wide, want at most %d", got, drawnDescW)
	}
}

func TestASettingsStepperIsAsTallAsTheOtherControls(t *testing.T) {
	th := shapingTheme()
	th.Surface = ui.Dark.Canvas
	var st stepperState
	spec := stepperSpec{value: 1, min: 0, max: 2, step: 1, display: "100%", dec: icPlus, inc: icPlus, onChange: func(float64) {}}
	got := drawn(func(gtx C) D { return st.layout(gtx, th, new(ui.Root), spec) }, 400).Y
	if got != drawnControlH {
		t.Errorf("stepper %d tall, want %d", got, drawnControlH)
	}
}

func TestASettingsSelectHasOneSize(t *testing.T) {
	for _, section := range []string{sectionProviders, sectionGeneral} {
		t.Run(section, func(t *testing.T) {
			_, r := settingsFrames(t, section)
			r.settle(t)
			want := image.Pt(drawnSelectW, drawnControlH)
			if !slices.ContainsFunc(r.nodes(), func(n input.SemanticNode) bool { return n.Desc.Bounds.Size() == want }) {
				t.Errorf("no %v select:\n%s", want, r.drawn())
			}
		})
	}
}

// The header's switch and a row's switch end on one edge.
func TestADetailHeaderEndsWhereTheRowsDo(t *testing.T) {
	_, r := claudeScreen(t)
	r.settle(t)
	ultra := r.glyph(t, i18n.T("settings.ultracodeSetting.title"))
	right := func(minY, maxY int) (x int) {
		for _, n := range r.nodes() {
			b := n.Desc.Bounds
			if n.Desc.Gestures&input.ClickGesture != 0 && b.Dx() < 100 && b.Min.Y >= minY && b.Max.Y <= maxY {
				x = max(x, b.Max.X)
			}
		}
		return x
	}
	head, row := right(0, headerBand), right(ultra.Y-drawnControlH, ultra.Y+3*drawnControlH)
	if head != row || head == 0 {
		t.Errorf("header's switch ends at %d, the row's at %d:\n%s", head, row, r.drawn())
	}
}

func TestADetailPagesWayBackIsOnItsHeaderLine(t *testing.T) {
	s, r := claudeScreen(t)
	r.settle(t)
	if r.shows(i18n.T("settings.providerDetail.back")) {
		t.Fatal("the way back is still a line of its own")
	}
	name := r.glyph(t, "Claude Code")
	// The chevron ends 8 before the mark, which is 16 and 8 before the name.
	back := image.Pt(name.X-2-8-16-8-7, name.Y+5)
	if _, ok := r.smallestClickAt(back); !ok {
		t.Fatalf("nothing to click left of the mark:\n%s", r.drawn())
	}
	r.click(t, f32.Pt(float32(back.X), float32(back.Y)))
	if s.providers.open != "" {
		t.Errorf("still on %q", s.providers.open)
	}
}

func TestTheScopePillStandsOnTheTitlesLine(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	s.scope = "pg"
	r.settle(t)
	title := r.glyph(t, sectionByID(sectionProviders).label())
	pill := r.glyph(t, scopeTitle(s.scopeOf()))
	// The nav's scope line names it too: the pill is the one in the pane.
	for _, n := range r.nodes() {
		if at := n.Desc.Bounds.Min; n.Desc.Label == scopeTitle(s.scopeOf()) && at.X > title.X {
			pill = at
		}
	}
	if pill.X <= title.X || pill.Y < title.Y-8 || pill.Y > title.Y+8 {
		t.Errorf("pill at %v, title at %v: not on its line", pill, title)
	}
}

const (
	drawnNameW     = 120
	drawnListRowH  = 36
	drawnPlanLineH = 24
)

func TestAListsNameHasAColumnALongOneOutgrows(t *testing.T) {
	th := shapingTheme()
	if got := drawn(listName(th, "Codex"), 600).X; got != drawnNameW {
		t.Errorf("a short name takes %d, want the column's %d", got, drawnNameW)
	}
	if got := drawn(listName(th, strings.Repeat("Antigravity ", 4)), 600).X; got <= drawnNameW {
		t.Errorf("a long name takes %d, want more than the column: never cut", got)
	}
}

func TestAProviderListRowIs36Tall(t *testing.T) {
	_, r := settingsFrames(t, sectionProviders)
	r.settle(t)
	row, ok := r.smallestClickAt(r.glyph(t, "Codex"))
	if !ok || row.Dy() != drawnListRowH {
		t.Errorf("row %v, want %d tall", row, drawnListRowH)
	}
}

func TestAPlansLinesAre24AndItsNameIsOnTheTitlesLine(t *testing.T) {
	th := shapingTheme()
	th.Surface = ui.Dark.Canvas
	plan := backend.QuotaPlan{Status: "ok", Plan: "Max", ResetCredits: 1, Windows: []backend.QuotaWindow{{Label: "Weekly", Seconds: 7 * day, Percent: 20}}}
	if got := drawn(func(gtx C) D { return planBody(gtx, th, plan) }, 700).Y; got != 2*drawnPlanLineH {
		t.Errorf("a window and the credits are %d tall, want two lines of %d", got, drawnPlanLineH)
	}
	title := drawn(func(gtx C) D { return settingRow{title: "Plan usage"}.text(gtx, th) }, 700).Y
	withPlan := drawn(func(gtx C) D { return settingRow{title: "Plan usage", aside: "Max"}.text(gtx, th) }, 700).Y
	if withPlan != title {
		t.Errorf("the plan's name makes the title %d tall, alone it is %d", withPlan, title)
	}
}
