package lich

import (
	"image/color"

	"image"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/gockup"

	"github.com/lichdotdev/lich/native/ui"
)

// colorProp is a color no tone has: a lane of the graph, a label's own.
func colorProp() gockup.Prop {
	return gockup.Prop{Name: "color", Type: gockup.Color, Default: color.NRGBA{}, Doc: "over tone, for a color no tone has"}
}

func inColor(c *gockup.Ctx, th *ui.Theme) color.NRGBA {
	if fg := c.Color("color"); fg.A > 0 {
		return fg
	}
	return tone(c, th)
}

func position(i int) string { return strconv.Itoa(i) }

var (
	textSizes = map[string]unit.Sp{"xxs": ui.Text2XS, "xs": ui.TextXS, "sm": ui.TextSM, "base": ui.TextBase}
	weights   = map[string]font.Weight{"medium": font.Medium, "semibold": font.SemiBold, "bold": font.Bold}
	aligns    = map[string]text.Alignment{"center": text.Middle, "end": text.End}
)

func (k kit) text() {
	k.add("Text", "the kit's text: sm is body, xs meta and paths, xxs a group's label", func(c *gockup.Ctx, th *ui.Theme) D {
		size := textSizes[c.Enum("size")]
		if sp := c.Number("sp"); sp > 0 {
			size = unit.Sp(sp)
		}
		l := th.Text(size, c.String("text")).In(inColor(c, th)).Weight(weights[c.Enum("font")])
		l.MaxLines, l.Align = int(c.Number("lines")), aligns[c.Enum("align")]
		if c.Bool("mono") {
			l = l.Mono()
		}
		if c.Bool("italic") {
			l = l.Italic()
		}
		if c.Bool("shimmer") {
			l = l.Shimmer()
		}
		if c.Bool("rainbow") {
			l = l.Rainbow()
		}
		return l.Layout(c.Gtx)
	}, str("text", ""), enum("size", "", "sm", "xxs", "xs", "base"), num("sp", 0, "a size off the scale, for a screen's title"),
		enum("font", "the weight", "normal", "medium", "semibold", "bold"), toneProp("foreground"),
		num("lines", 1, "cut with … past them; 0 wraps"), enum("align", "in the width it is made to fill", "start", "center", "end"),
		flag("mono", "code, paths, counts"), flag("italic", ""), flag("shimmer", "work in progress"), flag("rainbow", "the mode that asks for nothing"), colorProp())
	k.add("Label", "a form field's label", func(c *gockup.Ctx, th *ui.Theme) D {
		l := th.Label(c.String("text"))
		l.Disabled = c.Bool("disabled")
		return l.Layout(c.Gtx)
	}, str("text", ""), flag("disabled", ""))
	k.add("SectionHeading", "a group's muted uppercase label", func(c *gockup.Ctx, th *ui.Theme) D {
		h := th.SectionHeading(c.String("text"))
		h.Size = textSizes[c.Enum("size")]
		return h.Layout(c.Gtx)
	}, str("text", ""), enum("size", "", "xxs", "xs"))
	k.add("MarkedText", "a line of code with a search's hits marked", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.MarkedText(marked(c.String("text"), c.String("mark"))).Layout(c.Gtx)
	}, str("text", ""), str("mark", "the text searched for"))

	notes := []struct {
		name, doc string
		draw      func(th *ui.Theme, s string) layout.Widget
	}{
		{"Notice", "the quiet line a panel shows instead of content", func(th *ui.Theme, s string) layout.Widget { return th.Notice(s).Layout }},
		{"Footnote", "what a list owes the reader about itself, under it", func(th *ui.Theme, s string) layout.Widget { return th.Footnote(s).Layout }},
		{"PanelNotice", "a full-size screen's notice", func(th *ui.Theme, s string) layout.Widget { return th.PanelNotice(s, ui.Space(3.5)).Layout }},
		{"BodyLine", "what a file's body without a diff says", func(th *ui.Theme, s string) layout.Widget { return th.BodyLine(s).Layout }},
		{"SpinnerLine", "what a dialog shows while it waits", func(th *ui.Theme, s string) layout.Widget {
			return func(gtx C) D { return th.SpinnerLine(gtx, s) }
		}},
	}
	for _, n := range notes {
		k.add(n.name, n.doc, func(c *gockup.Ctx, th *ui.Theme) D { return n.draw(th, c.String("text"))(c.Gtx) }, str("text", ""))
	}

	k.holder("EmptyState", "a screen or panel with nothing to show, filling the space given; children are its actions, side by side", func(c *gockup.Ctx, th *ui.Theme) D {
		var actions layout.Widget
		if len(c.Children()) > 0 {
			actions = children(c, th, layout.Horizontal, 2)
		}
		if c.Bool("inline") {
			return th.InlineEmptyState(c.String("title"), c.String("description"), actions).Layout(c.Gtx)
		}
		gtx := c.Gtx
		gtx.Constraints.Min = gtx.Constraints.Max
		return th.EmptyState(icon(c, "icon"), c.String("title"), c.String("description"), actions).Layout(gtx)
	}, str("title", ""), str("description", ""), iconProp("icon"), flag("inline", "compact, at the top of a card, no icon"))
}

func marked(s, mark string) []ui.MarkedSegment {
	if mark == "" {
		return []ui.MarkedSegment{{Text: s}}
	}
	var segs []ui.MarkedSegment
	for i, part := range strings.Split(s, mark) {
		if i > 0 {
			segs = append(segs, ui.MarkedSegment{Text: mark, Marked: true})
		}
		if part != "" {
			segs = append(segs, ui.MarkedSegment{Text: part})
		}
	}
	return segs
}

func (k kit) marks() {
	k.add("Icon", "", func(c *gockup.Ctx, th *ui.Theme) D {
		ic := iconOr(c, "name")
		if c.Bool("rainbow") {
			return th.RainbowIcon(c.Gtx, ic, c.Dp("size"))
		}
		if c.Bool("filled") {
			return ic.LayoutFilled(c.Gtx, c.Dp("size"), inColor(c, th))
		}
		return ic.Layout(c.Gtx, c.Dp("size"), inColor(c, th))
	}, iconProp("name"), num("size", 16, "dp"), toneProp("foreground"), flag("filled", "its outlines filled"), flag("rainbow", "the mode that asks for nothing"), colorProp())
	k.add("FileIcon", "a file's icon, by its name", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.FileIcon(c.String("path"), c.Dp("size")).Layout(c.Gtx)
	}, str("path", ""), num("size", 14, "dp"))
	k.add("Avatar", "", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.Avatar(nil, c.String("initial"), c.Dp("size")).Layout(c.Gtx)
	}, str("initial", ""), num("size", 24, "dp"))
	k.add("StatusDot", "a state's dot; beating is something live", func(c *gockup.Ctx, th *ui.Theme) D {
		fg := tone(c, th)
		switch c.Enum("kind") {
		case "hollow":
			return ui.HollowDot(c.Gtx, fg)
		case "beating":
			return th.BeatingDot(c.Gtx, fg)
		case "mark":
			return ui.MarkDot(c.Gtx, fg)
		case "swatch":
			return ui.Swatch(c.Gtx, fg)
		}
		return ui.StatusDot(c.Gtx, fg)
	}, toneProp("pass"), enum("kind", "mark sits beside a title, swatch is a color's square", "solid", "hollow", "beating", "mark", "swatch"))
	k.add("MetaGlyph", "a small glyph and its words, in one tone: a branch, a state", func(c *gockup.Ctx, th *ui.Theme) D {
		if c.Bool("mono") {
			return th.MonoGlyph(iconOr(c, "icon"), c.String("text"), tone(c, th)).Layout(c.Gtx)
		}
		return th.MetaGlyph(iconOr(c, "icon"), c.String("text"), tone(c, th)).Layout(c.Gtx)
	}, iconProp("icon"), str("text", ""), toneProp("muted"), flag("mono", ""))
	k.add("Stat", "a state said in words that may wrap, after its glyph", func(c *gockup.Ctx, th *ui.Theme) D {
		fg := tone(c, th)
		glyph := func(gtx C) D { return iconOr(c, "icon").Layout(gtx, ui.Space(3.5), fg) }
		if c.Bool("busy") {
			glyph = func(gtx C) D { return th.BusyRing(gtx, ui.Space(3.5), fg, th.RingTrack(fg)) }
		}
		return th.Stat(c.Gtx, glyph, c.String("text"), fg)
	}, iconProp("icon"), str("text", ""), toneProp("muted"), flag("busy", "a ring for the glyph"))
	k.add("DiffStat", "+added -deleted", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.DiffStat(int(c.Number("added")), int(c.Number("deleted"))).Layout(c.Gtx)
	}, num("added", 0, ""), num("deleted", 0, ""))
	k.add("KeyCap", "a shortcut's caps, with the word beside them when set", func(c *gockup.Ctx, th *ui.Theme) D {
		if s := c.String("label"); s != "" {
			return th.KeyHint(c.String("keys"), s).Layout(c.Gtx)
		}
		return th.KeyCap(c.String("keys")).Layout(c.Gtx)
	}, str("keys", `"Ctrl+K"`), str("label", ""))
	k.add("Tag", "", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.Tag(c.String("text"), tone(c, th)).Layout(c.Gtx)
	}, str("text", ""), toneProp("muted"))
	k.add("TinyChip", "a state's word on a wash of its tone", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.TinyChip(c.String("text"), tone(c, th)).Layout(c.Gtx)
	}, str("text", ""), toneProp("wait"))
	k.add("OutlineBadge", "", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.OutlineBadge(c.String("text")).Layout(c.Gtx)
	}, str("text", ""))
	k.add("AbbrBadge", "a file's language in a tinted square", func(c *gockup.Ctx, th *ui.Theme) D {
		fg := c.Color("color")
		if fg.A == 0 {
			return th.AbbrBadge(c.String("text"), th.Over(th.Muted), th.MutedForeground).Layout(c.Gtx)
		}
		return th.AbbrBadge(c.String("text"), th.Over(ui.Alpha(fg, 0.15)), fg).Layout(c.Gtx)
	}, str("text", `"GO"`), gockup.Prop{Name: "color", Type: gockup.Color, Default: color.NRGBA{}, Doc: "left out, muted"})
	k.add("CountBadge", "what waits on the person, counted", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.CountBadge(c.Gtx, int(c.Number("count")))
	}, num("count", 0, "0 draws nothing"))
}

func (k kit) gauges() {
	percent := num("percent", 0, "0 to 100")
	k.add("Progress", "", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.Progress(int(c.Number("percent"))).Layout(c.Gtx)
	}, percent)
	k.add("GaugeBar", "a share of a limit; in segments when they are set", func(c *gockup.Ctx, th *ui.Theme) D {
		if n := int(c.Number("segments")); n > 0 {
			return th.SegmentedBar(c.Gtx, int(c.Number("percent")), n, tone(c, th))
		}
		return th.GaugeBar(c.Gtx, int(c.Number("percent")), tone(c, th))
	}, percent, toneProp("pass"), num("segments", 0, ""))
	k.add("WaveBar", "a segmented bar for work with no share to tell", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.WaveBar(c.Gtx, max(int(c.Number("segments")), 1), tone(c, th))
	}, toneProp("wait"), num("segments", 20, ""))
	k.add("DonutGauge", "", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.DonutGauge(c.Gtx, c.Dp("size"), int(c.Number("percent")), tone(c, th))
	}, percent, toneProp("pass"), num("size", 16, "dp"))
	k.add("GaugeRow", "a labelled gauge, its reading and what is left; rows stack in a grid", func(c *gockup.Ctx, th *ui.Theme) D {
		fg := tone(c, th)
		return ui.GaugeRowStyle{
			LabelW: ui.Space(20), ReadingW: ui.Space(10), LeftW: ui.Space(16),
			Label:   th.Text(ui.TextXS, c.String("label")).Muted().Layout,
			Bar:     func(gtx C) D { return th.GaugeBar(gtx, int(c.Number("percent")), fg) },
			Reading: th.Text(ui.TextXS, position(int(c.Number("percent")))+"%").In(fg).Layout,
			Left:    th.Text(ui.TextXS, c.String("left")).Muted().Layout,
		}.Layout(c.Gtx)
	}, str("label", ""), percent, str("left", `"4h 10m"`), toneProp("pass"))
	k.add("Spinner", "", func(c *gockup.Ctx, th *ui.Theme) D {
		if fg := tone(c, th); c.Bool("ring") {
			return th.BusyRing(c.Gtx, c.Dp("size"), fg, th.RingTrack(fg))
		}
		return th.Spinner(c.Gtx, c.Dp("size"), tone(c, th))
	}, num("size", 16, "dp"), toneProp("muted"), flag("ring", "a turn's busy ring"))
	k.add("Skeleton", "a block standing for content that loads", func(c *gockup.Ctx, th *ui.Theme) D {
		gtx := c.Gtx
		gtx.Constraints.Min = image.Point{}
		return th.Skeleton(c.Dp("width"), c.Dp("height")).Layout(gtx)
	}, num("width", 0, "dp; left out, the whole row"), num("height", 14, "dp"))
}
