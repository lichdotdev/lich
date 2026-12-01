package backend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// asServer is c as the client of server: same port and token.
func asServer(t *testing.T, c *Client, server string) *Client {
	t.Helper()
	s, err := newServer(server, Runtime{Port: 1, Token: "x"})
	if err != nil {
		t.Fatal(err)
	}
	s.base, s.token = c.base, c.token
	return s
}

func TestAKeyNamesItsServer(t *testing.T) {
	for _, tc := range []struct{ server, id string }{
		{"", "a1b2c3"},
		{"", "/home/me/repo"},
		{"box", "a1b2c3"},
		{"box", "/home/me/repo"},
	} {
		key := Key(tc.server, tc.id)
		if got := ServerOf(key); got != tc.server {
			t.Errorf("ServerOf(Key(%q, %q)) = %q", tc.server, tc.id, got)
		}
		if (tc.server == "") != (key == tc.id) {
			t.Errorf("Key(%q, %q) = %q: want the id itself exactly for the local backend", tc.server, tc.id, key)
		}
	}
	if Key("a", "/repo") == Key("b", "/repo") || Key("a", "/repo") == "/repo" {
		t.Error("the same path on two backends shares a key")
	}
}

func TestAServerIDMustBeKeyable(t *testing.T) {
	local := New(Runtime{Port: 1, Token: "x"})
	for _, bad := range []string{"", "a\x1fb"} {
		if _, err := local.AddServer(bad, Runtime{Port: 2, Token: "y"}); err == nil {
			t.Errorf("AddServer(%q) took the id", bad)
		}
	}
	if _, err := local.AddServer("box", Runtime{Port: 2, Token: "y"}); err != nil {
		t.Fatal(err)
	}
	if _, err := local.AddServer("box", Runtime{Port: 3, Token: "z"}); err == nil {
		t.Error("AddServer took a server twice")
	}
}

// Any client of a window reaches the backend of a key: the local one, a
// server it holds, or none once the server is removed.
func TestForIsTheBackendOfAKey(t *testing.T) {
	local := New(Runtime{Port: 1, Token: "x"})
	box, err := local.AddServer("box", Runtime{Port: 2, Token: "y"})
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range []*Client{local, box} {
		if from.For("p") != local || from.For(Key("box", "p")) != box {
			t.Errorf("from %q: For routes a key to another backend", from.Server())
		}
	}
	local.RemoveServer("box")
	if got := local.For(Key("box", "p")); got == box || got.Server() != "box" {
		t.Errorf("For on a removed server = %+v, want a refusing client of it", got)
	}
}

// What a server's client sends names that lich's own ids: its keys, whole or
// inside text, lose the mark; another server's keys and plain ids stay.
func TestAServerClientSendsItsOwnIDs(t *testing.T) {
	var got []json.RawMessage
	c := asServer(t, fakeBackend(t, func(_ string, args []json.RawMessage) (any, int) {
		got = args
		return nil, http.StatusOK
	}), "box")
	text := "look at " + Key("box", "/repo/a.go") + " and " + Key("other", "/repo")
	if err := c.RenameSession(context.Background(), Key("box", "s1"), text); err != nil {
		t.Fatal(err)
	}
	if want := `{"sessionId":"s1","label":"look at /repo/a.go and \u001fother\u001f/repo"}`; len(got) != 1 || string(got[0]) != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}

func TestAGoneServerRefusesEveryCall(t *testing.T) {
	if _, err := Gone("box").Diff(context.Background(), Key("box", "/repo")); !errors.Is(err, ErrServerGone) {
		t.Errorf("Diff = %v, want ErrServerGone", err)
	}
}

func TestAServerBlobAsksForItsOwnPath(t *testing.T) {
	c, got := blobBackend(t, http.StatusOK, "x")
	if _, err := asServer(t, c, "box").Blob(context.Background(), Key("box", "/repo"), "a.png", ""); err != nil {
		t.Fatal(err)
	}
	if got.Get("path") != "/repo" {
		t.Errorf("path = %q, want /repo", got.Get("path"))
	}
}

// A server's /ws frames come in under keys of that server and go out under
// the session id that lich knows.
func TestAServerStreamKeysItsSessions(t *testing.T) {
	sent := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		_ = conn.Write(r.Context(), websocket.MessageBinary, []byte("\x02s1out"))
		if _, data, err := conn.Read(r.Context()); err == nil {
			sent <- string(data)
		}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	c, err := New(Runtime{Port: 1, Token: "x"}).AddServer("box", Runtime{Port: port, Token: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	heard := make(chan string, 1)
	stream, _, err := c.Terminal(ctx, func(id string, data []byte) { heard <- id + "=" + string(data) }, func(string, []byte) {})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := <-heard, Key("box", "s1")+"=out"; got != want {
		t.Errorf("heard %q, want %q", got, want)
	}
	if err := stream.Send(ctx, Key("box", "s1"), []byte("in")); err != nil {
		t.Fatal(err)
	}
	if got := <-sent; got != "\x02s1in" {
		t.Errorf("sent %q, want the session id the server knows", got)
	}
}
