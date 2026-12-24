package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func launchChannel(unread int) api.Channel {
	return api.Channel{ID: "c", ProjectID: "p", Name: "launch", Unread: unread, Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"},
		{SessionID: "forge", Label: "Forge", Seat: "forge-seat"},
	}}
}

func channelMarkModel(t *testing.T) (*model, func(unread int) string) {
	t.Helper()
	m, _ := sidebarModel(t, ss("atlas", "forge", "atlas-seat", "forge-seat"))
	return m, func(unread int) string {
		m.channels.set("", []api.Channel{launchChannel(unread)})
		m.mu.Lock()
		defer m.mu.Unlock()
		if sv := m.channelViews("p")[0].mark(); sv != nil {
			return sv.ID
		}
		return ""
	}
}

func runTool(m *model, id, tool string) {
	send(m, api.SessionStatusEvent.Name, statusEvent{ID: id, State: statusBusy, Tool: tool})
}

// A channel's row ends in one thing: someone waiting on the person, else the
// unread count, else the mark of a member at work.
func TestAChannelsRowEndsInWaitingThenUnreadThenWork(t *testing.T) {
	m, mark := channelMarkModel(t)
	runTool(m, "atlas-seat", "Edit")
	if got := mark(0); got != "atlas-seat" {
		t.Fatalf("at work and read, the mark is %q, want atlas-seat", got)
	}
	if got := mark(2); got != "" {
		t.Errorf("at work with 2 unread, the mark is %q, want the count alone", got)
	}
	reportStatus(m, "forge-seat", statusWaiting)
	if got := mark(2); got != "forge-seat" {
		t.Errorf("one waiting and 2 unread, the mark is %q, want forge-seat", got)
	}
}

// Working follows the thread's live block: a turn that only reads shows nothing.
func TestAMemberOnlyReadingMarksNoChannel(t *testing.T) {
	m, mark := channelMarkModel(t)
	runTool(m, "atlas-seat", "Read")
	if got := mark(0); got != "" {
		t.Errorf("only reading, the mark is %q, want none", got)
	}
	runTool(m, "atlas-seat", "Edit")
	if got := mark(0); got != "atlas-seat" {
		t.Errorf("after an edit, the mark is %q, want atlas-seat", got)
	}
}

func TestAChannelsRowDrawsTheMarkOverTheCount(t *testing.T) {
	b := newBotsRig(t)
	b.m.projects[0].Sessions = ss("alpha", "beta", "atlas-seat", "forge-seat")
	b.setChannels(launchChannel(2))
	b.frames(3)
	if !b.shows("2") {
		t.Fatalf("2 unread draws no count:\n%s", b.drawn())
	}
	reportStatus(b.m, "forge-seat", statusWaiting)
	b.frames(3)
	if b.shows("2") || b.s.corners["forge-seat"] == nil {
		t.Errorf("a waiting member left the count and no corner:\n%s", b.drawn())
	}
}

func TestAChannelWithNoMessageSaysItsTopic(t *testing.T) {
	for name, c := range map[string]struct {
		channel api.Channel
		want    string
	}{
		"nothing":   {api.Channel{}, i18n.T("bots.channels.noMessages")},
		"a topic":   {api.Channel{Topic: "Friday launch"}, "Friday launch"},
		"a message": {api.Channel{Topic: "Friday launch", LastText: "hi", LastAuthor: "Atlas"}, "Atlas: hi"},
	} {
		if got := lastMessage(c.channel); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestARowsDateFollowsTheInterfaceLanguage(t *testing.T) {
	i18n.SetCurrent(i18n.RU)
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	for want, at := range map[string]time.Time{
		"21 дек.":      now.AddDate(0, 0, -3),
		"21 дек. 2025": now.AddDate(-1, 0, -3),
	} {
		if got := rowTime(at, now); got != want {
			t.Errorf("%v reads %q, want %q", at, got, want)
		}
	}
}

// Renaming, the field takes the whole first line, over the time.
func TestRenamingAChannelCoversItsTime(t *testing.T) {
	b := newBotsRig(t)
	c := launchChannel(0)
	c.LastAt = time.Date(2020, time.March, 4, 12, 0, 0, 0, time.UTC).Unix()
	b.setChannels(c)
	b.frames(2)
	if !b.shows("Mar 4, 2020") {
		t.Fatalf("no time on the row:\n%s", b.drawn())
	}
	b.s.renames[channelRowPrefix+"c"].Start("launch")
	b.frames(2)
	if b.shows("Mar 4, 2020") {
		t.Error("the time stays beside the rename field")
	}
}

func TestAChannelsPictureStandsOnTheSameTileOnAnyRow(t *testing.T) {
	for _, lit := range []bool{false, true} {
		r := newFrameRig(image.Pt(100, 100), func(gtx C, th *ui.Theme) {
			channelPicture(gtx, th.On(cardFill(th, "", lit, false)), nil, botTile)
		})
		r.frame()
		if at := image.Pt(18, 18); !pixelIs(t, r, at, r.theme.Tile()) {
			t.Errorf("lit %v: the tile is %v, want %v", lit, renderRig(t, r).RGBAAt(at.X, at.Y), r.theme.Tile())
		}
	}
}

func TestARenameFieldsRingStandsOutsideItsText(t *testing.T) {
	edit := new(ui.InlineEdit)
	edit.Start("x")
	var height int
	r := newFrameRig(image.Pt(200, 100), func(gtx C, th *ui.Theme) {
		ui.Fill(gtx, th.Sidebar, 0)
		defer op.Offset(image.Pt(20, 20)).Push(gtx.Ops).Pop()
		field := th.InlineEdit(edit, ui.TextSM)
		field.Bleed = ui.Space(1)
		gtx.Constraints.Max.X = 100
		d, _ := field.Layout(gtx)
		height = d.Size.Y
	})
	r.frame()
	// the 1px ring sits just past 4 on each side of the field's 20..120
	for x, ring := range map[int]bool{15: true, 19: false, 124: true, 120: false} {
		if at := image.Pt(x, 20+height/2); pixelIs(t, r, at, r.theme.Sidebar) == ring {
			t.Errorf("x %d: painted %v, ring wanted %v", x, renderRig(t, r).RGBAAt(at.X, at.Y), ring)
		}
	}
}

// A bot's rename field covers its time too, its ring 4 outside the text.
func TestRenamingABotCoversItsTime(t *testing.T) {
	b := newBotsRig(t)
	b.setBots(time.Date(2020, time.March, 4, 12, 0, 0, 0, time.UTC).Unix(), 0)
	b.frames(2)
	name := b.glyph(t, "alpha")
	if !b.shows("Mar 4, 2020") {
		t.Fatalf("no time on the row:\n%s", b.drawn())
	}
	b.s.renames["alpha"] = new(ui.InlineEdit)
	b.s.renames["alpha"].Start("alpha")
	b.frames(2)
	if b.shows("Mar 4, 2020") {
		t.Error("the time stays beside the rename field")
	}
	img := renderRig(t, b.frameRig)
	// The ring is the 1px line just outside the 4 of room left of the text.
	at := image.Pt(name.X-5, name.Y+4)
	if img.RGBAAt(at.X, at.Y) == img.RGBAAt(at.X-2, at.Y) {
		t.Errorf("no ring 4 left of the name, at %v", at)
	}
}
