package store

import (
	"path/filepath"
	"strconv"
	"testing"
)

// A database of the version before the channels' deliveries gains the table.
func TestOpenAddsTheDeliveriesToAnOlderDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	seedDB(t, path, `DROP TABLE channel_deliveries; PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addChannelDeliveries)))
	if svc, err = open(path); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if got, err := svc.ChannelDeliveries(); err != nil || len(got) != 0 {
		t.Fatalf("ChannelDeliveries = %+v, %v", got, err)
	}
	if v := userVersion(t, path); v != len(migrations) {
		t.Errorf("user_version = %d, want %d", v, len(migrations))
	}
}
