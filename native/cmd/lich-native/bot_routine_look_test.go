package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// An event routine's page says when lich looks next, not when the bot runs;
// Every and At keep the run, and a run in flight, a pause and off say what
// they did.
func TestAnEventRoutinesPageSaysNextLook(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	next := now.Add(59 * time.Minute).Unix()
	every := api.Routine{Name: "r", Every: 30, Next: next}
	at := api.Routine{Name: "r", Clock: "10:59", Next: next}
	event := api.Routine{Name: "r", Event: api.EventRunFinished, Every: 60, Next: next}
	off := event
	off.Off = true
	for name, c := range map[string]struct {
		bot  api.Bot
		r    api.Routine
		want string
	}{
		"every":   {r: every, want: "next run in 59m"},
		"at":      {r: at, want: "next run in 59m"},
		"event":   {r: event, want: "next look in 59m"},
		"running": {bot: api.Bot{Running: "r", RunState: api.RunRunning}, r: event, want: "running"},
		"waiting": {bot: api.Bot{Running: "r", RunState: api.RunWaiting}, r: event, want: "Waiting for you"},
		"paused":  {bot: api.Bot{PausedUntil: now.Add(time.Hour).Unix()}, r: event, want: "paused"},
		"off":     {r: off, want: "off"},
	} {
		if got := nextWords(c.bot, c.r, now); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The time beside the switch is never cut in the narrowest dock, however far
// off it is, in any language.
func TestTheNextTimeFitsTheNarrowDock(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		for _, away := range []time.Duration{59*time.Minute + 30*time.Second, 24 * time.Hour, 240 * time.Hour} {
			for _, event := range []string{"", api.EventRunFinished} {
				r := api.Routine{ID: "r1", Name: "r", Event: event, Every: 60, Next: time.Now().Add(away).Unix()}
				tab := &botTab{}
				rig := newFrameRig(image.Pt(narrowDock, 100), func(gtx C, th *ui.Theme) {
					gtx.Constraints.Min = image.Point{}
					tab.routineSwitch(gtx, th, api.Bot{}, r)
				})
				rig.frame()
				words := nextWords(api.Bot{}, r, time.Now())
				width := textWidth(rowGtx(1000, 100), rig.theme.Text(ui.TextXS, words))
				if room := narrowDock - int(botRowPad) - (rig.glyph(t, words).X - 2); width > room {
					t.Errorf("%s: %q is %d wide in %d", l, words, width, room)
				}
			}
		}
	}
}

// In the narrowest dock the picked event stands alone under Every, At and On an
// event, without "When", its name whole in every language; a wide dock keeps
// "When" beside it.
func TestThePickedEventFitsTheNarrowDock(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	// What the chip takes beyond the name: its padding, less the one it hangs
	// out by, the gap and the chevron.
	chip := int(2*ui.Space(2) - chipPad + ui.Space(1.5) + chatCrumbGlyph)
	// The card's inner edges.
	left, right := int(botRowPad+whenPad), narrowDock-int(botRowPad+whenPad)
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		var form routineForm
		form.start(api.Routine{})
		// Unnamed, the Name field's hint is the event's title too.
		form.name.SetText("r")
		var root ui.Root
		width := narrowDock
		rig := newFrameRig(image.Pt(484, 900), func(gtx C, th *ui.Theme) {
			gtx.Constraints = layout.Constraints{Max: image.Pt(width, 900)}
			form.update(gtx)
			ui.Stack(4, form.fields(th, &root)...)(gtx)
		})
		when, only := i18n.T("bots.kind.when"), i18n.T("bots.kind.only")
		word := func(label string) int { return textWidth(rowGtx(1000, 100), rig.theme.Text(ui.TextXS, label)) }
		// "When" never set the label column, so leaving it out moves no row.
		others := max(word(only), word(i18n.T("bots.kind.lookEvery")), int(whenLabelNarrow-ui.Space(2)))
		if word(when) > others {
			t.Errorf("%s: %q is wider than the column without it", l, when)
		}
		for _, e := range api.RoutineEvents {
			form.pick(e)
			width = narrowDock
			rig.frame()
			title := eventTitle(e)
			at := rig.glyph(t, title)
			if rig.shows(when) {
				t.Errorf("%s: %s still says %q", l, e, when)
			}
			// A first letter may overhang its line by a pixel.
			if x := rig.glyph(t, only).X; at.X < x-1 || at.X > x || at.Y >= rig.glyph(t, only).Y {
				t.Errorf("%s: %s is at %v, not above %q, which starts at x %d", l, e, at, only, x)
			}
			b, ok := rig.smallestClickAt(at)
			if want := word(title) + chip; !ok || b.Dx() != want || at.X-2+word(title)+int(ui.Space(1.5)+chatCrumbGlyph) > right {
				t.Errorf("%s: %s is cut: its chip is %v wide, want %d from %d to %d", l, e, b, want, left, right)
			}
			width = 468
			rig.frame()
			if d := rig.glyph(t, when).Y - rig.glyph(t, title).Y; d < -2 || d > 2 {
				t.Errorf("%s: %s wide, %q is %d off its event", l, e, when, d)
			}
		}
	}
}
