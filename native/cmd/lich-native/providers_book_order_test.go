package main

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// Two reads of the providers run side by side; the one asked first and
// answered last says what was true before the newer one.
func TestAnOlderReadOfTheProvidersNeverWins(t *testing.T) {
	var asked atomic.Int32
	held, release := make(chan struct{}), make(chan struct{})
	stub := &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		if method != api.ProvidersDetect.Name {
			return nil, http.StatusOK
		}
		first := asked.Add(1) == 1
		if first {
			close(held)
			<-release
		}
		return []backend.DetectedProvider{{ID: "codex", Installed: !first}}, http.StatusOK
	}}
	book := newProviderBook(stub.client(t), func() {})
	older := make(chan error)
	go func() { older <- book.reload(t.Context()) }()
	<-held
	if err := book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-older; err != nil {
		t.Fatal(err)
	}
	if book.noneInstalled() {
		t.Error("the older read replaced the newer one")
	}
}
