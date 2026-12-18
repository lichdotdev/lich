package servers

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/shquote"
	"github.com/lichdotdev/lich/internal/singleton"
	"github.com/lichdotdev/lich/internal/winexec"
)

const (
	// askpassKeyEnv carries the key `lich ssh-askpass` proves a question is
	// from an ssh this backend started with, and not from any process that
	// holds the token.
	askpassKeyEnv = "LICH_ASKPASS_KEY"
	// connectTimeout is ssh's ConnectTimeout, in seconds: how long reaching
	// the server may take before ssh gives up, questions aside.
	connectTimeout = "15"
	// aliveInterval and aliveCount are ssh's ServerAliveInterval and
	// ServerAliveCountMax: a server that stops answering drops the master,
	// and so the connection, after about 45 seconds.
	aliveInterval = "15"
	aliveCount    = "3"
	// masterPoll is how often the master's control socket is looked for while
	// ssh signs in.
	masterPoll = 50 * time.Millisecond
	// healthEvery is how often a ready connection asks the lich on the server
	// whether it still answers.
	healthEvery = 5 * time.Second
	// pingTries and pingPoll bound waiting for a lich just forwarded to answer
	// through the tunnel.
	pingTries = 50
	pingPoll  = 100 * time.Millisecond
	// firstBackoff and maxBackoff space the redials of a dropped connection.
	firstBackoff = time.Second
	maxBackoff   = 30 * time.Second
)

var errStopped = errors.New("the connection was closed")

// conn is one server's connection: the ssh master, the forward it carries and
// the goroutine that dials it and redials it when it drops.
type conn struct {
	cfg  api.ServerConfig
	dest string
	// dir is private to this connection: the master's control socket and the
	// askpass program live in it.
	dir string
	key string

	stop     chan struct{}
	stopOnce sync.Once
	// done is closed once loop returns; first once the first dial is over,
	// with firstErr its outcome.
	done     chan struct{}
	first    chan struct{}
	firstErr error

	// question is what ssh asks now, guarded by Service.mu.
	question *question

	mmu    sync.Mutex
	master *exec.Cmd
	exited chan struct{}
	stderr *bytes.Buffer

	// Owned by loop.
	port      int
	rport     int
	token     string
	forwarded bool
}

func newConn(cfg api.ServerConfig, dest string) (*conn, error) {
	dir, err := os.MkdirTemp("", "lich-ssh-")
	if err != nil {
		return nil, fmt.Errorf("make the ssh control directory: %w", err)
	}
	exited := make(chan struct{})
	close(exited)
	return &conn{
		cfg: cfg, dest: dest, dir: dir, key: randomHex(idBytes),
		stop: make(chan struct{}), done: make(chan struct{}), first: make(chan struct{}), exited: exited,
	}, nil
}

func (c *conn) ctl() string { return filepath.Join(c.dir, "c") }

func (c *conn) stopped() bool {
	select {
	case <-c.stop:
		return true
	default:
		return false
	}
}

// masterExited is closed once the current master exits, and already closed
// before the first.
func (c *conn) masterExited() <-chan struct{} {
	c.mmu.Lock()
	defer c.mmu.Unlock()
	return c.exited
}

func (c *conn) alive() bool {
	select {
	case <-c.masterExited():
		return false
	default:
		return true
	}
}

func (c *conn) kill() {
	c.mmu.Lock()
	master, exited := c.master, c.exited
	c.mmu.Unlock()
	if master == nil {
		return
	}
	_ = master.Process.Kill()
	<-exited
}

// connect brings server id's connection up, or waits for the one coming up,
// and returns how the window reaches the lich there.
func (s *Service) connect(id string) (api.ServerConnection, error) {
	s.mu.Lock()
	c, ok := s.conns[id]
	s.mu.Unlock()
	if !ok {
		var err error
		if c, err = s.open(id); err != nil {
			return api.ServerConnection{}, err
		}
		go s.loop(c)
	}
	return s.await(c)
}

// update quits the lich running on server id, whatever version it is and
// whatever runs on it, then connects over the same master, which installs and
// starts this version.
func (s *Service) update(id string) (api.ServerConnection, error) {
	s.disconnect(id)
	c, err := s.open(id)
	if err != nil {
		return api.ServerConnection{}, err
	}
	if err := s.replace(c); err != nil {
		s.drop(c)
		s.setStatus(id, status{state: api.ServerFailed, err: err.Error()})
		return api.ServerConnection{}, err
	}
	go s.loop(c)
	return s.await(c)
}

// replace signs c in and quits the lich running on its server.
func (s *Service) replace(c *conn) error {
	if err := s.signIn(c); err != nil {
		return err
	}
	return s.quitRunning(c)
}

// signIn dials c's master, saying so on the way.
func (s *Service) signIn(c *conn) error {
	s.setStatus(c.cfg.ID, status{state: api.ServerConnecting})
	if err := s.dial(c); err != nil {
		return err
	}
	s.setStatus(c.cfg.ID, status{state: api.ServerSignedIn})
	return nil
}

// quitRunning quits the lich running on c's server, if one runs.
func (s *Service) quitRunning(c *conn) error {
	p, err := s.probe(c)
	if err != nil || p.server == "" {
		return err
	}
	if _, err := s.run(c, p.anyLich()+" quit", nil); err != nil {
		return fmt.Errorf("quit lich %s running on %s: %w", p.server, c.cfg.Name, err)
	}
	return nil
}

// open registers a new connection for server id, refusing one already there.
func (s *Service) open(id string) (*conn, error) {
	cfg, err := s.server(id)
	if err != nil {
		return nil, err
	}
	dest, err := destinationArg(cfg.Destination)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conns[id]; ok {
		return nil, fmt.Errorf("%s is already connecting", cfg.Name)
	}
	c, err := newConn(cfg, dest)
	if err != nil {
		return nil, err
	}
	s.conns[id] = c
	return c, nil
}

// await waits for c's first dial and returns how the window reaches it.
func (s *Service) await(c *conn) (api.ServerConnection, error) {
	cfg, id := c.cfg, c.cfg.ID
	<-c.first
	if c.firstErr != nil {
		return api.ServerConnection{}, c.firstErr
	}
	s.mu.Lock()
	st := s.status[id]
	s.mu.Unlock()
	if st.state != api.ServerReady {
		return api.ServerConnection{}, fmt.Errorf("%s is %s: %s", cfg.Name, st.state, st.err)
	}
	return api.ServerConnection{Port: st.port, Token: st.token}, nil
}

// loop dials c and keeps it up. It ends when c is stopped, or on a dial that
// fails, the first or one found outdated: that one drops c and says why.
func (s *Service) loop(c *conn) {
	defer close(c.done)
	err := s.establish(c, api.ServerConnecting)
	c.firstErr = err
	close(c.first)
	if err == nil {
		err = s.supervise(c)
	}
	if err == nil {
		return
	}
	s.drop(c)
	if !c.stopped() {
		s.setStatus(c.cfg.ID, failure(err))
	}
}

func failure(err error) status {
	if o, ok := errors.AsType[*outdatedError](err); ok {
		return status{state: api.ServerOutdated, err: err.Error(), version: o.version, sessions: o.sessions}
	}
	return status{state: api.ServerFailed, err: err.Error()}
}

// establish walks a connect from state, skipping what is already true: a
// master still up is not dialed again, a lich already running on the version
// is not installed nor started, a forward to the same port is kept.
func (s *Service) establish(c *conn, state string) error {
	s.setStatus(c.cfg.ID, status{state: state})
	if !c.alive() {
		if err := s.dial(c); err != nil {
			return err
		}
		s.setStatus(c.cfg.ID, status{state: api.ServerSignedIn})
	}
	p, err := s.probe(c)
	if err != nil {
		return err
	}
	if err := s.outdated(c, p); err != nil {
		return err
	}
	bin, err := s.install(c, p)
	if err != nil {
		return err
	}
	s.setStatus(c.cfg.ID, status{state: api.ServerStarting})
	info, err := s.ensure(c, bin, p)
	if err != nil {
		return err
	}
	if err := s.forward(c, info.Port); err != nil {
		return err
	}
	if !awaitPing(c.port, info.Token) {
		return fmt.Errorf("lich on %s listens on its port %d and does not answer through the tunnel", c.cfg.Name, info.Port)
	}
	c.token = info.Token
	if err := s.store.ServerConnected(c.cfg.ID, api.ServerSeen{At: time.Now(), Version: s.version}); err != nil {
		slog.Warn("record a server as connected", "server", c.cfg.Name, "err", err)
	}
	s.setStatus(c.cfg.ID, status{state: api.ServerReady, port: c.port, token: c.token})
	return nil
}

// supervise keeps a ready connection up until it is stopped (nil) or found
// outdated: a master that exits, or a lich on the server that stops
// answering, is a reconnect.
func (s *Service) supervise(c *conn) error {
	tick := time.NewTicker(s.healthEvery)
	defer tick.Stop()
	for {
		select {
		case <-c.stop:
			return nil
		case <-c.masterExited():
		case <-tick.C:
			if singleton.Ping(c.port, c.token) {
				continue
			}
		}
		if err := s.reconnect(c); err != nil || c.stopped() {
			return err
		}
	}
}

// reconnect establishes c again, spacing the attempts, until one works or c
// is stopped (nil), or the server is found outdated, which no retry changes.
func (s *Service) reconnect(c *conn) error {
	delay := firstBackoff
	for {
		err := s.establish(c, api.ServerReconnecting)
		if _, outdated := errors.AsType[*outdatedError](err); err == nil || outdated {
			return err
		}
		s.setStatus(c.cfg.ID, status{state: api.ServerReconnecting, err: err.Error()})
		select {
		case <-c.stop:
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, maxBackoff)
	}
}

// halt ends c's goroutine, refusing the question ssh may be waiting on, and
// leaves the master as it is.
func (s *Service) halt(c *conn) {
	c.stopOnce.Do(func() { close(c.stop) })
	s.refuse(c)
	<-c.done
}

// drop ends c's master and forgets c.
func (s *Service) drop(c *conn) {
	c.kill()
	_ = os.RemoveAll(c.dir)
	s.mu.Lock()
	if s.conns[c.cfg.ID] == c {
		delete(s.conns, c.cfg.ID)
	}
	s.mu.Unlock()
}

// disconnect ends server id's connection and leaves lich running there.
func (s *Service) disconnect(id string) {
	s.mu.Lock()
	c := s.conns[id]
	s.mu.Unlock()
	if c == nil {
		return
	}
	s.halt(c)
	s.drop(c)
	s.setStatus(id, status{state: api.ServerDisconnected})
}

// stop quits lich on server id, its sessions with it, whatever version it is,
// and disconnects. It signs in when nothing is connected, and installs nothing.
func (s *Service) stop(id string) error {
	c, err := s.unsupervised(id)
	if err != nil {
		return err
	}
	defer func() {
		s.drop(c)
		s.setStatus(id, status{state: api.ServerDisconnected})
	}()
	return s.quitRunning(c)
}

// unsupervised is a signed-in connection to server id that nothing will
// start lich again behind: the one up, its supervision ended, or a new one.
func (s *Service) unsupervised(id string) (*conn, error) {
	s.mu.Lock()
	c := s.conns[id]
	s.mu.Unlock()
	if c != nil {
		s.halt(c)
		if c.alive() {
			return c, nil
		}
		s.drop(c)
	}
	c, err := s.open(id)
	if err != nil {
		return nil, err
	}
	if err := s.signIn(c); err != nil {
		s.drop(c)
		s.setStatus(id, status{state: api.ServerFailed, err: err.Error()})
		return nil, err
	}
	return c, nil
}

// Reconnect connects, in the background, every server left connected when
// lich last closed. Where each stands comes on the servers event.
func (s *Service) Reconnect() {
	configs, err := s.store.Servers()
	if err != nil {
		slog.Warn("read the servers to connect again", "err", err)
		return
	}
	for _, c := range configs {
		if c.Reconnect {
			go func() {
				if _, err := s.connect(c.ID); err != nil {
					slog.Warn("connect a server again", "server", c.Name, "err", err)
				}
			}()
		}
	}
}

// Shutdown ends every connection; lich on the servers keeps running.
func (s *Service) Shutdown() {
	s.mu.Lock()
	conns := make([]*conn, 0, len(s.conns))
	for _, c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	for _, c := range conns {
		s.halt(c)
		s.drop(c)
	}
}

// muxArgs are the options of every ssh lich runs for c: its own control
// socket, and BatchMode on for the commands that ride the master, which never
// have anything to ask; a master gone makes them fail instead of signing in
// again behind the window's back.
func (c *conn) muxArgs(batch string) []string {
	return []string{"-o", "BatchMode=" + batch, "-o", "ConnectTimeout=" + connectTimeout, "-o", "LogLevel=ERROR", "-S", c.ctl()}
}

// dial starts c's master and returns once it signed in. The questions ssh
// asks on the way reach the window through the askpass program.
func (s *Service) dial(c *conn) error {
	askpass, err := askpassProgram(c.dir, s.exe)
	if err != nil {
		return err
	}
	_ = os.Remove(c.ctl())
	args := append(c.muxArgs("no"), "-M", "-N", "-o", "ControlPersist=no",
		"-o", "ServerAliveInterval="+aliveInterval, "-o", "ServerAliveCountMax="+aliveCount, c.dest)
	cmd := s.sshCommand(args...)
	port, token := s.backend()
	cmd.Env = append(os.Environ(), "SSH_ASKPASS="+askpass, "SSH_ASKPASS_REQUIRE=force",
		"LICH_PORT="+strconv.Itoa(port), "LICH_TOKEN="+token, askpassKeyEnv+"="+c.key)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("run ssh: %w", err)
	}
	exited := make(chan struct{})
	c.mmu.Lock()
	c.master, c.exited, c.stderr = cmd, exited, stderr
	c.mmu.Unlock()
	c.forwarded = false
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	return c.awaitMaster(exited, stderr)
}

func (c *conn) awaitMaster(exited <-chan struct{}, stderr *bytes.Buffer) error {
	tick := time.NewTicker(masterPoll)
	defer tick.Stop()
	for {
		if _, err := os.Stat(c.ctl()); err == nil {
			return nil
		}
		select {
		case <-exited:
			return sshError(c.cfg.Name, stderr.String())
		case <-c.stop:
			c.kill()
			return errStopped
		case <-tick.C:
		}
	}
}

func sshError(name, stderr string) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("ssh to %s: %s", name, msg)
	}
	return fmt.Errorf("ssh to %s exited before it signed in", name)
}

// run runs script on the server through c's master, feeding it stdin.
func (s *Service) run(c *conn, script string, stdin *progressReader) (string, error) {
	args := append(c.muxArgs("yes"), "-o", "ControlMaster=no", "-T", c.dest, "sh -c "+shquote.Quote(script))
	cmd := s.sshCommand(args...)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("%s: %s", c.cfg.Name, msg)
		}
		return "", fmt.Errorf("%s: %w", c.cfg.Name, err)
	}
	return stdout.String(), nil
}

// forward has the master forward a loopback port here to rport on the server:
// the one it forwarded before when that is still free, so a window that
// reconnects finds lich where it was.
func (s *Service) forward(c *conn, rport int) error {
	if c.forwarded && c.rport == rport {
		return nil
	}
	if c.forwarded {
		_ = s.control(c, "cancel", c.port, c.rport)
		c.forwarded = false
	}
	port := c.port
	if port == 0 || !free(port) {
		var err error
		if port, err = freePort(); err != nil {
			return err
		}
	}
	if err := s.control(c, "forward", port, rport); err != nil {
		return err
	}
	c.port, c.rport, c.forwarded = port, rport, true
	return nil
}

func (s *Service) control(c *conn, op string, port, rport int) error {
	spec := fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", port, rport)
	args := append(c.muxArgs("yes"), "-O", op, "-L", spec, c.dest)
	out, err := s.sshCommand(args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ssh -O %s to %s: %s", op, c.cfg.Name, strings.TrimSpace(string(out)))
	}
	return nil
}

func (s *Service) sshCommand(args ...string) *exec.Cmd {
	cmd := exec.Command(s.ssh, args...)
	winexec.Hide(cmd)
	return cmd
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("find a free loopback port: %w", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func free(port int) bool {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

func awaitPing(port int, token string) bool {
	for range pingTries {
		if singleton.Ping(port, token) {
			return true
		}
		time.Sleep(pingPoll)
	}
	return false
}
