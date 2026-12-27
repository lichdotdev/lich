package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestMCPCreateChannelPostsItsArguments(t *testing.T) {
	t.Parallel()
	f := newFakeLich(t, `{"id":"c1","name":"launch","members":[]}`)

	replies := speak(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":
		{"name":"create_channel","arguments":{"name":"#launch","topic":"ship","members":["linus","Grace Hopper"],"first":"linus","stay_out":true}}}`)

	if text, failed := textOf(t, replies[0]); failed {
		t.Fatalf("tool reported a failure: %s", text)
	}
	call := f.only(t)
	if call.method != "channels.CreateOwn" {
		t.Fatalf("method = %q, want channels.CreateOwn", call.method)
	}
	want := api.CreateOwnChannelOptions{From: "s1", Name: "#launch", Topic: "ship", First: "linus", Members: []string{"linus", "Grace Hopper"}, StayOut: true}
	if got := optionsOf[api.CreateOwnChannelOptions](t, call); !reflect.DeepEqual(got, want) {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}

// channel_post hands its files to lich as the paths the agent named; the
// backend copies them (internal/bots).
func TestMCPChannelPostSendsItsFiles(t *testing.T) {
	t.Parallel()
	f := newFakeLich(t, `{}`)

	replies := speak(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":
		{"name":"channel_post","arguments":{"channel":"launch","text":"the mockup","files":["/tmp/a.png","/tmp/b.png"]}}}`)

	if text, failed := textOf(t, replies[0]); failed {
		t.Fatalf("tool reported a failure: %s", text)
	}
	want := api.ChannelSendOptions{From: "s1", Channel: "launch", Text: "the mockup", Files: []string{"/tmp/a.png", "/tmp/b.png"}}
	if got := optionsOf[api.ChannelSendOptions](t, f.only(t)); !reflect.DeepEqual(got, want) {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}

// channel_reply is channel_post naming the message it answers, and refuses a
// call that names none.
func TestMCPChannelReplyNamesTheMessage(t *testing.T) {
	t.Parallel()
	f := newFakeLich(t, `{}`)

	replies := speak(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":
		{"name":"channel_reply","arguments":{"channel":"launch","message_id":41,"text":"it was the cache","waiting_on":"person"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"channel_reply","arguments":{"channel":"launch","text":"yes"}}}`)

	if text, failed := textOf(t, replies[0]); failed {
		t.Fatalf("tool reported a failure: %s", text)
	}
	if text, failed := textOf(t, replies[1]); !failed || !strings.Contains(text, "channel_post") {
		t.Fatalf("a reply naming nothing answered %q (failed %v)", text, failed)
	}
	want := api.ChannelSendOptions{From: "s1", Channel: "launch", Text: "it was the cache", WaitingOn: "person", ReplyTo: 41}
	if got := optionsOf[api.ChannelSendOptions](t, f.only(t)); !reflect.DeepEqual(got, want) {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}

// What an edit leaves out stays as it is, and an empty first is a real
// request: the channel with no first.
func TestMCPEditChannelSendsOnlyWhatItChanges(t *testing.T) {
	t.Parallel()
	f := newFakeLich(t, `{"id":"c1","name":"launch","members":[]}`)

	replies := speak(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":
		{"name":"edit_channel","arguments":{"channel":"launch","first":"","add":["hopper"]}}}`)

	if text, failed := textOf(t, replies[0]); failed {
		t.Fatalf("tool reported a failure: %s", text)
	}
	call := f.only(t)
	if call.method != "channels.EditOwn" {
		t.Fatalf("method = %q, want channels.EditOwn", call.method)
	}
	got := optionsOf[api.EditOwnChannelOptions](t, call)
	if got.From != "s1" || got.Channel != "launch" || got.Name != nil || got.Topic != nil || got.First == nil || *got.First != "" ||
		!reflect.DeepEqual(got.Add, []string{"hopper"}) || len(got.Remove) != 0 {
		t.Errorf("options = %+v, want launch with hopper added, no first and the rest kept", got)
	}
}

// What a routine's save leaves out, or spells as no boolean, is sent as not
// said, so the backend keeps who wakes the bot.
func TestMCPScheduleRoutineSaysOnlyWhatWasGiven(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	for args, want := range map[string]api.SaveOwnRoutineOptions{
		``:                                 {},
		`,"writers":null,"failed":"maybe"`: {},
		`,"writers":false,"failed":"true"`: {Writers: &no, Failed: &yes},
	} {
		f := newFakeLich(t, `{}`)
		replies := speak(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":
			{"name":"schedule_routine","arguments":{"name":"CI","prompt":"look","event":"run_finished","every_minutes":2,"base":":default"`+args+`}}}`)
		if text, failed := textOf(t, replies[0]); failed {
			t.Fatalf("tool reported a failure: %s", text)
		}
		got := optionsOf[api.SaveOwnRoutineOptions](t, f.only(t))
		if !reflect.DeepEqual(got.Writers, want.Writers) || !reflect.DeepEqual(got.Failed, want.Failed) || got.Routine.Filter.Base != api.BranchDefault {
			t.Errorf("%s: sent %+v", args, got)
		}
	}
}

func TestMCPArgsList(t *testing.T) {
	cases := []struct {
		raw  any
		want []string
	}{
		{nil, nil},
		{[]any{"ada", " linus ", ""}, []string{"ada", "linus"}},
		{"ada, linus", []string{"ada", "linus"}},
	}
	for _, c := range cases {
		if got := (mcpArgs{"k": c.raw}).list("k"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("list(%#v) = %#v, want %#v", c.raw, got, c.want)
		}
	}
}

// channel_post shows the poster what the channel said that it had not read:
// the message it may have just repeated.
func TestMCPChannelPostShowsWhatItMissed(t *testing.T) {
	t.Parallel()
	for reply, want := range map[string]string{
		`{}`: "Posted.",
		`{"missed":[{"id":7,"author":"r1","authorLabel":"Review","text":"#1323 merged"}]}`:           "#1323 merged",
		`{"missed":[{"id":7,"author":"r1","authorLabel":"Review","text":"#1323 merged"}],"older":3}`: "channel_read with before 7",
	} {
		f := newFakeLich(t, reply)
		replies := speak(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":
			{"name":"channel_post","arguments":{"channel":"launch","text":"#1323 was merged"}}}`)
		text, failed := textOf(t, replies[0])
		if failed || !strings.Contains(text, want) {
			t.Fatalf("channel_post answered %q (failed %v), want %q in it", text, failed, want)
		}
	}
}
