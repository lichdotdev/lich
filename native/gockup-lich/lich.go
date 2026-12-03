// Package lich registers the native window's widget kit (native/ui) with
// gockup, so mockups are drawn with the components the window ships.
package lich

import (
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/lichdotdev/gockup"
	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

// highlightWait is how long a render waits for a code view to color its text.
const highlightWait = 300 * time.Millisecond

func Register(r *gockup.Registry) {
	dark, light := themes()
	r.Background = dark.Surface
	r.Themes = map[string]gockup.Theme{
		"dark":  {Background: dark.Surface, Value: dark},
		"light": {Background: light.Surface, Value: light},
	}
	r.Settle = highlightWait
	k := kit{Registry: r, fallback: dark}
	k.surfaces()
	k.overlays()
	k.text()
	k.buttons()
	k.fields()
	k.rows()
	k.marks()
	k.gauges()
	k.viewers()
	k.app()
}

// themes builds the window's two looks as lich-native does: Onest for the
// interface, the system's monospace for code, drawn on the canvas.
func themes() (dark, light *ui.Theme) {
	sans, err := fonts.Faces()
	if err != nil {
		panic("gockup-lich: " + err.Error()) // Onest is embedded
	}
	collection := append(gofont.Collection(), sans...)
	mono := font.Typeface("Go Mono")
	// A machine with no monospace of its own still draws, in Go's.
	if faces, err := fonts.Load(fonts.SystemMono); err == nil {
		collection, mono = append(collection, faces...), fonts.SystemMono
	}
	shaper := text.NewShaper(text.WithCollection(collection))
	build := func(p ui.Palette, code godemirror.Theme) *ui.Theme {
		return &ui.Theme{Palette: p, Shaper: shaper, Sans: fonts.Sans, Mono: mono, Surface: p.Canvas, Code: code}
	}
	return build(ui.Dark, godemirror.DarkTheme), build(ui.Light, godemirror.LightTheme)
}

// kit is the registry and the theme of a screen that names none.
type kit struct {
	*gockup.Registry
	fallback *ui.Theme
}

func (k kit) add(name, doc string, draw func(c *gockup.Ctx, th *ui.Theme) D, props ...gockup.Prop) {
	k.register(name, doc, false, draw, props)
}

// holder is add for a component with children.
func (k kit) holder(name, doc string, draw func(c *gockup.Ctx, th *ui.Theme) D, props ...gockup.Prop) {
	k.register(name, doc, true, draw, props)
}

func (k kit) register(name, doc string, children bool, draw func(c *gockup.Ctx, th *ui.Theme) D, props []gockup.Prop) {
	k.Register(name, gockup.Component{Doc: doc, Props: props, Children: children,
		Layout: func(c *gockup.Ctx) D { return draw(c, k.theme(c)) }})
}

// surfaceKey is where a component that paints a ground leaves the theme its
// children composite on.
type surfaceKey struct{}

func (k kit) theme(c *gockup.Ctx) *ui.Theme {
	for _, key := range []any{surfaceKey{}, gockup.ThemeKey{}} {
		if v, ok := c.Lookup(key); ok {
			if th, ok := v.(*ui.Theme); ok {
				return th
			}
		}
	}
	return k.fallback
}

// children lays the node's children out on th's surface, gap Space units
// apart; a child with a weight shares the free room.
func children(c *gockup.Ctx, th *ui.Theme, axis layout.Axis, gap float32) layout.Widget {
	c.Provide(surfaceKey{}, th)
	return stacked(c.Children(), axis, gap)
}

func stacked(nodes []gockup.Child, axis layout.Axis, gap float32) layout.Widget {
	return func(gtx C) D {
		flex := layout.Flex{Axis: axis}
		if axis == layout.Horizontal {
			flex.Alignment = layout.Middle
		}
		var kids []layout.FlexChild
		for i, n := range nodes {
			if i > 0 && gap > 0 {
				kids = append(kids, layout.Rigid(layout.Spacer{Width: ui.Space(gap), Height: ui.Space(gap)}.Layout))
			}
			w := n.Widget
			if axis == layout.Horizontal {
				w = func(gtx C) D { gtx.Constraints.Min.Y = 0; return n.Widget(gtx) }
			}
			if n.Weight > 0 {
				kids = append(kids, layout.Flexed(n.Weight, w))
				continue
			}
			kids = append(kids, layout.Rigid(w))
		}
		return flex.Layout(gtx, kids...)
	}
}

// opened lays w out in an hour-old frame nobody sees, so what it opens on its
// first frame is done animating in the mockup's.
func opened(gtx C, w layout.Widget) {
	gtx.Ops, gtx.Source, gtx.Now = new(op.Ops), input.Source{}, gtx.Now.Add(-time.Hour)
	w(gtx)
}

// sourced is w taking input from src: a child of an overlay that itself takes
// none, so it neither closes nor holds gockup's keyboard.
func sourced(src input.Source, w layout.Widget) layout.Widget {
	return func(gtx C) D { gtx.Source = src; return w(gtx) }
}

func str(name, doc string) gockup.Prop { return gockup.Prop{Name: name, Type: gockup.String, Doc: doc} }

func flag(name, doc string) gockup.Prop {
	return gockup.Prop{Name: name, Type: gockup.Bool, Default: false, Doc: doc}
}

func num(name string, def float64, doc string) gockup.Prop {
	return gockup.Prop{Name: name, Type: gockup.Number, Default: def, Doc: doc}
}

func enum(name, doc string, values ...string) gockup.Prop {
	return gockup.Prop{Name: name, Type: gockup.Enum, Enum: values, Doc: doc}
}

// tokens are the palette's colors by the name a mockup picks: a widget takes a
// token, never a hex.
var tokens = []struct {
	name string
	of   func(*ui.Theme) color.NRGBA
}{
	{"foreground", func(th *ui.Theme) color.NRGBA { return th.Foreground }},
	{"muted", func(th *ui.Theme) color.NRGBA { return th.MutedForeground }},
	{"pass", func(th *ui.Theme) color.NRGBA { return th.TonePass }},
	{"wait", func(th *ui.Theme) color.NRGBA { return th.ToneWait }},
	{"destructive", func(th *ui.Theme) color.NRGBA { return th.Destructive }},
	{"merged", func(th *ui.Theme) color.NRGBA { return th.ToneMerged }},
	{"primary", func(th *ui.Theme) color.NRGBA { return th.Primary }},
	{"primary-foreground", func(th *ui.Theme) color.NRGBA { return th.PrimaryForeground }},
}

var grounds = []struct {
	name string
	of   func(*ui.Theme) color.NRGBA
}{
	{"sidebar", func(th *ui.Theme) color.NRGBA { return th.Sidebar }},
	{"background", func(th *ui.Theme) color.NRGBA { return th.Background }},
	{"canvas", func(th *ui.Theme) color.NRGBA { return th.Canvas }},
	{"card", func(th *ui.Theme) color.NRGBA { return th.Card }},
	{"popover", func(th *ui.Theme) color.NRGBA { return th.Popover }},
	{"accent", func(th *ui.Theme) color.NRGBA { return th.Accent }},
	{"secondary", func(th *ui.Theme) color.NRGBA { return th.Secondary }},
	{"muted", func(th *ui.Theme) color.NRGBA { return th.Palette.Muted }},
	{"primary", func(th *ui.Theme) color.NRGBA { return th.Primary }},
}

func toneProp(def string) gockup.Prop {
	p := enum("tone", "")
	for _, t := range tokens {
		p.Enum = append(p.Enum, t.name)
	}
	p.Default = def
	return p
}

func groundProp(def string) gockup.Prop {
	p := enum("ground", "the token painted under the children")
	for _, g := range grounds {
		p.Enum = append(p.Enum, g.name)
	}
	p.Default = def
	return p
}

func tone(c *gockup.Ctx, th *ui.Theme) color.NRGBA {
	name := c.Enum("tone")
	for _, t := range tokens {
		if t.name == name {
			return t.of(th)
		}
	}
	return th.Foreground
}

func ground(c *gockup.Ctx, th *ui.Theme) color.NRGBA {
	name := c.Enum("ground")
	for _, g := range grounds {
		if g.name == name {
			return th.Over(g.of(th))
		}
	}
	return th.Surface
}

const iconDoc = `a Lucide name ("git-branch"), "lobe:claude" (claude, codex, antigravity, opencode, pi, cursor, kiro), "brand:github" (git, github, gitlab) or "lich"`

func iconProp(name string) gockup.Prop {
	p := str(name, iconDoc)
	p.Check = func(s string) string {
		if s != "" && lookupIcon(s) == nil {
			return "no icon " + s + "; " + iconDoc
		}
		return ""
	}
	return p
}

// iconCache keeps one Icon per name: a fresh one each frame is uploaded to the
// GPU again each frame. Only names the sets have get in, so it is bounded.
var iconCache = map[string]*icons.Icon{}

func lookupIcon(name string) *icons.Icon {
	if ic := iconCache[name]; ic != nil {
		return ic
	}
	var ic *icons.Icon
	set, mark, _ := strings.Cut(name, ":")
	switch {
	case set == "lobe":
		ic, _ = icons.LookupLobe(mark)
	case name == "brand:git", name == "brand:github", name == "brand:gitlab":
		ic = icons.Brand(mark)
	case name == "lich":
		ic = icons.LichMark()
	default:
		ic, _ = icons.LookupLucide(name)
	}
	if ic != nil {
		iconCache[name] = ic
	}
	return ic
}

// icon is the icon prop name holds, nil for none.
func icon(c *gockup.Ctx, name string) *icons.Icon {
	if s := c.String(name); s != "" {
		return lookupIcon(s)
	}
	return nil
}

// iconOr is icon for a widget that cannot draw none.
func iconOr(c *gockup.Ctx, name string) *icons.Icon {
	if ic := icon(c, name); ic != nil {
		return ic
	}
	return &icons.Icon{}
}

// list splits a "a, b, c" prop.
func list(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// at is list's i-th item, "" past its end.
func at(items []string, i int) string {
	if i < len(items) {
		return items[i]
	}
	return ""
}
