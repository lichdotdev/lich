package main

import (
	"image"
	"image/color"
	"maps"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func pixelAt(t *testing.T, r *frameRig, p image.Point) color.RGBA {
	t.Helper()
	return renderRig(t, r).RGBAAt(p.X, p.Y)
}

func wantSetApart(t *testing.T, r *frameRig, what string, in image.Point) {
	t.Helper()
	if got := pixelAt(t, r, in); got == (color.RGBA{R: r.ground.R, G: r.ground.G, B: r.ground.B, A: 255}) {
		t.Errorf("%s is painted %v, the ground it stands on", what, got)
	}
}

func TestAPermissionCardStandsOutOfTheChat(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.ground = r.theme.Sidebar
	u.model.chat.history("s1", []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "fix it"},
		{ID: "p1", Kind: api.ItemPermission, Turn: 1, Permission: &backend.ChatPermission{
			Tool:    backend.ChatToolCall{Name: "Edit", Title: "src/total.ts", State: api.ToolPending},
			Options: []api.ChatPermitOption{{ID: "no", Label: "Deny", Kind: api.PermitRejectOnce}},
		}},
	})
	r.settle(t)
	deny := labelBox(t, r, "Deny")
	wantSetApart(t, r, "the permission card", image.Pt(deny.Min.X-4, deny.Max.Y+4))
}

func TestAQuestionCardStandsOutOfTheChat(t *testing.T) {
	_, r, _ := questionFrames(t, nil, askFruit)
	r.ground = r.theme.Sidebar
	r.frame()
	text := labelBox(t, r, "Which fruit?")
	wantSetApart(t, r, "the question card", image.Pt(text.Min.X-4, text.Min.Y))
}

func TestTheFooterEditorsSidesStandOutOfSettings(t *testing.T) {
	f := newFooterRig(t, nil).f
	r := newFrameRig(image.Pt(400, 200), func(gtx C, th *ui.Theme) {
		f.zoneBox(gtx, th.On(th.Sidebar), footerLeft, nil, busySession())
	})
	r.ground = r.theme.Sidebar
	r.frame()
	wantSetApart(t, r, "the drop area", image.Pt(20, 20))
}

// A session's footer is a line on its island, with no pill under its items.
func TestASessionsFooterStandsOnItsIslandsGround(t *testing.T) {
	f := newFooterRig(t, nil).f
	f.dock, f.git, f.shown = new(dock), new(gitPanel), busySession()
	const inset = 10
	r := newFrameRig(image.Pt(900, 200), func(gtx C, th *ui.Theme) { f.layoutBalloons(gtx, th, inset) })
	r.ground = r.theme.Sidebar
	r.frame()
	r.frame()
	at := image.Pt(inset+2, 200-inset-int(footItemHeight)/2)
	if got := renderRig(t, r).RGBAAt(at.X, at.Y); !inkNear(got, r.theme.Sidebar) {
		t.Errorf("the footer at %v is %v, want its island's %v", at, got, r.theme.Sidebar)
	}
}

func TestATranslucentCanvasAndCardAreMadeOpaque(t *testing.T) {
	def := bundledTheme(t, themeDark)
	def.App = maps.Clone(def.App)
	def.App["canvas"], def.App["card"] = "#08080a80", "#1b1b1b80"
	p, err := paletteOf(def)
	if err != nil {
		t.Fatal(err)
	}
	if p.Canvas.A != 255 || p.Card.A != 255 {
		t.Fatalf("canvas %v, card %v: a surface draws over an opaque one only", p.Canvas, p.Card)
	}
	if want := rgb(0x0c0c0d); p.Canvas != want {
		t.Errorf("canvas = %v, want it over the background %v", p.Canvas, want)
	}
}

func TestTheActiveTabShowsWhereItsFillIsTheCanvas(t *testing.T) {
	bar, st, act := &topbar{}, &tabState{}, &topbarAction{}
	f := topbarFrame{tabs: []projectTab{{ID: "a", Name: "lich"}}, active: "a"}
	r := newFrameRig(image.Pt(160, 26), func(gtx C, th *ui.Theme) {
		bar.tabFace(gtx, th, f, 0, st, act)
	})
	// lotus-light, a published theme: card 1.02:1 against its canvas.
	r.theme.Card, r.theme.Canvas = rgb(0xe2e2e2), rgb(0xe0e0e0)
	r.theme.Surface = r.theme.Canvas
	r.frame()
	img := renderRig(t, r)
	if edge, fill := img.RGBAAt(80, 0), img.RGBAAt(80, 3); edge == fill {
		t.Errorf("no line around the tab: edge and fill are %v", edge)
	}
}

func TestNewChannelGivesEachBotsFaceItsOwnRoom(t *testing.T) {
	r := newChannelDrawn(t, 3, 0)
	if pitch := labelBox(t, r, "Forge").Min.Y - labelBox(t, r, "Atlas").Min.Y; pitch != 32 {
		t.Errorf("rows %dpx apart, want 32", pitch)
	}
	if memberFaceSize != 24 {
		t.Errorf("faces are %v, want 24 inside a row of 32", memberFaceSize)
	}
}

func TestAnIconButtonsSlotKeepsItsRoom(t *testing.T) {
	var slot, button D
	r := newFrameRig(image.Pt(200, 100), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		slot = hotkeySlot(gtx)
		button = hotkeyIconButton(gtx, th, new(ui.Clickable), icHotkeyMore)
	})
	r.frame()
	if slot.Size.Y != button.Size.Y {
		t.Errorf("slot %d tall, button %d", slot.Size.Y, button.Size.Y)
	}
}

// wantSteadyRow lays row out, puts the pointer on it and lays it out again.
func wantSteadyRow(t *testing.T, row func(gtx C, th *ui.Theme) D) {
	t.Helper()
	var d D
	r := newFrameRig(image.Pt(600, 200), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		d = row(gtx, th)
	})
	r.frame()
	rest := d.Size.Y
	r.hover(f32.Pt(100, float32(rest)/2))
	r.frame()
	r.frame()
	if d.Size.Y != rest {
		t.Errorf("row %d tall at rest, %d under the pointer", rest, d.Size.Y)
	}
}

func TestAServerRowKeepsItsHeightUnderThePointer(t *testing.T) {
	u := &window{ctx: t.Context(), model: &model{}}
	wantSteadyRow(t, func(gtx C, th *ui.Theme) D {
		return u.serverSettingsRow(gtx, th, backend.Server{ID: "s", Name: "box", Destination: "ana@box"})
	})
}

// A profile's two lines are taller than the slot, so what moves under the
// pointer there is Log in, by the width the slot and the button differ in.
func TestAProfileRowsLogInStaysPutUnderThePointer(t *testing.T) {
	s := flowScreen(t, &profileBackend{})
	s.root = new(ui.Root)
	r := newFrameRig(image.Pt(600, 100), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		s.profileListRow(gtx, th, &s.providers.claude, providersMachine{}, nil, backend.Profile{Slug: "work", Name: "Work"}, true)
	})
	login := i18n.T("settings.settingsProfilesView.logIn")
	r.frame()
	rest := labelBox(t, r, login)
	r.hover(f32.Pt(100, 20))
	r.frame()
	r.frame()
	if got := labelBox(t, r, login); got != rest {
		t.Errorf("Log in at %v at rest, %v under the pointer", rest, got)
	}
}

func TestThePullTitleFieldIsAsTallAsTheHeadersButtons(t *testing.T) {
	v, act := &pullView{}, &pullsAction{}
	var field, button D
	r := newFrameRig(image.Pt(600, 200), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		field = v.titleField(gtx, th, backend.PRDetail{}, act)
		b := th.Button(new(ui.Clickable), i18n.T("common.action.cancel"))
		b.Size = ui.SizeSM
		defer op.Offset(image.Pt(0, 100)).Push(gtx.Ops).Pop()
		button = b.Layout(gtx)
	})
	r.frame()
	if field.Size.Y != button.Size.Y {
		t.Errorf("field %d tall, button %d", field.Size.Y, button.Size.Y)
	}
}

// Each of these mixes a color with the surface it is drawn on. The theme
// names red for the surfaces they stood on before, so red says one still does.
func TestWhatMixesWithItsGroundUsesTheOneItStandsOn(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	for name, draw := range map[string]func(gtx C, base *ui.Theme) D{
		"spinner": func(gtx C, base *ui.Theme) D { return chatSpinner(gtx, onSidebar(base, red)) },
		"plan glyph": func(gtx C, base *ui.Theme) D {
			return planGlyph(gtx, onSidebar(base, red), api.ChatPlanEntry{Status: api.PlanPending}, false)
		},
		"file header on a pull request": func(gtx C, base *ui.Theme) D {
			p := &reviewPanel{th: onSidebar(base, red), pr: &prFiles{ticks: map[string]*ui.Bool{}}}
			return (&fileCard{}).header(gtx, p)
		},
		"flame": func(gtx C, base *ui.Theme) D {
			c, _ := chatFlameColor(onSidebar(base, red), '1')
			return ui.Fill(gtx, c, 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFrameRig(image.Pt(22, 22), func(gtx C, base *ui.Theme) { draw(gtx, base) })
			r.now = time.Unix(1, 0)
			r.frame()
			img := renderRig(t, r)
			for y := range 22 {
				for x := range 22 {
					if c := img.RGBAAt(x, y); c.A == 255 && int(c.R) > int(c.B)+30 {
						t.Fatalf("pixel %d,%d is %v, mixed with the old ground", x, y, c)
					}
				}
			}
		})
	}
}

// The focus ring is the one thing a segmented tab composites on the ground
// under it.
func TestASegmentedTabsFocusRingMixesWithItsTrack(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	state := &ui.TabsState{}
	r := newFrameRig(image.Pt(120, 40), func(gtx C, base *ui.Theme) {
		th := onSidebar(base, red)
		th.Muted, th.Ring = red, th.Foreground
		gtx.Constraints.Min = image.Point{}
		th.Tabs(state, ui.TabsTrigger{Text: "one"}, ui.TabsTrigger{Text: "two"}).Layout(gtx)
	})
	r.frame()
	r.router.MoveFocus(key.FocusForward)
	r.frame()
	r.frame()
	r.frame()
	img := renderRig(t, r)
	for y := range 40 {
		for x := range 120 {
			if c := img.RGBAAt(x, y); c.A == 255 && int(c.R) > int(c.B)+30 {
				t.Fatalf("pixel %d,%d is %v, mixed with the old track", x, y, c)
			}
		}
	}
}

func onSidebar(base *ui.Theme, old color.NRGBA) *ui.Theme {
	th := *base
	th.Background = old
	th.Surface = th.Sidebar
	// a neutral accent, so only the ground can bring red in
	th.Primary, th.MutedForeground = th.Foreground, th.Foreground
	return &th
}

// The ratios the card's type label read at before the input turned
// translucent.
func TestAnAttachmentCardStaysQuietUnderItsLabel(t *testing.T) {
	for theme, want := range map[string]float64{themeDark: 4.65, "light": 3.54} {
		def := bundledTheme(t, theme)
		palette, err := paletteOf(def)
		if err != nil {
			t.Fatal(err)
		}
		chat, chatRig, _ := chatFrames(t, api.ViewChat)
		channel, channelRig, _ := channelFrames(t)
		for name, composer := range map[string]struct {
			u    *window
			r    *frameRig
			pane func() *chatPane
		}{
			"chat":    {chat, chatRig, func() *chatPane { return chat.chats.pane("s1") }},
			"channel": {channel, channelRig, func() *chatPane { return channel.channels.pane("c1") }},
		} {
			r := composer.r
			r.theme.Palette, r.theme.Surface = palette, palette.Sidebar
			r.ground = palette.Sidebar
			composer.pane().attached = []backend.Attachment{{Path: "/home/me/repo/plan.pdf"}}
			r.settle(t)
			label := labelBox(t, r, "PDF")
			// The label's box starts at its text: the card is bare right of it.
			c := pixelAt(t, r, label.Min.Add(image.Pt(60, 6)))
			fill := color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
			t.Logf("%s %s %v %v %.2f", theme, name, label, fill, ui.Contrast(palette.MutedForeground, fill))
			if got := ui.Contrast(palette.MutedForeground, fill); got < want {
				t.Errorf("%s, %s composer: PDF reads at %.2f:1 on %v, want %.2f", theme, name, got, fill, want)
			}
		}
	}
}
