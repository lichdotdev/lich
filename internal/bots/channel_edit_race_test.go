package bots

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// racingStore runs race once, after an edit has read its channel and before it
// writes it: Bots is what an edit reads between the two.
type racingStore struct {
	Store
	race func()
}

func (s *racingStore) Bots() ([]api.Bot, error) {
	if race := s.race; race != nil {
		s.race = nil
		race()
	}
	return s.Store.Bots()
}

// Two edits of one channel at once both hold: neither writes back the members
// it read before the other.
func TestAnEditDoesNotUndoOneMadeMeanwhile(t *testing.T) {
	for _, tc := range []struct {
		name         string
		outer, inner api.EditOwnChannelOptions
		members      []string
		channel      string
		outerRefused bool
	}{
		{
			name:    "add while another removes",
			outer:   api.EditOwnChannelOptions{Add: []string{"grace"}},
			inner:   api.EditOwnChannelOptions{Remove: []string{"linus"}},
			members: []string{"ada", "grace"}, channel: "launch",
		},
		{
			name:    "rename after a removal",
			outer:   api.EditOwnChannelOptions{Name: new("ship")},
			inner:   api.EditOwnChannelOptions{Remove: []string{"linus"}},
			members: []string{"ada"}, channel: "ship",
		},
		{
			name:    "topic after a join",
			outer:   api.EditOwnChannelOptions{Topic: new("the release")},
			inner:   api.EditOwnChannelOptions{Add: []string{"grace"}},
			members: []string{"ada", "grace", "linus"}, channel: "launch",
		},
		{
			name:    "both of two removed",
			outer:   api.EditOwnChannelOptions{Remove: []string{"ada"}},
			inner:   api.EditOwnChannelOptions{Remove: []string{"linus"}},
			members: []string{"ada"}, channel: "launch", outerRefused: true,
		},
	} {
		for _, kind := range providerKinds() {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				r := newChannelRigOf(t, kind, "ada", "linus", "grace")
				if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada", "linus"}}); err != nil {
					t.Fatal(err)
				}
				outer, inner := tc.outer, tc.inner
				outer.From, outer.Channel, inner.From, inner.Channel = "ada", "launch", "ada", "launch"
				r.store = &racingStore{Store: r.db, race: func() {
					if _, err := r.EditOwnChannel(t.Context(), inner); err != nil {
						t.Fatal(err)
					}
				}}
				if _, err := r.EditOwnChannel(t.Context(), outer); (err != nil) != tc.outerRefused {
					t.Fatalf("outer edit err %v, refused want %v", err, tc.outerRefused)
				}
				chans, err := r.db.Channels()
				if err != nil {
					t.Fatal(err)
				}
				got := memberIDs(chans[0])
				slices.Sort(got)
				if !slices.Equal(got, tc.members) || chans[0].Name != tc.channel {
					t.Fatalf("#%s holds %v, want #%s with %v", chans[0].Name, got, tc.channel, tc.members)
				}
			})
		}
	}
}

// The window's checks name one change each, so one made from a list that is
// behind keeps what happened since, and says only what it changed.
func TestTheWindowsMemberEditKeepsWhatHappenedMeanwhile(t *testing.T) {
	r := newChannelRig(t, "ada", "linus", "grace")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "linus", Members: []string{"ada", "linus"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{From: "ada", Channel: "launch", Name: new("ship"), Remove: []string{"linus"}}); err != nil {
		t.Fatal(err)
	}
	before := r.f.emitted(api.ChannelMessageEvent.Name)
	got, err := r.EditChannelMembers(t.Context(), api.EditChannelMembersOptions{ID: c.ID, Add: []string{"grace", "ada"}, Remove: []string{"linus"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "ship" || got.First != "ada" || !slices.Equal(memberIDs(got), []string{"ada", "grace"}) {
		t.Fatalf("#%s holds %v, want #ship with ada then grace", got.Name, memberIDs(got))
	}
	if lines := r.f.emitted(api.ChannelMessageEvent.Name) - before; lines != 1 {
		t.Fatalf("%d lines, want grace's join alone", lines)
	}
	for _, o := range []api.EditChannelMembersOptions{
		{ID: c.ID, Remove: []string{"ada", "grace"}},
		{ID: c.ID, Add: []string{"ghost"}},
		{ID: "gone", Add: []string{"linus"}},
	} {
		if _, err := r.EditChannelMembers(t.Context(), o); err == nil {
			t.Fatalf("accepted %+v", o)
		}
	}
}

// An edit keeps the order the members answer in, which is neither their names'
// nor the order they joined in: those left stay put, new ones go last and First
// moves ahead.
func TestAnEditKeepsTheAnswerOrder(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "grace", "linus", "turing", "hopper")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"ada", "grace", "linus", "turing"}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.ReorderChannel(t.Context(), api.ReorderChannelOptions{ID: c.ID, Members: []string{"turing", "linus", "grace", "ada"}}); err != nil {
				t.Fatal(err)
			}
			got, err := r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{From: "ada", Channel: "launch", Add: []string{"hopper"}, Remove: []string{"grace"}, First: new("ada")})
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{"ada", "turing", "linus", "hopper"}; !slices.Equal(answerIDs(got), want) {
				t.Fatalf("answer order %v, want %v", answerIDs(got), want)
			}
		})
	}
}

// answerIDs is c's members as they answer: memberIDs sorts them.
func answerIDs(c api.Channel) []string {
	ids := make([]string, 0, len(c.Members))
	for _, m := range c.Members {
		ids = append(ids, m.SessionID)
	}
	return ids
}
