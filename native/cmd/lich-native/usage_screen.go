package main

import (
	"context"
	"slices"
	"strings"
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
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icUsage      = icons.Lucide("chart-column")
	icUsageCoins = icons.Lucide("coins")
)

var (
	usageTitleSize = unit.Sp(20)
	usagePlansW    = unit.Dp(280)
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

	close, periodClick, projectClick, count ui.Clickable
	periodMenu, projectMenu                 ui.MenuState
	tabs                                    ui.TabsState
	list                                    widget.List
	dayClicks                               []ui.Clickable
	dayTips                                 []ui.Tooltip
	cellTips                                map[string]*ui.Tooltip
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
	projects []projectTab
	plans    []usageAccount
	name     func(kind string) string
	look     func(botID string) string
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
	act.close = s.close.Clicked(gtx)
	act.countCost = s.count.Clicked(gtx)
	read := s.current()
	pullsIsland(gtx, th, th.Background, func(gtx C, th *ui.Theme) D {
		return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return s.header(gtx, th, in.projects) }),
				ui.VGap(6),
				layout.Flexed(1, func(gtx C) D {
					return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
						return s.body(gtx, th, read, in)
					})
				}),
			)
		})
	})
	return act
}

// body is the figures, or what stands in for them, beside the Plans column.
func (s *usageScreen) body(gtx C, th *ui.Theme, read usageRead, in usageInput) D {
	children := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return s.figures(gtx, th, read, in) })}
	if len(in.plans) > 0 {
		children = append(children, ui.Gap(12), ui.FixedColumn(usagePlansW, s.plansColumn(th, in.plans)))
	}
	return layout.Flex{Alignment: layout.Start}.Layout(gtx, children...)
}

// figures is the report: nothing while the first one is read, the reason it
// could not be, or the cost-off state while the readout is off.
func (s *usageScreen) figures(gtx C, th *ui.Theme, read usageRead, in usageInput) D {
	switch {
	case !read.loaded:
		return D{Size: gtx.Constraints.Max}
	case read.err != nil:
		return th.Text(ui.TextSM, i18n.T("usage.readFailed", i18n.Args{"error": backend.ErrorText(read.err)})).Muted().Wrapped().Layout(gtx)
	case !read.report.Readout:
		return s.costOff(gtx, th)
	case read.report.Total.Sessions == 0:
		return th.EmptyState(icUsage, i18n.T("usage.empty"), "", nil).Layout(gtx)
	}
	return s.report(gtx, th, read.report, in)
}

// costOff is the screen while the cost readout is off, when the ledger records
// no cost. It is the one place that state is drawn: the ledger keeps recording
// tokens with the cost off, and whether this state shows them waits on a
// redesign.
func (s *usageScreen) costOff(gtx C, th *ui.Theme) D {
	count := func(gtx C) D {
		b := th.Button(&s.count, i18n.T("usage.costOff.count"))
		b.Size = ui.SizeSM
		return b.Layout(gtx)
	}
	return th.EmptyState(icUsageCoins, i18n.T("usage.costOff.title"), i18n.T("usage.costOff.description"), count).Layout(gtx)
}

// header is the title, then the project and period pickers and the close.
func (s *usageScreen) header(gtx C, th *ui.Theme, projects []projectTab) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		ui.Gap(1.5),
		layout.Flexed(1, th.Text(usageTitleSize, i18n.T("usage.title")).Weight(font.SemiBold).Layout),
		layout.Rigid(func(gtx C) D { return s.projectPicker(gtx, th, projects) }),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D { return s.periodPicker(gtx, th) }),
		ui.Gap(1),
		layout.Rigid(func(gtx C) D {
			b := th.Button(&s.close, "")
			b.Icon, b.Variant, b.Size = icPullX, ui.VariantGhost, ui.SizeIconSM
			return b.Layout(gtx)
		}),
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
	b.Icon, b.Variant, b.Size = icPullDown, ui.VariantGhost, ui.SizeSM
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
	blocks := []layout.Widget{th.Text(ui.Text2XS, strings.ToUpper(i18n.T("usage.plans"))).Weight(font.SemiBold).Muted().Layout}
	for _, p := range plans {
		blocks = append(blocks, usagePlanBlock(th, p))
	}
	return ui.Stack(7, blocks...)
}

// usagePlanBlock is one account: its provider's mark, name and plan, then a
// gauge per window.
func usagePlanBlock(th *ui.Theme, p usageAccount) layout.Widget {
	head := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, p.plan.Provider, ui.Space(3.5), markPixel) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, joinNonEmpty(" · ", p.plan.Name, p.profile)).Weight(font.Medium).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, p.plan.Plan).Muted().Truncated().Layout),
		)
	}
	return func(gtx C) D {
		lines := []layout.Widget{head}
		for _, g := range quotaGauges(rankedWindows(p.plan), gtx.Now) {
			lines = append(lines, usageGaugeRow(th, g))
		}
		return ui.Stack(2.5, lines...)(gtx)
	}
}

// usageGaugeRow is a window on one line: its name, the bar and share in the
// tone of how full it is, and when it resets; a locked one in Destructive.
func usageGaugeRow(th *ui.Theme, g quotaGauge) layout.Widget {
	fg := contextBarColor(th, g.Percent)
	if g.Locked != "" {
		fg = th.Destructive
	}
	return ui.GaugeRowStyle{
		LabelW: ui.Space(20), ReadingW: ui.Space(10), LeftW: ui.Space(16),
		Label:   th.Text(ui.TextXS, g.Label).Muted().Truncated().Layout,
		Bar:     func(gtx C) D { return th.GaugeBar(gtx, g.Percent, fg) },
		Reading: th.Text(ui.TextXS, g.Reading).In(fg).Layout,
		Left:    th.Text(ui.TextXS, g.Left).Muted().Layout,
	}.Layout
}
