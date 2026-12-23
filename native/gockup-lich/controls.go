package lich

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/gockup"

	"github.com/lichdotdev/lich/native/ui"
)

var (
	variantProp = enum("variant", "default answers a dialog, raised is an empty screen's action, primary is the white New and Send", "default", "raised", "outline", "secondary", "ghost", "destructive", "destructive-ghost", "primary")
	variants    = map[string]ui.Variant{"raised": ui.VariantRaised, "outline": ui.VariantOutline, "secondary": ui.VariantSecondary, "ghost": ui.VariantGhost, "destructive": ui.VariantDestructive, "destructive-ghost": ui.VariantDestructiveGhost, "primary": ui.VariantPrimary}
	sizeProp    = enum("size", "the icon sizes are for a button with no text", "sm", "xs", "md", "lg", "icon", "icon-xs", "icon-sm", "icon-lg")
	sizes       = map[string]ui.Size{"md": ui.SizeMD, "xs": ui.SizeXS, "sm": ui.SizeSM, "lg": ui.SizeLG,
		"icon": ui.SizeIcon, "icon-xs": ui.SizeIconXS, "icon-sm": ui.SizeIconSM, "icon-lg": ui.SizeIconLG}
)

func (k kit) buttons() {
	k.add("Button", "", func(c *gockup.Ctx, th *ui.Theme) D {
		b := th.Button(gockup.State[ui.Clickable](c, nil), c.String("text"))
		b.Icon, b.Keys, b.AlsoKeys = icon(c, "icon"), c.String("keys"), c.String("alsoKeys")
		b.Variant, b.Size = variants[c.Enum("variant")], sizes[c.Enum("size")]
		b.Disabled, b.Lit, b.Busy = c.Bool("disabled"), c.Bool("lit"), c.Bool("busy")
		return b.Layout(c.Gtx)
	}, str("text", ""), iconProp("icon"), variantProp, sizeProp,
		str("keys", `the key that presses it, "Ctrl+Enter"`), str("alsoKeys", "a second key, Esc"),
		flag("lit", "drawn hovered"), flag("busy", "a spinner for the icon"), flag("disabled", ""))

	k.add("IconAction", "a panel header's bare icon button", func(c *gockup.Ctx, th *ui.Theme) D {
		s := gockup.State[ui.IconActionState](c, nil)
		return th.IconAction(new(ui.Root), s, iconOr(c, "icon"), "", c.Bool("on")).Layout(c.Gtx)
	}, iconProp("icon"), flag("on", ""))
	k.add("CornerButton", "a card's corner control", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.CornerButton(gockup.State[ui.Clickable](c, nil), iconOr(c, "icon"), c.Bool("on")).Layout(c.Gtx)
	}, iconProp("icon"), flag("on", "the glyph filled, as a set pin"))
	k.add("BarIconButton", "the top bar's icon button", func(c *gockup.Ctx, th *ui.Theme) D {
		click := gockup.State[ui.Clickable](c, nil)
		if c.Bool("disabled") {
			click = nil
		}
		d := th.BarIconButton(click, iconOr(c, "icon"), c.Bool("on")).Layout(c.Gtx)
		if c.Bool("notify") {
			th.NotifyDot(c.Gtx, d.Size)
		}
		return d
	}, iconProp("icon"), flag("on", "its popover is open"), flag("notify", "the red dot"), flag("disabled", ""))
	k.add("CardIconButton", "a small glyph in a square of a card", func(c *gockup.Ctx, th *ui.Theme) D {
		if c.Bool("disabled") {
			return th.CardIconDisabled(c.Gtx, iconOr(c, "icon"), c.Dp("side"), 0)
		}
		return th.CardIconButton(c.Gtx, gockup.State[ui.Clickable](c, nil), iconOr(c, "icon"), c.Dp("side"), 0)
	}, iconProp("icon"), num("side", 24, "dp"), flag("disabled", ""))
	k.add("GhostTextButton", "a small word that is a button", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.GhostTextButton(c.Gtx, gockup.State[ui.Clickable](c, nil), c.String("text"), tone(c, th))
	}, str("text", ""), toneProp("foreground"))
	k.add("Link", "a muted link, with an icon at its end when it leaves the window", func(c *gockup.Ctx, th *ui.Theme) D {
		click := gockup.State[ui.Clickable](c, nil)
		if ic := icon(c, "icon"); ic != nil {
			return th.TrailingIconLink(c.Gtx, click, c.String("text"), ic)
		}
		return th.HoverLink(c.Gtx, click, c.String("text"))
	}, str("text", ""), iconProp("icon"))
	k.add("Chip", "a filter with the count of what it shows", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.Chip(gockup.State[ui.Clickable](c, nil), c.String("text"), int(c.Number("count")), c.Bool("on")).Layout(c.Gtx)
	}, str("text", ""), num("count", 0, ""), flag("on", ""))
}

func editor(c *gockup.Ctx) *widget.Editor {
	return gockup.State(c, func(e *widget.Editor) { e.SetText(c.String("text")) })
}

func (k kit) fields() {
	width := num("width", 0, "dp; left out, the whole row")
	height := num("height", 0, "dp; 36 left out, 28 or 32 for a dense field")
	small := flag("small", "text-xs, for a dense field")
	textSize := func(c *gockup.Ctx) unit.Sp {
		if c.Bool("small") {
			return ui.TextXS
		}
		return 0
	}
	k.add("Input", "a one-line field", func(c *gockup.Ctx, th *ui.Theme) D {
		in := th.Input(editor(c), c.String("placeholder"))
		in.Leading, in.Height, in.Width, in.TextSize = icon(c, "icon"), c.Dp("height"), c.Dp("width"), textSize(c)
		in.Mono, in.Bare, in.Borderless = c.Bool("mono"), c.Bool("bare"), c.Bool("borderless")
		in.Disabled, in.Invalid = c.Bool("disabled"), c.Bool("invalid")
		if keys := c.String("keys"); keys != "" {
			in.Trailing = th.KeyCap(keys).Layout
		}
		return in.Layout(c.Gtx)
	}, str("text", ""), str("placeholder", ""), iconProp("icon"), width, height, small, flag("mono", ""),
		str("keys", "the shortcut that focuses it"), flag("bare", "no box at all: the field of a picker"),
		flag("borderless", "no border or ring: a field in a panel"), flag("invalid", ""), flag("disabled", ""))

	k.add("InputGroup", "a field with an icon or words inside its edges", func(c *gockup.Ctx, th *ui.Theme) D {
		in := th.InputGroup(editor(c), c.String("placeholder"))
		in.Width, in.Height, in.TextSize, in.Disabled, in.Invalid = c.Dp("width"), c.Dp("height"), textSize(c), c.Bool("disabled"), c.Bool("invalid")
		inner := in.Inner()
		if s := c.String("menu"); s != "" {
			b := inner.InputGroupButton(gockup.State[ui.Clickable](c, nil), s)
			b.Icon = lookupIcon("chevron-down")
			in.Start.Items, in.Start.Button = append(in.Start.Items, b.Layout), true
		}
		if ic := icon(c, "icon"); ic != nil {
			in.Start.Items = append(in.Start.Items, inner.InputGroupIcon(ic))
		}
		if s := c.String("prefix"); s != "" {
			in.Start.Items = append(in.Start.Items, inner.InputGroupText(s))
		}
		if s := c.String("suffix"); s != "" {
			in.End.Items = append(in.End.Items, inner.InputGroupText(s))
		}
		if s := c.String("button"); s != "" {
			b := inner.InputGroupButton(gockup.State[ui.Clickable](c, nil), s)
			in.End.Items, in.End.Button = append(in.End.Items, b.Layout), true
		}
		return in.Layout(c.Gtx)
	}, str("text", ""), str("placeholder", ""), iconProp("icon"), str("prefix", ""), str("suffix", ""), str("button", "a button's text at the end"), str("menu", "a menu's value, leading the field"),
		width, height, small, flag("invalid", ""), flag("disabled", ""))

	k.add("Textarea", "a field of several lines", func(c *gockup.Ctx, th *ui.Theme) D {
		area := th.Textarea(editor(c), c.String("placeholder"))
		area.Width, area.MinHeight, area.Mono = c.Dp("width"), c.Dp("minHeight"), c.Bool("mono")
		area.Disabled, area.Invalid = c.Bool("disabled"), c.Bool("invalid")
		return area.Layout(c.Gtx)
	}, str("text", ""), str("placeholder", ""), width, num("minHeight", 0, "dp"), flag("mono", ""), flag("invalid", ""), flag("disabled", ""))

	k.add("Select", "a select's closed field; its open list is a Popover", func(c *gockup.Ctx, th *ui.Theme) D {
		s := th.SelectTrigger(c.String("value"), c.Dp("width"))
		if ic := icon(c, "icon"); ic != nil {
			s.Lead = func(gtx C) D { return ic.Layout(gtx, ui.Space(4), th.MutedForeground) }
		}
		return s.Layout(c.Gtx)
	}, str("value", ""), iconProp("icon"), num("width", 240, "dp"))

	on := func(prop string) func(c *gockup.Ctx) *ui.Bool {
		return func(c *gockup.Ctx) *ui.Bool {
			return gockup.State(c, func(b *ui.Bool) { b.Value = c.Bool(prop) })
		}
	}
	k.add("Checkbox", "the box, with its label and a muted note under it when they are set", func(c *gockup.Ctx, th *ui.Theme) D {
		box := on("checked")(c)
		if c.String("label") != "" {
			return th.CheckRow(c.Gtx, box, c.String("label"), c.String("note"))
		}
		check := th.Checkbox(box)
		check.Disabled = c.Bool("disabled")
		return check.Layout(c.Gtx)
	}, flag("checked", ""), str("label", ""), str("note", ""), flag("disabled", "the bare box only"))
	k.add("Switch", "", func(c *gockup.Ctx, th *ui.Theme) D {
		s := th.Switch(gockup.State(c, func(s *ui.SwitchState) { s.Value = c.Bool("on") }))
		s.Disabled = c.Bool("disabled")
		if c.Enum("size") == "sm" {
			s.Size = ui.SwitchSizeSM
		}
		return s.Layout(c.Gtx)
	}, flag("on", ""), enum("size", "", "md", "sm"), flag("disabled", ""))

	toggleVariant := enum("variant", "", "default", "outline")
	toggleSize := enum("size", "", "md", "sm", "lg")
	look := func(c *gockup.Ctx) (v ui.ToggleVariant, s ui.ToggleSize) {
		if c.Enum("variant") == "outline" {
			v = ui.ToggleVariantOutline
		}
		return v, map[string]ui.ToggleSize{"sm": ui.ToggleSizeSM, "lg": ui.ToggleSizeLG}[c.Enum("size")]
	}
	k.add("Toggle", "a button that stays pressed", func(c *gockup.Ctx, th *ui.Theme) D {
		t := th.Toggle(on("on")(c), c.String("text"))
		t.Icon, t.Disabled = icon(c, "icon"), c.Bool("disabled")
		t.Variant, t.Size = look(c)
		return t.Layout(c.Gtx)
	}, str("text", ""), iconProp("icon"), flag("on", ""), toggleVariant, toggleSize, flag("disabled", ""))
	k.add("ToggleGroup", "one choice of a few, side by side", func(c *gockup.Ctx, th *ui.Theme) D {
		texts, names := list(c.String("items")), list(c.String("icons"))
		items := make([]ui.ToggleItem, max(len(texts), len(names)))
		for i := range items {
			items[i] = ui.ToggleItem{Value: position(i), Text: at(texts, i), Icon: lookupIcon(at(names, i))}
		}
		g := th.ToggleGroup(gockup.State(c, func(e *ui.Enum) { e.Value = position(int(c.Number("selected"))) }), items...)
		g.Variant, g.Size = look(c)
		if c.Bool("dense") {
			// chat_switch.go's GUI | TUI selector
			g.Size, g.ItemHeight, g.ItemPadX, g.ItemText, g.ItemIcon = ui.ToggleSizeSM, ui.Space(5), ui.Space(1.5), ui.Text2XS, ui.Space(3)
		}
		return g.Layout(c.Gtx)
	}, str("items", `the texts, "List, Grid"`), iconsProp, num("selected", 0, "from 0"), toggleVariant, toggleSize, flag("dense", "the size of a session header's GUI | TUI"))

	k.holder("Tabs", "the tab list and, with children, the selected tab's panel under it: one child a tab, filling the space given", func(c *gockup.Ctx, th *ui.Theme) D {
		texts, names, counts := list(c.String("items")), list(c.String("icons")), list(c.String("counts"))
		triggers := make([]ui.TabsTrigger, max(len(texts), len(names)))
		if len(triggers) == 0 {
			return D{}
		}
		countSize := ui.TextSM
		if c.Enum("variant") == "ghost" {
			countSize = ui.TextXS
		}
		for i := range triggers {
			triggers[i].Text = at(texts, i)
			// a nil *icons.Icon in the Glyph would be an icon to draw
			if ic := lookupIcon(at(names, i)); ic != nil {
				triggers[i].Icon = ic
			}
			if n, alert := strings.CutPrefix(at(counts, i), "!"); n != "" {
				fg := th.MutedForeground
				if alert {
					fg = th.Destructive
				}
				triggers[i].Trailing = th.Text(countSize, n).In(fg).Layout
			}
		}
		t := th.Tabs(gockup.State(c, func(s *ui.TabsState) { s.Selected = int(c.Number("selected")) }), triggers...)
		t.Variant = map[string]ui.TabsVariant{"line": ui.TabsVariantLine, "ghost": ui.TabsVariantGhost}[c.Enum("variant")]
		if c.Bool("vertical") {
			t.Orientation = ui.TabsVertical
		}
		var panels []layout.Widget
		for _, n := range c.Children() {
			panels = append(panels, n.Widget)
		}
		return t.Layout(c.Gtx, panels...)
	}, str("items", `the texts, "Overview, Activity"`), iconsProp, str("counts", `one an item, muted after it, "!" before one that alerts: ", 4, !1"`), num("selected", 0, "from 0"),
		enum("variant", "ghost is the dock header's", "default", "line", "ghost"), flag("vertical", ""))
}

// iconsProp is one icon an item, an empty one for none: "list, , grid".
var iconsProp = func() gockup.Prop {
	one := iconProp("icons")
	check := one.Check
	one.Doc = `one an item, "list, layout-grid"`
	one.Check = func(s string) string {
		for _, name := range list(s) {
			if msg := check(name); msg != "" {
				return msg
			}
		}
		return ""
	}
	return one
}()

func (k kit) rows() {
	k.holder("NavRow", "a list's row, selected or not: children side by side, weight=1 on the one that takes the room", func(c *gockup.Ctx, th *ui.Theme) D {
		click := gockup.State[ui.Clickable](c, nil)
		return th.NavRow(c.Gtx, click, c.Bool("on"), c.Dp("height"), c.Dp("padX"), func(gtx C, th *ui.Theme) D {
			return children(c, th, layout.Horizontal, c.Number("gap")/4)(gtx)
		})
	}, flag("on", "selected"), num("height", 32, "dp"), num("padX", 6, "dp"), num("gap", 8, "dp"))
	k.holder("PanelRow", "a panel's row, as high as its children, which sit side by side", func(c *gockup.Ctx, th *ui.Theme) D {
		click := gockup.State[ui.Clickable](c, nil)
		return th.PanelRow(c.Gtx, click, true, ui.Space(2), ui.Space(1.5), func(gtx C, th *ui.Theme) D {
			return children(c, th, layout.Horizontal, c.Number("gap")/4)(gtx)
		})
	}, num("gap", 8, "dp"))
	k.holder("PopoverRow", "a Popover's row for what a MenuItem cannot say: children side by side", func(c *gockup.Ctx, th *ui.Theme) D {
		row := th.PopoverRow(gockup.State[ui.Clickable](c, nil), func(gtx C, th *ui.Theme) D {
			return children(c, th, layout.Horizontal, c.Number("gap")/4)(gtx)
		})
		row.Lit = c.Bool("lit")
		return row.Layout(c.Gtx)
	}, flag("lit", "the row under the cursor"), num("gap", 8, "dp"))
	k.add("TwoLines", "a name and, muted under it, what places it", func(c *gockup.Ctx, th *ui.Theme) D {
		return th.TwoLines(c.String("top"), c.String("under")).Layout(c.Gtx)
	}, str("top", ""), str("under", ""))
}
