package main

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// botsRig is the Bots list drawn: bots alpha and beta and the channel launch,
// beta the latest active and on the stage.
type botsRig struct {
	*frameRig
	s    *sidebar
	m    *model
	acts []sidebarAction
}

func newBotsRig(t *testing.T) *botsRig {
	t.Helper()
	m, _ := sidebarModel(t, ss("alpha", "beta"))
	m.active = "beta"
	b := &botsRig{m: m}
	b.setBots(1, 3)
	b.setChannels(api.Channel{ID: "c", ProjectID: "p", Name: "launch", LastAt: 2}, api.Channel{ID: "o", ProjectID: "p", Name: "ops", LastAt: 0})
	root := new(ui.Root)
	b.s = newSidebar(root)
	b.s.open, b.s.widthRem = true, 20
	b.frameRig = newFrameRig(image.Pt(500, 600), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			_, act := b.s.layout(gtx, th, m, m.active)
			b.acts = append(b.acts, act)
			return D{Size: gtx.Constraints.Max}
		})
	})
	b.settle(t)
	return b
}

func (b *botsRig) setBots(alpha, beta int64) {
	b.m.bots.set("", []api.Bot{
		{SessionID: "alpha", Label: "alpha", Role: "r", ProjectID: "p", LastAt: alpha},
		{SessionID: "beta", Label: "beta", Role: "r", ProjectID: "p", LastAt: beta},
	})
}

func (b *botsRig) setChannels(channels ...api.Channel) { b.m.channels.set("", channels) }

// onScreen is labels from the top of the list down.
func (b *botsRig) onScreen(t *testing.T, labels ...string) []string {
	t.Helper()
	slices.SortFunc(labels, func(x, y string) int { return cmp.Compare(b.glyph(t, x).Y, b.glyph(t, y).Y) })
	return labels
}

// move makes alpha the latest active and brings a new channel.
func (b *botsRig) move() {
	b.setBots(4, 3)
	b.setChannels(
		api.Channel{ID: "c", ProjectID: "p", Name: "launch", LastAt: 2},
		api.Channel{ID: "o", ProjectID: "p", Name: "ops", LastAt: 0},
		api.Channel{ID: "n", ProjectID: "p", Name: "news", LastAt: 9},
	)
	b.frames(2)
}

// While the person is on the list it does not move, frame after frame, what is
// new waiting at its foot; let go, it reorders once.
func TestTheBotsListHoldsStillWhileThePersonIsOnIt(t *testing.T) {
	away := f32.Pt(450, 580)
	for name, c := range map[string]struct {
		hold, release func(t *testing.T, b *botsRig)
	}{
		"the pointer over it": {
			func(t *testing.T, b *botsRig) {
				g := b.glyph(t, "beta")
				b.hover(f32.Pt(float32(g.X), float32(g.Y)))
			},
			func(_ *testing.T, b *botsRig) { b.hover(away) },
		},
		"a row's menu open": {
			func(t *testing.T, b *botsRig) {
				g := b.glyph(t, "beta")
				b.rightClick(f32.Pt(float32(g.X), float32(g.Y)))
				b.hover(away)
			},
			func(_ *testing.T, b *botsRig) { b.press(key.NameEscape) },
		},
		"a row being renamed": {
			func(_ *testing.T, b *botsRig) {
				b.s.renames[channelRowPrefix+"c"].Start("launch")
				b.frames(2)
			},
			func(_ *testing.T, b *botsRig) { b.press(key.NameEscape) },
		},
		"the keyboard on a row": {
			func(_ *testing.T, b *botsRig) {
				b.router.Source().Execute(key.FocusCmd{Tag: &b.s.cards["beta"].Clickable})
				b.frames(2)
			},
			func(_ *testing.T, b *botsRig) { b.router.Source().Execute(key.FocusCmd{}) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBotsRig(t)
			c.hold(t, b)
			b.move()
			for range 3 {
				b.frames(1)
				if got := b.onScreen(t, "news", "alpha", "beta", "ops"); !slices.Equal(got, []string{"beta", "alpha", "ops", "news"}) {
					t.Fatalf("held, the list reads %v, want it as it was with news at the foot", got)
				}
			}
			c.release(t, b)
			b.frames(3)
			if got := b.onScreen(t, "news", "alpha", "beta", "ops"); !slices.Equal(got, []string{"news", "alpha", "beta", "ops"}) {
				t.Fatalf("let go, the list reads %v, want the latest active first", got)
			}
		})
	}
}

// Previous and next session walk the order on screen, held or not.
func TestTheSessionChordsFollowTheOrderOnScreen(t *testing.T) {
	b := newBotsRig(t)
	u := &window{model: b.m, sidebar: b.s}
	ids := func() []string {
		var out []string
		for _, c := range u.hotkeyCards() {
			out = append(out, c.id)
		}
		return out
	}
	g := b.glyph(t, "beta")
	b.hover(f32.Pt(float32(g.X), float32(g.Y)))
	b.move()
	if got := ids(); !slices.Equal(got, []string{"beta", "alpha"}) {
		t.Errorf("held, the chords walk %v, want the order on screen", got)
	}
	b.hover(f32.Pt(450, 580))
	b.frames(3)
	if got := ids(); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Errorf("let go, the chords walk %v, want the latest active first", got)
	}
	// Collapsed there is nothing to hold still.
	b.hover(f32.Pt(float32(g.X), float32(g.Y)))
	b.setBots(1, 3)
	b.s.open = false
	b.frames(3)
	if got := ids(); !slices.Equal(got, []string{"beta", "alpha"}) {
		t.Errorf("collapsed, the chords walk %v, want the list's own order", got)
	}
}

// A channel is renamed on its row: Enter keeps the name, Escape drops it, a
// name the project has leaves the field open, and the field stops at the limit.
func TestAChannelIsRenamedOnItsRow(t *testing.T) {
	long := strings.Repeat("a", api.ChannelNameLimit+5)
	for name, c := range map[string]struct {
		typed string
		end   key.Name
		want  string
		open  bool
	}{
		"Enter":                  {"release", key.NameReturn, "release", false},
		"Escape":                 {"release", key.NameEscape, "", false},
		"a name the project has": {"ops", key.NameReturn, "", true},
		"past the limit":         {long, key.NameReturn, long[:api.ChannelNameLimit], false},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBotsRig(t)
			g := b.glyph(t, "launch")
			b.rightClick(f32.Pt(float32(g.X), float32(g.Y)))
			b.settle(t)
			b.clickMenu(t, i18n.T("sidebar.sessionCard.rename"))
			b.frames(2)
			rename := b.s.renames[channelRowPrefix+"c"]
			if !rename.Active() {
				t.Fatal("Rename in the menu opened no field")
			}
			b.acts = nil
			b.router.Queue(key.EditEvent{Range: key.Range{End: len("launch")}, Text: c.typed})
			b.frame()
			b.press(c.end)
			b.frames(2)
			var got string
			for _, a := range b.acts {
				if a.channelEdit.Name != nil {
					got = *a.channelEdit.Name
				}
			}
			if got != c.want || rename.Active() != c.open {
				t.Errorf("renamed to %q with the field open %v, want %q and %v", got, rename.Active(), c.want, c.open)
			}
			if taken := b.shows(i18n.T("bots.channels.taken")); taken != c.open {
				t.Errorf("says the name is taken %v, want %v", taken, c.open)
			}
		})
	}
}

// New channel's name field stops at the limit too.
func TestNewChannelsNameStopsAtTheLimit(t *testing.T) {
	u := &window{model: &model{}}
	u.channels = newChannelsScreen()
	u.model.bots.list = []api.Bot{{SessionID: "Atlas", Role: "Lead", Look: api.Looks[0]}}
	d := &u.channels.newChannel
	d.show("p1", []backend.Session{{ID: "Atlas", Label: "Atlas", Kind: "claude"}})
	r := newFrameRig(image.Pt(500, 760), func(gtx C, th *ui.Theme) { u.layoutChannelDialog(gtx, th) })
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &d.name})
	r.frame()
	r.router.Queue(key.EditEvent{Text: strings.Repeat("a", api.ChannelNameLimit+5)})
	r.frame()
	if got := d.name.Len(); got != api.ChannelNameLimit {
		t.Errorf("the field holds %d, want %d", got, api.ChannelNameLimit)
	}
}

// The header gives a channel its topic and takes it away.
func TestTheTopicIsEditedInTheHeader(t *testing.T) {
	for name, c := range map[string]struct{ had, click, typed string }{
		"added":  {"", "addTopic", "Friday launch"},
		"erased": {"Friday launch", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, f := channelFrames(t)
			u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Topic: c.had}})
			label := c.had
			if c.click != "" {
				label = i18n.T("bots.channels." + c.click)
			}
			r.clickLabel(t, label)
			r.frames(2)
			r.router.Queue(key.EditEvent{Range: key.Range{End: len(c.had)}, Text: c.typed})
			r.frame()
			r.press(key.NameReturn)
			body := f.waitCall(t, api.ChannelsEdit.Name)
			if !strings.Contains(body, `"topic":"`+c.typed+`"`) {
				t.Errorf("%s = %s, want the topic %q", api.ChannelsEdit.Name, body, c.typed)
			}
		})
	}
}

// Each list's rail button wears the amber dot while something in it waits.
func TestEachListsRailButtonDotsWhatWaits(t *testing.T) {
	for name, c := range map[string]struct {
		waiting        string
		sessions, bots bool
	}{
		"a session":          {"plain", true, false},
		"a bot's own worker": {"worker", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := sidebarModel(t, openedBy(ss("plain", "bot", "worker"), "worker", "bot"))
			m.bots.set("", []api.Bot{{SessionID: "bot", Role: "r"}})
			reportStatus(m, c.waiting, statusWaiting)
			sessions, bots := m.listMarks(nil)
			a := newArrangeRig(480, topbarFrame{sessionsWait: sessions.waits, botsWait: bots.waits})
			a.ground = a.theme.Canvas
			a.frame()
			dot := a.theme.On(a.theme.Canvas).ToneWait
			for id, want := range map[string]bool{railSessions: c.sessions, railBots: c.bots} {
				got := a.dotAt(t, a.spot(t, id))
				if worn := got.R == dot.R && got.G == dot.G && got.B == dot.B; worn != want {
					t.Errorf("%s wears the dot %v, want %v", id, worn, want)
				}
			}
		})
	}
}

// A bot's row is carried onto a pane and becomes one beside it.
func TestABotIsDraggedIntoAPane(t *testing.T) {
	u, r, _ := chatFramesIn(t, api.ViewTerminal, image.Pt(1400, 800), busySession())
	m, _ := newLayoutsModel(t)
	m.invalidate = r.invalidate
	m.projects[0].Sessions[0].ID, m.projects[0].Sessions[1].ID = "alpha", "beta"
	m.projects[0].Sessions[0].Label, m.projects[0].Sessions[1].Label = "alpha", "beta"
	m.activeProject, m.active = "lich", "alpha"
	m.bots.set("", []api.Bot{{SessionID: "alpha", Label: "alpha", Role: "r"}, {SessionID: "beta", Label: "beta", Role: "r"}})
	u.model = m
	u.sidebar, u.topbar, u.dock, u.git, u.extPanel = newSidebar(&u.root), &topbar{}, &dock{}, &gitPanel{}, &extensionPanel{}
	u.sidebar.open, u.sidebar.widthRem = true, 20
	pane := image.Rect(400, 0, 1400, 800)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.readDragPointer(gtx)
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &u.layoutStage.pointer.tag)
			u.sidebar.layout(gtx, th, m, "alpha")
			at := op.Offset(pane.Min).Push(gtx.Ops)
			u.paneDropZones(gtx, "alpha", image.Rectangle{Max: pane.Size()}, pane, true)
			at.Pop()
			area.Pop()
			u.endStrandedDrag(gtx)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.settle(t)
	g := r.glyph(t, "beta")
	from, to := f32.Pt(float32(g.X), float32(g.Y)), f32.Pt(1350, 400)
	for _, e := range []pointer.Event{
		{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: from},
		{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(0, 12))},
		{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: to},
		{Kind: pointer.Release, Position: to},
	} {
		e.Source = pointer.Mouse
		r.router.Queue(e)
		r.frame()
	}
	u.ctx = context.Background()
	u.applyLayoutStage()
	if alpha, beta := m.layoutOf("alpha"), m.layoutOf("beta"); alpha == "" || beta != alpha {
		t.Errorf("alpha is in layout %q and beta in %q, want both in one", alpha, beta)
	}
}
