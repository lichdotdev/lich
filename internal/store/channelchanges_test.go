package store

import (
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// The files of a worked line outlive a restart and go with their channel.
func TestChannelChangesOutliveARestartAndGoWithTheChannel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	// The first open stops one migration short: lines written by it have no
	// changes to read.
	saved := migrations
	t.Cleanup(func() { migrations = saved })
	migrations = saved[:len(saved)-1]
	db, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := db.AddProject(ctx, api.AddProjectOptions{ID: "p1", Name: "proj", Path: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec(`INSERT INTO channel_messages (channel_id, author, author_label, at, kind, text) VALUES ('c1', 's1', 'S', 1, 'worked', '')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	migrations = saved
	if db, err = open(path); err != nil {
		t.Fatal(err)
	}
	id, err := db.AddWorked(api.ChannelMessage{ChannelID: "c1", Kind: api.MessageWorked}, []ChannelChange{{
		Path: "a.go", Added: 2, Removed: 1,
		Diffs: []string{"d"}, Cut: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if db, err = open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	msgs, err := db.Messages("c1", 0, 10)
	if err != nil || len(msgs) != 2 || msgs[0].Changes != nil || len(msgs[1].Changes) != 1 || msgs[1].Changes[0].Added != 2 {
		t.Fatalf("Messages = %+v, %v", msgs, err)
	}
	o := api.ChannelDiffOptions{ID: "c1", MessageID: id, Path: "a.go"}
	if d, err := db.ChannelDiff(o); err != nil || !d.Cut || len(d.Diffs) != 1 {
		t.Fatalf("ChannelDiff = %+v, %v", d, err)
	}
	if err := db.DeleteChannel("c1"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.db.QueryRow(`SELECT COUNT(*) FROM channel_changes`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d changes left after the channel, %v", left, err)
	}
}
