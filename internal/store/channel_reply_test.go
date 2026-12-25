package store

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A thread written before replies existed reads as plain messages, and takes
// a reply to one of them.
func TestUpgradeKeepsOldMessagesPlain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
ALTER TABLE channel_messages DROP COLUMN reply_to;
INSERT INTO channel_messages (channel_id, author, author_label, at, kind, text) VALUES ('c1', 'ada', 'ada', 1, 'post', 'hello');
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addChannelReplyTo)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	msgs, err := svc.Messages("c1", 0, 10)
	if err != nil || len(msgs) != 1 || msgs[0].ReplyTo != nil {
		t.Fatalf("messages %+v (%v), want one plain message", msgs, err)
	}
	if _, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", Kind: api.MessagePost, Text: "hi", At: 2,
		ReplyTo: &api.ChannelQuote{ID: msgs[0].ID}}); err != nil {
		t.Fatal(err)
	}
	msgs, err = svc.Messages("c1", 0, 10)
	want := api.ChannelQuote{ID: msgs[0].ID, Author: "ada", AuthorLabel: "ada", Text: "hello"}
	if err != nil || msgs[1].ReplyTo == nil || *msgs[1].ReplyTo != want {
		t.Fatalf("messages %+v (%v), want the reply quoting the old one", msgs, err)
	}
}
