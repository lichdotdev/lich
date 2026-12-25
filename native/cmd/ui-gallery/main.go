// ui-gallery is a standalone window that shows every primitive of package ui
// in each of its variants and states, fully interactive, so the kit can be
// judged without the lich backend.
package main

import (
	"flag"
	"log"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/internal/shot"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	flagShot       = flag.String("shot", "", "write a PNG of the page drawn -shot-after into the run, then exit")
	flagAfter      = flag.Duration("shot-after", time.Second, "when to take -shot")
	flagShotHeight = flag.Int("shot-height", 0, "height in px of the -shot render, 0 for the window's; the page scrolls, so a shot of all of it is taller")
)

type (
	C = layout.Context
	D = layout.Dimensions
)

// pagePad is the margin around the two columns of sections.
const pagePad unit.Dp = 24

func main() {
	flag.Parse()
	if _, ok := toastPositions[*flagToastsAt]; !ok {
		log.Fatalf("-toasts-at %q: want top-right, top-left, bottom-right or bottom-left", *flagToastsAt)
	}
	go func() {
		w := new(app.Window)
		w.Option(app.Title("lich ui gallery"), app.Size(unit.Dp(1400), unit.Dp(900)))
		if err := run(w); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(w *app.Window) error {
	shaper := text.NewShaper(text.WithCollection(gofont.Collection()))
	g := newGallery(&ui.Theme{
		Palette: ui.Dark,
		Shaper:  shaper,
		Sans:    "Go",
		Mono:    "Go Mono",
		Surface: ui.Dark.Background,
		Code:    godemirror.DarkTheme,
	})
	g.toaster.Invalidate = w.Invalidate
	if *flagToasts {
		g.raiseDemoToasts()
	}
	started := time.Now()
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			g.layout(gtx)
			if *flagShot != "" {
				gtx.Execute(op.InvalidateCmd{At: started.Add(*flagAfter)})
				if time.Since(started) > *flagAfter {
					return g.shoot(e)
				}
			}
			e.Frame(gtx.Ops)
		}
	}
}

// shoot lays the page out once more at the shot's own height, off screen, so
// a page taller than the window is captured whole.
func (g *gallery) shoot(e app.FrameEvent) error {
	if *flagShotHeight > 0 {
		e.Size.Y = *flagShotHeight
	}
	var ops op.Ops
	g.layout(app.NewContext(&ops, e))
	return shot.Write(*flagShot, e.Size, &ops)
}

// gallery owns the state of every widget on the page: the kit's primitives
// keep none of their own.
type gallery struct {
	th   *ui.Theme
	root ui.Root
	page widget.List

	icons map[string]*icons.Icon

	buttons  [6][8]ui.Clickable
	inert    ui.Clickable
	inputs   [6]widget.Editor
	textarea widget.Editor
	areaFit  ui.TextareaResize
	areaBar  widget.Scrollbar
	groups   [3]widget.Editor
	copyURL  ui.Clickable

	checks    [4]ui.Bool
	switches  [4]ui.SwitchState
	toggles   [4]ui.Bool
	groupBold ui.Enum
	groupGrid ui.Enum
	tabsH     [3]ui.TabsState
	tabsV     [3]ui.TabsState

	tipLabelTrigger ui.Clickable
	tipLabel        ui.Tooltip
	tipCardTrigger  ui.Clickable
	tipCard         ui.Tooltip
	menuTrigger     ui.Clickable
	menu            ui.MenuState
	contextMenu     ui.MenuState
	pinned          bool
	cardColor       string
	lastAction      string

	dialog       ui.DialogState
	dialogOpen   bool
	dialogOpener ui.Clickable
	dialogCancel ui.Clickable
	dialogDelete ui.Clickable

	sortable    ui.Sortable
	footerLeft  []string
	footerRight []string

	side *sidebar
	cov  coverageState
	rich richState

	toastState
	contentState
	rowsState
	marksState
	composedState
}

func newGallery(th *ui.Theme) *gallery {
	g := &gallery{th: th, icons: map[string]*icons.Icon{}, lastAction: "none yet"}
	g.page.Axis = layout.Vertical
	g.inputs[1].SetText("lich/native-ui")
	g.inputs[2].SetText("locked value")
	g.inputs[3].SetText("not a branch name")
	g.groups[2].SetText("lichdotdev/lich")
	g.checks[1].Value = true
	g.checks[3].Value = true
	g.switches[1].Value = true
	g.switches[3].Value = true
	g.toggles[1].Value = true
	g.groupBold.Value = "left"
	g.groupGrid.Value = "list"
	g.footerLeft = []string{"Attach", "Files", "3 · +10 -2", "PR #123"}
	g.footerRight = []string{"feature/toolbar", "Opus 4.1 · high", "Context 42%", "12:30"}
	g.side = newSidebar(g.icon)
	return g
}

// icon is a Lucide icon parsed once: Lucide re-reads the set on every call.
func (g *gallery) icon(name string) *icons.Icon {
	ic, ok := g.icons[name]
	if !ok {
		ic = icons.Lucide(name)
		g.icons[name] = ic
	}
	return ic
}

func (g *gallery) layout(gtx C) D {
	paint.Fill(gtx.Ops, ui.Dark.Background)
	g.root.Theme = g.th
	return g.root.Layout(gtx, func(gtx C) D {
		g.layoutDialog(gtx)
		g.layoutCoverageDialogs(gtx)
		toaster := g.th.Toaster(&g.toaster)
		toaster.Expand = *flagToastsExpanded
		toaster.Position = toastPositions[*flagToastsAt]
		toaster.Layout(gtx)
		return g.th.ScrollArea(&g.page).Layout(gtx, 1, func(gtx C, _ int) D {
			return layout.UniformInset(pagePad).Layout(gtx, g.content)
		})
	})
}

func (g *gallery) content(gtx C) D {
	th := g.th
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextBase, "lich ui").Weight(font.Medium).Layout),
		layout.Rigid(th.Text(ui.TextSM, "Every primitive of the native kit, in each variant and state. All of it is live.").Muted().Layout),
		ui.VGap(6),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(1, ui.Stack(6,
					g.section("Button", g.buttonsSection),
					g.section("Input, Textarea, InputGroup", g.inputsSection),
					g.section("Tooltip, menus and Dialog", g.overlaysSection),
					g.section("Chip, ResizeHandle, Collapse, Presence, Sortable list", g.sidebarSection),
					g.section("Notice, Footnote, PanelNotice, BodyLine", g.noticesSection),
					g.section("PopoverRow, SelectTrigger, RuleAbove, VerticalRule", g.rowsSection),
					g.section("Stat", g.statSection),
					g.section("NavRow, PanelRow, FillRow, MenuHeader, MenuSeparator, RailHairline, CaptionDivider, OrRule", g.listRowsSection),
					g.section("GhostTextButton, CardIconButton, GhostIconButton, SquareFace, LabelFace", g.facesSection),
					g.section("StatusDot, MarkDot, Dot, Swatch, NotifyDot", g.dotsSection),
					g.section("GaugeBar, SegmentBar, DonutGauge, GaugeRow", g.gaugesSection),
				)),
				ui.Gap(6),
				layout.Flexed(1, ui.Stack(6,
					g.section("Checkbox, Switch, Toggle, ToggleGroup", g.selectionSection),
					g.section("Tabs", g.tabsSection),
					g.section("Label, Text, Skeleton, Separator, icons", g.typographySection),
					g.section("Wrap, Sortable", g.layoutSection),
					g.section("Toast", g.toastsSection),
					g.section("IconAction, CornerButton, BarIconButton", g.iconButtonsSection),
					g.section("DiffStat, MetaGlyph, Pill, KeyCap", g.metaSection),
					g.section("Markdown", g.markdownSection),
					g.section("Markdown document", g.markdownDocumentSection),
					g.section("Code view", g.codeSection),
					g.section("Diff view", g.diffSection),
					g.section("File tree", g.treeSection),
					g.section("IconLine, IconLabel, MonoGlyph, MutedGlyph, CenteredIcon, BoxIcon, TriggerChevron, TinyChip", g.glyphsSection),
					g.section("HoverLink, TrailingIconLink, TwoLines, SpinnerLine, SpinnerBeside, CheckRow", g.linesSection),
					g.section("CountBadge, OutlineBadge, AbbrBadge, Tag, KeyHint", g.badgesSection),
					g.section("Tray, DashedBorder, rings, Fillet, Checker, FillIf, DropHint", g.surfacesSection),
					g.section("Composed", g.composedSection),
				)),
			)
		}),
		ui.VGap(6),
		layout.Rigid(g.coverage),
	)
}
