package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	usagePlansW = unit.Dp(280)
	// usageSplitW is the narrowest body that holds the table beside the Plans
	// column; a narrower one stacks the plans under the table.
	usageSplitW     = unit.Dp(860)
	usageBodyTop    = ui.Space(2)
	usageBodyBottom = ui.Space(4)
	// The gauges' label column grows for a longer language, and stops where the
	// bar would be too short to read.
	usageLabelMin = ui.Space(20)
	usageLabelMax = ui.Space(24)
)

// usageScreen is the Usage screen, drawn over the stage like Pulls: what the
// daily usage ledger adds up to over a period, and the live plan readings
// beside it.
type usageScreen struct {
	root       *ui.Root
	fetch      func(context.Context, api.UsageReportOptions) (api.UsageReport, error)
	ctx        context.Context
	invalidate func()

	open    bool
	period  int    // days, ending today
	project string // a project id, "" for all of them

	periodClick, projectClick, count ui.Clickable
	periodMenu, projectMenu          ui.MenuState
	tabs                             ui.TabsState
	list                             widget.List
	dayClicks                        []ui.Clickable
	dayTips                          []ui.Tooltip
	cellTips                         map[string]*ui.Tooltip
	// unwatch stops the plan readings the Plans column keeps current, by key.
	unwatch map[string]func()

	mu   sync.Mutex
	seq  int
	read usageRead
	// pinned holds a -usage shot's sample against the backend's own report.
	pinned bool
}

// usageRead is the last report the backend answered, loaded false until the
// first lands.
type usageRead struct {
	report api.UsageReport
	loaded bool
	err    error
}

// usageInput is what the window hands the screen each frame.
type usageInput struct {
	// fieldHeld is whether a field holds the keyboard, whose Esc is not the screen's.
	fieldHeld bool
	projects  []projectTab
	plans     []usageAccount
	name      func(kind string) string
	look      func(botID string) string
}

// usageAccount is one logged-in account's plan reading; profile is the profile's
// name, "" for the machine's own login.
type usageAccount struct {
	plan    backend.QuotaPlan
	profile string
}

// usageAction is what the screen asked of the window this frame.
type usageAction struct {
	close, countCost bool
}

func newUsageScreen(root *ui.Root, ctx context.Context, fetch func(context.Context, api.UsageReportOptions) (api.UsageReport, error), invalidate func()) *usageScreen {
	s := &usageScreen{root: root, ctx: ctx, fetch: fetch, invalidate: invalidate, period: usageDefaultPeriod,
		cellTips: map[string]*ui.Tooltip{}, unwatch: map[string]func(){}}
	s.list.Axis = layout.Vertical
	return s
}

func (s *usageScreen) show() {
	s.open = true
	s.reload()
}

// hide closes the screen and stops the plan readings it kept current.
func (s *usageScreen) hide() {
	if s == nil {
		return
	}
	s.open = false
	s.follow(nil, nil)
}

// follow keeps a reading current for each of keys and lets the others go.
func (s *usageScreen) follow(keys []string, watch func(string) func()) {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	for k, unwatch := range s.unwatch {
		if !want[k] {
			unwatch()
			delete(s.unwatch, k)
		}
	}
	for k := range want {
		if s.unwatch[k] == nil {
			s.unwatch[k] = watch(k)
		}
	}
}

// reload asks for the report of the period and project picked now; the last
// one stays on screen until it lands.
func (s *usageScreen) reload() {
	s.mu.Lock()
	if s.pinned {
		s.mu.Unlock()
		return
	}
	s.seq++
	seq := s.seq
	from, to := usageRange(time.Now(), s.period)
	opts := api.UsageReportOptions{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Project: s.project}
	s.mu.Unlock()
	go func() {
		report, err := s.fetch(s.ctx, opts)
		s.mu.Lock()
		if seq == s.seq {
			s.read = usageRead{report: report, loaded: true, err: err}
		}
		s.mu.Unlock()
		s.invalidate()
	}()
}

func (s *usageScreen) current() usageRead {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read
}

func (s *usageScreen) layout(gtx C, th *ui.Theme, in usageInput) usageAction {
	var act usageAction
	act.close = !th.Overlays.Open() && !in.fieldHeld && escapePressed(gtx)
	act.countCost = s.count.Clicked(gtx)
	read := s.current()
	pullsIsland(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return s.header(gtx, th, in.projects) }),
			layout.Flexed(1, func(gtx C) D {
				body := layout.Inset{Top: usageBodyTop, Left: ui.Space(4), Right: ui.Space(4), Bottom: usageBodyBottom}
				return body.Layout(gtx, func(gtx C) D { return s.body(gtx, th, read, in) })
			}),
		)
	})
	return act
}

// body is the figures, or what stands in for them, beside the Plans column.
func (s *usageScreen) body(gtx C, th *ui.Theme, read usageRead, in usageInput) D {
	// The first read stacks as the table it stands for does, so nothing moves
	// when it lands.
	table := !read.loaded || read.err == nil && !read.empty()
	if len(in.plans) == 0 || table && gtx.Constraints.Max.X < gtx.Dp(usageSplitW) {
		return s.figures(gtx, th, read, in)
	}
	plans := s.plansColumn(th, in.plans)
	// The plans the figures are handed are the ones the report draws itself.
	in.plans = nil
	return layout.Flex{Alignment: layout.Start}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return s.figures(gtx, th, read, in) }),
		ui.Gap(6),
		ui.FixedColumn(usagePlansW, plans),
	)
}

// empty is a read that answered with nothing counted.
func (r usageRead) empty() bool {
	return r.loaded && r.err == nil && r.report.Total.Sessions == 0
}

// figures is the report, its skeleton while the first one is read, or the
// reason it could not be.
func (s *usageScreen) figures(gtx C, th *ui.Theme, read usageRead, in usageInput) D {
	switch {
	case !read.loaded:
		return s.skeleton(gtx, th, in)
	case read.err != nil:
		notice := th.Text(ui.TextSM, i18n.T("usage.readFailed", i18n.Args{"error": backend.ErrorText(read.err)})).Muted().Wrapped()
		return layout.Inset{Top: ui.Space(1)}.Layout(gtx, notice.Layout)
	case read.empty():
		// The empty screen centres in the island, so it leaves under it what
		// the header and the body's insets take more over it.
		under := layout.Inset{Bottom: ui.ScreenHeaderHeight + 2*ui.Space(2) + usageBodyTop - usageBodyBottom}
		return under.Layout(gtx, th.EmptyState(icRailUsage, i18n.T("usage.empty"), "", nil).Layout)
	}
	return s.report(gtx, th, read.report, in)
}

// header is the screen's line: the project and period pickers at its end.
func (s *usageScreen) header(gtx C, th *ui.Theme, projects []projectTab) D {
	return th.ScreenHeader(gtx, i18n.T("usage.title"),
		// What the period picker leaves: a long project name is cut to it.
		layout.Flexed(1, func(gtx C) D {
			return layout.E.Layout(gtx, func(gtx C) D { return s.projectPicker(gtx, th, projects) })
		}),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return s.periodPicker(gtx, th) }),
	)
}

func (s *usageScreen) projectPicker(gtx C, th *ui.Theme, projects []projectTab) D {
	s.dropClosedProject(projects)
	pick := func(id string) func() { return func() { s.setProject(id) } }
	label := i18n.T("usage.allProjects")
	entries := []ui.MenuEntry{{Kind: ui.MenuRadioItem, Label: label, Checked: s.project == "", OnClick: pick("")}}
	for _, p := range projects {
		if p.ID == s.project {
			label = p.Name
		}
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuRadioItem, Label: p.Name, Checked: p.ID == s.project, OnClick: pick(p.ID)})
	}
	return s.picker(gtx, th, &s.projectClick, &s.projectMenu, label, entries)
}

func (s *usageScreen) periodPicker(gtx C, th *ui.Theme) D {
	entries := make([]ui.MenuEntry, len(usagePeriods))
	for i, n := range usagePeriods {
		entries[i] = ui.MenuEntry{Kind: ui.MenuRadioItem, Label: usagePeriodLabel(n), Checked: n == s.period, OnClick: func() { s.setPeriod(n) }}
	}
	return s.picker(gtx, th, &s.periodClick, &s.periodMenu, usagePeriodLabel(s.period), entries)
}

func (s *usageScreen) picker(gtx C, th *ui.Theme, click *ui.Clickable, menu *ui.MenuState, label string, entries []ui.MenuEntry) D {
	b := th.Button(click, label)
	b.TrailingIcon, b.Variant, b.Size = icPullDown, ui.VariantGhost, ui.SizeSM
	return th.DropdownMenu(s.root, menu, entries).Layout(gtx, b.Layout)
}

// setProject and setPeriod are the pickers' choices. They write under the
// lock: Count cost reloads from a goroutine of its own, which reads them.
func (s *usageScreen) setProject(id string) {
	s.mu.Lock()
	s.project = id
	s.mu.Unlock()
	s.reload()
}

func (s *usageScreen) setPeriod(days int) {
	s.mu.Lock()
	s.period = days
	s.mu.Unlock()
	s.reload()
}

// dropClosedProject puts the filter back on every project once the one it
// names is no longer open: the picker could not name it, and would read All
// projects over figures still narrowed to it.
func (s *usageScreen) dropClosedProject(projects []projectTab) {
	if s.project == "" || slices.ContainsFunc(projects, func(p projectTab) bool { return p.ID == s.project }) {
		return
	}
	s.setProject("")
}

func usagePeriodLabel(days int) string {
	return i18n.T("usage.period.lastDays", i18n.Args{"count": days})
}

// plansColumn is every logged-in account's plan as it reads now. There is no
// history of a plan to chart, so it is the reading alone.
func (s *usageScreen) plansColumn(th *ui.Theme, plans []usageAccount) layout.Widget {
	heading := th.SectionHeading(i18n.T("usage.plans"))
	heading.Inset = layout.Inset{Bottom: ui.Space(0.5)}
	return func(gtx C) D {
		labelW := usageLabelW(gtx, th, plans)
		blocks := []layout.Widget{heading.Layout}
		for _, p := range plans {
			blocks = append(blocks, usagePlanCard(th, p, labelW))
		}
		return ui.Stack(2, blocks...)(gtx)
	}
}

// usageLabelW is the gauges' label column, the same on every card: the widest
// window name they list, between usageLabelMin and usageLabelMax.
func usageLabelW(gtx C, th *ui.Theme, plans []usageAccount) unit.Dp {
	w := gtx.Dp(usageLabelMin)
	for _, p := range plans {
		for _, g := range quotaGauges(p.plan, gtx.Now) {
			w = max(w, textWidth(gtx, th.Text(ui.TextXS, g.Label)))
		}
	}
	return min(gtx.Metric.PxToDp(w), usageLabelMax)
}

// usagePlanCard is one account: its provider's mark, name and plan, then a
// gauge per window.
func usagePlanCard(th *ui.Theme, p usageAccount, labelW unit.Dp) layout.Widget {
	fill := th.Over(th.Card)
	th = th.On(fill)
	head := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.plan.Provider, ui.Space(3.5), markPixel) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, joinNonEmpty(" · ", p.plan.Name, p.profile)).Weight(font.SemiBold).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, p.plan.Plan).Muted().Truncated().Layout),
		)
	}
	return func(gtx C) D {
		lines := []layout.Widget{head}
		for _, g := range quotaGauges(rankedWindows(p.plan), gtx.Now) {
			lines = append(lines, usageGaugeRow(th, g, labelW))
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusXL) },
			func(gtx C) D { return layout.UniformInset(ui.Space(3)).Layout(gtx, ui.Stack(3, lines...)) },
		)
	}
}

// usageGaugeRow is a window on one line: its name, the bar and share in the
// tone of how full it is, and when it resets; a locked one in Destructive.
func usageGaugeRow(th *ui.Theme, g quotaGauge, labelW unit.Dp) layout.Widget {
	bar := contextBarColor(th, g.Percent)
	ink := bar
	if bar == th.Foreground {
		ink = th.Soft()
	}
	if g.Locked != "" {
		bar, ink = th.Destructive, th.Destructive
	}
	return ui.GaugeRowStyle{
		// The reading holds "locked" as well as a share.
		LabelW: labelW, ReadingW: ui.Space(10), LeftW: ui.Space(12),
		Label:   th.Text(ui.TextXS, g.Label).Muted().Truncated().Layout,
		Bar:     func(gtx C) D { return th.GaugeBar(gtx, g.Percent, bar) },
		Reading: th.Text(ui.Text2XS, g.Reading).Mono().In(ink).Layout,
		Left:    th.Text(ui.Text2XS, g.Left).Mono().In(th.Dim()).Layout,
	}.Layout
}
