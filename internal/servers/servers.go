// Package servers keeps the remote machines lich runs projects on and the
// connection to each. A connection is the system's own ssh, so ~/.ssh/config,
// the agent and ProxyJump work as they do in a terminal: one ssh per server
// stays up as the master of the connection, the remote commands and the port
// forward ride it, and a question ssh asks (a host key, a password) is put to
// the window through `lich ssh-askpass`. Over it the backend makes sure the
// server runs this same lich version, installing it when it does not, starts
// it without a window and forwards a loopback port here to it. The window then
// talks to that lich as it talks to this one.
package servers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// Store is where servers are saved.
type Store interface {
	Servers() ([]api.ServerConfig, error)
	SaveServer(c api.ServerConfig) error
	DeleteServer(id string) error
	ServerConnected(id string, seen api.ServerSeen) error
	ServerLeft(id string) error
}

// idBytes is the length of a server id before hex encoding, opaque like a
// service's.
const idBytes = 16

// Service is the saved servers and the connection to each.
type Service struct {
	store Store
	emit  func(name string, data any)
	// backend is this lich's loopback port and token, handed to the ssh it
	// starts so `lich ssh-askpass` can reach back.
	backend func() (int, string)

	// exe is this binary, uploaded to a server of the same platform and run
	// by ssh as its askpass; version is its version, the one a server must run.
	exe     string
	version string
	goos    string
	goarch  string
	// ssh is the ssh program, home the directory ~/.ssh is read from.
	ssh  string
	home string
	// releaseBase is where a release's assets are downloaded from, http the
	// client that downloads them.
	releaseBase string
	http        *http.Client
	healthEvery time.Duration

	mu     sync.Mutex
	conns  map[string]*conn
	status map[string]status
	// emitMu orders the ServersEvent payloads, as internal/services does.
	emitMu sync.Mutex
}

// status is where a server's connection is, kept past the connection itself so
// a failure stays readable until the next connect.
type status struct {
	state           string
	received, total int64
	err             string
	port            int
	token           string
	// version and sessions are an outdated server's.
	version  string
	sessions int
}

// New returns the servers of store, none connected. backend reports this
// lich's loopback coordinates once it listens.
func New(store Store, version string, backend func() (int, string), emit func(name string, data any)) *Service {
	exe, _ := os.Executable()
	home, _ := os.UserHomeDir()
	return &Service{
		store: store, emit: emit, backend: backend,
		exe: exe, version: version, goos: runtime.GOOS, goarch: runtime.GOARCH,
		ssh: "ssh", home: home, releaseBase: releaseBase,
		http: &http.Client{Timeout: downloadTimeout}, healthEvery: healthEvery,
		conns: map[string]*conn{}, status: map[string]status{},
	}
}

func (s *Service) list() ([]api.Server, error) {
	configs, err := s.store.Servers()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]api.Server, 0, len(configs))
	for _, c := range configs {
		out = append(out, s.view(c))
	}
	return out, nil
}

func (s *Service) view(c api.ServerConfig) api.Server {
	v := api.Server{ServerConfig: c, State: api.ServerDisconnected}
	if st, ok := s.status[c.ID]; ok {
		v.State, v.Received, v.Total, v.Error, v.Port, v.Token = st.state, st.received, st.total, st.err, st.port, st.token
		v.Version, v.Sessions = st.version, st.sessions
	}
	if cn, ok := s.conns[c.ID]; ok && cn.question != nil {
		q := cn.question.q
		v.Question = &q
	}
	return v
}

func (s *Service) server(id string) (api.ServerConfig, error) {
	configs, err := s.store.Servers()
	if err != nil {
		return api.ServerConfig{}, err
	}
	for _, c := range configs {
		if c.ID == id {
			return c, nil
		}
	}
	return api.ServerConfig{}, fmt.Errorf("no server %q", id)
}

func (s *Service) save(opts api.SaveServerOptions) (api.Server, error) {
	c := api.ServerConfig{ID: opts.ID, Name: strings.TrimSpace(opts.Name), Destination: strings.TrimSpace(opts.Destination)}
	if _, err := destinationArg(c.Destination); err != nil {
		return api.Server{}, err
	}
	if c.Name == "" {
		c.Name = c.Destination
	}
	if c.ID == "" {
		c.ID = randomHex(idBytes)
	} else if _, err := s.server(c.ID); err != nil {
		return api.Server{}, err
	}
	if err := s.store.SaveServer(c); err != nil {
		return api.Server{}, err
	}
	s.changed()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.view(c), nil
}

func (s *Service) delete(id string) error {
	s.disconnect(id)
	if err := s.store.DeleteServer(id); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.status, id)
	s.mu.Unlock()
	s.changed()
	return nil
}

// setStatus records where server id's connection is and tells the window.
func (s *Service) setStatus(id string, st status) {
	s.mu.Lock()
	s.status[id] = st
	s.mu.Unlock()
	s.changed()
}

// changed sends the list as it is now. Read and sent under emitMu, so the
// window never ends on an older list than the last change.
func (s *Service) changed() {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	list, err := s.list()
	if err != nil {
		return
	}
	events.Send(s.emit, api.ServersEvent, list)
}

// hostPort is [user@]host:port, which ssh only takes as an ssh:// URL.
var hostPort = regexp.MustCompile(`^([^@\s/]+@)?(\[[0-9A-Fa-f:.]+\]|[^:@\s/\[\]]+):([0-9]{1,5})$`)

// destinationArg is the argument ssh takes for d: d itself for a Host alias
// or [user@]host, an ssh:// URL for one that names a port.
func destinationArg(d string) (string, error) {
	switch {
	case d == "":
		return "", errors.New("a server needs an ssh destination: a Host from ~/.ssh/config, or user@host:port")
	case strings.HasPrefix(d, "-"):
		return "", fmt.Errorf("ssh destination %q starts with a dash, which ssh reads as an option", d)
	case strings.ContainsFunc(d, func(r rune) bool { return r <= ' ' || r == 0x7f }):
		return "", fmt.Errorf("ssh destination %q holds a space or a control character", d)
	case hostPort.MatchString(d):
		return "ssh://" + d, nil
	}
	return d, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
