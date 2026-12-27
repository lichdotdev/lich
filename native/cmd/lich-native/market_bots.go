package main

import (
	"image"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// sectionBots is the Marketplace's Bots page, botsCatalogKey its search
// result; nothing is stored under it.
const (
	sectionBots    = "bots"
	botsCatalogKey = "bots.catalog"
)

var (
	// marketRoutinesW is the column of a template's routines, beside its
	// instructions.
	marketRoutinesW = ui.Space(86)
)

// botsMarket is the Marketplace's Bots page: the catalog, its search and the
// template whose page is open.
type botsMarket struct {
	catalog *botCatalogStore
	// use opens New bot filled from a template; canUse is whether New bot has
	// a project to open in.
	use    func(api.BotTemplate)
	canUse func() bool

	query             widget.Editor
	clearQuery, retry ui.Clickable
	back, headUse     ui.Clickable
	shownQuery        string
	// detail is the id of the template whose page is open, "" for the list.
	detail string
	rows   map[string]*botRowState
	// routines unfold the prompts of the open page, unfolded by index.
	routines []ui.Clickable
	unfolded map[int]bool
}

type botRowState struct {
	row marketRowState
	use ui.Clickable
}

func (b *botsMarket) row(id string) *botRowState {
	if b.rows == nil {
		b.rows = map[string]*botRowState{}
	}
	r, ok := b.rows[id]
	if !ok {
		r = new(botRowState)
		b.rows[id] = r
	}
	return r
}

func (b *botsMarket) show(id string) {
	b.detail, b.routines, b.unfolded = id, nil, map[int]bool{}
}

// botsMatching is the templates whose name, role or line holds query.
func botsMatching(bots []api.BotTemplate, query string) []api.BotTemplate {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []api.BotTemplate
	for _, t := range bots {
		for _, field := range []string{t.Name, t.Role, t.Line} {
			if strings.Contains(strings.ToLower(field), query) {
				out = append(out, t)
				break
			}
		}
	}
	return out
}

// botCategories is the catalog's headings, in the order it first names them.
func botCategories(bots []api.BotTemplate) []string {
	var out []string
	for _, t := range bots {
		if !slices.Contains(out, t.Category) {
			out = append(out, t.Category)
		}
	}
	return out
}

func (s *settingsScreen) botsPageRows(th *ui.Theme) []layout.Widget {
	b := &s.bots
	if b.catalog == nil {
		return nil
	}
	cat, readErr := b.catalog.read()
	if b.detail != "" && cat != nil {
		if i := slices.IndexFunc(cat.Bots, func(t api.BotTemplate) bool { return t.ID == b.detail }); i >= 0 {
			return s.botDetail(th, cat.Bots[i])
		}
		b.detail = "" // the catalog no longer lists it
	}
	b.shownQuery = b.query.Text()
	rows := []layout.Widget{marketTitle(th, i18n.T("settings.botsPage.title")), s.botSearch(th)}
	switch {
	case cat == nil && readErr != "":
		return append(rows, ui.Stack(0, marketGap, marketReadFailed(th, &b.retry, i18n.T("settings.botsPage.readFailed"), readErr, b.catalog.refresh)))
	case cat == nil:
		return append(rows, ui.Stack(0, marketGap, marketGrid(4, func(gtx C, _ int) D { return marketSkeleton(gtx, th) })))
	}
	shown := botsMatching(cat.Bots, b.shownQuery)
	for _, category := range botCategories(shown) {
		var in []api.BotTemplate
		for _, t := range shown {
			if t.Category == category {
				in = append(in, t)
			}
		}
		rows = append(rows, marketHeading(th, category, nil),
			marketGrid(len(in), func(gtx C, i int) D { return s.botRow(gtx, th, in[i]) }))
	}
	if len(shown) == 0 {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Top: ui.Space(4)}.Layout(gtx, th.Text(ui.TextSM, i18n.T("settings.botsPage.noMatch")).Muted().Layout)
		})
	}
	return rows
}

func marketGap(gtx C) D { return D{Size: image.Pt(0, gtx.Dp(marketSectionGap))} }

func (s *settingsScreen) botSearch(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		b := &s.bots
		d := marketSearch(gtx, th, &b.query, &b.clearQuery, i18n.T("settings.botsPage.search"))
		if b.query.Text() != b.shownQuery {
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
}

// botPicture is a look centred on a cover, at New bot's size: its frame is
// taller than the cover, the transparent margin hanging out of it.
func botPicture(look string) layout.Widget {
	return func(gtx C) D {
		size, box := gtx.Constraints.Max, gtx.Dp(lookLarge)
		defer op.Offset(size.Sub(image.Pt(box, box)).Div(2)).Push(gtx.Ops).Pop()
		drawLook(gtx, look, botPose{name: poseIdle, still: true}, lookLarge)
		return D{Size: size}
	}
}

// botUse is a template's Use, nothing while New bot has no project to open in.
func (s *settingsScreen) botUse(th *ui.Theme, click *ui.Clickable, t api.BotTemplate, v ui.Variant) []layout.Widget {
	if s.bots.canUse == nil || !s.bots.canUse() {
		return nil
	}
	return []layout.Widget{func(gtx C) D {
		if click.Clicked(gtx) {
			s.bots.use(t)
			gtx.Execute(op.InvalidateCmd{})
		}
		b := th.Button(click, i18n.T("settings.botsPage.use"))
		b.Variant, b.Size = v, ui.SizeSM
		return b.Layout(gtx)
	}}
}

func (s *settingsScreen) botRow(gtx C, th *ui.Theme, t api.BotTemplate) D {
	r := s.bots.row(t.ID)
	if r.row.open.Clicked(gtx) {
		s.bots.show(t.ID)
		gtx.Execute(op.InvalidateCmd{})
	}
	wakes := i18n.T("settings.botsPage.whenAsked")
	if len(t.Routines) > 0 {
		wakes = templateWhen(t.Routines[0])
	}
	picture := botPicture(t.Look)
	return marketRow{
		state: &r.row, name: t.Name, bare: true,
		cover: func(gtx C, _ *ui.Theme) D { return picture(gtx) },
		desc:  func(gtx C, th *ui.Theme) D { return th.Text(ui.TextXS, t.Line).Muted().Wrapped().Layout(gtx) },
		meta: func(gtx C, th *ui.Theme) D {
			return th.Text(ui.Text2XS, t.Role+" · "+wakes).In(th.Dim()).Truncated().Layout(gtx)
		},
		actions: func(th *ui.Theme) []layout.Widget { return s.botUse(th, &r.use, t, ui.VariantSecondary) },
	}.layout(gtx, th)
}

// botDetail is a template's page: the way back, its head, its whole
// instructions and its routines.
func (s *settingsScreen) botDetail(th *ui.Theme, t api.BotTemplate) []layout.Widget {
	b := &s.bots
	if len(b.routines) != len(t.Routines) {
		b.routines = make([]ui.Clickable, len(t.Routines))
	}
	line, size := utf8.DecodeRuneInString(t.Line)
	said := t.Role + " · " + string(unicode.ToLower(line)) + t.Line[size:]
	return []layout.Widget{
		func(gtx C) D {
			if b.back.Clicked(gtx) {
				b.detail = ""
				gtx.Execute(op.InvalidateCmd{})
			}
			return marketBackButton(gtx, th, &b.back, i18n.T("settings.botsPage.title"))
		},
		func(gtx C) D {
			picture := func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(marketCoverW), gtx.Dp(marketCoverH)))
				return botPicture(t.Look)(gtx)
			}
			return marketHead(gtx, th, picture, t.Name, false, said, "", s.botUse(th, &b.headUse, t, ui.VariantDefault))
		},
		func(gtx C) D {
			return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D { return s.botBody(gtx, th, t) })
		},
	}
}

// botBody is the instructions with the routines beside them, under them where
// the page is narrow.
func (s *settingsScreen) botBody(gtx C, th *ui.Theme, t api.BotTemplate) D {
	heading := func(key string, w layout.Widget) layout.Widget {
		return func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(marketHeading(th, i18n.T(key), nil)), layout.Rigid(w))
		}
	}
	instructions := heading("settings.botsPage.instructions", botInstructions(th, t.Instructions))
	routines := heading("settings.botsPage.routines", s.botRoutines(th, t.Routines))
	if gtx.Constraints.Max.X < gtx.Dp(marketTwoColumns) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(instructions), layout.Rigid(routines))
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, instructions), ui.Gap(8),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(marketRoutinesW), gtx.Dp(marketRoutinesW)
			return routines(gtx)
		}))
}

// botInstructions is a template's instructions, whole, one paragraph a line.
func botInstructions(th *ui.Theme, text string) layout.Widget {
	on := th.On(th.Background)
	var lines []layout.Widget
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, on.Text(ui.TextSM, line).Wrapped().Layout)
		}
	}
	return func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusMenu) },
			func(gtx C) D { return layout.UniformInset(ui.Space(4)).Layout(gtx, ui.Stack(3, lines...)) })
	}
}

// botRoutines are a template's routines, each unfolding its prompt on a click.
func (s *settingsScreen) botRoutines(th *ui.Theme, routines []api.TemplateRoutine) layout.Widget {
	if len(routines) == 0 {
		return th.Text(ui.TextSM, i18n.T("settings.botsPage.whenAsked")).Muted().Layout
	}
	rows := make([]layout.Widget, len(routines))
	for i, r := range routines {
		rows[i] = func(gtx C) D { return s.botRoutine(gtx, th, i, r) }
	}
	return ui.Stack(3, rows...)
}

func (s *settingsScreen) botRoutine(gtx C, th *ui.Theme, i int, r api.TemplateRoutine) D {
	b := &s.bots
	click := &b.routines[i]
	if click.Clicked(gtx) {
		b.unfolded[i] = !b.unfolded[i]
		gtx.Execute(op.InvalidateCmd{})
	}
	chevron := icChevronRight
	if b.unfolded[i] {
		chevron = icChevronDown
	}
	return click.Layout(gtx, func(gtx C) D {
		pointer.CursorPointer.Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(inNodeColumn(func(gtx C) D {
				return layout.Inset{Top: ui.Space(0.5)}.Layout(gtx, iconGlyph(routineGlyph(r.Routine("")), th.MutedForeground))
			})),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				lines := []layout.Widget{
					th.Text(ui.TextSM, r.Name).Weight(font.Medium).Wrapped().Layout,
					th.Text(ui.TextXS, templateWhenFull(r)).Muted().Wrapped().Layout,
				}
				if b.unfolded[i] {
					lines = append(lines, th.Text(ui.TextXS, r.Prompt).Wrapped().Layout)
				}
				return ui.Stack(1, lines...)(gtx)
			}),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: ui.Space(0.5)}.Layout(gtx, iconGlyph(chevron, th.Dim()))
			}),
		)
	})
}

// templateWhen is what wakes a routine, as a listing says it.
func templateWhen(r api.TemplateRoutine) string {
	switch {
	case r.Event == api.EventPROpened:
		return i18n.T("settings.botsPage.onPullRequest")
	case r.Event == api.EventIssueOpened:
		return i18n.T("settings.botsPage.onIssue")
	case r.Event == api.EventRunFinished && r.Filter.Failed:
		return i18n.T("settings.botsPage.onFailedRun")
	case r.Event != "":
		return eventTitle(r.Event)
	}
	if said, ok := daysEvery(r); ok {
		return said
	}
	return routineSentence(r.Routine(""))
}

// templateWhenFull is templateWhen with the hour, or with all that narrows an
// event: what the person agrees to.
func templateWhenFull(r api.TemplateRoutine) string {
	if r.Event == "" {
		said, ok := daysEvery(r)
		if !ok {
			return routineSentence(r.Routine(""))
		}
		return i18n.T("settings.botsPage.atTime", i18n.Args{"when": said, "time": strings.TrimPrefix(r.Clock, "0")})
	}
	parts := []string{templateWhen(r)}
	switch r.Filter.Base {
	case "":
	case api.BranchDefault:
		parts = append(parts, i18n.T("settings.botsPage.defaultBranch"))
	default:
		parts = append(parts, i18n.T("bots.routine.into", i18n.Args{"base": r.Filter.Base}))
	}
	if r.Filter.Label != "" {
		parts = append(parts, i18n.T("settings.botsPage.label", i18n.Args{"label": r.Filter.Label}))
	}
	if r.Filter.Writers {
		parts = append(parts, i18n.T("settings.botsPage.writers"))
	}
	if r.Filter.Drafts {
		parts = append(parts, i18n.T("settings.botsPage.drafts"))
	}
	return strings.Join(parts, i18n.T("bots.routine.separator"))
}

// daysEvery is "Every weekday" and its like for a clock routine on every day,
// the weekdays or one day; false for any other.
func daysEvery(r api.TemplateRoutine) (string, bool) {
	days := slices.Sorted(slices.Values(r.Days))
	switch {
	case r.Clock == "":
		return "", false
	case len(days) == 0 || len(days) == len(weekOrder):
		return i18n.T("settings.botsPage.everyDay"), true
	case slices.Equal(days, []int{1, 2, 3, 4, 5}):
		return i18n.T("settings.botsPage.everyWeekday"), true
	case len(days) == 1:
		if names := strings.Split(i18n.T("settings.botsPage.everyOn"), ","); days[0] < len(names) {
			return names[days[0]], true
		}
	}
	return "", false
}
