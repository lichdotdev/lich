package bots

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// card adds a session labelled label.
func (r *rig) card(t *testing.T, id, label string) {
	t.Helper()
	if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: label, Kind: "claude", NextSeq: 9}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) born(t *testing.T, id string) {
	t.Helper()
	if _, err := r.SetUp(t.Context(), api.SetUpBotOptions{SessionID: id, Role: "Reviewer", Look: "mage", Instructions: "From the template."}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) dir(t *testing.T, id string) string {
	t.Helper()
	bot, ok, err := r.db.Bot(id)
	if err != nil || !ok {
		t.Fatalf("%q is no bot: %v", id, err)
	}
	return bot.Home
}

func (r *rig) drop(t *testing.T, id string) {
	t.Helper()
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: id}); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q, %v; want %q", path, got, err, want)
	}
}

const fromTemplate = "# Reviewer\n\nFrom the template.\n"

// removedMerlin is a Merlin the person edited and then took the role from,
// whose home stays on disk.
func removedMerlin(t *testing.T) (*rig, string) {
	t.Helper()
	r := newRig(t)
	r.card(t, "old", "Merlin")
	r.born(t, "old")
	home := r.homeOf("old")
	put(t, filepath.Join(home, instructionsFile), "Mine.")
	put(t, filepath.Join(home, memoryFile), "- a secret")
	r.drop(t, "old")
	return r, home
}

func untouched(t *testing.T, home string) {
	t.Helper()
	holds(t, filepath.Join(home, instructionsFile), "Mine.")
	holds(t, filepath.Join(home, memoryFile), "- a secret")
}

func TestANewBotNeverTakesAHomeLeftOnDisk(t *testing.T) {
	for name, id := range map[string]string{"another session of the same name": "new", "the same session": "old"} {
		t.Run(name, func(t *testing.T) {
			r, left := removedMerlin(t)
			if id == "new" {
				r.card(t, id, "Merlin")
			}
			r.born(t, id)
			if got := r.dir(t, id); got != "merlin-2" {
				t.Fatalf("home %q, want merlin-2", got)
			}
			untouched(t, left)
			holds(t, filepath.Join(r.homeOf(id), instructionsFile), fromTemplate)
			holds(t, filepath.Join(r.homeOf(id), memoryFile), "")
		})
	}
}

// Giving the role back by SetRole is not a birth: it finds the home by name.
func TestARoleGivenBackFindsItsHome(t *testing.T) {
	r, left := removedMerlin(t)
	r.bot(t, "old")
	if got := r.dir(t, "old"); got != "merlin" {
		t.Fatalf("home %q, want merlin", got)
	}
	untouched(t, left)
}

// Windows and macOS read merlin and Merlin as one folder.
func TestAHomeDifferingOnlyInCaseIsTaken(t *testing.T) {
	for _, label := range []string{"merlin", "MERLIN"} {
		r := newRig(t)
		left := filepath.Join(r.root, "p1", "Merlin")
		put(t, filepath.Join(left, instructionsFile), "Mine.")
		r.card(t, "new", label)
		r.born(t, "new")
		if got := r.dir(t, "new"); got != "merlin-2" {
			t.Errorf("%s: home %q, want merlin-2", label, got)
		}
		holds(t, filepath.Join(left, instructionsFile), "Mine.")
	}
}

// A copy the person last opened outlives a home they deleted: a new bot under
// that name would show the dead one's memory in its diff.
func TestANameWithOpenedCopiesLeftIsTaken(t *testing.T) {
	r := newRig(t)
	put(t, filepath.Join(filepath.Dir(r.root), seenDir, "p1", "merlin", memoryFile), "- a secret")
	r.card(t, "new", "Merlin")
	r.born(t, "new")
	if got := r.dir(t, "new"); got != "merlin-2" {
		t.Errorf("home %q, want merlin-2", got)
	}
}

// failing fails one call of the store once.
type failing struct {
	Store
	home, look bool
}

func (f *failing) SetBotHome(id, home string) error {
	if f.home {
		f.home = false
		return errors.New("disk full")
	}
	return f.Store.SetBotHome(id, home)
}

func (f *failing) SetBotLook(id, look string) error {
	// The look asked for, past the free one setRole gives.
	if f.look && look == "mage" {
		f.look = false
		return errors.New("disk full")
	}
	return f.Store.SetBotLook(id, look)
}

func TestARetryStaysInTheBotsOwnHome(t *testing.T) {
	for name, fail := range map[string]failing{"naming the home": {home: true}, "setting the look": {look: true}} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.card(t, "new", "Merlin")
			fail.Store = r.Service.store
			r.Service.store = &fail
			o := api.SetUpBotOptions{SessionID: "new", Role: "Reviewer", Look: "mage", Instructions: "From the template."}
			if _, err := r.SetUp(t.Context(), o); err == nil {
				t.Fatal("the failure was swallowed")
			}
			r.born(t, "new")
			if got := r.dir(t, "new"); got != "merlin" {
				t.Fatalf("home %q, want merlin", got)
			}
			holds(t, filepath.Join(r.homeOf("new"), instructionsFile), fromTemplate)
			if _, err := os.Stat(instructionsFile); err == nil {
				t.Error("instructions written into the backend's own directory")
			}
		})
	}
}

// Set up again, a bot keeps what the person has since written.
func TestSetUpAgainOverwritesNothing(t *testing.T) {
	r := newRig(t)
	r.card(t, "new", "Merlin")
	r.born(t, "new")
	put(t, filepath.Join(r.homeOf("new"), instructionsFile), "Mine.")
	r.born(t, "new")
	holds(t, filepath.Join(r.homeOf("new"), instructionsFile), "Mine.")
}

func TestCreateOwnNeverTakesAHomeLeftOnDisk(t *testing.T) {
	create := api.CreateBotOptions{From: "maker", Name: "Merlin", Role: "Reviewer", Instructions: "From the template."}
	for _, name := range []string{"Merlin", "MERLIN"} {
		t.Run(name, func(t *testing.T) {
			r, left := removedMerlin(t)
			r.card(t, "maker", "maker")
			o := create
			o.Name = name
			made, err := r.CreateOwn(t.Context(), o)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.dir(t, made.ID); got != "merlin-2" {
				t.Fatalf("home %q, want merlin-2", got)
			}
			untouched(t, left)
			holds(t, filepath.Join(r.homeOf(made.ID), instructionsFile), fromTemplate)
		})
	}
	t.Run("asked again after a failure", func(t *testing.T) {
		r := newRig(t, "maker")
		r.Service.store = &failing{Store: r.Service.store, home: true}
		if _, err := r.CreateOwn(t.Context(), create); err == nil {
			t.Fatal("the failure was swallowed")
		}
		made, err := r.CreateOwn(t.Context(), create)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.dir(t, made.ID); got != "merlin" {
			t.Fatalf("home %q, want merlin", got)
		}
	})
}
