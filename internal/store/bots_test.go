package store

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func botTestStore(t *testing.T) *Service {
	t.Helper()
	svc := linkTestStore(t)
	if _, err := svc.SetBotRole("s1", "Team lead", 48); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestBotRoleSetRenameAndDrop(t *testing.T) {
	svc := botTestStore(t)
	if was, err := svc.SetBotRole("s1", "Builder", 10); err != nil || !was {
		t.Fatalf("rename = %v, %v; want it was a bot already", was, err)
	}
	b, ok, err := svc.Bot("s1")
	if err != nil || !ok || b.Role != "Builder" || b.DailyLimit != 48 {
		t.Fatalf("bot = %+v %v %v, want Builder keeping its limit", b, ok, err)
	}
	if err := svc.SaveRoutine(StoredRoutine{ID: "r1", SessionID: "s1", Name: "hb", Every: 30, Prompt: "x", Anchor: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBotRole("s1", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := svc.Bot("s1"); ok {
		t.Fatal("bot still there after its role was dropped")
	}
	if _, ok, _ := svc.Routine("r1"); ok {
		t.Fatal("routine outlived its bot")
	}
}

func TestRoutineRoundTripKeepsGridOnEdit(t *testing.T) {
	svc := botTestStore(t)
	r := StoredRoutine{ID: "r1", SessionID: "s1", Name: "standup", Clock: "09:00",
		Days: []int{1, 2, 3, 4, 5}, ActiveFrom: "09:00", ActiveTo: "18:00", Prompt: "p", Check: "true", By: api.ScheduledByAgent, Anchor: 100, LastDue: 200}
	if err := svc.SaveRoutine(r); err != nil {
		t.Fatal(err)
	}
	r.Name, r.Anchor, r.LastDue = "renamed", 999, 999
	if err := svc.SaveRoutine(r); err != nil {
		t.Fatal(err)
	}
	got, ok, err := svc.Routine("r1")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if got.Name != "renamed" || got.Anchor != 100 || got.LastDue != 200 || !slices.Equal(got.Days, []int{1, 2, 3, 4, 5}) || got.By != api.ScheduledByAgent {
		t.Fatalf("routine = %+v, want the edit with the old grid and days", got)
	}
}

// An event routine keeps what it saw across an edit of its filters, and
// forgets it when its event changes: what the old event saw says nothing of
// the new one.
func TestEventRoutineKeepsWhatItSaw(t *testing.T) {
	svc := botTestStore(t)
	r := StoredRoutine{ID: "r1", SessionID: "s1", Name: "prs", Every: 2, Prompt: "p",
		Event: api.EventPROpened, Filter: api.RoutineFilter{Base: "main", Label: "bug", Drafts: true, Writers: true, Failed: true}, Anchor: 1}
	if err := svc.SaveRoutine(r); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := svc.Routine("r1"); got.Looked || got.Filter != r.Filter || got.Event != api.EventPROpened {
		t.Fatalf("new routine = %+v, want its event and filter, never looked", got)
	}
	if err := svc.SetRoutineSeen("r1", nil); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := svc.Routine("r1"); !got.Looked || len(got.Seen) != 0 {
		t.Fatalf("after an empty look = %+v, want looked with nothing seen", got)
	}
	if err := svc.SetRoutineSeen("r1", []string{"7"}); err != nil {
		t.Fatal(err)
	}
	r.Filter.Label, r.Filter.Writers, r.Filter.Failed = "", false, false
	if err := svc.SaveRoutine(r); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := svc.Routine("r1"); !slices.Equal(got.Seen, []string{"7"}) || got.Filter != r.Filter {
		t.Fatalf("after a filter edit = %+v, want the seen keys kept", got)
	}
	r.Event = api.EventIssueOpened
	if err := svc.SaveRoutine(r); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := svc.Routine("r1"); got.Looked {
		t.Fatalf("after an event change = %+v, want it to look afresh", got)
	}
}

func TestRunsCountPruneAndPause(t *testing.T) {
	svc := botTestStore(t)
	for i, outcome := range []string{api.RunQuiet, api.RunSkipped, api.RunReported} {
		if _, err := svc.StartRun(api.RoutineRun{RoutineID: "r", RoutineName: "n", SessionID: "s1", Started: int64(100 + i), Outcome: outcome}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := svc.RunsSince("s1", 0); n != 2 {
		t.Fatalf("runs since 0 = %d, want 2 (a skip spends nothing)", n)
	}
	if err := svc.PruneRuns("s1", 0, 1); err != nil {
		t.Fatal(err)
	}
	if runs, _ := svc.Runs("s1", 10); len(runs) != 1 || runs[0].Outcome != api.RunReported {
		t.Fatalf("after prune = %+v, want the newest only", runs)
	}
	if err := svc.SetBotFailures("s1", 5); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBotPause("s1", 1<<40, api.PausedFailures); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBotPause("s1", 0, ""); err != nil {
		t.Fatal(err)
	}
	if b, _, _ := svc.Bot("s1"); b.PausedUntil != 0 || b.Failures != 0 {
		t.Fatalf("resumed bot = %+v, want running with its failures forgotten", b)
	}
}

func TestStopOpenRunsLeavesTheEndedOnes(t *testing.T) {
	svc := botTestStore(t)
	for i, r := range []api.RoutineRun{
		{Started: 100, Ended: 160, Outcome: api.RunFailed, Summary: "gh: not logged in"},
		{Started: 200, Outcome: api.RunRunning},
	} {
		r.RoutineID, r.SessionID = "r", "s1"
		if _, err := svc.StartRun(r); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if err := svc.StopOpenRuns(); err != nil {
		t.Fatal(err)
	}
	runs, _ := svc.Runs("s1", 10)
	if len(runs) != 2 || runs[0].Outcome != api.RunStopped || runs[0].Ended != 200 {
		t.Fatalf("runs = %+v, want the open one stopped", runs)
	}
	if runs[1].Outcome != api.RunFailed || runs[1].Ended != 160 || runs[1].Summary != "gh: not logged in" {
		t.Errorf("ended run = %+v, want it untouched", runs[1])
	}
}

// A resume re-keys the session; the bot, its routines, its runs and its
// channel seat go with it.
func TestBotRowsFollowResume(t *testing.T) {
	svc := botTestStore(t)
	if err := svc.SaveRoutine(StoredRoutine{ID: "r1", SessionID: "s1", Name: "hb", Every: 30, Prompt: "x", Anchor: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartRun(api.RoutineRun{RoutineID: "r1", SessionID: "s1", Started: 5, Outcome: api.RunQuiet}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", First: "s1", Members: []string{"s1", "keep"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSeat("c1", "keep", "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1", ActiveID: "keep"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "s1", NewSessionID: "fresh"}); err != nil {
		t.Fatal(err)
	}
	if b, ok, _ := svc.Bot("fresh"); !ok || b.Role != "Team lead" {
		t.Fatalf("bot after resume = %+v %v", b, ok)
	}
	if r, _, _ := svc.Routine("r1"); r.SessionID != "fresh" {
		t.Fatalf("routine session after resume = %q", r.SessionID)
	}
	if runs, _ := svc.Runs("fresh", 5); len(runs) != 1 {
		t.Fatalf("runs after resume = %+v", runs)
	}
	chans, err := svc.Channels()
	if err != nil || len(chans) != 1 || chans[0].First != "fresh" {
		t.Fatalf("channels after resume = %+v %v", chans, err)
	}
	if !slices.ContainsFunc(chans[0].Members, func(m api.ChannelMember) bool { return m.SessionID == "fresh" }) {
		t.Fatalf("members after resume = %+v", chans[0].Members)
	}
	if channel, member, ok, err := svc.SeatOf("fresh"); err != nil || !ok || channel != "c1" || member != "keep" {
		t.Fatalf("seat after resume = %q %q %v %v, want keep's seat in c1", channel, member, ok, err)
	}
	if seats, _ := svc.Seats("keep"); len(seats) != 1 || seats[0] != "fresh" {
		t.Fatalf("keep's seats = %v", seats)
	}
	if _, _, ok, _ := svc.SeatOf("nobody"); ok {
		t.Fatal("a session that is no seat read as one")
	}
}

func TestChannelThreadAndReads(t *testing.T) {
	svc := botTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", Members: []string{"s1", "keep"}}); err != nil {
		t.Fatal(err)
	}
	post := func(author, text string) {
		t.Helper()
		if _, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", Author: author, AuthorLabel: author, At: 1, Kind: api.MessagePost, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	post("", "hello team")
	post("s1", "on it")
	chans, _ := svc.Channels()
	if chans[0].Unread != 1 {
		t.Fatalf("person unread = %d, want 1 (their own line is read)", chans[0].Unread)
	}
	for _, m := range chans[0].Members {
		want := map[string]int{"s1": 1, "keep": 2}[m.SessionID]
		if m.Unread != want {
			t.Fatalf("member %s unread = %d, want %d", m.SessionID, m.Unread, want)
		}
	}
	if peek, _ := svc.Unread("c1", "keep", 1); len(peek) != 1 || peek[0].Text != "on it" {
		t.Fatalf("unread = %+v, want the newest one, left unread", peek)
	}
	got, err := svc.TakeUnread("c1", "keep", 1)
	if err != nil || len(got) != 1 || got[0].Text != "hello team" {
		t.Fatalf("take unread = %+v %v, want the oldest one", got, err)
	}
	if next, _ := svc.TakeUnread("c1", "keep", 10); len(next) != 1 || next[0].Text != "on it" {
		t.Fatalf("second take = %+v, want the one the first left", next)
	}
	if again, _ := svc.TakeUnread("c1", "keep", 10); len(again) != 0 {
		t.Fatalf("third take = %+v, want nothing left", again)
	}
	if err := svc.MarkRead("c1", "keep", 1); err != nil {
		t.Fatal(err)
	}
	if again, _ := svc.Unread("c1", "keep", 10); len(again) != 0 {
		t.Fatalf("a mark behind the read moved it back: %+v unread", again)
	}
	page, _ := svc.Messages("c1", 0, 10)
	if len(page) != 2 || page[0].Text != "hello team" {
		t.Fatalf("page = %+v, want oldest first", page)
	}
	if err := svc.MarkPersonRead("c1", page[len(page)-1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	chans, _ = svc.Channels()
	if chans[0].Unread != 0 || len(chans[0].Members) != 1 {
		t.Fatalf("after read and member drop = %+v", chans[0])
	}
}

func TestBotRole(t *testing.T) {
	svc := botTestStore(t)
	if svc.BotRole("s1") != "Team lead" || svc.BotRole("keep") != "" {
		t.Fatal("bot roles")
	}
}

func TestBotMCPRoundTripAndResume(t *testing.T) {
	svc := botTestStore(t)
	if names, err := svc.BotMCP("s1"); err != nil || names != nil {
		t.Fatalf("new bot mcp = %v %v, want none", names, err)
	}
	if err := svc.SetBotMCP("s1", []string{"gockup", "figma"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1", ActiveID: "keep"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "s1", NewSessionID: "fresh"}); err != nil {
		t.Fatal(err)
	}
	if names, err := svc.BotMCP("fresh"); err != nil || !slices.Equal(names, []string{"gockup", "figma"}) {
		t.Fatalf("bot mcp after resume = %v %v", names, err)
	}
	if names, err := svc.BotMCP("nobody"); err != nil || names != nil {
		t.Fatalf("no bot's mcp = %v %v", names, err)
	}
}

// A channel message keeps its files, and a channel exists until deleted,
// which keeps a cleanup off its files.
func TestChannelFiles(t *testing.T) {
	svc := botTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", Kind: api.MessagePost, Files: []string{"/d/channel-c1/a.png"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", Kind: api.MessagePost, Text: "plain"}); err != nil {
		t.Fatal(err)
	}
	page, _ := svc.Messages("c1", 0, 10)
	if len(page) != 2 || len(page[0].Files) != 1 || page[0].Files[0] != "/d/channel-c1/a.png" || page[1].Files != nil {
		t.Fatalf("page = %+v, want the files on the first message alone", page)
	}
	if !svc.ChannelExists("c1") || svc.ChannelExists("c2") {
		t.Error("ChannelExists does not tell c1 from a channel never made")
	}
	if err := svc.DeleteChannel("c1"); err != nil {
		t.Fatal(err)
	}
	if svc.ChannelExists("c1") {
		t.Error("a deleted channel still exists")
	}
}

// The routines of an older lich stay on, and one switched on again owes nothing
// from while it was off.
func TestAnOlderRoutineIsOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
ALTER TABLE routines DROP COLUMN off;
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, kind) VALUES ('atlas', 'p1', 'atlas', 'claude');
INSERT INTO bots (session_id, role, daily_limit) VALUES ('atlas', 'Lead', 7);
INSERT INTO routines (id, session_id, name, every_min, prompt, anchor, last_due, seen) VALUES ('r1', 'atlas', 'Heartbeat', 30, 'look', 5, 9, '["a"]');
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addRoutineOff)))
	if svc, err = open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	r, ok, err := svc.Routine("r1")
	if err != nil || !ok || r.Off || r.Name != "Heartbeat" || r.LastDue != 9 || !r.Looked {
		t.Fatalf("routine = %+v %v %v, want it on and as it was", r, ok, err)
	}
	for _, on := range []bool{false, true} {
		if err := svc.SwitchRoutine("r1", on, 50); err != nil {
			t.Fatal(err)
		}
		r, _, err := svc.Routine("r1")
		if err != nil || r.Off == on {
			t.Errorf("switched %v: %+v %v", on, r, err)
		}
		if on && (r.LastDue != 50 || r.Looked) {
			t.Errorf("on again: due %d, looked %v, want it to start from now", r.LastDue, r.Looked)
		}
		if !on && (r.LastDue != 9 || !r.Looked) {
			t.Errorf("off: due %d, looked %v, want nothing else to change", r.LastDue, r.Looked)
		}
	}
}

// A routine saved before a filter could say who wakes it keeps waking on what it
// did, and on what it had seen.
func TestAnOlderEventRoutineWakesForEveryone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
ALTER TABLE routines DROP COLUMN filter_writers; ALTER TABLE routines DROP COLUMN filter_failed;
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, kind) VALUES ('atlas', 'p1', 'atlas', 'claude');
INSERT INTO bots (session_id, role, daily_limit) VALUES ('atlas', 'Lead', 7);
INSERT INTO routines (id, session_id, name, every_min, event, filter_base, prompt, anchor, seen) VALUES ('r1', 'atlas', 'CI', 2, 'run_finished', 'main', 'look', 5, '["a"]');
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addRoutineWho)))
	if svc, err = open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	r, ok, err := svc.Routine("r1")
	if err != nil || !ok || r.Filter != (api.RoutineFilter{Base: "main"}) || !slices.Equal(r.Seen, []string{"a"}) {
		t.Fatalf("routine = %+v %v %v, want its filter as it was", r, ok, err)
	}
}

// Hours stopped bounding a clock time: a routine they kept from ever running
// starts from the update, owing nothing, and no other is touched.
func TestAClockRoutineItsHoursKeptOutStartsFromTheUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	kept := map[string]bool{"before": false, "opening": true, "inside": true, "closing": false, "after": false, "free": true, "every": true, "event": true}
	seedDB(t, path, `
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, kind) VALUES ('atlas', 'p1', 'atlas', 'claude');
INSERT INTO bots (session_id, role, daily_limit) VALUES ('atlas', 'Lead', 7);
INSERT INTO routines (id, session_id, name, every_min, clock, active_from, active_to, event, prompt, anchor, last_due) VALUES
('before', 'atlas', 'r', 0, '08:59', '09:00', '18:00', '', 'look', 5, 9),
('opening', 'atlas', 'r', 0, '09:00', '09:00', '18:00', '', 'look', 5, 9),
('inside', 'atlas', 'r', 0, '12:00', '09:00', '18:00', '', 'look', 5, 9),
('closing', 'atlas', 'r', 0, '18:00', '09:00', '18:00', '', 'look', 5, 9),
('after', 'atlas', 'r', 0, '20:00', '09:00', '18:00', '', 'look', 5, 9),
('free', 'atlas', 'r', 0, '20:00', '', '', '', 'look', 5, 9),
('every', 'atlas', 'r', 30, '', '09:00', '18:00', '', 'look', 5, 9),
('event', 'atlas', 'r', 2, '', '', '', 'pr_opened', 'look', 5, 9);
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, ownNoClockRuns)))
	updated := time.Now().Unix()
	if svc, err = open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	for id, same := range kept {
		r, ok, err := svc.Routine(id)
		if err != nil || !ok || r.Anchor != 5 || (r.LastDue == 9) != same || !same && r.LastDue < updated {
			t.Errorf("%s: due %d %v %v, want it kept %v", id, r.LastDue, ok, err, same)
		}
	}
}
