package store

import (
	"slices"
	"testing"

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
