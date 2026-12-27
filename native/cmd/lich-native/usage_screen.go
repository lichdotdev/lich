package main

import (
	"context"
	"image"
	"slices"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	usageSideW = unit.Dp(312)
	// usageSplitW is the narrowest body that holds the chart beside the side
	// column; a narrower one stacks the islands.
	usageSplitW = unit.Dp(960)
	// usageHalfW is the narrowest island By provider and Plans share a line in.
	usageHalfW = unit.Dp(280)
	// The gauges' label column grows for a longer language, and stops where the
	// bar would be too short to read.
	usageLabelMin = ui.Space(20)
	usageLabelMax = ui.Space(24)
)

// usageScreen is the Usage screen, drawn over the stage like Pulls: what the
// daily usage ledger adds up to over a period, and the live plan readings
// beside it, each block an island.
type usageScreen struct {
	root       *ui.Root
	fetch      func(context.Context, api.UsageReportOptions) (api.UsageReport, error)
	ctx        context.Context
	invalidate func()

	open    bool
	period  int    // days, ending today
	project string // a project id, "" for all of them

	// metric is what the chart counts; metricFor is what it shows.
	metric usageMetric

	periodClick, projectClick, count ui.Clickable
	periodMenu, projectMenu          ui.MenuState
	tabs, metricTabs                 ui.TabsState
	list                             widget.List
	chartMemo, ringMemo              ui.Memo
	dayClicks                        []ui.Clickable
	dayTips                          []ui.Tooltip
	// above is how much of the line of islands being laid out is scrolled off
	// the top of the body.
	above    int
	cellTips map[string]*ui.Tooltip
	// unwatch stops the plan readings the Plans column keeps current, by key.
	unwatch map[string]func()

	mu   sync.Mutex
	seq  int
	read usageRead
	// pinned holds a -usage shot's sample against the backend's own report.
	pinned bool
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
		read := s.fetchRead(opts, from, to)
		s.mu.Lock()
		if seq == s.seq {
			read.seq = seq
			s.read = read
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
	gtx.Constraints.Min = gtx.Constraints.Max
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.Y = gtx.Dp(ui.ScreenHeaderHeight) + 2*gtx.Dp(ui.Space(2))
			return pullsIsland(gtx, th, th.Sidebar, func(gtx C, th *ui.Theme) D { return s.header(gtx, th, in.projects) })
		}),
		layout.Rigid(layout.Spacer{Height: gutter}.Layout),
		layout.Flexed(1, func(gtx C) D { return s.body(gtx, th, read, in) }),
	)
	return act
}

// usagePart is what one island of the screen holds, drawn on its theme.
type usagePart func(gtx C, th *ui.Theme) D

// usageParts are the screen's islands under the header, plans nil with no
// account signed in.
type usageParts struct {
	totals                        []usagePart
	chart, provider, table, plans usagePart
}

// body is the figures, or what stands in for them, beside or over the Plans.
func (s *usageScreen) body(gtx C, th *ui.Theme, read usageRead, in usageInput) D {
	var plans usagePart
	if len(in.plans) > 0 {
		plans = usagePlansPart(in.plans)
	}
	switch {
	case !read.loaded:
		parts := s.skeletonParts()
		parts.plans = plans
		return s.page(gtx, th, parts)
	case read.err != nil:
		return usageNotice(gtx, th, plans, func(gtx C, th *ui.Theme) D {
			notice := th.Text(ui.TextSM, i18n.T("usage.readFailed", i18n.Args{"error": backend.ErrorText(read.err)})).Muted().Wrapped()
			size := gtx.Constraints.Min
			gtx.Constraints.Min = image.Point{}
			layout.UniformInset(ui.Space(4)).Layout(gtx, notice.Layout)
			return D{Size: size}
		})
	case read.empty():
		return usageNotice(gtx, th, plans, func(gtx C, th *ui.Theme) D {
			gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
			return th.EmptyState(icRailUsage, i18n.T("usage.empty"), "", nil).Layout(gtx)
		})
	}
	if read.to.IsZero() {
		read.from, read.to = usageRange(time.Now(), s.period)
	}
	parts := s.report(read, in)
	parts.plans = plans
	return s.page(gtx, th, parts)
}

// usageNotice is the island that says why there are no figures, with the Plans
// beside it or under it.
func usageNotice(gtx C, th *ui.Theme, plans usagePart, notice usagePart) D {
	height := gtx.Constraints.Max.Y
	switch {
	case plans == nil:
		return usageIslands(gtx, th, height, []int{0}, notice)
	case gtx.Constraints.Max.X >= gtx.Dp(usageSplitW):
		return usageIslands(gtx, th, height, []int{0, gtx.Dp(usageSideW)}, notice, plans)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return usageIslands(gtx, th, gtx.Constraints.Max.Y, []int{0}, notice) }),
		layout.Rigid(layout.Spacer{Height: gutter}.Layout),
		layout.Rigid(func(gtx C) D { return usageIslands(gtx, th, 0, []int{0}, plans) }),
	)
}

// usageLine is a line of islands: widths as usageIslands takes them.
type usageLine struct {
	widths []int
	parts  []usagePart
}

// lines are the islands in the order they stack, in a body w wide.
func (p usageParts) lines(gtx C, w int) []usageLine {
	var lines []usageLine
	add := func(widths []int, parts ...usagePart) { lines = append(lines, usageLine{widths, parts}) }
	wide, side := w >= gtx.Dp(usageSplitW), gtx.Dp(usageSideW)
	perLine := 2
	if wide {
		perLine = len(p.totals)
	}
	for totals := range slices.Chunk(p.totals, perLine) {
		add(make([]int, len(totals)), totals...)
	}
	switch {
	case wide:
		add([]int{0, side}, p.chart, p.provider)
	case p.plans != nil && w >= 2*gtx.Dp(usageHalfW)+gtx.Dp(gutter):
		add([]int{0}, p.chart)
		add([]int{0, 0}, p.provider, p.plans)
	default:
		add([]int{0}, p.chart)
		add([]int{0}, p.provider)
		if p.plans != nil {
			add([]int{0}, p.plans)
		}
	}
	if wide && p.plans != nil {
		add([]int{0, side}, p.table, p.plans)
	} else {
		add([]int{0}, p.table)
	}
	return lines
}

// page stacks the islands a gutter apart and scrolls them as one. In a wide
// body the table's line takes what is left of the window.
func (s *usageScreen) page(gtx C, th *ui.Theme, p usageParts) D {
	view := gtx.Constraints.Max.Y
	lines := p.lines(gtx, gtx.Constraints.Max.X)
	fill := gtx.Constraints.Max.X >= gtx.Dp(usageSplitW)
	return th.ThinScrollArea(&s.list).Layout(gtx, 1, func(gtx C, _ int) D {
		y, gap := 0, gtx.Dp(gutter)
		for i, line := range lines {
			minH := 0
			if fill && i == len(lines)-1 {
				minH = max(view-y, 0)
			}
			s.above = s.list.Position.Offset - y
			at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			y += usageIslands(gtx, th, minH, line.widths, line.parts...).Size.Y
			at.Pop()
			if i < len(lines)-1 {
				y += gap
			}
		}
		return D{Size: image.Pt(gtx.Constraints.Max.X, y)}
	})
}

// usageIslands lays islands side by side a gutter apart, each as tall as the
// tallest and at least minH. A width of 0 shares what the others leave.
func usageIslands(gtx C, th *ui.Theme, minH int, widths []int, parts ...usagePart) D {
	gap := gtx.Dp(gutter)
	left, shares := gtx.Constraints.Max.X-gap*(len(parts)-1), 0
	for _, w := range widths {
		if w == 0 {
			shares++
		}
		left -= w
	}
	on := th.On(th.Sidebar)
	calls := make([]op.CallOp, len(parts))
	widths = slices.Clone(widths)
	height := minH
	for i, part := range parts {
		if widths[i] == 0 {
			widths[i] = max(left, 0) / shares
			left -= widths[i]
			shares--
		}
		inner := gtx
		inner.Constraints = layout.Constraints{Min: image.Pt(widths[i], minH), Max: image.Pt(widths[i], unboundedHeight)}
		macro := op.Record(gtx.Ops)
		height = max(height, part(inner, on).Size.Y)
		calls[i] = macro.Stop()
	}
	x := 0
	for i := range parts {
		box := gtx
		box.Constraints = layout.Exact(image.Pt(widths[i], height))
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		pullsIsland(box, th, th.Sidebar, func(gtx C, _ *ui.Theme) D {
			calls[i].Add(gtx.Ops)
			return D{Size: gtx.Constraints.Max}
		})
		at.Pop()
		x += widths[i] + gap
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, height)}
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
