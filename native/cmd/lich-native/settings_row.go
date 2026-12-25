package main

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The row's opacities: a part of a row that cannot be used now dims to half,
// and the search's flash is the wait tone at 14%.
const (
	rowOffOpacity = 0.5
	rowLitFill    = 0.14
)

// The measures of Settings' pages, from gockup's Settings redesign.
var (
	rowPadX     = ui.Space(2)
	rowPadY     = ui.Space(2)
	rowGap      = ui.Space(6)
	rowLineGap  = ui.Space(0.5) // between a row's title, description and notes
	rowUnderGap = ui.Space(2)   // between a block's text and what stands under it
	rowTextMinW = ui.Space(40)
	// A row's description has a control beside it; a block's runs on.
	rowDescMaxW   = ui.Space(130)
	blockDescMaxW = ui.Space(150)
	rowNoteSize   = ui.TextXS

	settingsControlH = ui.RowHeight
	settingsSelectW  = ui.Space(56)
	// A list's name column, so what follows starts on one line, and the
	// heights of its rows.
	settingsNameW    = ui.Space(30)
	settingsListRowH = ui.Space(9)
	// A skill's, server's or plugin's switches.
	settingsSwitchRowH = ui.Space(8)
	settingsCardRowH   = ui.Space(12)

	groupAboveFirst = ui.Space(2) // under the header
	groupAbove      = ui.Space(6)
	groupBelow      = ui.Space(1)

	icRowFolder = icons.Lucide("folder")
	icRowReset  = icons.Lucide("undo-2")
)

// settingsSelect is the trigger of every select in Settings' rows.
func settingsSelect(th *ui.Theme, value string) ui.SelectTriggerStyle {
	t := th.SelectTrigger(value, settingsSelectW)
	t.Height = settingsControlH
	return t
}

// listName is a list row's name in its column; a longer one takes the room it
// needs and pushes what follows.
func listName(th *ui.Theme, name string) layout.Widget {
	return func(gtx C) D {
		column := gtx.Dp(settingsNameW)
		gtx.Constraints.Min.X = 0
		d := th.Text(ui.TextSM, name).Weight(font.Medium).Layout(gtx)
		d.Size.X = max(d.Size.X, column)
		return d
	}
}

// settingRow is SettingRow: a title and its description on the left, the
// control on the right, and the line under the description that says where
// the value comes from. It lives here rather than in the kit because every
// state it draws is lich's Global/project scoping.
type settingRow struct {
	title, description string
	kind               rowKind
	overriddenIn       []string
	globalValue        string        // rowChanged's "Global: <value>"
	reset              *ui.Clickable // rowChanged's Use Global
	// from names where an unchanged value comes from when it is not Global:
	// the profile a project's chats are born in.
	from string
	lit  float32 // the search's flash, 0 to 1
	// aside is muted on the title's line: the plan a reading is of.
	aside string
	// lead is drawn before the title when set: a provider's mark.
	lead layout.Widget
	// detail is a line under the description saying what the control's
	// value does.
	detail string
	// sample is drawn in the description's place when set, for a
	// description that is not text in the interface's font.
	sample layout.Widget
	// warning is drawn under the scope line, for a row whose value something
	// outside it overrides.
	warning func(gtx C, th *ui.Theme) D
}

// layout draws the row across gtx; first drops the divider above it. The
// control is drawn with the theme it is given, faded for the dimmed states.
func (r settingRow) layout(gtx C, th *ui.Theme, first bool, control func(gtx C, th *ui.Theme) D) D {
	return r.frame(gtx, th, first, func(gtx C, th *ui.Theme) D { return r.content(gtx, th, control) })
}

// layoutList is a list's row: the lead, the name in its column and the scope
// line beside it, the control at the right. A scope line that does not fit
// beside the name goes under it, and the control drops under only when the
// name itself leaves it no room.
func (r settingRow) layoutList(gtx C, th *ui.Theme, first bool, control func(gtx C, th *ui.Theme) D) D {
	return r.frame(gtx, th, first, func(gtx C, th *ui.Theme) D {
		return layout.Inset{Left: rowPadX, Right: rowPadX, Top: rowPadY, Bottom: rowPadY}.Layout(gtx, func(gtx C) D {
			loose := gtx
			loose.Constraints.Min = image.Point{}
			drawn := record(loose, func(gtx C) D { return control(gtx, th) })
			natural := loose.Disabled()
			natural.Constraints.Max.X = unbounded
			lead := record(natural, r.lead).size.X + gtx.Dp(ui.Space(2))
			named := lead + record(natural, listName(th, r.title)).size.X
			room := gtx.Constraints.Max.X - drawn.size.X - gtx.Dp(rowGap)
			note := r.note(th)
			noteW, beside := 0, named
			if note != nil {
				noteW = record(natural, note).size.X
				beside += gtx.Dp(ui.Space(2)) + noteW
			}
			name := func(under bool) layout.Widget { return r.listLead(th, note, under, lead) }
			if max(named, lead+noteW) > room {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name(false)),
					layout.Rigid(layout.Spacer{Height: rowUnderGap}.Layout), layout.Rigid(drawn.layout))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, name(beside > room)),
				layout.Rigid(layout.Spacer{Width: rowGap}.Layout),
				layout.Rigid(drawn.layout),
			)
		})
	})
}

// listLead is a list row's lead and name, with the note beside them or, under,
// on a line of its own starting where the name does, lead pixels in.
func (r settingRow) listLead(th *ui.Theme, note layout.Widget, under bool, lead int) layout.Widget {
	return func(gtx C) D {
		children := []layout.FlexChild{layout.Rigid(r.lead), ui.Gap(2), layout.Rigid(listName(th, r.title))}
		if note != nil && !under {
			children = append(children, ui.Gap(2), layout.Rigid(note))
		}
		line := func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(settingsControlH)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		}
		if note == nil || !under {
			return line(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(line),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: gtx.Metric.PxToDp(lead)}.Layout(gtx, note)
			}),
		)
	}
}

// layoutBlock is SettingBlock: the title and description over the control
// rather than beside it, for a control too wide to share the line.
func (r settingRow) layoutBlock(gtx C, th *ui.Theme, first bool, under func(gtx C, th *ui.Theme) D) D {
	return r.frame(gtx, th, first, func(gtx C, th *ui.Theme) D {
		return layout.Inset{Left: rowPadX, Right: rowPadX, Top: rowPadY, Bottom: rowPadY}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return r.textWithin(gtx, th, blockDescMaxW) }),
				layout.Rigid(layout.Spacer{Height: rowUnderGap}.Layout),
				layout.Rigid(func(gtx C) D { return under(gtx, th) }),
			)
		})
	})
}

// bodyInset sets what stands in the pane's list and is not a row (prose, a
// note, a card) on the rows' line, gap under it.
func bodyInset(gap unit.Dp) layout.Inset {
	return layout.Inset{Left: rowPadX, Right: rowPadX, Bottom: gap}
}

// mutedLine is a page's one muted line where its first row would start: an
// empty list, a read still under way.
func mutedLine(th *ui.Theme, text string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: rowPadX, Right: rowPadX, Top: rowPadY}.Layout(gtx, th.Text(ui.TextXS, text).Muted().Wrapped().Layout)
	}
}

// frame is what every row draws around its content: the divider and the
// search's flash.
func (r settingRow) frame(gtx C, th *ui.Theme, first bool, content func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	bg := th.Surface
	if r.lit > 0 {
		bg = th.Over(ui.Alpha(th.ToneWait, rowLitFill*r.lit))
	}
	macro := op.Record(gtx.Ops)
	d := content(gtx, th.On(bg))
	call := macro.Stop()
	if r.lit > 0 {
		lit := gtx
		lit.Constraints = layout.Exact(d.Size)
		ui.Fill(lit, bg, ui.RadiusLG)
	}
	call.Add(gtx.Ops)
	return d
}

// content puts the control beside the text, or under it when the control
// would leave the text less than rowTextMinW, as layoutBlock does.
func (r settingRow) content(gtx C, th *ui.Theme, control func(gtx C, th *ui.Theme) D) D {
	return layout.Inset{Left: rowPadX, Right: rowPadX, Top: rowPadY, Bottom: rowPadY}.Layout(gtx, func(gtx C) D {
		loose := gtx
		loose.Constraints.Min = image.Point{}
		drawn := record(loose, func(gtx C) D { return control(gtx, th) })
		textW := func(gtx C) D { return r.text(gtx, th) }
		if gtx.Constraints.Max.X-drawn.size.X-gtx.Dp(rowGap) < gtx.Dp(rowTextMinW) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(textW), layout.Rigid(layout.Spacer{Height: rowUnderGap}.Layout), layout.Rigid(drawn.layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, textW),
			layout.Rigid(layout.Spacer{Width: rowGap}.Layout),
			layout.Rigid(drawn.layout),
		)
	})
}

// text is the title, the description and the scope line under them.
func (r settingRow) text(gtx C, th *ui.Theme) D { return r.textWithin(gtx, th, rowDescMaxW) }

func (r settingRow) textWithin(gtx C, th *ui.Theme, descMaxW unit.Dp) D {
	desc := th.Text(ui.TextXS, r.description).Muted()
	desc.MaxLines = 0
	body := desc.Layout
	if r.sample != nil {
		body = r.sample
	}
	descLayout := func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(descMaxW))
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		return body(gtx)
	}
	title := th.Text(ui.TextSM, r.title).Weight(font.Medium).Wrapped().Layout
	if r.lead != nil {
		lead, name := r.lead, title
		title = func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(lead), ui.Gap(2), layout.Flexed(1, name))
		}
	}
	if r.aside != "" {
		name := title
		title = func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(name), ui.Gap(2),
				layout.Rigid(th.Text(rowNoteSize, r.aside).Muted().Layout))
		}
	}
	children := []layout.FlexChild{layout.Rigid(title)}
	if r.description != "" || r.sample != nil {
		children = append(children, layout.Rigid(layout.Spacer{Height: rowLineGap}.Layout), layout.Rigid(descLayout))
	}
	if r.detail != "" {
		detail := th.Text(rowNoteSize, r.detail).Muted()
		detail.MaxLines = 0
		children = append(children, layout.Rigid(layout.Spacer{Height: rowLineGap}.Layout), layout.Rigid(detail.Layout))
	}
	if note := r.note(th); note != nil {
		children = append(children, layout.Rigid(layout.Spacer{Height: rowLineGap}.Layout), layout.Rigid(note))
	}
	if r.warning != nil {
		children = append(children, ui.VGap(2), layout.Rigid(func(gtx C) D { return r.warning(gtx, th) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// note is the scope line, nil for a row with nothing to say.
func (r settingRow) note(th *ui.Theme) layout.Widget {
	line := func(children ...layout.FlexChild) layout.Widget {
		return func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...) }
	}
	switch r.kind {
	case rowOverridden:
		return line(
			layout.Rigid(func(gtx C) D { return icRowFolder.Layout(gtx, ui.Space(3), th.MutedForeground) }),
			ui.Gap(1),
			layout.Rigid(th.Text(rowNoteSize, i18n.T("settings.settingsRow.overriddenIn")).Muted().Layout),
			ui.Gap(1),
			layout.Rigid(th.Text(rowNoteSize, strings.Join(r.overriddenIn, ", ")).Muted().Weight(font.SemiBold).Layout),
		)
	case rowFollows:
		if r.from != "" {
			return th.Text(rowNoteSize, i18n.T("settings.settingsRow.followsFrom", i18n.Args{"name": r.from, "value": r.globalValue})).Muted().Layout
		}
		return th.Text(rowNoteSize, i18n.T("settings.settingsRow.followsGlobal")).Muted().Layout
	case rowProjectOnly:
		return th.Text(rowNoteSize, i18n.T("settings.settingsRow.projectOnly")).Muted().Layout
	case rowChanged:
		value, reset := i18n.T("settings.settingsRow.globalValue", i18n.Args{"value": r.globalValue}), i18n.T("settings.settingsRow.useGlobal")
		if r.from != "" {
			value = i18n.T("settings.settingsRow.fromValue", i18n.Args{"name": r.from, "value": r.globalValue})
			reset = i18n.T("settings.settingsRow.useFrom", i18n.Args{"name": r.from})
		}
		return line(
			layout.Rigid(th.Text(rowNoteSize, value).Muted().Layout),
			ui.Gap(3),
			layout.Rigid(func(gtx C) D { return resetButton(gtx, th, r.reset, reset) }),
		)
	}
	return nil
}

// resetButton is Use Global: its glyph and words, no edge. The hover fill
// reaches past them, so the line keeps the text's own height.
func resetButton(gtx C, th *ui.Theme, click *ui.Clickable, label string) D {
	return click.Layout(gtx, func(gtx C) D {
		macro := op.Record(gtx.Ops)
		gtx.Constraints.Min = image.Point{}
		d := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icRowReset.Layout(gtx, ui.Space(3), th.Foreground) }),
			ui.Gap(1),
			layout.Rigid(th.Text(rowNoteSize, label).Weight(font.Medium).Layout),
		)
		call := macro.Stop()
		if click.Hovered() {
			out := image.Pt(gtx.Dp(ui.Space(1)), 0)
			shift := op.Offset(image.Pt(-out.X, 0)).Push(gtx.Ops)
			hover := gtx
			hover.Constraints = layout.Exact(d.Size.Add(out.Mul(2)))
			ui.Fill(hover, th.Over(ui.Alpha(th.Accent, ghostHoverFill)), ui.RadiusMD)
			shift.Pop()
		}
		call.Add(gtx.Ops)
		return d
	})
}
