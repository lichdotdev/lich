package backend

import (
	"encoding/json"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func eventOf(name string, data any) Event {
	raw, _ := json.Marshal(data)
	return Event{Name: name, Data: raw}
}

func TestKeyEventKeysWhatNamesTheServersThings(t *testing.T) {
	for _, tc := range []struct {
		ev       Event
		name     string
		data     string
		applied  bool
		testName string
	}{
		{eventOf(api.SessionCwdEvent.Name, api.SessionCwd{ID: "s1", Cwd: "/repo"}), api.SessionCwdEvent.Name,
			`{"cwd":"\u001fbox\u001f/repo","host":"","id":"\u001fbox\u001fs1"}`, true, "named members"},
		{eventOf(api.SessionsFiledEvent.Name, api.SessionsFiled{ProjectID: "p", IDs: []string{"a", ""}}), api.SessionsFiledEvent.Name,
			`{"folder":"","ids":["\u001fbox\u001fa",""],"projectId":"\u001fbox\u001fp"}`, true, "lists, an empty id left empty"},
		{eventOf(api.ThreadFixesEvent.Name, []api.ThreadFix{{Path: "/repo", CommentID: 9007199254740993}}), api.ThreadFixesEvent.Name,
			`[{"commentId":9007199254740993,"number":0,"path":"\u001fbox\u001f/repo","threadId":""}]`, true, "nested, numbers kept whole"},
		{Event{Name: api.TerminalExitEvents.Prefix + "s1", Data: json.RawMessage(`{}`)},
			api.TerminalExitEvents.Prefix + Key("box", "s1"), `{}`, true, "an id in the name"},
		{eventOf(api.WindowCloseEvent.Name, nil), api.WindowCloseEvent.Name, `null`, false, "about the window"},
	} {
		got, applied := (&Client{server: "box"}).keyEvent(tc.ev)
		if applied != tc.applied || got.Name != tc.name || (applied && string(got.Data) != tc.data) {
			t.Errorf("%s: got %s %s applied=%v, want %s %s applied=%v", tc.testName, got.Name, got.Data, applied, tc.name, tc.data, tc.applied)
		}
	}
}

// A server's session waiting on others reaches the window, keyed: the chip
// over its composer names the sessions it waits on.
func TestAServersAwaitingIsKeyed(t *testing.T) {
	got, applied := (&Client{server: "box"}).keyEvent(eventOf(api.SessionAwaitingEvent.Name, api.SessionAwaiting{ID: "s1", On: []string{"s2"}}))
	if want := `{"id":"\u001fbox\u001fs1","on":["\u001fbox\u001fs2"]}`; !applied || string(got.Data) != want {
		t.Errorf("got %s applied=%v, want %s", got.Data, applied, want)
	}
}
