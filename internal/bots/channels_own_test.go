package bots

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func memberIDs(c api.Channel) []string {
	ids := make([]string, 0, len(c.Members))
	for _, m := range c.Members {
		ids = append(ids, m.SessionID)
	}
	slices.Sort(ids)
	return ids
}

// An agent opens a channel in its own project, naming members by label in any
// case: it joins unless it stays out, and First falls to the first member it
// named when it names none.
func TestCreateOwnChannel(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus", "grace")
			c, err := r.CreateOwnChannel(t.Context(), api.CreateOwnChannelOptions{
				From: "ada", Name: "#launch", Topic: "ship it", Members: []string{"LINUS"}, First: "Linus",
			})
			if err != nil {
				t.Fatal(err)
			}
			if c.Name != "launch" || c.Topic != "ship it" || c.ProjectID != "p1" || c.First != "linus" {
				t.Fatalf("channel %+v, want #launch in p1 with linus first", c)
			}
			if got := memberIDs(c); !slices.Equal(got, []string{"ada", "linus"}) {
				t.Fatalf("members %v, want the caller and linus", got)
			}
			out, err := r.CreateOwnChannel(t.Context(), api.CreateOwnChannelOptions{
				From: "ada", Name: "review", Members: []string{"grace", "linus"}, StayOut: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := memberIDs(out); !slices.Equal(got, []string{"grace", "linus"}) || out.First != "grace" {
				t.Fatalf("members %v first %q, want grace and linus, grace first", got, out.First)
			}
		})
	}
}

// A routine with a model of its own runs in a session of its own: the channel
// it opens holds the bot, not that session.
func TestARoutinesSessionOpensAChannelAsItsBot(t *testing.T) {
	r := newChannelRig(t, "ada")
	r.routine(t, "ada", api.Routine{Every: 30, Model: "opus"})
	r.advance(30 * time.Minute)
	routines, err := r.db.Routines()
	if err != nil || len(routines) != 1 || routines[0].Seat == "" {
		t.Fatalf("routines %+v (%v), want one with a session", routines, err)
	}
	c, err := r.CreateOwnChannel(t.Context(), api.CreateOwnChannelOptions{From: routines[0].Seat, Name: "launch"})
	if err != nil || !slices.Equal(memberIDs(c), []string{"ada"}) {
		t.Fatalf("channel %+v (%v), want ada its member", c, err)
	}
}

func TestCreateOwnChannelRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		o    api.CreateOwnChannelOptions
	}{
		{"unknown label", api.CreateOwnChannelOptions{Name: "x", Members: []string{"ghost"}}},
		{"a session that is no bot", api.CreateOwnChannelOptions{Name: "x", Members: []string{"plain"}}},
		{"a caller that is no bot", api.CreateOwnChannelOptions{From: "plain", Name: "x", Members: []string{"linus"}}},
		{"another project's session", api.CreateOwnChannelOptions{Name: "x", Members: []string{"stranger"}}},
		{"a shell", api.CreateOwnChannelOptions{Name: "x", Members: []string{"term"}}},
		{"an ambiguous label", api.CreateOwnChannelOptions{Name: "x", Members: []string{"twin"}}},
		{"a name taken", api.CreateOwnChannelOptions{Name: "#LAUNCH", Members: []string{"linus"}}},
		{"two lines", api.CreateOwnChannelOptions{Name: "two\nlines", Members: []string{"linus"}}},
		{"no member", api.CreateOwnChannelOptions{Name: "x", StayOut: true}},
		{"first outside", api.CreateOwnChannelOptions{Name: "x", Members: []string{"linus"}, First: "grace"}},
		{"no caller", api.CreateOwnChannelOptions{From: "-", Name: "x", Members: []string{"linus"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newChannelRig(t, "ada", "linus", "grace")
			r.addSession(t, "p1", "plain", "plain", "claude")
			r.addSession(t, "p1", "term", "term", "shell")
			r.addSession(t, "p1", "twin-1", "twin", "claude")
			r.addSession(t, "p1", "twin-2", "twin", "codex")
			r.bot(t, "twin-1")
			r.bot(t, "twin-2")
			if _, err := r.db.AddProject(t.Context(), api.AddProjectOptions{ID: "p2", Name: "beta", Path: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
			r.addSession(t, "p2", "stranger", "stranger", "claude")
			if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada"}}); err != nil {
				t.Fatal(err)
			}
			if tc.o.From == "" {
				tc.o.From = "ada"
			} else if tc.o.From == "-" {
				tc.o.From = ""
			}
			before, _ := r.store.Channels()
			if c, err := r.CreateOwnChannel(t.Context(), tc.o); err == nil {
				t.Fatalf("created %+v", c)
			}
			if after, _ := r.store.Channels(); len(after) != len(before) {
				t.Fatalf("%d channels after a refusal, want %d", len(after), len(before))
			}
		})
	}
}

// A member changes its channel: members in and out by label, a new name,
// topic and First; First taken out with its member falls to the next in
// order. Contract change: First is the first member, never none.
func TestEditOwnChannel(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus", "grace", "hopper")
			if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "grace", Members: []string{"ada", "linus", "grace"}}); err != nil {
				t.Fatal(err)
			}
			c, err := r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{
				From: "linus", Channel: "#launch", Name: new("ship"), Topic: new("the release"),
				Add: []string{"Hopper"}, Remove: []string{"grace"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if c.Name != "ship" || c.Topic != "the release" || c.First != "ada" {
				t.Fatalf("channel %+v, want #ship, its topic, and ada first once grace left", c)
			}
			if got := memberIDs(c); !slices.Equal(got, []string{"ada", "hopper", "linus"}) {
				t.Fatalf("members %v, want ada, hopper and linus", got)
			}
			c, err = r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{From: "ada", Channel: "ship", First: new("hopper")})
			if err != nil || c.First != "hopper" || c.Name != "ship" || c.Topic != "the release" {
				t.Fatalf("channel %+v err %v, want hopper first and the rest kept", c, err)
			}
		})
	}
}

// A bot whose chat is closed is still a bot a member can add by name.
func TestEditOwnChannelAddsAClosedBot(t *testing.T) {
	r := newChannelRigOf(t, "claude", "ada", "hopper")
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.CloseSession(t.Context(), api.ParkSessionOptions{SessionID: "hopper"}); err != nil {
		t.Fatal(err)
	}
	c, err := r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{From: "ada", Channel: "launch", Add: []string{"hopper"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := memberIDs(c); !slices.Equal(got, []string{"ada", "hopper"}) {
		t.Fatalf("members %v, want ada and the closed hopper", got)
	}
}

func TestEditOwnChannelRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		o    api.EditOwnChannelOptions
	}{
		{"not a member", api.EditOwnChannelOptions{From: "grace", Channel: "launch", Topic: new("mine now")}},
		{"a name taken", api.EditOwnChannelOptions{From: "ada", Channel: "launch", Name: new("Review")}},
		{"an unknown label", api.EditOwnChannelOptions{From: "ada", Channel: "launch", Add: []string{"ghost"}}},
		{"a session that is no bot", api.EditOwnChannelOptions{From: "ada", Channel: "launch", Add: []string{"plain"}}},
		{"everyone out", api.EditOwnChannelOptions{From: "ada", Channel: "launch", Remove: []string{"ada", "linus"}}},
		{"first outside", api.EditOwnChannelOptions{From: "ada", Channel: "launch", First: new("grace")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newChannelRig(t, "ada", "linus", "grace")
			r.addSession(t, "p1", "plain", "plain", "claude")
			for _, name := range []string{"launch", "review"} {
				if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: name, Members: []string{"ada", "linus"}}); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := r.store.Channels()
			if c, err := r.EditOwnChannel(t.Context(), tc.o); err == nil {
				t.Fatalf("edited %+v", c)
			}
			if after, _ := r.store.Channels(); !slices.EqualFunc(after, before, func(a, b api.Channel) bool {
				return a.Name == b.Name && a.Topic == b.Topic && a.First == b.First && slices.Equal(memberIDs(a), memberIDs(b))
			}) {
				t.Fatalf("channels changed by a refusal: %+v", after)
			}
		})
	}
}

// A refused member is named with the reason and what would let it in.
func TestNoBotIsRefusedByNameWithTheReason(t *testing.T) {
	r := newChannelRig(t, "ada")
	r.addSession(t, "p1", "s-9", "Fix login", "claude")
	_, byWindow := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "x", Members: []string{"s-9"}})
	_, byAgent := r.CreateOwnChannel(t.Context(), api.CreateOwnChannelOptions{From: "ada", Name: "x", Members: []string{"fix login"}})
	for _, err := range []error{byWindow, byAgent} {
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), `"fix login"`) || !strings.Contains(err.Error(), "only bots") || !strings.Contains(err.Error(), "role") {
			t.Errorf("refused with %v, want the session named, why, and what to do", err)
		}
	}
}

func (r *rig) addSession(t *testing.T, project, id, label, kind string) {
	t.Helper()
	if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: project, SessionID: id, Label: label, Kind: kind, NextSeq: 50 + len(id)}); err != nil {
		t.Fatal(err)
	}
}
