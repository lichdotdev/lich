package main

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var planNow = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

// planReading is a plan with one of each line: a window that runs out, extra
// usage, a grant and reset credits.
func planReading() backend.QuotaPlan {
	at := func(d time.Duration) string { return planNow.Add(d).Format(time.RFC3339) }
	limit := int64(5000)
	return backend.QuotaPlan{Status: "ok", Plan: "Max", ResetCredits: 1,
		Windows: []backend.QuotaWindow{{Kind: api.QuotaWindowWeekly, Seconds: 7 * day, Percent: 62, ResetsAt: at(72 * time.Hour), RunsOutAt: at(32 * time.Hour)}},
		Extra:   &backend.QuotaExtra{Used: 1250, Limit: &limit, Decimals: 2, Currency: "USD"},
		Resets:  []backend.QuotaReset{{Kind: api.QuotaResetFull, Left: 1, EndsAt: at(400 * time.Hour)}},
	}
}

// narrowPlanW is the reading column of a window 900 wide.
const narrowPlanW = 592

func TestEveryLineOfAPlansReadingIs24(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		gtx := C{Ops: new(op.Ops), Now: planNow, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		gtx.Constraints.Max = image.Pt(narrowPlanW, 1000)
		if got := planBody(gtx, th, planReading()).Size.Y; got != 4*drawnPlanLineH {
			t.Errorf("four lines are %d tall, want %d each", got, drawnPlanLineH)
		}
	})
}

func TestExtraUsageAndResetsStandInTheWindowsColumns(t *testing.T) {
	r := newFrameRig(image.Pt(800, 200), func(gtx C, th *ui.Theme) {
		gtx.Now = planNow
		planBody(gtx, th, planReading())
	})
	r.theme.Surface = ui.Dark.Canvas
	r.frame()
	l := i18n.Current()
	money := i18n.T("shell.planQuota.extraOf", i18n.Args{"used": formatMoney(1250, 2, "USD", l), "limit": formatMoney(5000, 2, "USD", l)})
	runsOut := r.glyph(t, i18n.T("shell.planQuota.runsOut", i18n.Args{"time": timeLeft(planReading().Windows[0].RunsOutAt, planNow)}))
	if got := r.glyph(t, money); got.X != runsOut.X {
		t.Errorf("extra usage's money at %d, the reset's column at %d", got.X, runsOut.X)
	}
	name := r.glyph(t, i18n.T("shell.planQuota.resets"))
	for _, n := range r.nodes() {
		if strings.Contains(n.Desc.Label, profileAccountSplit) && strings.HasPrefix(n.Desc.Label, i18n.T("shell.planQuota.resetsLeft", i18n.Args{"count": 1})) {
			if got := n.Desc.Bounds.Min.X + 2 - name.X; got != int(planLabelW) {
				t.Errorf("the grants start %d after the names, want the bars' column at %d", got, int(planLabelW))
			}
			return
		}
	}
	t.Fatalf("no grants line:\n%s", r.drawn())
}

// A grants line that wraps grows downwards: its name keeps the step of the
// lines above it.
func TestAWrappedResetsLineKeepsTheStep(t *testing.T) {
	plan := planReading()
	plan.ResetCredits, plan.Extra = 0, nil
	for range 8 {
		plan.Resets = append(plan.Resets, plan.Resets[0])
	}
	r := newFrameRig(image.Pt(narrowPlanW, 200), func(gtx C, th *ui.Theme) {
		gtx.Now = planNow
		planBody(gtx, th, plan)
	})
	r.frame()
	above := r.glyph(t, quotaGauges(rankedWindows(plan), planNow)[0].Label)
	if got := r.glyph(t, i18n.T("shell.planQuota.resets")).Y - above.Y; got != drawnPlanLineH {
		t.Errorf("the wrapped line starts %d under the one above, want %d:\n%s", got, drawnPlanLineH, r.drawn())
	}
}

func TestAProfileRowsNameAndStateAreCentredInIt(t *testing.T) {
	s, r := chatPrefFrames(t)
	s.providers.claude.book.list[1].LoggedIn = false
	r.settle(t)
	name := r.glyph(t, "Work")
	state := r.glyph(t, i18n.T("settings.profiles.notLoggedIn"))
	login, ok := r.smallestClickAt(r.glyph(t, i18n.T("settings.settingsProfilesView.logIn")))
	if !ok {
		t.Fatal("no Log in")
	}
	// glyph is 2 inside its line; the state's line is 16.
	texts := (name.Y - 2 + state.Y - 2 + 16) / 2
	if middle := (login.Min.Y + login.Max.Y) / 2; texts < middle-1 || texts > middle+1 {
		t.Errorf("the texts are centred on %d, Log in and the row on %d", texts, middle)
	}
}

func TestVersionControlsToolsStandOneRowApart(t *testing.T) {
	_, r := settingsFrames(t, sectionVersionControl)
	r.settle(t)
	if got := r.glyph(t, "GitHub CLI").Y - r.glyph(t, "git").Y; got != drawnToolRowH {
		t.Errorf("tools %d apart, want %d", got, drawnToolRowH)
	}
	th := shapingTheme()
	st := vcsToolState{version: "2.56.0", detail: "Name <mail>"}
	if got := drawn(func(gtx C) D { return vcsToolText(gtx, th, vcsTools[0], st) }, 500).Y; got > int(vcsTileSize) {
		t.Errorf("a tool's text is %d tall, over its %d tile: the row grows", got, int(vcsTileSize))
	}
}

func TestASandboxNoteThatDoesNotFitGoesUnderTheName(t *testing.T) {
	s, r := sandboxFrames(t)
	s.values = scopedValues{sandboxKey(claudeKind): {"pg": rungEverywhere}}
	r.size = image.Pt(800, 900)
	r.settle(t)
	name, note := r.glyph(t, "Claude Code"), r.glyph(t, i18n.T("settings.settingsRow.overriddenIn"))
	// The note's glyph and gap stand before its words.
	if note.Y <= name.Y+8 || note.X-name.X > 24 || note.X < name.X {
		t.Errorf("note at %v, name at %v: not under the name", note, name)
	}
	var ends []int
	for _, n := range r.nodes() {
		if n.Desc.Label == rungLabel(rungEverywhere) {
			ends = append(ends, n.Desc.Bounds.Min.X)
		}
	}
	if len(ends) < 2 || slices.Min(ends) != slices.Max(ends) {
		t.Errorf("the segments start at %v: not all at the right", ends)
	}
}

func TestALongProjectNameLeavesTheHeadersSwitchIn(t *testing.T) {
	long := strings.Repeat("a-project-name-", 7)
	before := openTabs[1].name
	openTabs[1].name = long
	t.Cleanup(func() { openTabs[1].name = before })
	s, r := claudeScreen(t)
	s.scope = openTabs[1].id
	r.size = image.Pt(900, 900)
	r.settle(t)
	ends := 0
	var head int
	for _, n := range r.nodes() {
		box := n.Desc.Bounds
		if n.Desc.Gestures&input.ClickGesture == 0 {
			continue
		}
		if box.Size() == image.Pt(drawnSelectW, drawnControlH) {
			ends = max(ends, box.Max.X)
		}
		// The switch itself, not the taller area around it that takes the click.
		if box.Max.Y <= headerBand && box.Dy() <= drawnControlH && box.Min.X > drawnNavW {
			head = max(head, box.Max.X)
		}
	}
	if head != ends || ends == 0 {
		t.Errorf("header's switch ends at %d, the profile's select at %d:\n%s", head, ends, r.drawn())
	}
	said := func() (n int) {
		for _, node := range r.nodes() {
			if node.Desc.Label == long {
				n++
			}
		}
		return n
	}
	at := r.headerGlyph(t, long)
	shown := said()
	r.hover(f32.Pt(float32(at.X), float32(at.Y)))
	r.frames(3)
	if said() <= shown {
		t.Errorf("no tooltip says the name whole:\n%s", r.drawn())
	}
}

// headerGlyph is the point at the first glyph of label on the header line,
// in the pane: the nav says some of the same words.
func (r *frameRig) headerGlyph(t *testing.T, label string) image.Point {
	t.Helper()
	for _, n := range r.nodes() {
		if at := n.Desc.Bounds.Min; n.Desc.Label == label && at.Y < headerBand && at.X > drawnNavW {
			return at.Add(image.Pt(2, 2))
		}
	}
	t.Fatalf("nothing on the header drawn as %q:\n%s", label, r.drawn())
	return image.Point{}
}

const drawnNavW = 232

// Every detail page's chevron goes back to its list.
func TestADetailPagesChevronGoesBack(t *testing.T) {
	library := func(section, kind, item string) func(*testing.T) (*frameRig, func() string, int) {
		return func(t *testing.T) (*frameRig, func() string, int) {
			s, r, _ := libraryFrames(t, section)
			r.clickLabel(t, item)
			return r, func() string { return s.library.open[kind] }, 0
		}
	}
	for name, page := range map[string]struct {
		open  func(*testing.T) (*frameRig, func() string, int)
		title string
	}{
		"skills":  {library(sectionSkills, api.LibrarySkill, "pdf"), "pdf"},
		"mcp":     {library(sectionMCP, api.LibraryMCP, "postgres"), "postgres"},
		"plugins": {library(sectionPlugins, api.LibraryPluginKind, "@dietrichgebert/ponytail"), "@dietrichgebert/ponytail"},
		"subagents": {func(t *testing.T) (*frameRig, func() string, int) {
			s, r, _ := subagentFrames(t)
			r.clickLabel(t, "Claude Code")
			// The provider's mark and its gap stand before the name.
			return r, func() string { return s.subagents.open }, providerMarkDrawn
		}, "Claude Code"},
	} {
		t.Run(name, func(t *testing.T) {
			r, open, mark := page.open(t)
			r.settle(t)
			if open() == "" {
				t.Fatal("the detail page did not open")
			}
			title := r.headerGlyph(t, page.title)
			// The chevron is 22 wide, 4 before what follows it.
			r.click(t, f32.Pt(float32(title.X-2-mark-4-11), float32(title.Y+5)))
			if got := open(); got != "" {
				t.Errorf("still on %q", got)
			}
		})
	}
}

const providerMarkDrawn = 16 + 8
