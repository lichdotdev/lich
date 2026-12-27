//go:build !windows

package servers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lichdotdev/lich/internal/cli"
	"github.com/lichdotdev/lich/testexec"
)

// fakeEnv makes the test binary play the far side of a connection, by its
// first argument: ssh itself ("fake-ssh", run through the ssh script on PATH),
// lich's ssh-askpass, and the lich installed on the server (version,
// --no-window, quit).
const fakeEnv = "LICH_SERVERS_FAKE"

// The fake server's environment: fakeHomeEnv is the server's home, fakeCtlEnv
// the directory whose files steer the fake ssh.
const (
	fakeHomeEnv = "LICH_SERVERS_FAKE_HOME"
	fakeCtlEnv  = "LICH_SERVERS_FAKE_CTL"
)

// Files in the control directory.
const (
	ctlFail = "fail" // the fake ssh prints it and exits before signing in
	ctlAsk  = "ask"  // the question the fake ssh asks through askpass
	ctlWant = "want" // the answer that question wants
	ctlOS   = "os"   // what uname -s says on the server
	ctlArch = "arch" // what uname -m says on the server
)

// fakeVersion is the version the test binary reports as the server's lich,
// and so the version the tests' Service runs.
const fakeVersion = "1.2.3"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) != "" && len(os.Args) > 1 {
		os.Exit(fake(os.Args[1], os.Args[2:]))
	}
	os.Exit(m.Run())
}

func fake(role string, args []string) int {
	switch role {
	case "fake-ssh":
		return fakeSSH(args)
	case "ssh-askpass":
		return cli.Run(append([]string{role}, args...), fakeVersion, os.Getenv, os.Stdout, os.Stderr)
	case "version":
		fmt.Println("lich " + fakeVersion)
		if info := fakeRunning(); info != nil {
			fmt.Println("server " + fakeServerVersion())
		}
		return 0
	case "--no-window":
		return fakeLich()
	case "sessions":
		return fakeSessions()
	case "quit":
		return fakeQuit()
	}
	fmt.Fprintf(os.Stderr, "fake: unknown role %q\n", role)
	return 2
}

type fakeInfo struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func fakeRuntimeFile() string {
	return filepath.Join(os.Getenv("HOME"), ".config", "lich", "runtime.json")
}

// fakeServerVersionFile, when there, is the version the lich running on the
// server reports instead of fakeVersion: one an older lich left running.
func fakeServerVersionFile() string {
	return filepath.Join(os.Getenv("HOME"), ".config", "lich", "fake-server-version")
}

func fakeServerVersion() string {
	if data, err := os.ReadFile(fakeServerVersionFile()); err == nil {
		return strings.TrimSpace(string(data))
	}
	return fakeVersion
}

// fakeSessionsFile, when there, holds how many sessions the lich running on
// the server runs, or "fail" for one that cannot say; none means none.
func fakeSessionsFile() string {
	return filepath.Join(os.Getenv("HOME"), ".config", "lich", "fake-sessions")
}

// fakeSessions is `lich sessions --json`: the running lich's live sessions.
func fakeSessions() int {
	data, _ := os.ReadFile(fakeSessionsFile())
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if fakeRunning() == nil || (len(data) > 0 && err != nil) {
		fmt.Fprintln(os.Stderr, "lich: no lich is running")
		return 1
	}
	fmt.Println("[" + strings.TrimSuffix(strings.Repeat("{},", n), ",") + "]")
	return 0
}

func fakeRunning() *fakeInfo {
	data, err := os.ReadFile(fakeRuntimeFile())
	if err != nil {
		return nil
	}
	var info fakeInfo
	if json.Unmarshal(data, &info) != nil || syscall.Kill(info.PID, 0) != nil {
		return nil
	}
	return &info
}

// fakeQuitWait bounds fakeQuit's wait, as quitWait bounds lich quit's.
const fakeQuitWait = 5 * time.Second

// fakeQuit is `lich quit`: it ends the running lich and, like the real one,
// returns only once it is gone.
func fakeQuit() int {
	info := fakeRunning()
	if info == nil {
		return 0
	}
	_ = syscall.Kill(info.PID, syscall.SIGTERM)
	_ = os.Remove(fakeRuntimeFile())
	_ = os.Remove(fakeServerVersionFile())
	_ = os.Remove(fakeSessionsFile())
	for deadline := time.Now().Add(fakeQuitWait); syscall.Kill(info.PID, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			fmt.Fprintln(os.Stderr, "lich: still running after quit")
			return 1
		}
	}
	return 0
}

// fakeLich is lich running on the server: /ping behind its token, and its
// runtime file written once it listens.
func fakeLich() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 1
	}
	token := fmt.Sprintf("token-%d", os.Getpid())
	data, _ := json.Marshal(fakeInfo{PID: os.Getpid(), Port: l.Addr().(*net.TCPAddr).Port, Token: token})
	_ = os.MkdirAll(filepath.Dir(fakeRuntimeFile()), 0o755)
	if os.WriteFile(fakeRuntimeFile(), data, 0o600) != nil {
		return 1
	}
	_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" && r.URL.Query().Get("token") == token {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	return 0
}

// sshArgs is the part of an ssh command line the fake reads.
type sshArgs struct {
	master  bool
	socket  string
	op      string
	forward string
	command []string
}

func parseSSH(args []string) sshArgs {
	var a sshArgs
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-M":
			a.master = true
		case "-N", "-T":
		case "-o":
			i++
		case "-S":
			i++
			a.socket = args[i]
		case "-O":
			i++
			a.op = args[i]
		case "-L":
			i++
			a.forward = args[i]
		default:
			a.command = args[i+1:] // args[i] is the destination
			return a
		}
	}
	return a
}

func ctlFile(name string) string {
	return strings.TrimSpace(ctlRaw(name))
}

func ctlRaw(name string) string {
	data, _ := os.ReadFile(filepath.Join(os.Getenv(fakeCtlEnv), name))
	return string(data)
}

func fakeSSH(args []string) int {
	a := parseSSH(args)
	switch {
	case a.master:
		return fakeMaster(a.socket)
	case a.op != "":
		return fakeControl(a.socket, a.op+" "+a.forward)
	}
	if fakeControl(a.socket, "check") != 0 {
		return 255
	}
	return fakeRemote(strings.Join(a.command, " "))
}

// fakeMaster signs in, asking what ctlAsk says through SSH_ASKPASS, then
// serves its control socket: check, and forwards it opens in this process.
func fakeMaster(socket string) int {
	if msg := ctlFile(ctlFail); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
		return 255
	}
	if prompt := ctlRaw(ctlAsk); prompt != "" {
		out, err := exec.Command(os.Getenv("SSH_ASKPASS"), prompt).Output()
		if err != nil || strings.TrimSpace(string(out)) != ctlFile(ctlWant) {
			fmt.Fprintln(os.Stderr, "Permission denied (password).")
			return 255
		}
	}
	l, err := listenWhole(socket)
	if err != nil {
		return 255
	}
	forwards := map[string]net.Listener{}
	for {
		c, err := l.Accept()
		if err != nil {
			return 255
		}
		line, _ := bufio.NewReader(c).ReadString('\n')
		op, spec, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch op {
		case "forward":
			fl, err := startForward(spec)
			if err != nil {
				fmt.Fprintf(c, "%v\n", err)
				_ = c.Close()
				continue
			}
			forwards[spec] = fl
		case "cancel":
			if fl := forwards[spec]; fl != nil {
				_ = fl.Close()
			}
		}
		fmt.Fprintln(c, "ok")
		_ = c.Close()
	}
}

// listenWhole puts a listening socket at path in one step, as ssh's master
// does (it listens on a temporary path and links it into place, mux.c
// muxserver_listen): net.Listen binds first, and a client that sees the file
// before it listens is refused.
func listenWhole(path string) (net.Listener, error) {
	tmp := path + ".tmp"
	l, err := net.Listen("unix", tmp)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

// startForward forwards 127.0.0.1:L to 127.0.0.1:R, spec being ssh's
// 127.0.0.1:L:127.0.0.1:R.
func startForward(spec string) (net.Listener, error) {
	parts := strings.Split(spec, ":")
	if len(parts) != 4 {
		return nil, fmt.Errorf("bad forward %q", spec)
	}
	l, err := net.Listen("tcp", parts[0]+":"+parts[1])
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer in.Close()
				out, err := net.Dial("tcp", parts[2]+":"+parts[3])
				if err != nil {
					return
				}
				defer out.Close()
				go func() { _, _ = io.Copy(out, in) }()
				_, _ = io.Copy(in, out)
			}()
		}
	}()
	return l, nil
}

func fakeControl(socket, request string) int {
	c, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Control socket connect(%s): %v\n", socket, err)
		return 255
	}
	defer c.Close()
	fmt.Fprintln(c, request)
	reply, _ := bufio.NewReader(c).ReadString('\n')
	if strings.TrimSpace(reply) != "ok" {
		fmt.Fprint(os.Stderr, reply)
		return 255
	}
	return 0
}

// fakeRemote runs command as the server's shell would, in the server's home,
// with only what a real ssh session would carry over and uname answering from
// the control directory.
func fakeRemote(command string) int {
	home := os.Getenv(fakeHomeEnv)
	bin := filepath.Join(home, ".fake-bin")
	_ = os.MkdirAll(bin, 0o755)
	uname := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in -s) echo %s;; -m) echo %s;; esac\n", ctlFile(ctlOS), ctlFile(ctlArch))
	_ = testexec.WriteFile(filepath.Join(bin, "uname"), []byte(uname), 0o755)
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = home
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch {
		case key == "HOME", key == "PATH", key == "XDG_CONFIG_HOME", key == "LICH_PORT", key == "LICH_TOKEN",
			key == askpassKeyEnv, strings.HasPrefix(key, "SSH_ASKPASS"):
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	// A system PATH, so no lich installed on this machine is found there; zstd
	// may live elsewhere (Homebrew), and tar runs it for a release archive.
	path := bin + ":/usr/bin:/bin:/usr/sbin:/sbin"
	if zstd, err := exec.LookPath("zstd"); err == nil {
		path += ":" + filepath.Dir(zstd)
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "PATH="+path)
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		return 255
	}
	return 0
}

// The fake master's socket answers as soon as it appears, since dial takes the
// file for a master that is ready.
func TestFakeMasterSocketAnswersOnceItAppears(t *testing.T) {
	// One P keeps the listener goroutine parked between bind and listen, where
	// the old fake refused about 2.5% of dials.
	const dials = 300
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	// Short, as conn's own dir: t.TempDir passes macOS's 104-byte socket path.
	dir, err := os.MkdirTemp("", "lich-ssh-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	type listened struct {
		l   net.Listener
		err error
	}
	refused := 0
	for i := range dials {
		path := filepath.Join(dir, strconv.Itoa(i))
		ready := make(chan listened, 1)
		go func() {
			l, err := listenWhole(path)
			ready <- listened{l, err}
		}()
		var got *listened
		for {
			if got == nil {
				select {
				case r := <-ready:
					if r.err != nil {
						t.Fatal(r.err)
					}
					got = &r
				default:
				}
			}
			if _, err := os.Stat(path); err == nil {
				break
			}
		}
		if c, err := net.Dial("unix", path); err != nil {
			refused++
		} else {
			_ = c.Close()
		}
		if got == nil {
			r := <-ready
			got = &r
		}
		_ = got.l.Close()
	}
	if refused > 0 {
		t.Fatalf("%d of %d dials were refused by a socket that already existed", refused, dials)
	}
}
