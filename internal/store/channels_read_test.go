package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestThePersonsMarkStopsAtTheMessageShownAndNeverGoesBack(t *testing.T) {
	svc := botTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	post := func(text string) int64 {
		id, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", Author: "s1", Kind: api.MessagePost, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	shown := post("drawn")
	post("landed before the call")
	for _, upTo := range []int64{shown, shown - 1} {
		if err := svc.MarkPersonRead("c1", upTo); err != nil {
			t.Fatal(err)
		}
		list, err := svc.Channels()
		if err != nil {
			t.Fatal(err)
		}
		if list[0].PersonRead != shown || list[0].Unread != 1 {
			t.Fatalf("after marking %d: read %d, %d unread, want %d and 1", upTo, list[0].PersonRead, list[0].Unread, shown)
		}
	}
}
