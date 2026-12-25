package bots

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/botenv"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/spawn"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/terminal"
)

// fakes stand in for the relay, the terminal and the window: the boundary a
// bot reaches a session and the person through.
type fakes struct {
	// channels and message are the last payloads of their events.
	channels     []api.Channel
	message      api.ChannelMessage
	mu           sync.Mutex
	delivered    map[string][]string
	files        map[string][]api.DropAttachment
	busy         map[string]bool
	down         map[string]bool
	stoppedTurns map[string]bool
	final        map[string]string
	dirs         map[string]string
	edits        map[string][]api.ChatToolCall
	// faults is how each session's last turn failed; unsettled is how many
	// more reads find a session's turn end not on record yet, and early what
	// those reads know of it.
	early     map[string]terminal.TurnFault
	faults    map[string]terminal.TurnFault
	unsettled map[string]int
	events    []string
	// botsMoved is every bot announced in another session.
	botsMoved []api.BotMoved
	// botEnvs is every BotEnvEvent.
	botEnvs  []api.BotEnv
	notified []string
	attached bool
	failSend bool
	// failFiles refuses a delivery that carries files, as a chat refuses a
	// file it cannot read.
	failFiles bool
	stopped   []string
	// failForget refuses to forget a conversation.
	failForget bool
	// moved is every Continue in asked, as "session>profile".
	moved []string
	// failMove refuses Continue in for these sessions with its error.
	failMove map[string]error
	// working is the sessions whose hooks report a turn running.
	working map[string]bool
	// owes is the sessions holding an errand their asker waits on.
	owes map[string]bool
	// awaits is the sessions with an errand they sent still out.
	awaits map[string]bool
	// tokens is each session's context; a session missing from it reads as
	// one whose provider records none.
	tokens map[string]int
	// releases is the lich-plugin release each session's hooks named.
	releases map[string]string
	// given is what of its bot's variables each running session has.
	given map[string]terminal.EnvSum
	db    *store.Service
}

func (f *fakes) Deliver(id, text string, files []api.DropAttachment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failSend || f.failFiles && len(files) > 0 {
		return os.ErrDeadlineExceeded
	}
	f.delivered[id] = append(f.delivered[id], text)
	f.files[id] = append(f.files[id], files...)
	return nil
}

func (f *fakes) Deliverable(id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.busy[id], nil
}

func (f *fakes) Working(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.working[id]
}

func (f *fakes) Owes(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owes[id]
}

func (f *fakes) Awaits(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.awaits[id]
}

func (f *fakes) Lang() prompt.Lang { return prompt.English }

func (f *fakes) Reachable(_ context.Context, o api.SessionIDOptions) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.down[o.ID], nil
}

func (f *fakes) FinalMessage(id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.final[id], true
}

func (f *fakes) TurnEdits(id string) (string, []api.ChatToolCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dirs[id], f.edits[id]
}

func (f *fakes) TurnWasStopped(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stoppedTurns[id]
}

func (f *fakes) TurnFault(id string) (terminal.TurnFault, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unsettled[id] > 0 {
		f.unsettled[id]--
		return f.early[id], false
	}
	return f.faults[id], true
}

func (f *fakes) Emit(name string, data any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if moved, ok := data.(api.BotMoved); ok {
		f.botsMoved = append(f.botsMoved, moved)
	}
	if env, ok := data.(api.BotEnv); ok {
		f.botEnvs = append(f.botEnvs, env)
	}
	if chans, ok := data.([]api.Channel); ok {
		f.channels = chans
	}
	if m, ok := data.(api.ChannelMessage); ok {
		f.message = m
	}
	f.events = append(f.events, name)
}

func (f *fakes) Attached() bool { return f.attached }

func (f *fakes) ForgetConversation(id string) error {
	f.mu.Lock()
	fail := f.failForget
	f.mu.Unlock()
	if fail {
		return os.ErrPermission
	}
	return f.db.SetProviderSession(id, "")
}

func (f *fakes) ContextTokens(id string) (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.tokens[id]
	return n, ok
}

func (f *fakes) ContinueIn(_ context.Context, o api.ContinueInOptions) (api.None, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failMove[o.ID]; err != nil {
		return api.None{}, err
	}
	f.moved = append(f.moved, o.ID+">"+o.Profile)
	return api.None{}, f.db.SetSessionProfile(o.ID, o.Profile)
}

func (f *fakes) PluginRelease(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.releases[id]
}

func (f *fakes) BotEnvGiven(id string) (terminal.EnvSum, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sum, ok := f.given[id]
	return sum, ok
}

func (f *fakes) CloseBy(id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, id)
	f.down[id] = true
	return nil
}

// seats stands in for spawn: a seat is a real session row, so the store
// sees it as the bot's handoff successor would be.
type seats struct {
	t         *testing.T
	db        *store.Service
	mu        sync.Mutex
	n         int
	opened    []string
	restarted []string
	// resumed is the conversation each restart found on its seat's row,
	// the one spawn.Restart resumes ("" starts it empty).
	resumed []string
	closed  []string
	// opening runs before a channel seat's opening answers.
	opening func()
	on      []spawn.SeatOptions
	born    []spawn.SeatOptions
	// retuned is every Retune asked, as "session>model/effort"; failRetune
	// refuses it for these sessions with its error.
	retuned    []string
	failRetune map[string]error
	f          *fakes
}

// Retune records what the chat took, as the chat service does.
func (sp *seats) Retune(_ context.Context, id, model, effort string) error {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if err := sp.failRetune[id]; err != nil {
		return err
	}
	sp.retuned = append(sp.retuned, id+">"+model+"/"+effort)
	return errors.Join(sp.db.SetSessionModel(id, model), sp.db.SetSessionEffort(id, effort))
}

func (sp *seats) refuseRetune(id string, err error) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	sp.failRetune[id] = err
}

func (sp *seats) OpenSeat(ctx context.Context, member, label string) (api.OpenedSession, error) {
	sp.mu.Lock()
	sp.n++
	n := sp.n
	id := member + "-seat-" + strconv.Itoa(n)
	sp.opened = append(sp.opened, id)
	sp.mu.Unlock()
	if err := sp.add(ctx, member, id, label, "claude", 100+n); err != nil {
		return api.OpenedSession{}, err
	}
	if sp.opening != nil {
		sp.opening()
	}
	return api.OpenedSession{ID: id}, sp.db.SetSessionLean(id)
}

// add inserts a seat the way spawn opens one: from its member, sharing the
// member's files key (spawn.OpenSeatOn, handoff and sharesFiles). It is left
// being opened: what a test reads of a seat of its own making is what its first
// start would get. OpenSeatOn ends that, as spawn does.
func (sp *seats) add(ctx context.Context, member, id, label, kind string, seq int) error {
	_, err := sp.db.AddSessionFrom(ctx, api.AddSessionFromOptions{ProjectID: "p1", SessionID: id, Label: label, Kind: kind, NextSeq: seq, OriginID: member})
	sp.db.OpenSeatFor(id, member)
	return errors.Join(err, sp.db.SetSessionFilesKey(id, sp.db.SessionFilesKey(member)))
}

func (sp *seats) OpenSeatOn(ctx context.Context, o spawn.SeatOptions) (api.OpenedSession, error) {
	sp.mu.Lock()
	sp.n++
	n := sp.n
	id := o.Member + "-on-" + strconv.Itoa(n)
	sp.on = append(sp.on, o)
	sp.mu.Unlock()
	kind := cmp.Or(o.Kind, sp.db.SessionKind(o.Member))
	model, effort := o.Model, o.Effort
	if kind == sp.db.SessionKind(o.Member) {
		model, effort = cmp.Or(model, sp.db.SessionModel(o.Member)), cmp.Or(effort, sp.db.SessionEffort(o.Member))
	}
	if err := sp.add(ctx, o.Member, id, o.Label, kind, 100+n); err != nil {
		return api.OpenedSession{}, err
	}
	defer sp.db.OpenSeatFor(id, o.Member)()
	return api.OpenedSession{ID: id, Label: o.Label, Kind: kind}, errors.Join(sp.db.SetSessionModel(id, model), sp.db.SetSessionEffort(id, effort), sp.db.SetSessionProfile(id, o.Profile))
}

func (sp *seats) OpenLeanSeat(ctx context.Context, o spawn.SeatOptions) (api.OpenedSession, error) {
	opened, err := sp.OpenSeatOn(ctx, o)
	return opened, errors.Join(err, sp.db.SetSessionLean(opened.ID))
}

func (sp *seats) OpenBot(ctx context.Context, o spawn.SeatOptions) (api.OpenedSession, error) {
	sp.mu.Lock()
	sp.n++
	id := "bot-" + strconv.Itoa(sp.n)
	sp.born = append(sp.born, o)
	sp.mu.Unlock()
	kind := cmp.Or(o.Kind, sp.db.SessionKind(o.Member))
	if _, err := sp.db.AddSession(ctx, api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: o.Label, Kind: kind, NextSeq: 100 + sp.n}); err != nil {
		return api.OpenedSession{}, err
	}
	return api.OpenedSession{ID: id, Label: o.Label, Kind: kind}, nil
}

func (sp *seats) Restart(_ context.Context, id string) error {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	sp.restarted = append(sp.restarted, id)
	conv, err := sp.db.ProviderSession(id)
	if err != nil {
		return err
	}
	sp.resumed = append(sp.resumed, conv)
	sp.f.set(&sp.f.down, id, false)
	return nil
}

func (sp *seats) Close(_ context.Context, o api.CloseSessionOptions) (api.ClosedSession, error) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	sp.closed = append(sp.closed, o.Target)
	return api.ClosedSession{ID: o.Target}, nil
}

func (sp *seats) list(of func(*seats) []string) []string {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return append([]string(nil), of(sp)...)
}

func (f *fakes) set(m *map[string]bool, id string, v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	(*m)[id] = v
}

func (f *fakes) sent(id string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.delivered[id]...)
}

type rig struct {
	*Service
	f   *fakes
	sp  *seats
	db  *store.Service
	now time.Time
	// spendings numbers what spend files (spend_test.go).
	spendings int
}

func newRig(t *testing.T, sessions ...string) *rig {
	t.Helper()
	return newRigOf(t, "claude", sessions...)
}

// newRigOf is newRig with sessions of provider kind.
func newRigOf(t *testing.T, kind string, sessions ...string) *rig {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	t.Setenv("HOME", root)
	if dir, err := os.UserConfigDir(); err != nil || !strings.HasPrefix(dir, root) {
		t.Fatalf("config dir %q is outside the test's temp dir %q (%v)", dir, root, err)
	}
	db, err := store.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: root}); err != nil {
		t.Fatal(err)
	}
	for i, id := range sessions {
		if _, err := db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: kind, NextSeq: i + 2}); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakes{delivered: map[string][]string{}, files: map[string][]api.DropAttachment{}, busy: map[string]bool{}, down: map[string]bool{}, final: map[string]string{}, stoppedTurns: map[string]bool{}, early: map[string]terminal.TurnFault{}, faults: map[string]terminal.TurnFault{}, unsettled: map[string]int{}, tokens: map[string]int{}, owes: map[string]bool{}, awaits: map[string]bool{}, failMove: map[string]error{}, working: map[string]bool{}, releases: map[string]string{}, given: map[string]terminal.EnvSum{}, attached: true, db: db, dirs: map[string]string{}, edits: map[string][]api.ChatToolCall{}}
	r := &rig{f: f, db: db, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)}
	r.Service = New(db, f, f, f, func(summary, detail string) {
		f.mu.Lock()
		f.notified = append(f.notified, summary+": "+detail)
		f.mu.Unlock()
	}, filepath.Join(root, "bots"), func(id string) string { return filepath.Join(root, "files", id) }, botenv.New(root))
	r.Service.now = func() time.Time { return r.now }
	// Every fresh wake still goes through the debounce, with no wait.
	r.Service.after = func(time.Duration) <-chan time.Time {
		ch := make(chan time.Time, 1)
		ch <- time.Time{}
		return ch
	}
	r.sp = &seats{t: t, db: db, f: f, failRetune: map[string]error{}}
	r.SetSpawner(r.sp)
	db.SetBotMoved(r.Moved)
	// A wake's delivery outlives the test that only waited for one member's:
	// it still writes the store and the copies (attachTo waits again for its
	// own folder, removed before this runs).
	t.Cleanup(r.delivering.Wait)
	return r
}

// newChannelRig is newRig with every session a bot, as a channel's members are.
func newChannelRig(t *testing.T, sessions ...string) *rig {
	t.Helper()
	return newChannelRigOf(t, "claude", sessions...)
}

func newChannelRigOf(t *testing.T, kind string, sessions ...string) *rig {
	t.Helper()
	r := newRigOf(t, kind, sessions...)
	for _, id := range sessions {
		r.bot(t, id)
	}
	return r
}

func (r *rig) bot(t *testing.T, id string) {
	t.Helper()
	before := len(r.f.sent(id))
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: id, Role: "Team lead"}); err != nil {
		t.Fatal(err)
	}
	// The bot notice is delivered off the call that made the bot; a session
	// that cannot be reached gets none.
	if ok, _ := r.f.Reachable(t.Context(), api.SessionIDOptions{ID: id}); ok {
		eventually(t, id+" told it is a bot", func() bool { return len(r.f.sent(id)) > before })
	}
}

func (r *rig) routine(t *testing.T, sessionID string, rt api.Routine) api.Routine {
	t.Helper()
	rt.SessionID = sessionID
	if rt.Name == "" {
		rt.Name = "heartbeat"
	}
	if rt.Prompt == "" {
		rt.Prompt = "look around"
	}
	saved, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func (r *rig) advance(d time.Duration) {
	r.now = r.now.Add(d)
	r.tick()
}

func (r *rig) runs(t *testing.T, id string) []api.RoutineRun {
	t.Helper()
	runs, err := r.Runs(t.Context(), api.BotRunsOptions{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

// turn plays a turn's state reports, ending on final.
func (r *rig) turn(id, final string, end string) {
	r.f.mu.Lock()
	r.f.final[id] = final
	r.f.mu.Unlock()
	r.Observe(id, stateBusy)
	r.Observe(id, end)
}

// eventuallyLimit is far past any wake's delivery: a loaded Windows machine,
// slow to create a seat's notes folder, has taken 3.5 seconds over one.
const eventuallyLimit = 10 * time.Second

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(eventuallyLimit); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never: %s", what)
}
