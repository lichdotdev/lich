package ui

import (
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// Palette is the color tokens of an app theme.
type Palette struct {
	Background, Foreground                 color.NRGBA
	Canvas                                 color.NRGBA
	Card, CardForeground                   color.NRGBA
	Popover, PopoverForeground             color.NRGBA
	Primary, PrimaryForeground             color.NRGBA
	Secondary, SecondaryForeground         color.NRGBA
	Muted, MutedForeground                 color.NRGBA
	Accent, AccentForeground               color.NRGBA
	Destructive                            color.NRGBA
	TonePass, ToneWait                     color.NRGBA
	Border, Input, Ring                    color.NRGBA
	Sidebar, SidebarForeground             color.NRGBA
	SidebarAccent, SidebarAccentForeground color.NRGBA
	SidebarBorder                          color.NRGBA
	// GraphLanes, the tones below and FileIcons follow the scheme, not a theme
	// file: a new required token would refuse every theme already published.
	GraphLanes [6]color.NRGBA
	ToneMerged color.NRGBA
	// ToneNote and ToneImportant are the bars of a Markdown note and important
	// alert, the two GitHub alerts no state tone stands for.
	ToneNote, ToneImportant color.NRGBA
	FileIcons               icons.FileIcons
}

var graphLanesDark = [6]color.NRGBA{
	OKLCH(0.72, 0.13, 255, 1), OKLCH(0.75, 0.14, 150, 1), OKLCH(0.78, 0.14, 70, 1),
	OKLCH(0.72, 0.16, 320, 1), OKLCH(0.75, 0.12, 200, 1), OKLCH(0.72, 0.17, 25, 1),
}

var graphLanesLight = [6]color.NRGBA{
	OKLCH(0.55, 0.15, 255, 1), OKLCH(0.55, 0.14, 150, 1), OKLCH(0.58, 0.15, 60, 1),
	OKLCH(0.55, 0.17, 320, 1), OKLCH(0.55, 0.11, 200, 1), OKLCH(0.55, 0.19, 25, 1),
}

// toneMergedDark and toneMergedLight are Tailwind's purple-400 and purple-600,
// the light one picked for the contrast the other light tones have.
var (
	toneMergedDark  = OKLCH(0.714, 0.203, 305.504, 1)
	toneMergedLight = OKLCH(0.558, 0.288, 302.321, 1)
)

// ToneMergedFor is the merged tone of a theme's scheme.
func ToneMergedFor(light bool) color.NRGBA {
	if light {
		return toneMergedLight
	}
	return toneMergedDark
}

// toneNote* and toneImportant* are Tailwind's blue and violet at the steps
// the merged tone takes, violet so an important alert does not read as a merge.
var (
	toneNoteDark       = OKLCH(0.707, 0.165, 254.624, 1)
	toneNoteLight      = OKLCH(0.546, 0.245, 262.881, 1)
	toneImportantDark  = OKLCH(0.702, 0.183, 293.541, 1)
	toneImportantLight = OKLCH(0.541, 0.281, 293.009, 1)
)

// AlertTonesFor is the note and important tones of a theme's scheme.
func AlertTonesFor(light bool) (note, important color.NRGBA) {
	if light {
		return toneNoteLight, toneImportantLight
	}
	return toneNoteDark, toneImportantDark
}

// GraphLanesFor is the graph colors of a theme's scheme.
func GraphLanesFor(light bool) [6]color.NRGBA {
	if light {
		return graphLanesLight
	}
	return graphLanesDark
}

// FileIconsFor is the file icons of a theme's scheme.
func FileIconsFor(light bool) icons.FileIcons {
	if light {
		return icons.LightFileIcons
	}
	return icons.DarkFileIcons
}

// Dark is the dark theme (themes/dark.json).
var Dark = Palette{
	Background:              color.NRGBA{R: 0x10, G: 0x10, B: 0x10, A: 0xff},
	Foreground:              color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	Canvas:                  color.NRGBA{R: 0x08, G: 0x08, B: 0x0a, A: 0xff},
	Card:                    color.NRGBA{R: 0x1b, G: 0x1b, B: 0x1b, A: 0xff},
	CardForeground:          color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	Popover:                 color.NRGBA{R: 0x1b, G: 0x1b, B: 0x1b, A: 0xff},
	PopoverForeground:       color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	Primary:                 color.NRGBA{R: 0xf4, G: 0xf4, B: 0xf5, A: 0xff},
	PrimaryForeground:       color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	Secondary:               color.NRGBA{R: 0x26, G: 0x26, B: 0x26, A: 0xff},
	SecondaryForeground:     color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	Muted:                   color.NRGBA{R: 0x26, G: 0x26, B: 0x26, A: 0xff},
	MutedForeground:         color.NRGBA{R: 0xa3, G: 0xa3, B: 0xa3, A: 0xff},
	Accent:                  color.NRGBA{R: 0x26, G: 0x26, B: 0x26, A: 0xff},
	AccentForeground:        color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	Destructive:             color.NRGBA{R: 0xf8, G: 0x71, B: 0x71, A: 0xff},
	TonePass:                color.NRGBA{R: 0x4a, G: 0xde, B: 0x80, A: 0xff},
	ToneWait:                color.NRGBA{R: 0xf5, G: 0x9e, B: 0x0b, A: 0xff},
	Border:                  color.NRGBA{R: 0x2a, G: 0x2a, B: 0x2a, A: 0xff},
	Input:                   color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0x33},
	Ring:                    color.NRGBA{R: 0x52, G: 0x52, B: 0x52, A: 0xff},
	Sidebar:                 color.NRGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff},
	SidebarForeground:       color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	SidebarAccent:           color.NRGBA{R: 0x26, G: 0x26, B: 0x26, A: 0xff},
	SidebarAccentForeground: color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	SidebarBorder:           color.NRGBA{R: 0x2a, G: 0x2a, B: 0x2a, A: 0xff},
	GraphLanes:              graphLanesDark,
	ToneMerged:              toneMergedDark,
	ToneNote:                toneNoteDark,
	ToneImportant:           toneImportantDark,
}

// Light is the light theme (themes/light.json).
var Light = Palette{
	Background:              color.NRGBA{R: 0xf6, G: 0xf6, B: 0xf7, A: 0xff},
	Foreground:              color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	Canvas:                  color.NRGBA{R: 0xf0, G: 0xf0, B: 0xf1, A: 0xff},
	Card:                    color.NRGBA{R: 0xf4, G: 0xf4, B: 0xf5, A: 0xff},
	CardForeground:          color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	Popover:                 color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	PopoverForeground:       color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	Primary:                 color.NRGBA{R: 0x18, G: 0x18, B: 0x1b, A: 0xff},
	PrimaryForeground:       color.NRGBA{R: 0xfa, G: 0xfa, B: 0xfa, A: 0xff},
	Secondary:               color.NRGBA{R: 0xe2, G: 0xe2, B: 0xe5, A: 0xff},
	SecondaryForeground:     color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	Muted:                   color.NRGBA{R: 0xe2, G: 0xe2, B: 0xe5, A: 0xff},
	MutedForeground:         color.NRGBA{R: 0x52, G: 0x52, B: 0x52, A: 0xff},
	Accent:                  color.NRGBA{R: 0xe2, G: 0xe2, B: 0xe5, A: 0xff},
	AccentForeground:        color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	Destructive:             color.NRGBA{R: 0xdc, G: 0x26, B: 0x26, A: 0xff},
	TonePass:                color.NRGBA{R: 0x16, G: 0xa3, B: 0x4a, A: 0xff},
	ToneWait:                color.NRGBA{R: 0xd9, G: 0x77, B: 0x06, A: 0xff},
	Border:                  color.NRGBA{R: 0xdc, G: 0xdc, B: 0xdf, A: 0xff},
	Input:                   color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0x33},
	Ring:                    color.NRGBA{R: 0xa3, G: 0xa3, B: 0xa3, A: 0xff},
	Sidebar:                 color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	SidebarForeground:       color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	SidebarAccent:           color.NRGBA{R: 0xe2, G: 0xe2, B: 0xe5, A: 0xff},
	SidebarAccentForeground: color.NRGBA{R: 0x0a, G: 0x0a, B: 0x0a, A: 0xff},
	SidebarBorder:           color.NRGBA{R: 0xdc, G: 0xdc, B: 0xdf, A: 0xff},
	GraphLanes:              graphLanesLight,
	ToneMerged:              toneMergedLight,
	ToneNote:                toneNoteLight,
	ToneImportant:           toneImportantLight,
	FileIcons:               icons.LightFileIcons,
}

// Theme is what every primitive draws with: the palette, the shaper, the
// font families (font-sans and font-mono) and the surface being drawn on.
type Theme struct {
	Palette
	Shaper *text.Shaper
	Sans   font.Typeface
	Mono   font.Typeface
	// Surface is the opaque color under what is being drawn, which Over
	// composites translucent tokens onto. A widget that paints a background
	// hands its children On(that background).
	Surface color.NRGBA
	// Still is set while the window has no focus: looping animations slow
	// to StillFrame, a window seen from across the room.
	Still bool
	// Beat is the window's, kept across On: where Loop records the frame
	// it asked for.
	Beat *LoopBeat
	// Overlays is the window's, kept across On: how many dialogs and menus
	// are on screen.
	Overlays *OverlayCount
	// Code is the code views' palette, which a Markdown code block is
	// highlighted with so it matches them; with no Highlight, blocks stay plain.
	Code godemirror.Theme
	// ungrounded is the interface's theme, kept where Grounded changed a
	// color of it.
	ungrounded *Theme
}

// On returns a copy of th drawing on surface, for the children of a widget
// that painted it.
func (th *Theme) On(surface color.NRGBA) *Theme {
	on := *th
	on.Surface = surface
	return &on
}

// Grounded is th for what stands straight on ground, a color the palette need
// not have been made for, as a terminal theme's is. Its colors stay while its
// text reads there, the quiet text deepened as far as it must to read too;
// where the text itself would not, it takes the bundled palette that does.
func (th *Theme) Grounded(ground color.NRGBA) *Theme {
	on := th.On(ground)
	if ground == th.Sidebar {
		return on
	}
	on.Sidebar = ground
	// a segmented control's track is the quiet text's worst ground
	track := on.Raised()
	if Contrast(on.Foreground, ground) >= textContrast && Contrast(on.MutedForeground, track) >= textContrast {
		return on
	}
	on.ungrounded = th.Floating()
	if Contrast(on.Foreground, ground) >= textContrast && Contrast(on.Foreground, track) >= textContrast {
		on.MutedForeground = on.readable(on.MutedForeground, track)
		return on
	}
	// shortcut: a ground near mid gray reads under neither palette; push the
	// tones apart if a theme ever ships one.
	on.Palette = Dark
	if Contrast(Light.Foreground, ground) > Contrast(Dark.Foreground, ground) {
		on.Palette = Light
	}
	on.Sidebar = ground
	return on
}

// Floating is th for what floats over the window on a surface of its own, a
// tooltip, a menu or a popover: the interface's palette, even where th is
// Grounded.
func (th *Theme) Floating() *Theme {
	if th.ungrounded == nil {
		return th
	}
	return th.ungrounded.On(th.Surface)
}

// Over is c composited onto th.Surface as a browser would: every translucent
// token (bg-accent/60, border-border, ...) goes through it before reaching
// paint. It panics when no surface was set, since compositing onto nothing
// would draw the linear-light blend Over exists to avoid.
func (th *Theme) Over(c color.NRGBA) color.NRGBA {
	if th.Surface.A != 255 {
		panic("ui: Theme.Over without an opaque Surface; set it, or draw under th.On(background)")
	}
	return Over(th.Surface, c)
}

// The tones a theme file has no token for are derived from the ones it has,
// so every published theme gets them.
const (
	// textContrast is the WCAG 2.1 AA ratio for body text (SC 1.4.3).
	textContrast = 4.5

	softMix    = 0.43  // Foreground toward MutedForeground
	dimMix     = 0.155 // MutedForeground toward Sidebar
	faintMix   = 0.52  // MutedForeground toward Sidebar
	raisedFill = 0.03  // Foreground over the surface
	liftedFill = 0.08  // Foreground over the surface
	strongFill = 0.2   // Foreground over the surface

	strongFloor = 0.12 // still apart from liftedFill
	strongStep  = 0.01

	inkStep = 0.05
	dimStep = 0.01
)

// Soft is the text of a row at rest, between Foreground and MutedForeground,
// or Foreground where the theme would leave that tone hard to read.
func (th *Theme) Soft() color.NRGBA {
	soft := MixOKLab(th.Foreground, th.MutedForeground, softMix)
	if Contrast(soft, th.Surface) < textContrast {
		return th.Foreground
	}
	return soft
}

// Dim is the quietest text: a group label, a meta fact, a count, a time. It
// reads at textContrast on th.Surface, or is MutedForeground where a theme's
// own tone does not.
func (th *Theme) Dim() color.NRGBA {
	for mix := dimMix; mix > 0; mix -= dimStep {
		dim := MixOKLab(th.MutedForeground, th.Sidebar, mix)
		if Contrast(dim, th.Surface) >= textContrast {
			return dim
		}
	}
	return th.MutedForeground
}

// Faint is for what is not read: decoration, a disabled control.
func (th *Theme) Faint() color.NRGBA { return MixOKLab(th.MutedForeground, th.Sidebar, faintMix) }

// Raised is the fill one step above th.Surface: a composer, a tray, a card.
func (th *Theme) Raised() color.NRGBA { return th.Over(Alpha(th.Foreground, raisedFill)) }

// CardWell is a well inside a Raised card: its fill, and its edge where it
// takes one. A light well is lost on the card, so it is the floating surface's
// there, edged.
func (th *Theme) CardWell() (fill, edge color.NRGBA) {
	if isLight(th) {
		return th.Popover, th.Border
	}
	return th.Background, color.NRGBA{}
}

// Lifted is the fill of a button that stands beside the one that answers: a
// Secondary or an Outline one, over a dialog as over an island.
func (th *Theme) Lifted() color.NRGBA { return th.Over(Alpha(th.Foreground, liftedFill)) }

// Strong is the fill of the button that answers a dialog or a toast. Where a
// theme's Foreground would not read on it, it is the strongest fill it does
// read on, never under strongFloor.
func (th *Theme) Strong() color.NRGBA {
	for step := 0; ; step++ {
		share := max(strongFill-float32(step)*strongStep, strongFloor)
		fill := th.Over(Alpha(th.Foreground, share))
		if share == strongFloor || Contrast(th.Foreground, fill) >= textContrast {
			return fill
		}
	}
}

// The shares of Foreground over the surface that draw lich's own list rows: at
// rest, under the pointer, and the bones of one still loading. They are derived
// rather than read from Card and Accent, which a theme may give the surface's
// own color.
const (
	listFillDark, listFillLight   = 0.03, 0.045
	listHoverDark, listHoverLight = 0.052, 0.078
	listBoneDark, listBoneLight   = 0.078, 0.118
)

// ListFill is a row of a list standing on th.Surface.
func (th *Theme) ListFill() color.NRGBA { return th.listTone(listFillDark, listFillLight) }

// ListHover is that row under the pointer.
func (th *Theme) ListHover() color.NRGBA { return th.listTone(listHoverDark, listHoverLight) }

// ListBone is what stands in a loading row for its picture and lines.
func (th *Theme) ListBone() color.NRGBA { return th.listTone(listBoneDark, listBoneLight) }

func (th *Theme) listTone(dark, light float32) color.NRGBA {
	share := dark
	if isLight(th) {
		share = light
	}
	return th.Over(Alpha(th.Foreground, share))
}

// The shares of Foreground over Accent that make Tile the gray the design
// draws in each bundled theme.
const (
	tileMixDark  = 0.056
	tileMixLight = 0.063
)

// Tile is the opaque fill behind a channel's faces, the same on every surface.
func (th *Theme) Tile() color.NRGBA {
	mix := tileMixDark
	if isLight(th) {
		mix = tileMixLight
	}
	return MixOKLab(Over(th.Sidebar, th.Accent), th.Foreground, mix)
}

// Ink is c as text. A light theme's state tones are picked for dots and icons,
// so one used as text is deepened toward Foreground until it reads on the
// darkest surface it stands on, the active row. Every other color is kept.
func (th *Theme) Ink(c color.NRGBA) color.NRGBA {
	if c != th.TonePass && c != th.ToneWait && c != th.Destructive || !isLight(th) {
		return c
	}
	return th.readable(c, Over(th.Sidebar, th.Accent))
}

// Link is a link's text: the blue the note tone has, deepened as far as it
// must to read on the darkest surface a link stands on.
func (th *Theme) Link() color.NRGBA { return th.readable(th.ToneNote, Over(th.Sidebar, th.Accent)) }

// readable is c deepened toward Foreground until it reads on ground.
func (th *Theme) readable(c, ground color.NRGBA) color.NRGBA {
	return th.reaching(c, ground, textContrast)
}

// reaching is c deepened toward Foreground until it stands ratio:1 from ground.
func (th *Theme) reaching(c, ground color.NRGBA, ratio float64) color.NRGBA {
	ink := c
	// half a step past 1, which the additions fall short of or overshoot
	for mix := inkStep; Contrast(ink, ground) < ratio && mix <= 1+inkStep/2; mix += inkStep {
		ink = MixOKLab(c, th.Foreground, mix)
	}
	return ink
}

// floatEdgeContrast is the least a light theme's border must stand apart from
// its popover to be the edge of one.
const floatEdgeContrast = 1.05

// FloatEdge is the 1px edge of a floating surface, on the surface under it. A
// light theme's surface is white on white, which takes the theme's own edge
// while that edge shows.
func (th *Theme) FloatEdge() color.NRGBA {
	if isLight(th) {
		if edge := th.Over(th.Border); Contrast(edge, th.Over(th.Popover)) >= floatEdgeContrast {
			return edge
		}
	}
	return th.Over(Alpha(th.Foreground, menuRingOpacity))
}

// The amber of an open conflict on a light theme, #fbe9b8 on the default one.
// Mixing ToneWait into white only reaches a peach, so its hue is turned as far
// as amberHue; a hue already past it is kept, short of reading green.
const (
	amberLightness = 0.937
	amberChroma    = 0.066
	amberTurn      = 32
	amberHue       = 90.3
	// amberDepth is how much of a deeper share goes to lightness and chroma.
	amberDepth = 0.3
)

// ConflictShare is how much of ToneWait an open conflict's lines take on a
// dark theme, past a changed line's tint so that what waits reads first.
const ConflictShare = 0.27

// ConflictFill is the fill under what waits on the person, on th.Surface:
// ConflictShare for an open conflict's line, more for the words in it, less
// for the strip that announces it.
func (th *Theme) ConflictFill(share float64) color.NRGBA {
	if !isLight(th) {
		return MixOKLab(th.Surface, th.ToneWait, share)
	}
	tone := toOKLab(th.ToneWait)
	hue := math.Atan2(tone[2], tone[1]) * 180 / math.Pi
	deeper := (share - ConflictShare) * amberDepth
	return OKLCH(amberLightness-deeper, amberChroma+deeper, max(hue, min(hue+amberTurn, amberHue)), 1)
}

// CodeCard is the fill and edge of a card standing between lines of code. A
// light theme's card tone is its code's, so there it takes the island's fill
// with the theme's edge; a dark one has no edge.
func (th *Theme) CodeCard() (fill, edge color.NRGBA) {
	if !isLight(th) {
		return th.Card, color.NRGBA{}
	}
	return th.Sidebar, Over(th.Sidebar, th.Border)
}

// Space is Tailwind's spacing scale: p-2.5 is Space(2.5).
func Space(n float32) unit.Dp { return unit.Dp(4 * n) }

// Tailwind's type scale (text-xs, text-sm, text-base), and Text2XS under it:
// a group's uppercase label, a caption, a count.
const (
	Text2XS  unit.Sp = 10.5
	TextXS   unit.Sp = 12
	TextSM   unit.Sp = 14
	TextBase unit.Sp = 16
)

// Tailwind's radius scale (rounded-sm, rounded-md, rounded-lg).
const (
	RadiusSM unit.Dp = 4
	RadiusMD unit.Dp = 6
	RadiusLG unit.Dp = 8
	RadiusXL unit.Dp = 12
)

// The radii with a role: an island, and a menu or a tray inside one.
const (
	RadiusIsland         = RadiusXL
	RadiusMenu   unit.Dp = 10
)

// RowHeight is a list row's: sidebar, palette, popover, pull requests.
const RowHeight unit.Dp = 28

// InnerRadius is the radius of what stands gap inside a corner of radius
// outer, so the two curves share a center.
func InnerRadius(outer, gap unit.Dp) unit.Dp { return max(outer-gap, 0) }
