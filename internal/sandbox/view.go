package sandbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// maxLinks bounds the links one name goes through, as the kernel does.
const maxLinks = 40

var errEscapes = errors.New("path escapes from parent")

// View is a checkout as a confined session sees it, for code outside the
// sandbox that reads it for one: what the sandbox hides is not there. A hidden
// directory is known by its identity, not its path, since a session whose
// checkout holds it can rename a folder above it or link to it. So a name is
// walked one element at a time, and each directory is compared once opened.
type View struct {
	root   *os.Root
	hidden []os.FileInfo
}

// NewView is the view of root without hidden (HiddenIn). It owns root.
func NewView(root *os.Root, hidden []os.FileInfo) *View {
	return &View{root: root, hidden: hidden}
}

// Close closes the checkout.
func (v *View) Close() error { return v.root.Close() }

// HiddenIn is the directories the sandbox hides from a session started now. The
// error is for one that is there and could not be read: a reader that goes on
// without it would show it.
func HiddenIn(home string) ([]os.FileInfo, error) {
	paths, err := hiddenDirs(home)
	errs := []error{err}
	var out []os.FileInfo
	for _, path := range paths {
		info, err := Identity(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, info)
	}
	return out, errors.Join(errs...)
}

// Stat is fs.StatFS: a named pipe is told apart without being opened.
func (v *View) Stat(name string) (fs.FileInfo, error) {
	var info fs.FileInfo
	err := v.walk("stat", name, func(_ *os.Root, _ string, found fs.FileInfo) error {
		info = found
		return nil
	})
	return info, err
}

// Open is fs.FS. The file is compared once open, so one swapped for a link
// after it was looked up is not served.
func (v *View) Open(name string) (fs.File, error) {
	var file *os.File
	err := v.walk("open", name, func(dir *os.Root, base string, found fs.FileInfo) error {
		f, err := dir.Open(base)
		if err != nil {
			return err
		}
		info, err := f.Stat()
		if err == nil && !os.SameFile(info, found) {
			err = fs.ErrNotExist
		}
		if err != nil {
			return errors.Join(err, f.Close())
		}
		file = f
		return nil
	})
	if err != nil {
		return nil, err
	}
	return file, nil
}

// walk calls found with the directory name's last element is in, that element
// and what it is, never a link.
func (v *View) walk(op, name string, found func(dir *os.Root, base string, info fs.FileInfo) error) error {
	// More than fs.ValidPath: on Windows a "\\" would put two elements in one.
	if _, err := filepath.Localize(name); err != nil {
		return &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	w := walker{dirs: []*os.Root{v.root}, rest: elements(name)}
	defer w.close()
	err := v.follow(&w, found)
	if known, ok := errors.AsType[*fs.PathError](err); ok {
		err = known.Err
	}
	if err != nil {
		return &fs.PathError{Op: op, Path: name, Err: err}
	}
	return nil
}

func (v *View) follow(w *walker, found func(dir *os.Root, base string, info fs.FileInfo) error) error {
	if info, err := v.root.Stat("."); err != nil || v.hides(info) {
		return fs.ErrNotExist
	}
	for {
		dir, base, info, err := w.next()
		if err != nil {
			return err
		}
		if v.hides(info) {
			return fs.ErrNotExist
		}
		if len(w.rest) == 0 {
			return found(dir, base, info)
		}
		if err := w.enter(dir, base, info); err != nil {
			return err
		}
	}
}

// walker is a walk down from the first of dirs, each opened from the one before
// it, with the elements left to go.
type walker struct {
	dirs  []*os.Root
	rest  []string
	links int
}

func (w *walker) close() {
	for _, dir := range w.dirs[1:] {
		_ = dir.Close()
	}
}

// next takes the next element that is not a link or "..", following both, and
// is the directory it is in, "." with none left.
func (w *walker) next() (*os.Root, string, fs.FileInfo, error) {
	for {
		dir, base := w.dirs[len(w.dirs)-1], "."
		if len(w.rest) > 0 {
			base, w.rest = w.rest[0], w.rest[1:]
		}
		if base == ".." {
			if len(w.dirs) == 1 {
				return nil, "", nil, errEscapes
			}
			_ = dir.Close()
			w.dirs = w.dirs[:len(w.dirs)-1]
			continue
		}
		info, err := dir.Lstat(base)
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			return dir, base, info, err
		}
		target, err := dir.Readlink(base)
		if err != nil {
			return nil, "", nil, err
		}
		if w.links++; w.links > maxLinks {
			return nil, "", nil, syscall.ELOOP
		}
		if filepath.IsAbs(target) {
			return nil, "", nil, errEscapes
		}
		w.rest = append(elements(filepath.ToSlash(target)), w.rest...)
	}
}

// enter opens the directory base, which info was read from.
func (w *walker) enter(dir *os.Root, base string, info fs.FileInfo) error {
	if !info.IsDir() {
		return syscall.ENOTDIR
	}
	sub, err := dir.OpenRoot(base)
	if err != nil {
		return err
	}
	w.dirs = append(w.dirs, sub)
	if at, err := sub.Stat("."); err != nil || !os.SameFile(at, info) {
		return fs.ErrNotExist
	}
	return nil
}

func (v *View) hides(info os.FileInfo) bool {
	return slices.ContainsFunc(v.hidden, func(dir os.FileInfo) bool { return os.SameFile(dir, info) })
}

// elements is path's elements, "." and empty ones left out.
func elements(path string) []string {
	return slices.DeleteFunc(strings.Split(path, "/"), func(e string) bool { return e == "" || e == "." })
}
