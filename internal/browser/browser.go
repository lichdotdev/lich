package browser

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
)

// idleAfter is how long a headless browser no pane shows sits unused before
// the reaper asks the window whether to close it. Five minutes matches the
// "walked away from the card" window. The reaper never closes one on its own:
// a person away for an hour comes back to the page they left. A headed window
// is never asked about: lich cannot see a person using it, so only the card
// closing ends it.
const idleAfter = 5 * time.Minute

// reapEvery is how often the reaper looks. Shorter than idleAfter so a
// browser that went idle is asked about within a fraction of the idle window,
// not a full extra one.
const reapEvery = 30 * time.Second

// pageWait bounds one page action. Under the 90 seconds an MCP tool call may
// block for, long enough for a cold page, short enough that a hung
// lich-browser does not take the tool with it.
const pageWait = 30 * time.Second

var (
	errNoOwner = errors.New("browser needs a lich session id")
	errStopped = errors.New("browser service is shutting down")
)

// Service is one lich-browser page per lich session: the page the window
// shows beside the session and the page the agent drives are the same one.
// Beside the session until someone asks for a window; headed after
// OpenVisible.
type Service struct {
	mu      sync.Mutex
	launch  Launcher
	mkTmp   func(dir, pattern string) (string, error)
	now     func() time.Time
	idle    time.Duration
	byOwner map[string]*session
	byID    map[string]*session
	// owners serializes one session's launch, pop-out and reuse, so a slow
	// lich-browser start holds that card alone and mu is never held across a
	// page call.
	owners map[string]*sync.Mutex
	// dead holds what the locked code took out of the maps; unlock closes it
	// after mu is released, because closing waits on lich-browser.
	dead    []*session
	stop    chan struct{}
	stopped bool
	// emit pushes to the window's /events (events.Hub.Emit).
	emit func(name string, data any)
	// textWait is maxTextWait, which the suite shortens to test a wait that
	// gives up.
	textWait time.Duration
	// defaultView is the size a page no pane shows lays out at: the
	// window's. Zero until the window says.
	defaultView Viewport
	// isLocal and local are SetLocal's.
	isLocal func(raw string) bool
	local   func(owner, raw string) (string, error)
	// shotDirs is SetShotDirs's.
	shotDirs func(owner string) []ShotDir
	// newTab is SetNewTab's.
	newTab NewTab
	// pickFile and pickFiles are SetPicker's.
	pickFile  func(title string) (string, error)
	pickFiles func(title string) ([]string, error)
	// wk is the lich-browser every page lives in, nil where there is none and
	// so no browser.
	wk *lichBrowser
	// logins is SetLogins's; stores and toldLogins are by project, the last
	// one under mu.
	logins     Logins
	stores     map[string]*sync.RWMutex
	toldLogins map[string]api.BrowserLogins
	// telling orders the events of toldLogins; regrow and swap are
	// regrowWait and swapWait, which the suite shortens.
	telling      sync.Mutex
	regrow, swap time.Duration
}

type session struct {
	id, owner, dir string
	// project is the one whose store the page opened on, "" for none.
	project    string
	url, title string
	headed     bool
	// byAgent: the agent started it, not the window. watching: a pane shows
	// it, so the reaper leaves it alone like a headed window. asked: the
	// reaper asked the window whether to close it, and nobody has answered or
	// used it since.
	byAgent, watching, asked bool
	// windowDraws: the pane that shows it draws the page in a web view of its
	// own, so it gets no frames and is laid out at the pane's size only.
	windowDraws bool
	// attaches counts the panes that started drawing it, each on a window
	// that may hold none of its frames.
	attaches uint64
	// view is the pane that shows it, while watching.
	view Viewport
	// agentAt is where the agent last acted, where its next scroll turns.
	agentAt *point
	// shotW and shotH are the viewport of the agent's last screenshot.
	shotW, shotH int
	// told is the element list of the agent's last page answer.
	told []Interactive
	// downloads are the page's, until the agent has heard how each ended.
	downloads []*download
	// consoleErrors are the page's since the agent's last page answer, the
	// first consoleErrorMax of them; consoleMore counts the rest.
	consoleErrors []string
	consoleMore   int
	// dialog is the JavaScript dialog the page holds open; answered are the
	// ones the person answered since the agent's last page answer.
	dialog   *api.BrowserDialog
	answered []api.BrowserDialog
	// tabs are the page's as the agent lists them; paneTabs as the pane does,
	// with its DevTools tabs.
	tabs, paneTabs []api.BrowserTab
	// reloadsAsked is BrowserState.Reloads.
	reloadsAsked int
	page         Page
	lastUsed     time.Time
	// isNewTab is the service's, nil when there is no new-tab page.
	isNewTab func(raw string) bool
}

// New starts a service that holds its pages in lich-browser (findLichBrowser),
// its log under logDir, and tells the window about each browser through emit.
// Where lich-browser does not run there is no browser: every page fails with
// the reason.
func New(emit func(name string, data any), logDir string) *Service {
	s := newService(nil, os.MkdirTemp, time.Now, idleAfter)
	if b, err := findLichBrowser(logDir); err != nil {
		slog.Info("browser: no browser", "why", err)
		s.launch = noBrowser(err)
	} else {
		s.useLichBrowser(b)
	}
	s.emit = emit
	s.startReaper()
	return s
}

// noBrowser is the Launcher where lich-browser does not run: every page fails
// with why.
func noBrowser(why error) Launcher {
	return func(bool, float64, string) (Page, error) { return nil, why }
}

// useLichBrowser opens every page in b.
func (s *Service) useLichBrowser(b *lichBrowser) {
	s.launch, s.wk = b.launch, b
	b.gone = s.buryDead
}

// buryDead closes the browsers whose page died under them, which the window
// hears as closed: a page of lich-browser dies with its process or its web
// process, with nobody calling it.
func (s *Service) buryDead() {
	s.mu.Lock()
	for _, sess := range s.byID {
		if !sess.alive() {
			s.buryLocked(sess)
		}
	}
	s.unlock()
}

func newService(launch Launcher, mkTmp func(string, string) (string, error), now func() time.Time, idle time.Duration) *Service {
	return &Service{
		launch:     launch,
		mkTmp:      mkTmp,
		now:        now,
		idle:       idle,
		textWait:   maxTextWait,
		byOwner:    make(map[string]*session),
		byID:       make(map[string]*session),
		owners:     make(map[string]*sync.Mutex),
		stores:     make(map[string]*sync.RWMutex),
		regrow:     regrowWait,
		swap:       swapWait,
		toldLogins: make(map[string]api.BrowserLogins),
		stop:       make(chan struct{}),
		emit:       func(string, any) {},
	}
}

// Open navigates this session's browser to url, creating one beside the
// session if none exists. A headed window the user already opened is reused, not replaced.
func (s *Service) Open(owner, rawURL string) (Handle, error) {
	if owner == "" {
		return Handle{}, errNoOwner
	}
	u, err := s.resolveURL(owner, rawURL)
	if err != nil {
		return Handle{}, err
	}
	lock := s.ownerLock(owner)
	lock.Lock()
	defer lock.Unlock()
	sess := s.current(owner)
	if sess == nil {
		return s.launchFresh(owner, u, false, true)
	}
	if err := s.goTo(sess, u); err != nil {
		return Handle{}, err
	}
	return s.handleOf(sess), nil
}

// OpenVisible brings this session's browser on screen. No browser yet: a
// headed window on the new-tab page. Already headed: focus it. Beside the
// session only: move it to a window of its own (popOut).
func (s *Service) OpenVisible(owner string) (Handle, error) {
	if owner == "" {
		return Handle{}, errNoOwner
	}
	lock := s.ownerLock(owner)
	lock.Lock()
	defer lock.Unlock()
	sess := s.current(owner)
	switch {
	case sess == nil:
		return s.launchFresh(owner, s.blankURL(owner), true, false)
	case !sess.headed:
		return s.popOut(sess)
	}
	if err := runPage(sess.page.Focus); err != nil {
		return Handle{}, s.failed(sess, err)
	}
	s.touch(sess)
	return s.handleOf(sess), nil
}

// popOut moves a page to a window of its own in place: a half-filled form
// and sessionStorage stay.
func (s *Service) popOut(sess *session) (Handle, error) {
	if err := runPage(sess.page.PopOut); err != nil {
		return Handle{}, s.failed(sess, err)
	}
	s.mu.Lock()
	sess.headed, sess.watching, sess.windowDraws, sess.asked = true, false, false, false
	s.mu.Unlock()
	s.emitState(sess, true)
	s.touch(sess)
	return s.handleOf(sess), nil
}

// List returns this session's browser, or an empty list. Never null: a
// script should not have to tell those apart.
func (s *Service) List(owner string) ([]Handle, error) {
	if owner == "" {
		return nil, errNoOwner
	}
	out := []Handle{}
	if sess := s.current(owner); sess != nil {
		out = append(out, s.handleOf(sess))
	}
	return out, nil
}

// Close tears down one browser, by handle id or by the lich session that owns it.
func (s *Service) Close(id string) error {
	s.mu.Lock()
	sess := s.lookupLocked(id)
	if sess != nil {
		s.detachLocked(sess)
	}
	s.unlock()
	if sess == nil {
		return nil
	}
	err := sess.destroy()
	s.emitState(sess, false)
	s.lookForLogins(sess)
	return err
}

// CloseOwnedBy tears down the browser of a lich session that is going away.
// Missing is not an error: most sessions never opened one.
func (s *Service) CloseOwnedBy(owner string) error {
	return s.Close(owner)
}

// Cleanup closes every browser this process started. Wired from main so a
// window-close exit does not leave lich-browser behind.
func (s *Service) Cleanup() error {
	s.mu.Lock()
	if !s.stopped {
		s.stopped = true
		close(s.stop)
	}
	all := append([]*session{}, s.dead...)
	s.dead = nil
	for _, sess := range s.byID {
		s.detachLocked(sess)
		all = append(all, sess)
	}
	s.mu.Unlock()
	var errs []error
	for _, sess := range all {
		errs = append(errs, sess.destroy())
	}
	if s.wk != nil {
		s.wk.stop()
	}
	return errors.Join(errs...)
}

// launchFresh opens a page for owner at u, with a folder of its own for the
// agent's screenshots, and registers it. The caller holds the owner's lock;
// mu is taken only to register.
func (s *Service) launchFresh(owner, u string, headed, byAgent bool) (Handle, error) {
	dir, err := s.mkTmp("", "lich-browser-")
	if err != nil {
		return Handle{}, err
	}
	s.mu.Lock()
	scale := launchScale(s.defaultView.Scale)
	s.mu.Unlock()
	project, store, opened := s.holdStore(owner)
	defer opened()
	page, err := s.launch(headed, scale, store)
	if err != nil {
		return Handle{}, errors.Join(err, os.RemoveAll(dir))
	}
	sess := &session{
		id: newID(), owner: owner, dir: dir, project: project, url: u, headed: headed,
		byAgent: byAgent, page: page, lastUsed: s.now(), isNewTab: s.newTab.Is,
	}
	page.OnFileChooser(s.fileSink(sess))
	page.Listen(s.frameSink(sess), s.infoSink(sess), s.downloadSink(sess), s.consoleSink(sess), s.dialogSink(sess), s.tabsSink(sess))
	if err := runPage(func(ctx context.Context) error { return s.load(ctx, sess) }); err != nil {
		return Handle{}, errors.Join(err, sess.destroy())
	}
	s.mu.Lock()
	if s.stopped {
		s.dead = append(s.dead, sess)
		s.unlock()
		return Handle{}, errStopped
	}
	s.byOwner[owner] = sess
	s.byID[sess.id] = sess
	h := sess.handle()
	s.unlock()
	s.emitState(sess, true)
	return h, nil
}

// load lays a just opened page out and loads its URL.
func (s *Service) load(ctx context.Context, sess *session) error {
	view := s.unwatchedView()
	if !sess.headed && view != (Viewport{}) {
		if err := sess.page.Resize(ctx, view); err != nil {
			return err
		}
	}
	download, err := s.navigate(ctx, sess, sess.url)
	if download {
		s.mu.Lock()
		sess.url = "about:blank"
		s.mu.Unlock()
	}
	return err
}

func (s *Service) ownerLock(owner string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock := s.owners[owner]
	if lock == nil {
		lock = &sync.Mutex{}
		s.owners[owner] = lock
	}
	return lock
}

// current is owner's live browser, or nil.
func (s *Service) current(owner string) *session {
	s.mu.Lock()
	defer s.unlock()
	return s.liveByOwner(owner)
}

func (s *Service) handleOf(sess *session) Handle {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sess.handle()
}

func (s *Service) liveByOwner(owner string) *session {
	sess := s.byOwner[owner]
	if sess == nil {
		return nil
	}
	if !sess.alive() {
		s.buryLocked(sess)
		return nil
	}
	return sess
}

func (s *Service) lookupLocked(id string) *session {
	for _, sess := range []*session{s.byID[id], s.byOwner[id]} {
		if sess == nil {
			continue
		}
		if sess.alive() {
			return sess
		}
		s.buryLocked(sess)
	}
	return nil
}

func (s *Service) detachLocked(sess *session) {
	delete(s.byID, sess.id)
	if s.byOwner[sess.owner] == sess {
		delete(s.byOwner, sess.owner)
	}
}

// buryLocked takes sess out of the maps and leaves it for unlock to close.
func (s *Service) buryLocked(sess *session) {
	s.detachLocked(sess)
	s.dead = append(s.dead, sess)
}

// unlock releases mu, then closes what the locked section buried. Nobody waits
// on these closes, so a failure is logged rather than returned.
func (s *Service) unlock() {
	dead := s.dead
	s.dead = nil
	s.mu.Unlock()
	for _, sess := range dead {
		if err := sess.destroy(); err != nil {
			slog.Warn("close a session browser", "owner", sess.owner, "err", err)
		}
		s.emitState(sess, false)
	}
}

func (s *session) destroy() error {
	return errors.Join(s.page.Close(), os.RemoveAll(s.dir))
}

func (s *session) alive() bool {
	return s != nil && s.page != nil && s.page.Alive()
}

func (s *session) handle() Handle {
	return Handle{ID: s.id, URL: s.url, Title: s.title, Owner: s.owner, Headed: s.headed}
}

func (s *Service) startReaper() {
	go func() {
		tick := time.NewTicker(reapEvery)
		defer tick.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-tick.C:
				s.Reap()
				s.restUnseen()
			}
		}
	}()
}

// Reap asks the window, once each, whether to close the browsers no window
// or pane shows that have sat idle past the idle window. Close or Keep answers.
func (s *Service) Reap() {
	s.mu.Lock()
	cutoff := s.now().Add(-s.idle)
	var asked []*session
	for _, sess := range s.byID {
		if !sess.headed && !sess.watching && !sess.asked && sess.lastUsed.Before(cutoff) {
			sess.asked = true
			asked = append(asked, sess)
		}
	}
	s.mu.Unlock()
	for _, sess := range asked {
		s.emitState(sess, true)
	}
}

func runPage(fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), pageWait)
	defer cancel()
	return fn(ctx)
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
