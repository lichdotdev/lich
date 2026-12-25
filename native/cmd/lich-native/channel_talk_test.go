package main

import (
	"encoding/json"
	"image"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// bubbleAt is a time of the day the talk tests happen on, in seconds.
func bubbleAt(hour, minute int) int64 {
	return time.Date(2026, 12, 25, hour, minute, 0, 0, time.Local).Unix()
}

func bubblePost(id int64, author, label, text string, at int64) api.ChannelMessage {
	return api.ChannelMessage{ID: id, ChannelID: "c1", Kind: api.MessagePost, Author: author, AuthorLabel: label, Text: text, At: at}
}

// bubbleFrames is channelFrames with two bots in the channel, Atlas and Forge,
// each with its seat, on the day of bubbleAt.
func bubbleFrames(t *testing.T, msgs ...api.ChannelMessage) (*window, *frameRig) {
	t.Helper()
	u, r, _ := channelFrames(t, msgs...)
	r.now = time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "atlas-seat", Kind: "claude", Label: "Atlas in #launch"},
		{ID: "forge", Kind: "codex", Label: "Forge"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", Role: "Builder", Look: "smith"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"}, {SessionID: "forge", Label: "Forge"},
	}}})
	return u, r
}

// boundsOf is where the first thing labelled label was drawn.
func (r *frameRig) boundsOf(t *testing.T, label string) image.Rectangle {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			return n.Desc.Bounds
		}
	}
	t.Fatalf("nothing labelled %q:\n%s", label, r.drawn())
	return image.Rectangle{}
}

const (
	bubbleLong   = "Forge, make the banner for the post, 1200 by 630, with the logo on the left, and then export the same banner once more for the newsletter at 600 by 200, keeping the same margins on every side of it."
	bubbleAnswer = "The banner is ready in #412."
)

// A member's messages in a row are one group under one name, their balloons
// from one column, short of the column's right, where the person's end.
func TestAMembersMessagesInARowAreOneGroup(t *testing.T) {
	_, r := bubbleFrames(t,
		bubblePost(1, "", "", "Plan the launch.", bubbleAt(11, 2)),
		bubblePost(2, "atlas", "Atlas", "On it.", bubbleAt(11, 2)),
		bubblePost(3, "atlas", "Atlas", bubbleLong, bubbleAt(11, 3)),
		bubblePost(4, "forge", "Forge", bubbleAnswer, bubbleAt(11, 4)),
	)
	r.settle(t)
	for name, want := range map[string]int{"Atlas": 1, "Forge": 1} {
		if got := r.count(name); got != want {
			t.Errorf("%s is named %d times, want %d:\n%s", name, got, want, r.drawn())
		}
	}
	person, first, long := r.boundsOf(t, "Plan the launch."), r.boundsOf(t, "On it."), r.boundsOf(t, bubbleLong)
	if first.Min.X != long.Min.X {
		t.Errorf("the group's balloons start at %d and %d", first.Min.X, long.Min.X)
	}
	if room := person.Max.X - long.Max.X; room < 80 {
		t.Errorf("a long balloon stops %d short of the person's right edge, want 80:\n%v %v", room, long, person)
	}
	writeShot(t, r, "channel-talk-group.png")
}

// A group that gains a message moves its face, never the rows over it.
func TestAGroupThatGrowsKeepsItsRows(t *testing.T) {
	msgs := []api.ChannelMessage{
		bubblePost(1, "atlas", "Atlas", "One.", bubbleAt(11, 2)),
		bubblePost(2, "atlas", "Atlas", "Two.", bubbleAt(11, 2)),
	}
	u, r := bubbleFrames(t, msgs...)
	r.settle(t)
	apart := r.boundsOf(t, "Two.").Min.Y - r.boundsOf(t, "One.").Min.Y
	u.model.channels.setThread("c1", append(msgs, bubblePost(3, "atlas", "Atlas", "Three.", bubbleAt(11, 3))))
	r.settle(t)
	if got := r.boundsOf(t, "Two.").Min.Y - r.boundsOf(t, "One.").Min.Y; got != apart {
		t.Errorf("the rows stand %d apart after the group grew, %d before", got, apart)
	}
	if next := r.boundsOf(t, "Three.").Min.Y - r.boundsOf(t, "Two.").Min.Y; next != apart {
		t.Errorf("the new row stands %d under the last, want %d", next, apart)
	}
}

// One centred line says when the conversation started and when it came back
// after a pause; a message's own time is not drawn at rest.
func TestAThreadDatesItsStartAndItsPauses(t *testing.T) {
	_, r := bubbleFrames(t,
		bubblePost(1, "atlas", "Atlas", "One.", bubbleAt(11, 2)),
		bubblePost(2, "atlas", "Atlas", "Two.", bubbleAt(11, 8)),
		bubblePost(3, "atlas", "Atlas", "Three.", bubbleAt(11, 40)),
	)
	r.settle(t)
	if !r.showsAll("Today, 11:02", "11:40") {
		t.Errorf("the thread lacks its start or its pause:\n%s", r.drawn())
	}
	if r.shows("11:08") || r.shows("11:02") {
		t.Errorf("a message's own time is drawn at rest:\n%s", r.drawn())
	}
	if got := r.count("Atlas"); got != 2 {
		t.Errorf("Atlas is named %d times, want 2: the pause starts a new group", got)
	}
}

// A task stays in its sender's balloon and a line under it says who took it.
func TestAHandoffSaysWhoTookIt(t *testing.T) {
	task := bubblePost(2, "atlas", "Atlas", "Make the banner.", bubbleAt(11, 3))
	task.Kind, task.To = api.MessageHandoff, "forge"
	_, r := bubbleFrames(t,
		bubblePost(1, "atlas", "Atlas", "On it.", bubbleAt(11, 2)),
		task,
		bubblePost(3, "atlas", "Atlas", "And the post is mine.", bubbleAt(11, 4)),
	)
	r.settle(t)
	if !r.showsAll("Handed to", "Forge", "11:03") {
		t.Fatalf("no line says who took the task:\n%s", r.drawn())
	}
	line, over, under := r.glyph(t, "Handed to").Y, r.boundsOf(t, "Make the banner."), r.boundsOf(t, "And the post is mine.")
	if line < over.Max.Y || line > under.Min.Y {
		t.Errorf("the line at %d does not stand between %v and %v", line, over, under)
	}
	if got := r.count("Atlas"); got != 2 {
		t.Errorf("Atlas is named %d times, want 2: the line ends a group", got)
	}
	writeShot(t, r, "channel-talk-handed.png")
}

// A message's role, time and turn show under the pointer, without moving a
// row, and the turn opens the seat that worked.
func TestAMessagesDetailsShowUnderThePointer(t *testing.T) {
	u, r := bubbleFrames(t,
		bubblePost(1, "atlas", "Atlas", "Done.", bubbleAt(11, 2)),
		api.ChannelMessage{ID: 2, Kind: api.MessageWorked, Author: "atlas", AuthorLabel: "Atlas", Seconds: 190, At: bubbleAt(11, 4)},
		bubblePost(3, "atlas", "Atlas", "More.", bubbleAt(11, 5)),
	)
	r.settle(t)
	if r.shows("Team lead") || r.shows("11:02") {
		t.Fatalf("a message's details are drawn at rest:\n%s", r.drawn())
	}
	done, more := r.boundsOf(t, "Done."), r.boundsOf(t, "More.")
	r.hover(r.at(t, "Done."))
	r.frame()
	if !r.showsAll("Team lead", "worked 3m", "11:02") {
		t.Fatalf("the pointer on a message shows no details:\n%s", r.drawn())
	}
	if r.boundsOf(t, "Done.") != done || r.boundsOf(t, "More.") != more {
		t.Errorf("the details moved the rows")
	}
	writeShot(t, r, "channel-talk-hover.png")
	r.click(t, r.at(t, "worked 3m"))
	if p, _ := u.model.project(); p.ActiveSessionID != "atlas-seat" {
		t.Errorf("worked opened %q, want the seat", p.ActiveSessionID)
	}
}

// The menu says what the pointer does, for who has none.
func TestAMessagesMenuHoldsItsDetails(t *testing.T) {
	u, r := bubbleFrames(t,
		bubblePost(1, "atlas", "Atlas", "Done.", bubbleAt(11, 2)),
		api.ChannelMessage{ID: 2, Kind: api.MessageWorked, Author: "atlas", AuthorLabel: "Atlas", Seconds: 190, At: bubbleAt(11, 4)},
	)
	r.settle(t)
	r.rightClick(r.at(t, "Done."))
	r.settle(t)
	if !r.shows("Team lead · 11:02") {
		t.Fatalf("the menu lacks the role and time:\n%s", r.drawn())
	}
	r.clickMenu(t, "worked 3m")
	r.frames(2)
	if p, _ := u.model.project(); p.ActiveSessionID != "atlas-seat" {
		t.Errorf("the menu opened %q, want the seat", p.ActiveSessionID)
	}
}

// A member at work is a balloon with its step, going on its own group when
// the last message is its own.
func TestAWorkingMemberGoesOnItsGroup(t *testing.T) {
	u, r := bubbleFrames(t, bubblePost(1, "atlas", "Atlas", "On it.", bubbleAt(11, 2)))
	data, err := json.Marshal(api.SessionStatus{ID: "atlas-seat", State: statusBusy, Tool: "Edit", Detail: "banner.svg"})
	if err != nil {
		t.Fatal(err)
	}
	if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
		t.Fatal(err)
	}
	r.frames(3)
	if !r.shows("Editing banner.svg") {
		t.Fatalf("no step drawn:\n%s", r.drawn())
	}
	if got := r.count("Atlas"); got != 1 {
		t.Errorf("Atlas is named %d times, want 1:\n%s", got, r.drawn())
	}
	if said, step := r.boundsOf(t, "On it."), r.boundsOf(t, "Editing banner.svg"); said.Min.X != step.Min.X {
		t.Errorf("the step starts at %d, the balloons at %d", step.Min.X, said.Min.X)
	}
	writeShot(t, r, "channel-talk-live.png")
}

// A task handed to a bot since deleted has no name to say: no line, never its
// session id. A bot that is only closed and out of the channel keeps its own.
func TestAHandoffToAGoneBotDrawsNoLine(t *testing.T) {
	const gone = "c3478e2fb7c3cbda94bd8b9a70754ef9"
	task := bubblePost(1, "atlas", "Atlas", "Make the banner.", bubbleAt(11, 3))
	task.Kind, task.To = api.MessageHandoff, gone
	u, r := bubbleFrames(t, task)
	r.settle(t)
	if r.shows(gone) || r.shows("Handed to") {
		t.Errorf("a line names a bot that is gone:\n%s", r.drawn())
	}
	u.model.bots.set("", []api.Bot{{SessionID: gone, ProjectID: "p", Label: "Nova", Look: "king"}})
	r.settle(t)
	if !r.showsAll("Handed to", "Nova") {
		t.Errorf("a closed bot's task lacks its name:\n%s", r.drawn())
	}
}
