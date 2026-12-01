// Package backend talks to a lich backend: the RPC methods api declares, over
// HTTP, the /events WebSocket for state changes, the /ws WebSocket for
// terminal bytes, and /blob for a preview's raw bytes.
//
// The backend serves one client per socket and a new connection drops the
// previous one, so a backend the lich window is using cannot also serve this
// client.
package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"
	"github.com/lichdotdev/lich/api"
)

// Runtime is what a running lich writes to <config>/lich/runtime.json (or
// runtime-dev.json under LICH_DEV) so clients can find it.
type Runtime struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// ReadRuntime reads a runtime file.
func ReadRuntime(path string) (Runtime, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Runtime{}, err
	}
	var rt Runtime
	if err := json.Unmarshal(data, &rt); err != nil {
		return Runtime{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if rt.Port == 0 || rt.Token == "" {
		return Runtime{}, fmt.Errorf("%s: want port and token, got %+v", path, rt)
	}
	return rt, nil
}

// RuntimePath is the runtime file a lich on this machine writes, the way
// internal/singleton names it: LICH_DEV selects the dev instance's own.
func RuntimePath(getenv func(string) string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	name := "runtime.json"
	if getenv("LICH_DEV") != "" {
		name = "runtime-dev.json"
	}
	return filepath.Join(dir, "lich", name), nil
}

// Client is a connection to one lich backend.
type Client struct {
	http *http.Client

	mu    sync.Mutex
	base  string // http://127.0.0.1:<port>
	token string

	// server is the server c reaches, "" for the local backend, and
	// escapedMark its keys' mark as JSON encodes it; servers is every
	// backend of c's window (server.go).
	server      string
	escapedMark []byte
	servers     *servers
}

// New returns a client for the backend rt describes, the one a window starts
// on.
func New(rt Runtime) *Client {
	c := &Client{http: http.DefaultClient}
	c.servers = &servers{local: c, byID: map[string]*Client{}}
	c.Retarget(rt)
	return c
}

// Retarget points c at the backend rt describes, for every holder of c: a
// restarted lich answers on a new token. Sockets already open stay on the old
// backend.
func (c *Client) Retarget(rt Runtime) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.base, c.token = "http://127.0.0.1:"+strconv.Itoa(rt.Port), rt.Token
}

// Answers reports whether the backend c points at is up and takes its token.
func (c *Client) Answers(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url("http", "/ping"), nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}

func (c *Client) url(scheme, path string) string {
	c.mu.Lock()
	base, token := c.base, c.token
	c.mu.Unlock()
	u, _ := url.Parse(base)
	u.Scheme = scheme
	u.Path = path
	u.RawQuery = url.Values{"token": {token}}.Encode()
	return u.String()
}

// callMethod posts m and decodes its result: the one way this client reaches
// the backend, so every call is held to the types api declares.
func callMethod[Req, Resp any](ctx context.Context, c *Client, m api.Method[Req, Resp], req Req) (Resp, error) {
	var out Resp
	body, err := json.Marshal(m.Args(req))
	if err != nil {
		return out, fmt.Errorf("%s: %w", m.Name, err)
	}
	body = c.unkeyJSON(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url("http", "/rpc/"+m.Name), bytes.NewReader(body))
	if err != nil {
		return out, fmt.Errorf("%s: %w", m.Name, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return out, fmt.Errorf("%s: %w", m.Name, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, fmt.Errorf("%s: %w", m.Name, err)
	}
	if resp.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &failure) != nil || failure.Error == "" {
			failure.Error = string(data)
		}
		return out, &RemoteError{Method: m.Name, Message: failure.Error, Status: resp.StatusCode}
	}
	if data, err = c.keyResult(m.Name, data); err != nil {
		return out, fmt.Errorf("%s: key result: %w", m.Name, err)
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("%s: decode result: %w", m.Name, err)
	}
	return out, nil
}

// RemoteError is a call the backend refused. Message is the backend's own
// sentence, the one a person reads; Error adds the method and status for logs.
type RemoteError struct {
	Method, Message string
	Status          int
}

func (e *RemoteError) Error() string {
	return fmt.Sprintf("%s: %s (HTTP %d)", e.Method, e.Message, e.Status)
}

// ErrorText is what a person reads for err: the backend's sentence when the
// backend refused, err as it is otherwise.
func ErrorText(err error) string {
	if remote, ok := errors.AsType[*RemoteError](err); ok {
		return remote.Message
	}
	return err.Error()
}

// Event is one message of the /events stream.
type Event struct {
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
}

// Decode reads ev's payload as the one api declares for e. It fails for an
// event of another name, so a payload is never read as the wrong type.
func Decode[T any](ev Event, e api.Event[T]) (T, error) {
	var payload T
	if ev.Name != e.Name {
		return payload, fmt.Errorf("decode %s as %s", ev.Name, e.Name)
	}
	if err := json.Unmarshal(ev.Data, &payload); err != nil {
		return payload, fmt.Errorf("%s: %w", ev.Name, err)
	}
	return payload, nil
}

// ErrOtherBackend is a socket the backend refused this client's token for:
// the port answers, but for a lich other than the one the token came from (each
// backend draws its own token), or for none.
var ErrOtherBackend = errors.New("the backend refused the token: it is not the lich this window started on")

// dial opens the socket at path, telling a refused token (ErrOtherBackend) from
// a backend that cannot be reached.
func (c *Client) dial(ctx context.Context, path string) (*websocket.Conn, error) {
	conn, resp, err := websocket.Dial(ctx, c.url("ws", path), nil)
	if err != nil && resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
		err = fmt.Errorf("%w: %w", ErrOtherBackend, err)
	}
	return conn, err
}

// Events connects to /events and delivers its messages until ctx ends or the
// connection drops, then closes the channel. Events sent while no client is
// connected are lost: the backend does not replay them. Once the channel is
// closed, replaced reports whether the backend gave the socket to another
// window (api.WindowReplacedStatus).
func (c *Client) Events(ctx context.Context) (events <-chan Event, replaced func() bool, err error) {
	conn, err := c.dial(ctx, "/events")
	if err != nil {
		return nil, nil, fmt.Errorf("events: %w", err)
	}
	conn.SetReadLimit(api.MaxEventBytes)
	out := make(chan Event, 64)
	var took atomic.Bool
	go func() {
		defer close(out)
		defer conn.CloseNow()
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				took.Store(websocket.CloseStatus(err) == websocket.StatusCode(api.WindowReplacedStatus))
				return
			}
			var ev Event
			if err := json.Unmarshal(data, &ev); err != nil {
				continue
			}
			ev, ok := c.keyEvent(ev)
			if !ok {
				continue
			}
			select {
			case out <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, took.Load, nil
}

// maxFrame bounds one /ws message: output frames carry PTY reads, far smaller,
// and a replay frame stays under it (internal/terminal's replay test). It is
// not api.MaxEventBytes: /ws carries no frame that needs that room.
const maxFrame = 4 << 20

// Stream is the /ws socket: PTY output of every session in, keystrokes out.
type Stream struct {
	conn  *websocket.Conn
	unkey func(string) string
	mu    sync.Mutex
}

// Terminal connects to /ws and calls onOutput with every output frame and
// onReplay with every replay frame (Replay), from its own goroutine and in the
// order they arrive, until ctx ends or the connection drops; done is closed
// then.
func (c *Client) Terminal(ctx context.Context, onOutput, onReplay func(id string, data []byte)) (s *Stream, done <-chan struct{}, err error) {
	conn, err := c.dial(ctx, "/ws")
	if err != nil {
		return nil, nil, fmt.Errorf("terminal stream: %w", err)
	}
	conn.SetReadLimit(maxFrame)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer conn.CloseNow()
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if typ != websocket.MessageBinary {
				continue
			}
			handle := onOutput
			if len(data) > 1 && data[0] == 0 {
				handle, data = onReplay, data[1:]
			}
			id, payload, err := decodeFrame(data)
			if err != nil {
				continue
			}
			handle(c.key(id), payload)
		}
	}()
	return &Stream{conn: conn, unkey: c.unkey}, finished, nil
}

// Send writes bytes to session id's PTY that nobody typed: an emulator's reply,
// a mouse report.
func (s *Stream) Send(ctx context.Context, id string, data []byte) error {
	id = s.unkey(id)
	frame, err := encodeFrame(id, data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.Write(ctx, websocket.MessageBinary, frame)
}

// SendTyped writes what a person typed or pasted to session id's PTY, behind
// the text frame that tells the backend somebody typed
// (internal/terminal/transport.go, readLoop).
func (s *Stream) SendTyped(ctx context.Context, id string, data []byte) error {
	id = s.unkey(id)
	frame, err := encodeFrame(id, data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.conn.Write(ctx, websocket.MessageText, []byte(id)); err != nil {
		return err
	}
	return s.conn.Write(ctx, websocket.MessageBinary, frame)
}

// A /ws frame is [id length: 1 byte][id][payload], and a replay frame the same
// behind a zero byte (internal/terminal/transport.go).
func encodeFrame(id string, payload []byte) ([]byte, error) {
	if len(id) == 0 || len(id) > 255 {
		return nil, fmt.Errorf("session id %q: want 1 to 255 bytes", id)
	}
	frame := make([]byte, 0, 1+len(id)+len(payload))
	frame = append(frame, byte(len(id)))
	frame = append(frame, id...)
	return append(frame, payload...), nil
}

var errShortFrame = errors.New("frame shorter than its id")

func decodeFrame(frame []byte) (id string, payload []byte, err error) {
	if len(frame) == 0 || int(frame[0]) == 0 || len(frame) < 1+int(frame[0]) {
		return "", nil, errShortFrame
	}
	n := int(frame[0])
	return string(frame[1 : 1+n]), frame[1+n:], nil
}
