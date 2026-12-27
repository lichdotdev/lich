package main

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// usageLedger answers a report from a record of one dollar and one session a
// day since first, the calls it took kept.
type usageLedger struct {
	first string
	fail  func(api.UsageReportOptions) bool
	asked []api.UsageReportOptions
}

func (l *usageLedger) fetch(_ context.Context, o api.UsageReportOptions) (api.UsageReport, error) {
	l.asked = append(l.asked, o)
	if l.fail != nil && l.fail(o) {
		return api.UsageReport{}, errors.New("locked")
	}
	r := api.UsageReport{Readout: true}
	day, err := time.Parse(time.DateOnly, max(o.From, l.first))
	if err != nil {
		return r, err
	}
	for ; day.Format(time.DateOnly) <= o.To; day = day.AddDate(0, 0, 1) {
		f := api.UsageFigures{CostUSD: 1, InputTokens: 10, Sessions: 1, HandsOnSeconds: 60}
		r.Days = append(r.Days, api.UsageGroup{Key: day.Format(time.DateOnly), UsageFigures: f})
		r.Total.CostUSD++
	}
	r.Total.Sessions = min(len(r.Days), 1)
	return r, nil
}

func usageDay(t *testing.T, day string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func usageReadOf(t *testing.T, l *usageLedger, days int) usageRead {
	t.Helper()
	s := newUsageScreen(new(ui.Root), context.Background(), l.fetch, func() {})
	from, to := usageRange(usageDay(t, "2026-03-10"), days)
	return s.fetchRead(api.UsageReportOptions{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Project: "p1"}, from, to)
}

func comparedDays(r usageRead) int {
	n := 0
	for _, b := range r.buckets() {
		if b.compared {
			n++
		}
	}
	return n
}

// A change and the gray bars show only against a period lich was recording
// from its first day.
func TestTheUsageChangeNeedsTheWholePeriodBeforeOnRecord(t *testing.T) {
	for _, tt := range []struct {
		name, first string
		change      bool
		days        int
	}{
		{"full", "2026-01-01", true, 7},
		{"from its first day", "2026-02-25", true, 7},
		{"partial", "2026-02-28", false, 0},
		{"none", "2026-03-04", false, 0},
	} {
		l := &usageLedger{first: tt.first}
		read := usageReadOf(t, l, 7)
		if _, ok := read.change(usageByCost); ok != tt.change {
			t.Errorf("%s: change shown = %v", tt.name, ok)
		}
		if got := comparedDays(read); got != tt.days {
			t.Errorf("%s: %d days compared, want %d", tt.name, got, tt.days)
		}
		for _, o := range l.asked {
			if o.From == "" && o.Project != "" {
				t.Errorf("%s: the record's start was asked of one project: %+v", tt.name, o)
			}
		}
	}
}

// A figure of nothing before is no base for a percent.
func TestTheUsageChangeNeedsAFigureBefore(t *testing.T) {
	read := usageReadOf(t, &usageLedger{first: "2026-01-01"}, 7)
	if _, ok := read.change(usageByTokens); ok {
		t.Error("a change against zero tokens")
	}
}

// Without the period before the screen keeps its figures.
func TestAFailedComparisonKeepsTheFigures(t *testing.T) {
	for name, fail := range map[string]func(api.UsageReportOptions) bool{
		"the record": func(o api.UsageReportOptions) bool { return o.From == "" },
		"the before": func(o api.UsageReportOptions) bool { return o.To == "2026-03-03" && o.From != "" },
	} {
		read := usageReadOf(t, &usageLedger{first: "2026-01-01", fail: fail}, 7)
		if read.err != nil || read.report.Total.CostUSD != 7 {
			t.Errorf("%s failing: err %v, cost %v", name, read.err, read.report.Total.CostUSD)
		}
		if _, ok := read.change(usageByCost); ok || comparedDays(read) != 0 {
			t.Errorf("%s failing: still compared", name)
		}
	}
}

// One week before that cannot be read takes the whole comparison with it.
func TestAFailedWeekBeforeDropsTheUsageComparison(t *testing.T) {
	fail := func(o api.UsageReportOptions) bool { return o.From == "2025-09-12" && o.To == "2025-09-17" }
	l := &usageLedger{first: "2025-01-01", fail: fail}
	read := usageReadOf(t, l, 90)
	if !slices.ContainsFunc(l.asked, fail) {
		t.Fatalf("the week before was never asked for: %v", l.asked)
	}
	if _, ok := read.change(usageByCost); ok || comparedDays(read) != 0 || read.err != nil || len(read.buckets()) != 13 {
		t.Errorf("err %v, %d of %d weeks still compared", read.err, comparedDays(read), len(read.buckets()))
	}
}

// A long period is read a week at a time, counted back from today, so the
// oldest is short and a week's sessions are the report's, not its days' sum.
func TestALongUsagePeriodGoesByWeek(t *testing.T) {
	read := usageReadOf(t, &usageLedger{first: "2025-01-01"}, 90)
	weeks := read.buckets()
	if len(weeks) != 13 || comparedDays(read) != 13 {
		t.Fatalf("%d weeks, %d compared", len(weeks), comparedDays(read))
	}
	if days := int(weeks[0].to.Sub(weeks[0].from)/(24*time.Hour)) + 1; days != 6 {
		t.Errorf("the oldest week has %d days", days)
	}
	if last := weeks[12]; last.to != read.to || last.now.CostUSD != 7 || last.now.Sessions != 1 {
		t.Errorf("the last week = %+v", last)
	}
	for _, days := range []int{7, 30} {
		if read := usageReadOf(t, &usageLedger{first: "2025-01-01"}, days); read.weeks != nil || len(read.buckets()) != days {
			t.Errorf("%d days drew %d bars", days, len(read.buckets()))
		}
	}
}

// Weeks and days step over month ends and clock changes without losing a day.
func TestUsageSpansCrossMonthsAndClockChanges(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skipf("no tz data: %v", err)
	}
	from, to := usageRange(time.Date(2026, 10, 1, 15, 0, 0, 0, santiago), 90)
	next := from
	for _, w := range usageSpans(from, to, usageWeekDays) {
		if w.from != next {
			t.Fatalf("a week starts %v, want %v", w.from, next)
		}
		next = w.to.AddDate(0, 0, 1)
	}
	if next != to.AddDate(0, 0, 1) {
		t.Errorf("the weeks end before %v", next)
	}
	if got := usageSpanName(usageDay(t, "2026-02-26"), usageDay(t, "2026-03-04")); got != "Feb 26 to Mar 4" {
		t.Errorf("a week over a month end is %q", got)
	}
	if got := usageSpanName(usageDay(t, "2026-11-21"), usageDay(t, "2026-11-27")); got != "Nov 21 to 27" {
		t.Errorf("a week in a month is %q", got)
	}
}

// A read of an older choice that lands late is dropped.
func TestALateUsageReadIsDropped(t *testing.T) {
	release, landed := make(chan struct{}), make(chan struct{}, 2)
	fetch := func(_ context.Context, o api.UsageReportOptions) (api.UsageReport, error) {
		if o.Project == "old" {
			<-release
		}
		return api.UsageReport{Total: api.UsageFigures{Sessions: len(o.Project)}}, nil
	}
	s := newUsageScreen(new(ui.Root), context.Background(), fetch, func() { landed <- struct{}{} })
	s.setProject("old")
	s.setProject("newer")
	<-landed
	close(release)
	<-landed
	if got := s.current().report.Total.Sessions; got != len("newer") {
		t.Errorf("the screen holds the read of %d letters", got)
	}
}

// Shares never pass 100, anything at all keeps 1, and a sliver keeps an arc.
func TestUsageSharesAndSweeps(t *testing.T) {
	if got := usageShares([]float64{5}, 5); !slices.Equal(got, []int{100}) {
		t.Errorf("one alone = %v", got)
	}
	for _, weights := range [][]float64{{1000, 1, 1, 1}, {1, 1, 1}, {497, 497, 3, 3}} {
		sum := 0
		for _, share := range usageShares(weights, usageSum(weights)) {
			if share < 1 {
				t.Errorf("%v: a share of %d", weights, share)
			}
			sum += share
		}
		if sum != 100 {
			t.Errorf("%v adds up to %d", weights, sum)
		}
	}
	const least = 0.02
	sweeps := usageSweeps([]float64{1000, 1}, least)
	if sweeps[1] != least || math.Abs(usageSum(sweeps)-1) > 1e-9 {
		t.Errorf("sweeps = %v", sweeps)
	}
}

// A provider with nothing read is counted apart, never listed at zero, and the
// ring's parts keep their own sum where a session has two providers.
func TestAUsageProviderWithNoTokensIsNotAZeroSlice(t *testing.T) {
	r := usageSample()
	r.Readout = true
	name := func(kind string) string { return kind }
	for metric, want := range map[usageMetric][2]int{usageByTokens: {2, 3}, usageByCost: {4, 1}, usageByHandsOn: {5, 0}} {
		slices, uncounted := usageSlices(new(ui.Theme), r, metric, name)
		if len(slices) != want[0] || uncounted != want[1] {
			t.Errorf("metric %d: %d slices and %d uncounted, want %v", metric, len(slices), uncounted, want)
		}
	}
}

// The axis steps by round numbers, whole in the metric's own unit.
func TestUsageAxisSteps(t *testing.T) {
	for _, tt := range []struct {
		metric usageMetric
		max    int64
		step   int64
		label  string
	}{
		{usageByCost, 0, 1, "$0.01"},
		{usageByCost, 867, 1000, "$10"},
		{usageByCost, 21, 25, "$0.25"},
		{usageByCost, 1_800_000_00, 2_000_000_00, "$2M"},
		{usageByTokens, 983_000, 1_000_000, "1M"},
		{usageBySessions, 2, 2, "2"},
		{usageByHandsOn, 700, 900, "15m"},
		{usageByHandsOn, 5000, 7200, "2h"},
	} {
		step := tt.metric.step(tt.max)
		if step != tt.step || tt.metric.axis(step, step) != tt.label {
			t.Errorf("%d over %d: step %d %q, want %d %q", tt.metric, tt.max, step, tt.metric.axis(step, step), tt.step, tt.label)
		}
	}
}

// Dates under the chart never meet, whatever the language and the width.
func TestUsageDatesNeverOverlap(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		for _, days := range []int{7, 30, 13} {
			for _, width := range []int{220, 420, 1000} {
				from, to := usageRange(usageDay(t, "2026-12-30"), days)
				buckets := usageSpans(from, to, 1)
				r := newFrameRig(image.Pt(width, 40), func(gtx C, _ *ui.Theme) { usageDates(gtx, th, buckets) })
				r.frame()
				var boxes []image.Rectangle
				for _, n := range r.nodes() {
					if n.Desc.Label != "" {
						boxes = append(boxes, n.Desc.Bounds)
					}
				}
				if len(boxes) < 2 {
					t.Errorf("%d days in %d: %d dates", days, width, len(boxes))
				}
				for i, a := range boxes {
					for _, b := range boxes[:i] {
						if a.Overlaps(b) {
							t.Errorf("%s, %d days in %d: dates at %v and %v meet", i18n.Current(), days, width, a, b)
						}
					}
				}
			}
		}
	})
}

// usageWindow draws the body over read, settled.
func usageWindow(t *testing.T, s *usageScreen, size image.Point, read usageRead) *frameRig {
	t.Helper()
	in := usageInput{name: func(kind string) string { return kind }, look: func(string) string { return "" }}
	root := new(ui.Root)
	s.root = root
	r := newFrameRig(size, func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D { return s.body(gtx, th, read, in) })
	})
	r.settle(t)
	return r
}

func usageSampleRead(t *testing.T) usageRead {
	t.Helper()
	s := newUsageScreen(new(ui.Root), context.Background(), usageSampleFetch("sample", time.Now()), func() {})
	from, to := usageRange(time.Now(), usageDefaultPeriod)
	return s.fetchRead(api.UsageReportOptions{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)}, from, to)
}

// clickRightOf clicks the label drawn on the line of anchor: a choice named as
// a total above it is.
func clickRightOf(t *testing.T, r *frameRig, anchor, label string) {
	t.Helper()
	line := r.glyph(t, anchor).Y
	for _, n := range r.nodes() {
		if n.Desc.Label == label && n.Desc.Bounds.Min.Y > line-10 && n.Desc.Bounds.Min.Y < line+14 {
			at := n.Desc.Bounds.Min.Add(image.Pt(2, 2))
			r.click(t, f32.Pt(float32(at.X), float32(at.Y)))
			r.settle(t)
			return
		}
	}
	t.Fatalf("no %q on %q's line:\n%s", label, anchor, r.drawn())
}

// The chart's choice drives the chart, the ring and the table, which on Model
// has no hands-on column to follow it.
func TestTheUsageChoiceDrivesTheScreen(t *testing.T) {
	s := newUsageScreen(nil, context.Background(), nil, func() {})
	r := usageWindow(t, s, image.Pt(1400, 900), usageSampleRead(t))
	title := "Cost per day"
	for _, tt := range []struct{ label, title, centre string }{
		{"Tokens", "Tokens per day", "44.3M"},
		{"Sessions", "Sessions per day", "126"},
		{"Hands-on", "Hands-on per day", "31h 30m"},
		{"Cost", "Cost per day", "$412.80"},
	} {
		clickRightOf(t, r, title, tt.label)
		title = tt.title
		if !r.shows(title) || !r.shows(tt.centre) {
			t.Errorf("%s: %s", tt.label, r.drawn())
		}
	}
	clickRightOf(t, r, title, "Hands-on")
	if !r.usageHeads("Hands-on") {
		t.Errorf("Project has no hands-on column:\n%s", r.drawn())
	}
	s.tabs.Selected = usageByModel
	r.settle(t)
	if r.usageHeads("Hands-on") {
		t.Errorf("Model has a hands-on column:\n%s", r.drawn())
	}
}

// Hovering the first and the last day names it and the day before it was
// compared with, and the screen at rest asks for no frame.
func TestHoveringTheEndDaysOfTheUsageChart(t *testing.T) {
	read := usageSampleRead(t)
	s := newUsageScreen(nil, context.Background(), nil, func() {})
	r := usageWindow(t, s, image.Pt(1400, 900), read)
	if _, redraw := r.frame(); redraw {
		t.Error("an idle screen asked for a frame")
	}
	first, last := r.glyph(t, usageDate(read.from)), r.glyph(t, usageDate(read.to))
	for _, tt := range []struct {
		day time.Time
		at  image.Point
	}{{read.from, first}, {read.to, image.Pt(last.X+30, last.Y)}} {
		was := usageDate(tt.day.AddDate(0, 0, -usageDefaultPeriod))
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(tt.at.X), float32(tt.at.Y-100))})
		r.settle(t)
		if !r.shows(was) {
			t.Errorf("hovering %s does not name %s:\n%s", usageDate(tt.day), was, r.drawn())
		}
	}
}

// With no account signed in the figures take the whole width.
func TestUsageWithNoPlans(t *testing.T) {
	for _, width := range []int{600, 1400} {
		r := usageWindow(t, newUsageScreen(nil, context.Background(), nil, func() {}), image.Pt(width, 900), usageSampleRead(t))
		if r.shows("Plans") || !r.shows("By provider") || !r.shows("Project") {
			t.Errorf("%d wide, no plans: %s", width, r.drawn())
		}
	}
}
