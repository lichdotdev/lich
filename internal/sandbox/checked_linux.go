//go:build linux

package sandbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// The sandbox runs the agent only in the checkout it checked: what bubblewrap
// mounted is compared from inside, before the agent runs, with what Wrap
// judged. This lich's own binary does it: static, it runs on any distribution,
// and it is mounted read-only at a path of its own, so neither PATH nor the
// checkout has a say.

// runnerPath is this lich's binary in every sandbox.
const runnerPath = "/.lich-sandbox"

// runChecked, as the first argument, has this binary check the sandbox it is
// in (init) and become the command after it.
const runChecked = "__sandbox-run"

// checks is what has to hold inside the sandbox, as Wrap saw it outside.
type checks struct {
	Cwd, GitCommon     string
	CwdID, GitCommonID fileID
	// Lich is lich's config directory, nil when there is none, Own the paths
	// in it that are the session's, and Homes the directories in it whose
	// children are checkouts (checkoutRoots), all as their file system names
	// them.
	Lich       *place
	Own, Homes []string
}

// fileID is a file whatever its name, the zero one for a file that was not
// there.
type fileID struct{ Dev, Ino uint64 }

// place is a directory as the mount table names it: its file system and the
// path in it.
type place struct {
	ID     fileID
	Device string
	Root   string
}

func init() {
	if len(os.Args) < 4 || os.Args[1] != runChecked {
		return
	}
	err := runIfChecked(os.Args[2], os.Args[3:])
	fmt.Fprintln(os.Stderr, "lich: the session was not started:", err)
	os.Exit(1)
}

// runIfChecked becomes argv when the sandbox is the one raw describes. It
// returns only an error. It runs in init, on the process's first thread: the
// signal bubblewrap asks for when lich dies is that thread's.
func runIfChecked(raw string, argv []string) error {
	var c checks
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return fmt.Errorf("read what the sandbox has to hold: %w", err)
	}
	if err := c.verify(); err != nil {
		return err
	}
	return become(argv)
}

// execvpPath is where execvp looks with no PATH in the environment.
const execvpPath = "/bin:/usr/bin"

// become runs argv in this process's place as bubblewrap would (execvp): with
// a default PATH, through a relative entry of it, and through the shell for a
// script that names no interpreter.
func become(argv []string) error {
	env := os.Environ()
	if _, set := os.LookupEnv("PATH"); !set {
		if err := os.Setenv("PATH", execvpPath); err != nil {
			return err
		}
	}
	path, err := exec.LookPath(argv[0])
	if err != nil && !errors.Is(err, exec.ErrDot) {
		return err
	}
	err = syscall.Exec(path, argv, env)
	if errors.Is(err, syscall.ENOEXEC) {
		err = syscall.Exec("/bin/sh", append([]string{"/bin/sh", path}, argv[1:]...), env)
	}
	return fmt.Errorf("run %s: %w", argv[0], err)
}

// checked judges the spec's checkout and is what has to hold once bubblewrap
// mounted it. The directory is judged through a descriptor, the same one its
// identity is read from.
func (s Spec) checked() (checks, error) {
	c := checks{Cwd: s.Cwd, GitCommon: s.GitCommon}
	for _, dir := range []struct {
		path string
		id   *fileID
	}{{s.Cwd, &c.CwdID}, {s.GitCommon, &c.GitCommonID}} {
		if dir.path == "" {
			continue
		}
		f, real, err := openPath(dir.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // bubblewrap's to report; its zero id matches nothing
		}
		if err != nil {
			return checks{}, fmt.Errorf("the sandbox cannot open the session's checkout: %w", err)
		}
		*dir.id, err = identify(f)
		if err == nil && dir.id == &c.CwdID && s.Checkout != nil {
			err = sameDir(f, s.Checkout)
		}
		_ = f.Close()
		if err != nil {
			return checks{}, fmt.Errorf("the sandbox cannot read the session's checkout: %w", err)
		}
		if err := (Spec{Home: s.Home, Cwd: real}).refuse(); err != nil {
			return checks{}, err
		}
	}
	config := lichConfigDirs(s.Home)[0]
	lich, err := locate(config)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return checks{}, fmt.Errorf("the sandbox cannot find lich's config directory: %w", err)
	}
	c.Lich = &lich
	// By name alone, under either of the directory's names: an own path is
	// lich's to spell.
	real, err := filepath.EvalSymlinks(config)
	if err != nil {
		return checks{}, fmt.Errorf("the sandbox cannot find lich's config directory: %w", err)
	}
	for _, path := range slices.Concat(s.Session, s.Write) {
		for _, dir := range []string{config, real} {
			if path != dir && inside(dir, path) {
				rel, _ := filepath.Rel(dir, path) // inside says there is one
				c.Own = append(c.Own, filepath.Join(lich.Root, rel))
			}
		}
	}
	for _, dir := range checkoutDirs(s.Home) {
		if at, err := locate(dir); err == nil && at.Device == lich.Device && at.Root != lich.Root && inside(lich.Root, at.Root) {
			c.Homes = append(c.Homes, at.Root)
		}
	}
	return c, nil
}

// verify is an error unless the checkout mounted is the one judged and no
// mount shows lich's config directory, but for what is the session's.
func (c checks) verify() error {
	for _, dir := range []struct {
		path string
		want fileID
	}{{".", c.CwdID}, {c.Cwd, c.CwdID}, {c.GitCommon, c.GitCommonID}} {
		if dir.path == "" {
			continue
		}
		got, err := identifyPath(dir.path)
		if err != nil {
			return fmt.Errorf("the sandbox cannot read the session's checkout: %w", err)
		}
		if got != dir.want || got == (fileID{}) {
			return errors.New("the checkout in the sandbox is not the one lich checked")
		}
	}
	if c.Lich == nil {
		return nil
	}
	mounts, err := readMounts()
	if err != nil {
		return fmt.Errorf("the sandbox cannot read its mounts: %w", err)
	}
	for _, m := range mounts {
		shows, err := c.shows(m)
		if err != nil {
			return fmt.Errorf("the sandbox cannot check a mount: %w", err)
		}
		if shows {
			return fmt.Errorf("%w: %s", ErrLichDir, m.point)
		}
	}
	return nil
}

// shows reports whether m gives the session what is lich's alone: it is a
// mount of something in lich's config directory that is not the session's, or
// one of a directory around it that nothing covers.
func (c checks) shows(m mount) (bool, error) {
	if m.device != c.Lich.Device {
		return false, nil
	}
	if inside(c.Lich.Root, m.root) {
		if slices.Contains(c.Own, m.root) || slices.ContainsFunc(c.Homes, func(home string) bool { return m.root != home && inside(home, m.root) }) {
			return false, nil
		}
		return m.visible()
	}
	if !inside(m.root, c.Lich.Root) {
		return false, nil
	}
	rel, err := filepath.Rel(m.root, c.Lich.Root)
	if err != nil {
		return false, err
	}
	got, err := identifyPath(filepath.Join(m.point, rel))
	if notThere(err) {
		return false, nil
	}
	return got == c.Lich.ID, err
}

// inside reports whether path is dir or in it, by name.
func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

func notThere(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// openPath opens path, following its links, for what it is and not for what
// it holds, and answers its real path.
func openPath(path string) (*os.File, string, error) {
	f, err := os.OpenFile(path, unix.O_PATH, 0)
	if err != nil {
		return nil, "", err
	}
	real, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(f.Fd())))
	if err != nil {
		return nil, "", errors.Join(err, f.Close())
	}
	return f, real, nil
}

func sameDir(f *os.File, want os.FileInfo) error {
	info, err := f.Stat()
	if err == nil && !os.SameFile(info, want) {
		err = ErrOtherDir
	}
	return err
}

func identify(f *os.File) (fileID, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return fileID{}, err
	}
	return fileID{Dev: st.Dev, Ino: st.Ino}, nil
}

func identifyPath(path string) (fileID, error) {
	f, _, err := openPath(path)
	if err != nil {
		return fileID{}, err
	}
	defer func() { _ = f.Close() }()
	return identify(f)
}

// locate is where path's directory is in the mount table.
func locate(path string) (place, error) {
	f, real, err := openPath(path)
	if err != nil {
		return place{}, err
	}
	defer func() { _ = f.Close() }()
	id, err := identify(f)
	if err != nil {
		return place{}, err
	}
	on, err := mountOf(f)
	if err != nil {
		return place{}, err
	}
	mounts, err := readMounts()
	if err != nil {
		return place{}, err
	}
	for _, m := range mounts {
		if m.id == on {
			rel, err := filepath.Rel(m.point, real)
			if err != nil {
				return place{}, err
			}
			return place{ID: id, Device: m.device, Root: filepath.Join(m.root, rel)}, nil
		}
	}
	return place{}, fmt.Errorf("%s is on no mount", path)
}

// mountOf is the id of the mount f was opened on.
func mountOf(f *os.File) (string, error) {
	info, err := os.ReadFile("/proc/self/fdinfo/" + strconv.Itoa(int(f.Fd())))
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(info)) {
		if id, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			return strings.TrimSpace(id), nil
		}
	}
	return "", errors.New("the kernel names no mount for a file")
}

// mount is a line of the mount table: root is the directory of device's file
// system that is mounted at point.
type mount struct{ id, device, root, point string }

// visible reports whether m is what its mount point shows: not one that
// another mount covers.
func (m mount) visible() (bool, error) {
	f, _, err := openPath(m.point)
	if notThere(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	on, err := mountOf(f)
	return on == m.id, err
}

// mountFields are the first five of a line of mountinfo (proc(5)): the
// mount's id, its parent's, the device, the root and the mount point.
const mountFields = 5

func readMounts() ([]mount, error) {
	table, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	return parseMounts(string(table))
}

func parseMounts(table string) ([]mount, error) {
	var out []mount
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) < mountFields {
			return nil, fmt.Errorf("a mount of %d fields", len(fields))
		}
		out = append(out, mount{id: fields[0], device: fields[2], root: unescapeMount(fields[3]), point: unescapeMount(fields[4])})
	}
	return out, nil
}

// unescapeMount puts back the characters mountinfo writes in octal.
var unescapeMount = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace
