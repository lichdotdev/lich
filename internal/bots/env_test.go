package bots

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/terminal"
)

const (
	fakeValue = "fake-value-3f9a"
	fakeEntry = "API_TOKEN=" + fakeValue
)

func (r *rig) giveToken(t *testing.T, bot string) {
	t.Helper()
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: bot, Name: "API_TOKEN", Description: "the staging API", Value: fakeValue}); err != nil {
		t.Fatal(err)
	}
}

// envFile is the file the variables are in, "" once it is gone.
func (r *rig) envFile(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(r.root), "bot-env.json"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(raw)
}

// The bot, its seats and its routines' sessions get the values; what they open,
// what the person forks and every other session do not.
func TestEnvOfReachesTheBotAndNothingItOpens(t *testing.T) {
	r := newRig(t, "ada", "other", "fork")
	r.bot(t, "ada")
	r.giveToken(t, "ada")
	seat, err := r.sp.OpenSeat(t.Context(), "ada", "ada #launch")
	if err != nil {
		t.Fatal(err)
	}
	r.routine(t, "ada", api.Routine{Every: 30, Model: "haiku"})
	r.advance(30 * time.Minute)
	routines, err := r.db.Routines()
	if err != nil || len(routines) != 1 || routines[0].Seat == "" {
		t.Fatalf("routines %+v, %v; want one in a session of its own", routines, err)
	}
	// open_session, a subagent card and a handoff: a caller, and files of
	// their own (internal/spawn).
	for id, opener := range map[string]string{"worker": "ada", "seat-worker": seat.ID, "routine-worker": routines[0].Seat} {
		if _, err := r.db.AddSessionFrom(t.Context(), api.AddSessionFromOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: "claude", NextSeq: 50, OriginID: opener}); err != nil {
			t.Fatal(err)
		}
	}
	for session, want := range map[string][]string{
		"ada": {fakeEntry}, seat.ID: {fakeEntry}, routines[0].Seat: {fakeEntry},
		"other": nil, "fork": nil, "worker": nil, "seat-worker": nil, "routine-worker": nil, "no-session": nil,
	} {
		if got := r.EnvOf(session); !slices.Equal(got, want) {
			t.Errorf("EnvOf(%s) = %q, want %q", session, got, want)
		}
	}
}

func TestEnvIsForBotsOnly(t *testing.T) {
	r := newRig(t, "ada")
	if _, err := r.Env(t.Context(), api.SessionIDOptions{ID: "ada"}); err == nil {
		t.Error("Env answered for a session that is no bot")
	}
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: "ada", Name: "API_TOKEN", Value: fakeValue}); err == nil || strings.Contains(err.Error(), fakeValue) {
		t.Errorf("SetEnv on a session that is no bot = %v", err)
	}
	if _, err := r.DeleteEnv(t.Context(), api.BotEnvNameOptions{SessionID: "ada", Name: "API_TOKEN"}); err == nil {
		t.Error("DeleteEnv answered for a session that is no bot")
	}
	if got := r.envFile(t); got != "" {
		t.Error("a refused write left a file")
	}
}

// The values follow the bot to the session a resume or another agent gives it,
// and leave the chat it left.
func TestEnvFollowsTheBot(t *testing.T) {
	r := newRig(t, "ada")
	r.bot(t, "ada")
	r.giveToken(t, "ada")
	if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Kind: "codex"}); err != nil {
		t.Fatal(err)
	}
	moved := onlyBot(t, r)
	if got := r.EnvOf(moved); !slices.Equal(got, []string{fakeEntry}) {
		t.Errorf("after moving to another agent: %q", got)
	}
	if got := r.EnvOf("ada"); len(got) != 0 {
		t.Error("the chat the bot left still gets its variables")
	}
	eventually(t, "the moved bot told of its variables", func() bool {
		return slices.ContainsFunc(r.f.sent(moved), func(s string) bool { return strings.Contains(s, "- API_TOKEN: the staging API") })
	})
	if _, err := r.db.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: moved}); err != nil {
		t.Fatal(err)
	}
	r.tick()
	if _, err := r.db.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: moved, NewSessionID: "resumed"}); err != nil {
		t.Fatal(err)
	}
	r.tick()
	if got := r.EnvOf("resumed"); !slices.Equal(got, []string{fakeEntry}) {
		t.Errorf("after a resume: %q", got)
	}
}

func TestEnvIsErasedWithTheBot(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, r *rig) error{
		"the role removed": func(t *testing.T, r *rig) error {
			_, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"})
			return err
		},
		"the session deleted": func(_ *testing.T, r *rig) error {
			defer r.tick()
			return r.db.DeleteSession("p1", "ada", "")
		},
		"the project deleted": func(_ *testing.T, r *rig) error {
			defer r.tick()
			return r.db.DeleteProject("p1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, "ada")
			r.bot(t, "ada")
			r.giveToken(t, "ada")
			if !strings.Contains(r.envFile(t), fakeValue) {
				t.Fatal("the value is not where this test looks")
			}
			if err := end(t, r); err != nil {
				t.Fatal(err)
			}
			if got := r.envFile(t); got != "" {
				t.Error("the bot's variables outlived it on disk")
			}
		})
	}
	t.Run("a role given back starts with none", func(t *testing.T) {
		r := newRig(t, "ada")
		r.bot(t, "ada")
		r.giveToken(t, "ada")
		if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"}); err != nil {
			t.Fatal(err)
		}
		r.bot(t, "ada")
		if got, err := r.Env(t.Context(), api.SessionIDOptions{ID: "ada"}); err != nil || len(got.Vars) != 0 {
			t.Errorf("Env = %+v, %v; want none", got, err)
		}
	})
}

// Every wake that lists a bot's skills lists its variables, and one with none
// hears nothing of them.
func TestEveryBotWakeNamesItsVariables(t *testing.T) {
	const line = "\n- API_TOKEN: the staging API\n"
	intro := prompt.For(prompt.English).BotEnv
	for _, given := range []bool{true, false} {
		wakes := map[string]string{}
		r, c := channelRig(t, "ada")
		if given {
			r.giveToken(t, "ada")
		}
		r.post(t, c, "the login test fails on Safari")
		seat := r.wokeWith(t, c, "ada", "Safari")
		wakes["channel"] = r.f.sent(seat)[0]
		r = newRig(t, "atlas")
		r.bot(t, "atlas")
		if given {
			r.giveToken(t, "atlas")
		}
		r.routine(t, "atlas", api.Routine{Every: 30})
		r.advance(30 * time.Minute)
		sent := r.f.sent("atlas")
		wakes["routine"] = sent[len(sent)-1]
		for name, text := range wakes {
			if strings.Contains(text, intro) != given || strings.Contains(text, line) != given {
				t.Errorf("%s, variables %v:\n%s", name, given, text)
			}
			if strings.Contains(text, fakeValue) {
				t.Errorf("%s: the notice carries the value", name)
			}
		}
	}
}

// The value leaves only through EnvOf: no answer, event, error or notice holds
// it, and an edit of the description keeps it. The whole path, the disk
// included, is internal/routes' TestABotsValueIsNowhereElse.
func TestTheValueStaysOutOfEverythingElse(t *testing.T) {
	r := newRig(t, "ada")
	r.bot(t, "ada")
	r.giveToken(t, "ada")
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: "ada", Name: fakeValue, Value: fakeValue}); err == nil || strings.Contains(err.Error(), fakeValue) {
		t.Errorf("a value pasted as the name: %v", err)
	}
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: "ada", Name: "API_TOKEN", Description: "production"}); err != nil {
		t.Fatal(err)
	}
	want := []api.BotEnvVar{{Name: "API_TOKEN", Description: "production"}}
	if got, err := r.Env(t.Context(), api.SessionIDOptions{ID: "ada"}); err != nil || got.SessionID != "ada" || !slices.Equal(got.Vars, want) {
		t.Errorf("Env = %+v, %v; want %+v", got, err, want)
	}
	if _, err := r.DeleteEnv(t.Context(), api.BotEnvNameOptions{SessionID: "ada", Name: "NOT_THERE"}); err != nil {
		t.Fatal(err)
	}
	if told := r.envEvents(); len(told) != 3 || !slices.Equal(told[1].Vars, want) {
		t.Errorf("events %+v, want one per write and delete with the variables as they stand", told)
	}
	if got := r.EnvOf("ada"); !slices.Equal(got, []string{fakeEntry}) {
		t.Fatalf("EnvOf = %q", got)
	}
	if note := r.envNote("ada", prompt.English); strings.Contains(note, fakeValue) || !strings.Contains(note, "API_TOKEN: production") {
		t.Errorf("notice:\n%s", note)
	}
}

func (r *rig) envEvents() []api.BotEnv {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return slices.Clone(r.f.botEnvs)
}

// twoBots is ada moved to a new session, b, and given a role again: two bots
// of one files key, the second opened from the first, each with a variable
// and a server of its own.
func twoBots(t *testing.T) (r *rig, b string) {
	t.Helper()
	r = newRig(t, "ada")
	r.SetLibrary(&fakeLibrary{})
	r.bot(t, "ada")
	r.giveToken(t, "ada")
	if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Kind: "codex"}); err != nil {
		t.Fatal(err)
	}
	b = onlyBot(t, r)
	r.bot(t, "ada")
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: "ada", Name: "SECOND", Value: "fake-second"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup", On: true}); err != nil {
		t.Fatal(err)
	}
	return r, b
}

func (r *rig) wants(t *testing.T, session string, env, mcp []string) {
	t.Helper()
	if got := r.EnvOf(session); !slices.Equal(got, env) {
		t.Errorf("EnvOf(%s) = %q, want %q", session, got, env)
	}
	if _, got := r.SpawnOf(session); !slices.Equal(got, mcp) {
		t.Errorf("SpawnOf(%s) servers = %q, want %q", session, got, mcp)
	}
}

// A session that is a bot no more gets nothing of the one it was opened from.
func TestAFormerBotGetsNothingOfTheOneItCameFrom(t *testing.T) {
	r, b := twoBots(t)
	r.wants(t, b, []string{fakeEntry}, nil)
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: b}); err != nil {
		t.Fatal(err)
	}
	r.wants(t, b, nil, nil)
	r.wants(t, "ada", []string{"SECOND=fake-second"}, []string{"gockup"})
}

// Of two bots sharing their files, a seat gets those of the one it serves,
// while it opens and once recorded.
func TestASeatGetsItsOwnBotsShareOfTwo(t *testing.T) {
	r, b := twoBots(t)
	saved, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada", b}})
	if err != nil {
		t.Fatal(err)
	}
	for bot, want := range map[string]struct{ env, mcp []string }{
		b: {[]string{fakeEntry}, nil}, "ada": {[]string{"SECOND=fake-second"}, []string{"gockup"}},
	} {
		seat, err := r.sp.OpenSeat(t.Context(), bot, "seat")
		if err != nil {
			t.Fatal(err)
		}
		r.wants(t, seat.ID, want.env, want.mcp)
		r.db.OpenSeatFor(seat.ID, bot)()
		r.wants(t, seat.ID, nil, nil)
		if err := r.db.SetSeat(saved.ID, bot, seat.ID); err != nil {
			t.Fatal(err)
		}
		r.wants(t, seat.ID, want.env, want.mcp)
	}
}

// A change is pending while a session of the bot runs without it, and said so
// once as that ends.
func TestAChangeIsPendingUntilTheNextStart(t *testing.T) {
	r := newRig(t, "ada")
	r.bot(t, "ada")
	start := func() {
		r.f.mu.Lock()
		r.f.given["ada"] = terminal.SumEnv(r.EnvOf("ada"))
		r.f.mu.Unlock()
		r.noteEnvGiven("ada")
	}
	pending := func(want bool, when string) {
		t.Helper()
		if got, err := r.Env(t.Context(), api.SessionIDOptions{ID: "ada"}); err != nil || got.Pending != want {
			t.Errorf("%s: pending %v, %v; want %v", when, got.Pending, err, want)
		}
	}
	r.giveToken(t, "ada")
	pending(false, "saved with nothing running")
	start()
	pending(false, "started with it")
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: "ada", Name: "API_TOKEN", Description: "production"}); err != nil {
		t.Fatal(err)
	}
	pending(false, "only the description changed")
	if _, err := r.SetEnv(t.Context(), api.SetBotEnvOptions{SessionID: "ada", Name: "API_TOKEN", Value: "fake-new"}); err != nil {
		t.Fatal(err)
	}
	pending(true, "another value")
	told := len(r.envEvents())
	start()
	r.noteEnvGiven("ada")
	pending(false, "started again")
	if got := r.envEvents()[told:]; len(got) != 1 || got[0].Pending {
		t.Errorf("events after the start: %+v, want one, no longer pending", got)
	}
	if _, err := r.DeleteEnv(t.Context(), api.BotEnvNameOptions{SessionID: "ada", Name: "API_TOKEN"}); err != nil {
		t.Fatal(err)
	}
	pending(true, "deleted while running")
}
