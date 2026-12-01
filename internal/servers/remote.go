package servers

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/semver"
	"github.com/lichdotdev/lich/internal/shquote"
	"github.com/lichdotdev/lich/internal/singleton"
)

// ownBin is where lich installs itself on a server, as a shell word: no
// package manager and no sudo, the user's own data directory.
const ownBin = `"$HOME/.local/share/lich/bin/lich"`

// probeScript reports the server's system and processor, and the version of
// each lich it has: the one lich installed and the one on PATH. `lich version`
// also names the version of the lich running there, from its runtime file.
const probeScript = `echo "os $(uname -s)"
echo "arch $(uname -m)"
b=` + ownBin + `
[ -x "$b" ] && "$b" version 2>/dev/null | sed 's/^/own /'
p=$(command -v lich 2>/dev/null)
if [ -n "$p" ]; then echo "path $p"; "$p" version 2>/dev/null | sed 's/^/onpath /'; fi
true`

// uploadScript writes what arrives on stdin as the server's lich, through %s
// (cat, or tar for a release archive), and prints the version it reports.
const uploadScript = `set -e
d="$HOME/.local/share/lich/bin"
mkdir -p "$d"
t="$d/.lich-$$"
trap 'rm -f "$t"' EXIT
%s > "$t"
chmod 755 "$t"
mv -f "$t" "$d/lich"
"$d/lich" version 2>/dev/null | sed -n 's/^lich //p'`

// untarLich takes lich out of a release archive. A release archive is zstd,
// which the server's tar reads through the zstd program.
const untarLich = "tar --zstd -xOf - lich"

// ensureScript starts the lich at $b without a window unless one runs, which
// its runtime file names with a live pid, and prints that runtime file: the
// port and token of the lich running there.
const ensureScript = `b=%s
f="${XDG_CONFIG_HOME:-$HOME/.config}/lich/runtime.json"
alive() { [ -f "$f" ] && kill -0 "$(sed -n 's/.*"pid":\([0-9]*\).*/\1/p' "$f")" 2>/dev/null; }
if ! alive; then
  if command -v setsid >/dev/null 2>&1; then setsid "$b" --no-window </dev/null >/dev/null 2>&1 &
  else nohup "$b" --no-window </dev/null >/dev/null 2>&1 &
  fi
  i=0
  until alive; do
    i=$((i+1))
    if [ "$i" -gt 300 ]; then echo "lich did not start within 30 seconds; lich doctor on the server walks its boot" >&2; exit 1; fi
    sleep 0.1
  done
fi
cat "$f"`

// goArch is the Go name of each processor `uname -m` names that lich builds for.
var goArch = map[string]string{"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}

// probe is what probeScript found.
type probe struct {
	os, arch string
	// own is the version of the lich lich installed, path the lich on PATH
	// and onPath its version, server the version of the lich running.
	own, path, onPath, server string
}

func (s *Service) probe(c *conn) (probe, error) {
	out, err := s.run(c, probeScript, nil)
	if err != nil {
		return probe{}, err
	}
	return parseProbe(out), nil
}

func parseProbe(out string) probe {
	var p probe
	fields := map[string]*string{
		"os ": &p.os, "arch ": &p.arch, "path ": &p.path, "own lich ": &p.own, "onpath lich ": &p.onPath,
		"own server ": &p.server, "onpath server ": &p.server,
	}
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		for prefix, field := range fields {
			if v, ok := strings.CutPrefix(line, prefix); ok {
				*field = v
			}
		}
	}
	return p
}

// install returns the lich to run on the server, as a shell word: the one on
// PATH or the one lich installed when either is this version, else this
// version, installed now.
func (s *Service) install(c *conn, p probe) (string, error) {
	if p.os != "Linux" {
		return "", fmt.Errorf("%s runs %s, and lich runs projects only on Linux servers", c.cfg.Name, p.os)
	}
	arch, ok := goArch[p.arch]
	if !ok {
		return "", fmt.Errorf("%s has a %s processor, which lich has no build for", c.cfg.Name, p.arch)
	}
	switch {
	case p.path != "" && p.onPath == s.version:
		return shquote.Quote(p.path), nil
	case p.own == s.version:
		return ownBin, nil
	}
	src, size, err := s.source(arch)
	if err != nil {
		return "", fmt.Errorf("install lich %s on %s: %w", s.version, c.cfg.Name, err)
	}
	defer src.Close()
	unpack := "cat"
	if src.archive {
		unpack = untarLich
	}
	s.setStatus(c.cfg.ID, status{state: api.ServerInstalling, total: size})
	out, err := s.run(c, fmt.Sprintf(uploadScript, unpack), s.progress(c.cfg.ID, src, size))
	if err != nil {
		return "", fmt.Errorf("install lich %s on %s: %w", s.version, c.cfg.Name, err)
	}
	if got := strings.TrimSpace(out); got != s.version {
		return "", fmt.Errorf("the lich installed on %s reports version %q, not %s", c.cfg.Name, got, s.version)
	}
	return ownBin, nil
}

// source is the lich to upload for linux/arch: this binary when it is one, a
// release's otherwise, which a development build has none of.
func (s *Service) source(arch string) (*upload, int64, error) {
	if s.goos == "linux" && s.goarch == arch {
		f, err := os.Open(s.exe)
		if err != nil {
			return nil, 0, err
		}
		st, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, 0, err
		}
		return &upload{File: f}, st.Size(), nil
	}
	if !semver.IsRelease(s.version) {
		return nil, 0, fmt.Errorf("this lich is a development build, which installs only itself, and it is built for %s/%s, not linux/%s",
			s.goos, s.goarch, arch)
	}
	return s.downloadRelease(arch)
}

// outdatedError is a server that runs another lich version with sessions on
// it, or sessions it could not count.
type outdatedError struct {
	name, version, want string
	sessions            int
}

func (e *outdatedError) Error() string {
	if e.sessions == api.ServerSessionsUnknown {
		return fmt.Sprintf("%s runs lich %s, which could not say what runs on it; updating it to %s ends whatever does",
			e.name, e.version, e.want)
	}
	return fmt.Sprintf("%s runs lich %s with %d sessions, which updating it to %s ends", e.name, e.version, e.sessions, e.want)
}

// outdated refuses a server running another lich version unless it runs no
// session: replacing it would end them, and only Update does that.
func (s *Service) outdated(c *conn, p probe) error {
	if p.server == "" || p.server == s.version {
		return nil
	}
	n := s.sessions(c, p.anyLich())
	if n == 0 {
		return nil
	}
	return &outdatedError{name: c.cfg.Name, version: p.server, want: s.version, sessions: n}
}

// sessions is how many sessions the lich running on c's server runs, asked
// through bin, or api.ServerSessionsUnknown.
func (s *Service) sessions(c *conn, bin string) int {
	out, err := s.run(c, bin+" sessions --json", nil)
	var list []json.RawMessage
	if err != nil || json.Unmarshal([]byte(out), &list) != nil {
		return api.ServerSessionsUnknown
	}
	return len(list)
}

// anyLich is a lich on the server as a shell word, the one running there
// first: what asks the running one about itself. The probe only knows the
// running version through one of them, so there is always one.
func (p probe) anyLich() string {
	switch {
	case p.path != "" && (p.onPath == p.server || p.own == ""):
		return shquote.Quote(p.path)
	default:
		return ownBin
	}
}

// ensure starts lich on the server unless it runs on this version, quitting
// one that runs another first, and returns where it listens there. A
// version running sessions never gets here: outdated stopped the connect.
func (s *Service) ensure(c *conn, bin string, p probe) (singleton.Info, error) {
	if p.server != "" && p.server != s.version {
		if _, err := s.run(c, bin+" quit", nil); err != nil {
			return singleton.Info{}, fmt.Errorf("quit lich %s running on %s: %w", p.server, c.cfg.Name, err)
		}
	}
	out, err := s.run(c, fmt.Sprintf(ensureScript, bin), nil)
	if err != nil {
		return singleton.Info{}, fmt.Errorf("start lich on %s: %w", c.cfg.Name, err)
	}
	var info singleton.Info
	if err := json.Unmarshal([]byte(out), &info); err != nil || info.Port == 0 || info.Token == "" {
		return singleton.Info{}, fmt.Errorf("read the runtime file of lich on %s: %q", c.cfg.Name, strings.TrimSpace(out))
	}
	return info, nil
}

// upload is the file sent to a server; archive says it is a release archive
// and not lich itself. Close removes a downloaded one.
type upload struct {
	*os.File
	archive bool
}

func (u *upload) Close() error {
	err := u.File.Close()
	if u.archive {
		_ = os.Remove(u.Name())
	}
	return err
}

const (
	// A progress event per ~1% or per 250 ms, whichever comes first, as an
	// app update reports its download (internal/appupdate).
	progressStepPct  = 1
	progressInterval = 250 * time.Millisecond
)

// progressReader counts an upload as ssh reads it and reports it.
type progressReader struct {
	r               io.Reader
	total, received int64
	lastN           int64
	lastAt          time.Time
	report          func(received int64)
}

func (s *Service) progress(id string, r io.Reader, total int64) *progressReader {
	return &progressReader{r: r, total: total, lastAt: time.Now(), report: func(n int64) {
		s.setStatus(id, status{state: api.ServerInstalling, received: n, total: total})
	}}
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.received += int64(n)
	if err == io.EOF || (p.total > 0 && (p.received-p.lastN)*100/p.total >= progressStepPct) ||
		time.Since(p.lastAt) >= progressInterval {
		p.lastN, p.lastAt = p.received, time.Now()
		p.report(p.received)
	}
	return n, err
}
