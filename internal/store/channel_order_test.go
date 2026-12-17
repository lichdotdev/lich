package store

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func memberIDs(t *testing.T, svc *Service) []string {
	t.Helper()
	chans, err := svc.Channels()
	if err != nil || len(chans) != 1 {
		t.Fatalf("channels = %+v %v", chans, err)
	}
	var ids []string
	for _, m := range chans[0].Members {
		ids = append(ids, m.SessionID)
	}
	if chans[0].First != ids[0] {
		t.Fatalf("First = %q, want the first member %q", chans[0].First, ids[0])
	}
	return ids
}

// A channel's members come back in the order saved, whatever their labels,
// and First is the first of them.
func TestChannelKeepsItsMemberOrder(t *testing.T) {
	svc := linkTestStore(t)
	for _, order := range [][]string{{"s1", "keep"}, {"keep", "s1"}} {
		if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", Members: order}); err != nil {
			t.Fatal(err)
		}
		if got := memberIDs(t, svc); !slices.Equal(got, order) {
			t.Fatalf("members %v, want %v", got, order)
		}
	}
}

// A reorder sets the order alone: a rename saved after the caller read the
// channel stays.
func TestReorderChannelKeepsTheName(t *testing.T) {
	svc := linkTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "ship", Topic: "go", Members: []string{"s1", "keep"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReorderChannel("c1", []string{"keep", "s1"}); err != nil {
		t.Fatal(err)
	}
	if got := memberIDs(t, svc); !slices.Equal(got, []string{"keep", "s1"}) {
		t.Fatalf("members %v, want the new order", got)
	}
	chans, err := svc.Channels()
	if err != nil || chans[0].Name != "ship" || chans[0].Topic != "go" {
		t.Fatalf("channel %+v (%v), want its name and topic kept", chans, err)
	}
}

// The order step keeps every channel as the previous version showed it:
// First first, then the rest by label.
func TestOpenOrdersChannelMembersFirstThenByLabel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
DROP TABLE usage_daily; DROP TABLE usage_fork_pending; DROP TABLE usage_owed; ALTER TABLE session_costs DROP COLUMN input_tokens; ALTER TABLE session_costs DROP COLUMN output_tokens; ALTER TABLE session_costs DROP COLUMN cache_read_tokens; ALTER TABLE session_costs DROP COLUMN cache_write_tokens; ALTER TABLE session_costs DROP COLUMN priced; ALTER TABLE session_costs DROP COLUMN tokens_untracked;
ALTER TABLE sessions DROP COLUMN lean;
ALTER TABLE channel_members DROP COLUMN position;
ALTER TABLE channels ADD COLUMN first_member TEXT NOT NULL DEFAULT '';
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label) VALUES ('a', 'p1', 'zed'), ('b', 'p1', 'ada'), ('c', 'p1', 'linus');
INSERT INTO channels (id, project_id, name, first_member) VALUES ('c1', 'p1', 'launch', 'a');
INSERT INTO channel_members (channel_id, session_id) VALUES ('c1', 'c'), ('c1', 'a'), ('c1', 'b');
INSERT INTO bots (session_id, role, daily_limit) VALUES ('a', 'Lead', 48), ('b', 'Builder', 48), ('c', 'Scout', 48);
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, orderChannelMembers)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	if got, want := memberIDs(t, svc), []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Fatalf("members %v, want %v", got, want)
	}
}

// A channel saved before its members had to be bots keeps its bots and its
// thread: the others leave, and the seat one held is parked with it.
func TestOpenTakesTheMembersThatAreNoBotsOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label) VALUES ('plain', 'p1', 'Fix login'), ('ada', 'p1', 'ada'),
    ('plain-seat', 'p1', 'Fix login #launch'), ('ada-seat', 'p1', 'ada #launch');
UPDATE projects SET active_session_id = 'plain-seat';
INSERT INTO bots (session_id, role, daily_limit) VALUES ('ada', 'Lead', 48);
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
INSERT INTO channel_members (channel_id, session_id, seat, position) VALUES ('c1', 'plain', 'plain-seat', 0), ('c1', 'ada', 'ada-seat', 1);
INSERT INTO channel_messages (channel_id, author, author_label, at, kind, text) VALUES ('c1', 'plain', 'Fix login', 1, 'post', 'hi');
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, dropMembersNoBot)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	if got := memberIDs(t, svc); !slices.Equal(got, []string{"ada"}) {
		t.Fatalf("members %v, want the bot alone", got)
	}
	if msgs, err := svc.Messages("c1", 0, 10); err != nil || len(msgs) != 1 {
		t.Fatalf("thread %+v (%v), want what was said kept", msgs, err)
	}
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatal(err)
	}
	var open []string
	for _, s := range projects[0].Sessions {
		open = append(open, s.ID)
	}
	slices.Sort(open)
	if !slices.Equal(open, []string{"ada", "ada-seat", "plain"}) {
		t.Fatalf("open sessions %v, want the seat of the member that left parked", open)
	}
	if got := projects[0].ActiveSessionID; got != "plain" {
		t.Fatalf("the project shows %q, want the member whose seat was on screen", got)
	}
}

// versionBefore is the schema version a database stands at just before step
// runs, wherever later steps put it in the list.
func versionBefore(t *testing.T, step func(*sql.Tx) error) int {
	t.Helper()
	at := slices.IndexFunc(migrations, func(m func(*sql.Tx) error) bool {
		return reflect.ValueOf(m).Pointer() == reflect.ValueOf(step).Pointer()
	})
	if at < 0 {
		t.Fatal("the step is not among the migrations")
	}
	return at
}

// A project showing the seat of a member whose own chat is closed moves to a
// session with a card, never a bot's seat or a routine's session.
func TestOpenMovesOffAParkedSeatToASessionWithACard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label, is_open, lean, position) VALUES ('plain', 'p1', 'Fix login', 0, 0, 0),
    ('ada-seat', 'p1', 'ada #launch', 1, 1, 1), ('ada', 'p1', 'ada', 1, 0, 2), ('plain-seat', 'p1', 'Fix login #launch', 1, 1, 3);
UPDATE projects SET active_session_id = 'plain-seat';
INSERT INTO bots (session_id, role, daily_limit) VALUES ('ada', 'Lead', 48);
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
INSERT INTO channel_members (channel_id, session_id, seat, position) VALUES ('c1', 'plain', 'plain-seat', 0), ('c1', 'ada', 'ada-seat', 1);
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, dropMembersNoBot)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	projects, err := svc.LoadState(t.Context(), api.None{})
	if err != nil {
		t.Fatal(err)
	}
	if got := projects[0].ActiveSessionID; got != "ada" {
		t.Fatalf("the project shows %q, want ada, the first session with a card", got)
	}
}
