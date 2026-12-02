package browser

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/browserwire"
)

func started(id, kind string, at time.Duration) browserwire.RequestEvent {
	return browserwire.RequestEvent{ID: id, Type: kind, Started: true, At: int64(at)}
}

func TestFetchesHoldOnlyAnActionThatBeganBeforeThem(t *testing.T) {
	var p webkitPage
	before := time.Unix(100, 0)
	action := before.Add(time.Second)
	p.noteRequest(started("poll", browserwire.RequestFetch, 0), before)
	if p.requests.since(browserTime{wall: action}) {
		t.Fatal("a fetch from before the action holds it")
	}
	p.noteRequest(started("api", browserwire.RequestXHR, 0), action)
	if !p.requests.since(browserTime{wall: action}) {
		t.Fatal("the action's own XHR does not hold it")
	}
	p.noteRequest(browserwire.RequestEvent{ID: "api", Finished: true}, action)
	if p.requests.since(browserTime{wall: action}) {
		t.Fatal("a finished XHR still holds the action")
	}
	p.noteRequest(started("img", browserwire.RequestImage, 0), action)
	if p.requests.since(browserTime{wall: action}) {
		t.Fatal("an image holds the action")
	}
}

func TestFetchesUseTheBrowserClockWhenWallTimeDiffers(t *testing.T) {
	var p webkitPage
	wall := time.Unix(100, 0)
	start := browserTime{wall: wall, ticks: time.Second}
	p.noteRequest(started("poll", browserwire.RequestFetch, 500*time.Millisecond), wall.Add(time.Second))
	if p.requests.since(start) {
		t.Error("a fetch from before the action holds it")
	}
	p.noteRequest(browserwire.RequestEvent{ID: "poll", Finished: true}, wall)
	p.noteRequest(started("api", browserwire.RequestFetch, 2*time.Second), wall.Add(-time.Second))
	if !p.requests.since(start) {
		t.Error("the action's own fetch does not hold it")
	}
}

func TestFetchesKeepARedirectAtItsFirstBegin(t *testing.T) {
	var p webkitPage
	first := time.Unix(100, 0)
	p.noteRequest(started("r", browserwire.RequestFetch, 0), first)
	p.noteRequest(started("r", browserwire.RequestFetch, 0), first.Add(time.Second))
	if p.requests.since(browserTime{wall: first.Add(time.Millisecond)}) {
		t.Fatal("a redirect moved the fetch's begin past the action that started it")
	}
}
