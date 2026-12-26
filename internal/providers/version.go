package providers

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/semver"
	"github.com/lichdotdev/lich/internal/winexec"
)

// versionTimeout bounds one `--version`. The slowest of the eight measured
// under 0.7s warm (oh-my-pi and Cursor CLI, both booting a JS runtime); a cold
// cache or a version-manager shim resolving first can take several times that.
const versionTimeout = 10 * time.Second

// versionPattern finds the version in what a CLI prints, which no two of them
// spell alike: "2.1.299 (Claude Code)", "codex-cli 0.162.1", "omp/18.8.9",
// "crush version v0.98.1", "2026.10.01-e373342".
var versionPattern = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?(?:-[0-9A-Za-z.]+)?`)

type Binary = api.ProviderBinary

// Version runs opts.Bin (resolved as Verify resolves it) with `--version` and
// returns the version it printed. It is the slow half of what Detect answers,
// kept out of it: a probe boots the whole CLI, and Detect runs on every launch
// menu.
//
// The probe inherits lich's own environment, PATH pinned from the login shell,
// so a shim that picks its version from the user's config answers as it would
// inside a session.
func (s *Service) Version(ctx context.Context, opts api.BinaryOptions) (string, error) {
	check := s.verify(opts.Bin)
	if check.Status != CheckOK {
		return "", fmt.Errorf("resolve %q: %s", opts.Bin, check.Status)
	}
	return s.probe(ctx, check.Path)
}

// OnPath lists every distinct executable on $PATH that a provider's binary
// names resolve to, in $PATH order (so the first one is what Detect picks when
// no binary is configured), each with its version. Two entries that are the
// same file (a directory listed twice, two symlinks to one install) count once.
//
// A probe that fails leaves that entry's version empty rather than dropping
// it: the binary is still there for the spawn to find.
func (s *Service) OnPath(ctx context.Context, opts api.ProviderIDOptions) ([]Binary, error) {
	names := binariesOf(opts.ID)
	if names == nil {
		return nil, fmt.Errorf("unknown provider %q", opts.ID)
	}
	out := []Binary{}
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		for _, name := range names {
			path, err := s.lookPath(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			real, err := filepath.EvalSymlinks(path)
			if err != nil {
				real = path
			}
			if seen[real] {
				continue
			}
			seen[real] = true
			version, _ := s.probe(ctx, path)
			out = append(out, Binary{Path: path, Version: version})
		}
	}
	return out, nil
}

func binariesOf(id string) []string {
	for _, p := range Registry {
		if p.ID == id {
			return p.Binaries
		}
	}
	return nil
}

func (s *Service) probe(ctx context.Context, path string) (string, error) {
	run := s.runVersion
	if run == nil {
		run = runVersion
	}
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	stdout, stderr, err := run(ctx, path)
	if err != nil {
		return "", fmt.Errorf("%s --version: %w", path, err)
	}
	if v := parseVersion(stdout); v != "" {
		return v, nil
	}
	if v := parseVersion(stderr); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("%s --version printed no version", path)
}

func runVersion(ctx context.Context, path string) (stdout, stderr []byte, err error) {
	cmd := exec.CommandContext(ctx, path, "--version")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	// A CLI that forks a helper keeps the pipes open past the kill; WaitDelay
	// stops Wait from waiting on that helper.
	cmd.WaitDelay = time.Second
	winexec.Hide(cmd)
	err = cmd.Run()
	return out.Bytes(), errOut.Bytes(), err
}

// parseVersion is the first version-shaped token on the first line carrying
// one. Line by line, so a warning a CLI prints ahead of its version cannot lend
// it digits from a path.
func parseVersion(out []byte) string {
	lines := bufio.NewScanner(bytes.NewReader(out))
	for lines.Scan() {
		if v := versionPattern.FindString(strings.TrimSpace(lines.Text())); v != "" {
			return v
		}
	}
	return ""
}

// ProbeVersion is Version for a binary already resolved, for a caller that
// holds no Service: the spawn, which picks an argv by the version it runs.
func ProbeVersion(ctx context.Context, path string) (string, error) {
	return (&Service{}).probe(ctx, path)
}

// OpenCode2StandaloneFlag runs an opencode 2 command on a private server of its
// own. Without it 2.x attaches to a background service every opencode on the
// machine shares, which read its config, data home and environment once, when
// whichever command came first started it (measured on 2.2.5), so a spawn's
// profile, inline config or MCP server would reach it only by luck.
const OpenCode2StandaloneFlag = "--standalone"

const (
	openCode2Major = 2
	kiro3Major     = 3

	// kiroProbeTimeout bounds what a Kiro CLI that hangs on --version adds to a
	// spawn: 2.21.0, 3.0.0 and 3.10.2 answer in under 25ms.
	kiroProbeTimeout = 2 * time.Second

	// CrushACPVersion is the first Crush with `crush acp`, the server its chat
	// runs on (its release notes; measured on 1.2.1). 0.100.0 answers "Unknown
	// command" and exits.
	CrushACPVersion = "1.2.0"
	// crushProbeTimeout bounds what a Crush that hangs on --version adds to a new
	// session: 0.100.0 and 1.2.1 answer in under 100ms.
	crushProbeTimeout = 2 * time.Second
)

// binaryVersions caches each binary's version by path, size and modification
// time: the --version probe runs once per install rather than per spawn
// (opencode 1.19.4 takes about 0.4s to answer), and again after an upgrade
// rewrites the file.
var binaryVersions sync.Map

// IsOpencode2 reports whether bin, resolved on PATH, is opencode 2 or later,
// which shares the 1.x binary name, config and database but not its argv.
// False whenever that cannot be told, which keeps the 1.x argv every opencode
// before 2.0 accepts.
func IsOpencode2(bin string) bool {
	return binaryMajor(context.Background(), bin) >= openCode2Major
}

// IsKiro3 reports whether bin, resolved on PATH, is Kiro CLI 3 or later, whose
// sessions run the V3 engine unless the spawn names another. False whenever
// that cannot be told: an engine flag a CLI does not know kills its spawn.
func IsKiro3(bin string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), kiroProbeTimeout)
	defer cancel()
	return binaryMajor(ctx, bin) >= kiro3Major
}

// CrushHasACP reports whether bin, resolved on PATH, is a Crush with `crush
// acp`. False whenever that cannot be told: the terminal is what every Crush
// runs.
func CrushHasACP(bin string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), crushProbeTimeout)
	defer cancel()
	version := binaryVersion(ctx, bin)
	return version != "" && !semver.Less(version, CrushACPVersion)
}

// binaryMajor is the major version of bin, resolved on PATH, 0 when it cannot
// be told.
func binaryMajor(ctx context.Context, bin string) int {
	return versionMajor(binaryVersion(ctx, bin))
}

// binaryVersion is the version of bin, resolved on PATH, "" when it cannot be
// told.
func binaryVersion(ctx context.Context, bin string) string {
	path, err := exec.LookPath(bin)
	if err != nil {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s\x00%d\x00%d", path, info.Size(), info.ModTime().UnixNano())
	if version, ok := binaryVersions.Load(key); ok {
		return version.(string)
	}
	version, err := ProbeVersion(ctx, path)
	if err != nil {
		return ""
	}
	binaryVersions.Store(key, version)
	return version
}

// versionMajor is the leading number of a version, 0 when there is none.
func versionMajor(version string) int {
	head, _, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(head)
	if err != nil {
		return 0
	}
	return major
}
