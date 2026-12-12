package browser

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	_ "modernc.org/sqlite"
)

// regrowWait is how long after its files were deleted a store's are deleted
// again: WebKit writes what it still held of its cache up to 0.51 s later
// (WebKitGTK 2.54, 18 runs, measured 2026-12-12).
const regrowWait = 2 * time.Second

// swapWait bounds taking every page of a store off it, and putting them back.
const swapWait = 10 * time.Second

// savedAfter is how long after a page moved, or closed, its store is looked
// at: what the page saved is on disk by then.
const savedAfter = time.Second

var (
	errNoStores   = errors.New("this lich's browser does not keep logins")
	errNotDeleted = errors.New("the saved site data may not all be deleted; the log says why")
)

// Logins is where a project's pages keep their logins, and what decides it.
// Dir must be out of a confined session's reach.
type Logins struct {
	Dir string
	// Project is the project whose logins a session's pages get, false for a
	// session that gets none.
	Project func(owner string) (project string, ok bool)
	Keeps   func(project string) bool
	SetKeep func(project string, keep bool) error
}

// SetLogins wires the projects' saved logins.
func (s *Service) SetLogins(l Logins) { s.logins = l }

func (s *Service) supportsLogins() bool {
	return keepsStores && s.wk != nil && s.logins.Dir != ""
}

// storeDir is project's store. The id comes off the RPC and names a directory
// that gets deleted, so one that could name any other is refused.
func (s *Service) storeDir(project string) (string, error) {
	if !s.supportsLogins() {
		return "", errNoStores
	}
	if project == "." || project != filepath.Base(project) || !filepath.IsLocal(project) {
		return "", fmt.Errorf("no project %q", project)
	}
	return filepath.Join(s.logins.Dir, project), nil
}

func (s *Service) storeLock(project string) *sync.RWMutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock := s.stores[project]
	if lock == nil {
		lock = &sync.RWMutex{}
		s.stores[project] = lock
	}
	return lock
}

// holdStore is the store owner's next page opens on, "" for none. No deletion
// of it starts until release, which the page's registration comes before.
func (s *Service) holdStore(owner string) (project, dir string, release func()) {
	none := func() {}
	if !s.supportsLogins() {
		return "", "", none
	}
	project, ok := s.logins.Project(owner)
	if !ok {
		return "", "", none
	}
	dir, err := s.storeDir(project)
	if err != nil {
		slog.Warn("browser: a page that keeps no logins", "err", err)
		return "", "", none
	}
	lock := s.storeLock(project)
	lock.RLock()
	if !s.logins.Keeps(project) {
		lock.RUnlock()
		return "", "", none
	}
	return project, dir, lock.RUnlock
}

func (s *session) keepsLogins() bool {
	p, ok := s.page.(*webkitPage)
	return ok && p.kept.Load()
}

// LoginsOf is what a project's pages keep.
func (s *Service) LoginsOf(_ context.Context, opts api.ProjectIDOptions) (api.BrowserLogins, error) {
	return s.loginsOf(opts.ID), nil
}

func (s *Service) loginsOf(project string) api.BrowserLogins {
	dir, err := s.storeDir(project)
	if err != nil {
		return api.BrowserLogins{ID: project}
	}
	return api.BrowserLogins{ID: project, Supported: true, Keep: s.logins.Keeps(project), Saved: saved(dir)}
}

// KeepLogins has the project's pages opened from now on keep their logins.
func (s *Service) KeepLogins(_ context.Context, opts api.ProjectIDOptions) (api.None, error) {
	if _, err := s.storeDir(opts.ID); err != nil {
		return api.None{}, err
	}
	if err := s.logins.SetKeep(opts.ID, true); err != nil {
		return api.None{}, err
	}
	s.tellLogins(opts.ID)
	return api.None{}, nil
}

// ForgetLogins deletes what the project's pages kept and has them keep
// nothing more.
func (s *Service) ForgetLogins(_ context.Context, opts api.ProjectIDOptions) (api.None, error) {
	return api.None{}, s.emptyStore(opts.ID, func() error { return s.logins.SetKeep(opts.ID, false) })
}

// DeleteLogins deletes what the project's pages kept.
func (s *Service) DeleteLogins(_ context.Context, opts api.ProjectIDOptions) (api.None, error) {
	return api.None{}, s.emptyStore(opts.ID, func() error { return nil })
}

// emptyStore deletes project's store with its pages off it, runs then once
// nothing is left, and puts the pages back, on the store again while the
// project still keeps one. A failure says nothing of why: the log does.
func (s *Service) emptyStore(project string, then func() error) error {
	dir, err := s.storeDir(project)
	if err != nil {
		return err
	}
	lock := s.storeLock(project)
	lock.Lock()
	defer lock.Unlock()
	defer s.tellLogins(project)
	pages := s.keptPages(project)
	err = s.deleteStore(dir, pages)
	if err == nil {
		err = then()
	}
	if !s.logins.Keeps(project) {
		dir = ""
	}
	s.putBack(pages, dir)
	if err != nil {
		slog.Error("browser: delete a project's saved logins", "project", project, "err", err)
		return errNotDeleted
	}
	return nil
}

func (s *Service) keptPages(project string) []*session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*session
	for _, sess := range s.byID {
		if sess.project == project && sess.alive() && sess.keepsLogins() {
			out = append(out, sess)
		}
	}
	return out
}

// deleteStore deletes what dir holds, once no page of any lich-browser is on
// it, and checks that nothing is left. Until
// that check passes dir is marked, so that it reads as saved whatever a half
// deletion took, and after a restart too.
func (s *Service) deleteStore(dir string, pages []*session) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return pathless(err)
	}
	if err := os.WriteFile(dir+deletingSuffix, nil, 0o600); err != nil {
		return pathless(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.swap)
	defer cancel()
	ids := make([]string, 0, len(pages))
	for _, sess := range pages {
		ids = append(ids, sess.page.(*webkitPage).id)
	}
	if err := s.wk.blank(ctx, dir, ids); err != nil {
		return err
	}
	unlock, err := lockStore(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	_ = removeFiles(dir) // the second run meets again whatever stopped this one
	time.Sleep(s.regrow)
	if err := errors.Join(removeFiles(dir), leftIn(dir)); err != nil {
		return err
	}
	return pathless(os.Remove(dir + deletingSuffix))
}

func (s *Service) putBack(pages []*session, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), s.swap)
	defer cancel()
	for _, sess := range pages {
		if err := sess.page.(*webkitPage).restore(ctx, dir); err != nil && sess.alive() {
			slog.Warn("browser: put back a page after its logins were deleted", "owner", sess.owner, "err", err)
		}
		if sess.alive() {
			s.emitState(sess, true)
		}
	}
}

// deletingSuffix names the mark beside a store that deleteStore leaves until
// nothing of the store is left.
const deletingSuffix = ".deleting"

// cacheDir is WebKit's cache in a store. Its directories stay: without them
// WebKit made them again some 8 s later, to write its empty index in
// (measured 2026-12-12).
const cacheDir = "cache"

// lockFile is what a lich-browser holds a lock on while a page of it is on
// the store (store_linux.c). It is never deleted: two processes could then
// each lock a file of that name.
const lockFile = "lock"

func removeFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{pathless(err)}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		switch e.Name() {
		case lockFile:
		case cacheDir:
			errs = append(errs, eachFile(path, func(file string) error { return pathless(os.Remove(file)) }))
		default:
			errs = append(errs, pathless(os.RemoveAll(path)))
		}
	}
	return errors.Join(errs...)
}

// leftIn is an error unless dir surely holds no file but its lock.
func leftIn(dir string) error {
	left := 0
	err := eachFile(dir, func(path string) error {
		if path != filepath.Join(dir, lockFile) {
			left++
		}
		return nil
	})
	if err == nil && left > 0 {
		err = fmt.Errorf("%d files are still there", left)
	}
	return err
}

// eachFile runs fn on every file under dir, none when dir is not there, and
// fails when a directory of it cannot be read.
func eachFile(dir string, fn func(path string) error) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return pathless(err)
		case d.IsDir():
			return nil
		}
		if err := fn(path); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
}

// pathless is err without the path it names: a store's files are named after
// the sites in it, which the log does not need.
func pathless(err error) error {
	if path, ok := errors.AsType[*fs.PathError](err); ok {
		return fmt.Errorf("%s: %w", path.Op, path.Err)
	}
	return err
}

// tellLogins tells the window project's logins, the same as last time too:
// it may have read others since (LoginsOf).
func (s *Service) tellLogins(project string) {
	s.telling.Lock()
	defer s.telling.Unlock()
	now := s.loginsOf(project)
	s.mu.Lock()
	s.toldLogins[project] = now
	s.mu.Unlock()
	events.Send(s.emit, api.BrowserLoginsEvent, now)
}

// lookForLogins tells the window once sess's page saved something in a store
// that held nothing.
func (s *Service) lookForLogins(sess *session) {
	if sess.project == "" || s.toldSaved(sess.project) {
		return
	}
	time.AfterFunc(savedAfter, func() {
		if !s.toldSaved(sess.project) && s.loginsOf(sess.project).Saved {
			s.tellLogins(sess.project)
		}
	})
}

func (s *Service) toldSaved(project string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.toldLogins[project].Saved
}

// saved says whether a site left anything in the store at dir: a cookie or
// what it stores itself, not the cache and the empty databases WebKit makes
// for any page. What cannot be read counts as saved.
func saved(dir string) bool {
	if _, err := os.Stat(dir + deletingSuffix); !errors.Is(err, fs.ErrNotExist) {
		return true
	}
	// lich-browser's file of the cookies that end with a session
	// (store_linux.c), empty for none.
	if info, err := os.Stat(filepath.Join(dir, "session-cookies")); err == nil && info.Size() > 0 {
		return true
	}
	if hasCookies(filepath.Join(dir, "cookies.sqlite")) {
		return true
	}
	err := eachFile(dir, func(path string) error {
		name := filepath.Base(path)
		if strings.HasSuffix(name, ".localstorage") || name == "IndexedDB.sqlite3" || name == "cacheslist" {
			return errFound
		}
		return nil
	})
	return err != nil
}

var errFound = errors.New("found")

func hasCookies(path string) bool {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Size() == 0 {
		return false
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(500)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return true
	}
	defer func() { _ = db.Close() }()
	var some bool
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM moz_cookies)`).Scan(&some)
	return err != nil || some
}
