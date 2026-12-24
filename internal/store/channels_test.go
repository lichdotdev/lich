package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A channel every member left is still renamed and given a topic.
func TestAChannelWithNoMembersIsStillEdited(t *testing.T) {
	svc := botTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "team", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LeaveChannels("s1"); err != nil {
		t.Fatal(err)
	}
	name, topic := "new", "t"
	if _, err := svc.EditChannel(ChannelEdit{ID: "c1", Name: &name, Topic: &topic}); err != nil {
		t.Fatal(err)
	}
	channels, err := svc.Channels()
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 1 || channels[0].Name != name || channels[0].Topic != topic {
		t.Errorf("channels = %+v, want %q with topic %q", channels, name, topic)
	}
}
