package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/semantic"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A list page's title is the pane header's alone: the nav's entry and it.
func TestAListPageDrawsItsTitleOnce(t *testing.T) {
	for _, section := range []string{sectionSkills, sectionMCP, sectionPlugins, sectionSubagents} {
		var r *frameRig
		if section == sectionSubagents {
			_, r, _ = subagentFrames(t)
		} else {
			_, r, _ = libraryFrames(t, section)
		}
		title := sectionByID(section).label()
		count := 0
		for _, n := range r.nodes() {
			if n.Desc.Label == title {
				count++
			}
		}
		if count != 2 {
			t.Errorf("%s: %q drawn %d times, want the nav's and the header's:\n%s", section, title, count, r.drawn())
		}
	}
}

// The counts sit on the title's line.
func TestServicesCountsShareTheTitleLine(t *testing.T) {
	services := newServicesScreen()
	r := newFrameRig(image.Pt(900, 200), func(gtx C, th *ui.Theme) {
		services.header(gtx, th, "", servicesTally{up: 1, failed: 1}, &sidebarAction{})
	})
	r.frames(2)
	title := labelBox(t, r, i18n.T("sidebar.services.title"))
	running := labelBox(t, r, i18n.T("sidebar.services.screen.running", i18n.Args{"count": 1}))
	if d := running.Min.Y - title.Min.Y; d < -3 || d > 3 {
		t.Errorf("counts at %v, title at %v", running, title)
	}
}

// Usage has no close button to lose: in a narrow island a long project name is
// cut and the period picker stays.
func TestNarrowUsageHeaderKeepsThePeriodPicker(t *testing.T) {
	long := strings.Repeat("a long project name ", 6)
	s := &usageScreen{root: new(ui.Root), period: usagePeriods[0], project: "p"}
	for _, width := range []int{360, 420} {
		r := newFrameRig(image.Pt(width, 200), func(gtx C, th *ui.Theme) {
			s.header(gtx, th, []projectTab{{ID: "p", Name: long}})
		})
		r.frames(2)
		at := labelBox(t, r, usagePeriodLabel(s.period)).Min
		var box image.Rectangle
		for _, n := range r.nodes() {
			if n.Desc.Class == semantic.Button && at.In(n.Desc.Bounds) {
				box = n.Desc.Bounds
			}
		}
		if box.Max.X != width-8 {
			t.Errorf("%d wide: period at %v, want it to end at %d", width, box, width-8)
		}
	}
}
