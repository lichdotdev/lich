package store

import (
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func TestServersRoundTripInInsertOrderAndDelete(t *testing.T) {
	svc := newTestStore(t)
	want := []api.ServerConfig{
		{ID: "a", Name: "devbox", Destination: "devbox"},
		{ID: "b", Name: "gpu", Destination: "ana@10.0.4.12:2222"},
	}
	for _, c := range want {
		if err := svc.SaveServer(c); err != nil {
			t.Fatal(err)
		}
	}
	renamed := api.ServerConfig{ID: "a", Name: "work", Destination: "work-box"}
	if err := svc.SaveServer(renamed); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Servers()
	if err != nil {
		t.Fatal(err)
	}
	if order := []api.ServerConfig{renamed, want[1]}; !slices.Equal(got, order) {
		t.Errorf("Servers() = %+v, want %+v", got, order)
	}
	if err := svc.DeleteServer("a"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteServer("a"); err != nil {
		t.Errorf("deleting a gone server: %v", err)
	}
	if got, _ := svc.Servers(); !slices.Equal(got, want[1:]) {
		t.Errorf("after delete Servers() = %+v, want %+v", got, want[1:])
	}
}

func TestServerConnectedIsKeptAcrossARenameUntilLeft(t *testing.T) {
	svc := newTestStore(t)
	if err := svc.SaveServer(api.ServerConfig{ID: "a", Name: "devbox", Destination: "devbox"}); err != nil {
		t.Fatal(err)
	}
	seen := api.ServerSeen{At: time.UnixMilli(1_764_590_000_000), Version: "0.95.0"}
	if err := svc.ServerConnected("a", seen); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveServer(api.ServerConfig{ID: "a", Name: "work", Destination: "devbox"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Servers()
	if err != nil {
		t.Fatal(err)
	}
	want := api.ServerConfig{ID: "a", Name: "work", Destination: "devbox", Seen: seen, Reconnect: true}
	if len(got) != 1 || !got[0].Seen.At.Equal(seen.At) || got[0].Seen.Version != want.Seen.Version || !got[0].Reconnect || got[0].Name != want.Name {
		t.Fatalf("after connect and rename Servers() = %+v, want %+v", got, want)
	}
	if err := svc.ServerLeft("a"); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Servers(); got[0].Reconnect || !got[0].Seen.At.Equal(seen.At) {
		t.Errorf("after leaving Servers() = %+v, want Reconnect off and Seen kept", got)
	}
}
