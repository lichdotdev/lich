package main

import (
	"image"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
)

// delivery is channel c1's pull request n, merged n seconds in, of a session
// that is gone.
func delivery(n int) api.ChannelDelivery {
	return api.ChannelDelivery{
		ChannelID: "c1", Forge: api.ForgeGitHub, Number: n, Here: true, MergedAt: int64(n),
		URL:      "https://github.com/o/r/pull/" + strconv.Itoa(n),
		MemberID: "forge", MemberLabel: "Forge", SessionID: "gone" + strconv.Itoa(n), SessionTitle: "Delivery " + strconv.Itoa(n),
	}
}

// deliveries are n of them, the newest first, as the backend sends them.
func deliveries(n int) []api.ChannelDelivery {
	var out []api.ChannelDelivery
	for i := n; i > 0; i-- {
		out = append(out, delivery(i))
	}
	return out
}

func deliveredFrames(t *testing.T, list []api.ChannelDelivery) (*window, *frameRig) {
	t.Helper()
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	u.pulls = newPullsScreen(newPullsStore(t.Context(), u.client, newForgeStore(u.client, func() {}), func() {}), &u.root)
	u.model.deliveries.set("", list)
	u.channels.rail.work.OpenAt(image.Point{})
	r.frames(3)
	return u, r
}

func TestDeliveredShowsFiveThenTheRest(t *testing.T) {
	_, r := deliveredFrames(t, deliveries(9))
	title := i18n.T("bots.channels.delivered")
	more := i18n.T("bots.channels.showMore", i18n.Args{"count": 4})
	// Work counts the open sessions alone, its group what was delivered.
	if !r.showsAll(title, "9", "3", "Delivery 9", "#9", "Delivery 5", more) || r.shows("Delivery 4") {
		t.Fatalf("nine delivered:\n%s", r.drawn())
	}
	if newest, older := r.boundsOf(t, "Delivery 9"), r.boundsOf(t, "Delivery 5"); newest.Min.Y >= older.Min.Y {
		t.Errorf("the newest at %v is not above the older at %v", newest, older)
	}
	r.queueClick(r.at(t, more))
	r.frames(2)
	if !r.showsAll("Delivery 4", "Delivery 1") || r.shows(more) {
		t.Errorf("after Show more:\n%s", r.drawn())
	}
}

func TestNothingDeliveredIsNoGroup(t *testing.T) {
	_, r := deliveredFrames(t, nil)
	if r.shows(i18n.T("bots.channels.delivered")) {
		t.Errorf("a group with nothing in it:\n%s", r.drawn())
	}
}

// Another channel's deliveries stay out, and so does one an open session
// still shows.
func TestDeliveredHidesOpenSessionsAndOtherChannels(t *testing.T) {
	open, other := delivery(2), delivery(3)
	open.SessionID, other.ChannelID = "banner", "c2"
	_, r := deliveredFrames(t, []api.ChannelDelivery{other, open, delivery(1)})
	if !r.shows("Delivery 1") || r.shows("Delivery 2") || r.shows("Delivery 3") {
		t.Errorf("delivered:\n%s", r.drawn())
	}
}

func TestOnlyDeliveriesStandWithoutTheNoWorkLine(t *testing.T) {
	u, r := deliveredFrames(t, deliveries(1))
	u.model.projects[0].Sessions = nil
	r.frames(2)
	if !r.shows("Delivery 1") || r.shows(i18n.T("bots.channels.noWork")) {
		t.Errorf("only deliveries:\n%s", r.drawn())
	}
}

func TestADeliveredRowOpensItsPullRequest(t *testing.T) {
	u, r := deliveredFrames(t, deliveries(1))
	r.queueClick(r.at(t, "Delivery 1"))
	r.frames(2)
	if !u.pulls.open {
		t.Errorf("Pulls did not open:\n%s", r.drawn())
	}
}

// A title the row cuts is whole in a tooltip; one it holds has none.
func TestACutTitleInWorkShowsWholeOnHover(t *testing.T) {
	long, short := delivery(2), delivery(1)
	long.SessionTitle = "A title long enough to run past the end of a row in the Work panel"
	_, r := deliveredFrames(t, []api.ChannelDelivery{long, short})
	for title, drawn := range map[string]int{long.SessionTitle: 2, short.SessionTitle: 1} {
		r.hover(r.at(t, title))
		r.now = r.now.Add(time.Second)
		r.frames(2)
		if got := r.count(title); got != drawn {
			t.Errorf("%q drawn %d times under the pointer, want %d:\n%s", title, got, drawn, r.drawn())
		}
	}
}
