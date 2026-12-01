package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// keyMark wraps a server's id in a key. No id, path or typed text holds it,
// so a key never reads as anything else, and stripping it never touches what
// a person wrote.
const keyMark = "\x1f"

// Key is what the window calls id, a project, session or checkout of the
// backend on server ("" for the local backend): id itself for the local
// backend, id behind the server's mark for any other, so the same path on two
// machines is two keys.
func Key(server, id string) string {
	if server == "" {
		return id
	}
	return keyMark + server + keyMark + id
}

// ServerOf is the server key belongs to, "" for the local backend.
func ServerOf(key string) string {
	rest, ok := strings.CutPrefix(key, keyMark)
	if !ok {
		return ""
	}
	server, _, _ := strings.Cut(rest, keyMark)
	return server
}

// IDOf is the id key names on its own backend, key itself for the local
// backend's: what a person reads, a path on that machine.
func IDOf(key string) string {
	rest, ok := strings.CutPrefix(key, keyMark)
	if !ok {
		return key
	}
	_, id, _ := strings.Cut(rest, keyMark)
	return id
}

// servers is the servers a window holds besides the backend it started on,
// shared by every client of that window.
type servers struct {
	local *Client
	mu    sync.Mutex
	byID  map[string]*Client
}

// AddServer adds the lich on server, reached at rt, to the servers c's window
// holds, and returns its client: every key of server it sends goes out as the
// id that lich knows, and every session id its /ws frames carry comes in as a
// key of server.
func (c *Client) AddServer(server string, rt Runtime) (*Client, error) {
	s, err := newServer(server, rt)
	if err != nil {
		return nil, err
	}
	s.servers = c.servers
	c.servers.mu.Lock()
	defer c.servers.mu.Unlock()
	if _, held := c.servers.byID[server]; held {
		return nil, fmt.Errorf("server %q is already added", server)
	}
	c.servers.byID[server] = s
	return s, nil
}

// RemoveServer drops server from the servers c's window holds: a call on one
// of its keys fails from then on (ErrServerGone).
func (c *Client) RemoveServer(server string) {
	c.servers.mu.Lock()
	defer c.servers.mu.Unlock()
	delete(c.servers.byID, server)
}

// For is the client of the backend key belongs to, a project, session or
// checkout key: c's window's local backend or one of its servers, and a
// client that refuses every call for a server it no longer holds.
func (c *Client) For(key string) *Client {
	server := ServerOf(key)
	if server == c.server {
		return c
	}
	if c.servers == nil {
		return Gone(server)
	}
	c.servers.mu.Lock()
	defer c.servers.mu.Unlock()
	if server == "" {
		return c.servers.local
	}
	if s := c.servers.byID[server]; s != nil {
		return s
	}
	return Gone(server)
}

func newServer(server string, rt Runtime) (*Client, error) {
	if server == "" || strings.Contains(server, keyMark) {
		return nil, fmt.Errorf("server id %q: want a non-empty id without U+001F", server)
	}
	c := &Client{http: http.DefaultClient, server: server}
	c.Retarget(rt)
	escaped, err := json.Marshal(Key(server, ""))
	if err != nil {
		return nil, err
	}
	c.escapedMark = escaped[1 : len(escaped)-1]
	return c, nil
}

// ErrServerGone is a call on a server the window no longer holds.
var ErrServerGone = errors.New("the lich server is not connected to this window")

// Gone returns a client for a server the window no longer holds, every call
// of which fails with ErrServerGone.
func Gone(server string) *Client {
	c := &Client{http: &http.Client{Transport: goneTransport{}}, server: server}
	c.Retarget(Runtime{})
	return c
}

type goneTransport struct{}

func (goneTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, ErrServerGone
}

// Server is the server c reaches, "" for the local backend.
func (c *Client) Server() string { return c.server }

// key is id as the window calls it.
func (c *Client) key(id string) string { return Key(c.server, id) }

// unkey is s with every key of c's server in it read back as the id the
// backend knows.
func (c *Client) unkey(s string) string {
	if c.server == "" {
		return s
	}
	return strings.ReplaceAll(s, Key(c.server, ""), "")
}

// unkeyJSON is unkey for an encoded request body, where the mark appears
// JSON-escaped.
func (c *Client) unkeyJSON(body []byte) []byte {
	if c.server == "" {
		return body
	}
	return bytes.ReplaceAll(body, c.escapedMark, nil)
}
