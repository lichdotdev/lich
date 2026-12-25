package main

import (
	"encoding/json"
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A worked line stands in the head of its turn's message: the author's last one
// inside the turn, else the final message posted right after the line.
func TestWorkedOnFindsTheTurnsMessage(t *testing.T) {
	post := func(id int64, author string, at int64) api.ChannelMessage {
		return api.ChannelMessage{ID: id, Author: author, Kind: api.MessagePost, At: at}
	}
	worked := func(id int64, author string, at, seconds int64) api.ChannelMessage {
		return api.ChannelMessage{ID: id, Author: author, Kind: api.MessageWorked, At: at, Seconds: seconds}
	}
	cases := []struct {
		name string
		msgs []api.ChannelMessage
		want map[int64]int64 // message id to worked id
	}{
		{"one post in the turn", []api.ChannelMessage{post(1, "a", 110), worked(2, "a", 180, 80)}, map[int64]int64{1: 2}},
		{"several posts take the last", []api.ChannelMessage{post(1, "a", 110), post(2, "a", 150), worked(3, "a", 180, 80)}, map[int64]int64{2: 3}},
		{"two members at once", []api.ChannelMessage{post(1, "a", 110), post(2, "b", 120), worked(3, "a", 130, 30), worked(4, "b", 140, 40)}, map[int64]int64{1: 3, 2: 4}},
		{"nothing posted: the final message follows", []api.ChannelMessage{post(1, "", 90), worked(2, "a", 180, 80), post(3, "b", 180), post(4, "a", 181)}, map[int64]int64{4: 2}},
		{"a silent turn keeps its line", []api.ChannelMessage{worked(1, "a", 180, 80)}, map[int64]int64{}},
		{"a later turn's message is not the final one", []api.ChannelMessage{worked(1, "a", 180, 80), post(2, "a", 500)}, map[int64]int64{}},
		{"an earlier turn's post stays out", []api.ChannelMessage{post(1, "a", 50), worked(2, "a", 180, 80)}, map[int64]int64{}},
		{"the previous worked line ends the turn", []api.ChannelMessage{post(1, "a", 100), worked(2, "a", 101, 2), worked(3, "a", 103, 4)}, map[int64]int64{1: 2}},
		{"a list loaded from the worked line on", []api.ChannelMessage{worked(1, "a", 180, 80), worked(2, "b", 181, 5)}, map[int64]int64{}},
		{"clocks cut to the second", []api.ChannelMessage{post(1, "a", 99), worked(2, "a", 180, 80)}, map[int64]int64{1: 2}},
		{"a handoff is the turn's message", []api.ChannelMessage{{ID: 1, Author: "a", Kind: api.MessageHandoff, At: 110}, worked(2, "a", 180, 80)}, map[int64]int64{1: 2}},
		{"joins between are passed over", []api.ChannelMessage{post(1, "a", 110), {ID: 2, Author: "a", Kind: api.MessageJoined, At: 120}, worked(3, "a", 180, 80)}, map[int64]int64{1: 3}},
	}
	for _, tc := range cases {
		got := map[int64]int64{}
		for id, w := range workedOn(tc.msgs) {
			got[id] = w.ID
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A turn that left a message draws no line of its own: the head of the message
// says how long it worked. A turn that left none keeps its line.
func TestChannelHeadSaysHowLongItWorked(t *testing.T) {
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 190, At: 200},
		api.ChannelMessage{ID: 3, Author: "s2", AuthorLabel: "Scout", Kind: api.MessageWorked, Seconds: 6, At: 300},
	)
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}, {SessionID: "s2", Label: "Scout"}}}})
	drawn := r.settle(t)
	if !r.shows("worked 3m") || strings.Contains(drawn, "Atlas worked 3m in its session") {
		t.Errorf("the turn's time is not in the message's head:\n%s", drawn)
	}
	if !r.shows("Scout worked 6s in its session") {
		t.Errorf("a turn with no message lost its line:\n%s", drawn)
	}
}

// A member called with @ reads by its name, in a member's message and in the
// person's, and what is copied is as typed.
func TestAChannelDrawsAMentionedMember(t *testing.T) {
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "@Atlas look", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "ok @atlas", At: 110},
	)
	r.settle(t)
	p := u.channels.pane("c1")
	if p.mentions == nil || len(p.mentions.Names) != 1 || p.mentions.Names[0] != "Atlas" {
		t.Fatalf("the thread marks %+v, want the channel's members", p.mentions)
	}
}

// A member waiting on the person shows what it asks, under the messages.
func TestAChannelWaitSaysWhatIsAsked(t *testing.T) {
	u, r, _ := channelFrames(t)
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{{ID: "s1", Kind: "codex", Label: "Atlas"}}}}
	for _, s := range []api.SessionStatus{{ID: "s1", State: statusBusy}, {ID: "s1", State: statusWaiting, Reason: "May I post the brief?"}} {
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	r.frames(3)
	if !r.showsAll(i18n.T("bots.channels.waiting", i18n.Args{"name": "Atlas"}), "May I post the brief?") {
		t.Errorf("the thread lacks what is asked:\n%s", r.drawn())
	}
}

// A mention is drawn with the member's face, in a member's message and in the
// person's own.
func TestAMentionsFaceIsDrawnInEveryMessage(t *testing.T) {
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "@Nova look", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "ok @Nova", At: 110},
	)
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{{ID: "s1", Kind: "claude", Label: "Atlas"}, {ID: "s2", Kind: "claude", Label: "Nova"}}}}
	u.model.bots.set("", []api.Bot{{SessionID: "s2", Role: "Plans", Look: "king"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}, {SessionID: "s2", Label: "Nova"}}}})
	r.settle(t)
	img := renderGrounded(t, r)
	// Nova posted nothing, so under the head its crown is only in a mention.
	crown := color.RGBA{R: 229, G: 224, B: 101, A: 255}
	head := int(botHeadHeight)
	person := image.Rectangle{}
	for _, n := range r.nodes() {
		if n.Desc.Label == "@Nova look" {
			person = n.Desc.Bounds
		}
	}
	mine, theirs := 0, 0
	for y := head; y < img.Bounds().Max.Y; y++ {
		for x := range img.Bounds().Max.X {
			switch {
			case img.RGBAAt(x, y) != crown:
			case image.Pt(x, y).In(person):
				mine++
			case y >= person.Max.Y:
				theirs++
			}
		}
	}
	if mine == 0 || theirs == 0 {
		t.Errorf("the face's crown: %d pixels in the person's message, %d in the member's", mine, theirs)
	}
}

// The wait's row opens the conversation that waits.
func TestAChannelWaitOpensTheSessionThatWaits(t *testing.T) {
	u, r, _ := channelFrames(t)
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{{ID: "s1", Kind: "claude", Label: "Atlas"}, {ID: "seat", Kind: "claude", Label: "Atlas #launch"}}}}
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas", Seat: "seat"}}}})
	for _, state := range []string{statusBusy, statusWaiting} {
		data, err := json.Marshal(api.SessionStatus{ID: "seat", State: state})
		if err != nil {
			t.Fatal(err)
		}
		if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	r.frames(3)
	r.click(t, r.at(t, i18n.T("bots.channels.waiting", i18n.Args{"name": "Atlas"})))
	if p, _ := u.model.project(); p.ActiveSessionID != "seat" {
		t.Errorf("the row opened %q, want the seat that waits", p.ActiveSessionID)
	}
}

// A bot whose chat is closed is still a member with a face: its messages and
// its mentions draw it, never a provider's mark.
func TestAClosedBotKeepsItsFaceInTheThread(t *testing.T) {
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "s2", AuthorLabel: "Nova", Kind: api.MessagePost, Text: "done", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "ok @Nova", At: 110},
	)
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{{ID: "s1", Kind: "claude", Label: "Atlas"}}}}
	u.model.bots.set("", []api.Bot{{SessionID: "s2", ProjectID: "p", Label: "Nova", Look: "king"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}, {SessionID: "s2", Label: "Nova"}}}})
	r.settle(t)
	img := renderGrounded(t, r)
	column := r.glyph(t, "Nova").X - 2
	crown := color.RGBA{R: 229, G: 224, B: 101, A: 255}
	face, mention := 0, 0
	for y := int(botHeadHeight); y < img.Bounds().Max.Y; y++ {
		for x := range img.Bounds().Max.X {
			switch {
			case img.RGBAAt(x, y) != crown:
			case x < column:
				face++
			default:
				mention++
			}
		}
	}
	if face == 0 || mention == 0 {
		t.Errorf("the closed bot's crown: %d pixels beside its message, %d in its mention:\n%s", face, mention, r.drawn())
	}
}

// The @ list draws a bot whose chat is closed with its look, as its messages
// do, never its provider's mark.
func TestTheMentionListDrawsAClosedBotsFace(t *testing.T) {
	u, _, _ := channelFrames(t)
	u.model.bots.set("", []api.Bot{{SessionID: "s2", ProjectID: "p", Label: "Nova", Role: "Plans", Look: "king"}})
	members := u.mentionMembers(api.Channel{ID: "c1", ProjectID: "p", Members: []api.ChannelMember{{SessionID: "s2", Label: "Nova"}}})
	r := newFrameRig(image.Pt(40, 40), func(gtx C, th *ui.Theme) { members[0].face(gtx, th) })
	r.frame()
	crown := color.RGBA{R: 229, G: 224, B: 101, A: 255}
	img := renderGrounded(t, r)
	for y := range img.Bounds().Max.Y {
		for x := range img.Bounds().Max.X {
			if img.RGBAAt(x, y) == crown {
				return
			}
		}
	}
	t.Error("the closed bot's row drew no crown")
}
