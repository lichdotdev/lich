package bots

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func (r *rig) named(name string) (api.Channel, error) {
	return r.SaveChannel(context.Background(), api.SaveChannelOptions{ProjectID: "p1", Name: name, First: "ada", Members: []string{"ada", "linus"}})
}

func TestAChannelNameIsAnyOneLine(t *testing.T) {
	long := strings.Repeat("ã", channelNameLimit)
	for typed, want := range map[string]string{
		"Melhorias UI":             "Melhorias UI",
		"  #Melhorias   UI  ":      "Melhorias UI",
		"Revisão: PRs & \"bugs\"!": "Revisão: PRs & \"bugs\"!",
		long:                       long,
		"":                         "",
		"#":                        "",
		"a\nb":                     "",
		"a\tb":                     "",
		"a\x00b":                   "",
		"a\u2028b":                 "",
		long + "a":                 "",
	} {
		r := newChannelRig(t, "ada", "linus")
		c, err := r.named(typed)
		if (err == nil) != (want != "") || c.Name != want {
			t.Errorf("%q: name %q, err %v, want %q", typed, c.Name, err, want)
		}
	}
}

func TestAnAgentOpensAndFindsAChannelWithSpaces(t *testing.T) {
	r := newChannelRig(t, "ada", "linus")
	c, err := r.CreateOwnChannel(t.Context(), api.CreateOwnChannelOptions{From: "ada", Name: "Melhorias  UI", Members: []string{"linus"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Melhorias UI" {
		t.Fatalf("name %q", c.Name)
	}
	topic := "the window"
	if _, err := r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{From: "ada", Channel: "#melhorias  ui", Topic: &topic}); err != nil {
		t.Fatalf("not found by name: %v", err)
	}
	r.post(t, c, "hello")
	if label := r.db.SessionLabel(r.wokeWith(t, c, "linus", "hello")); label != "linus #Melhorias UI" {
		t.Errorf("seat label %q", label)
	}
}

func TestRenamingAChannelKeepsItsNotes(t *testing.T) {
	rename := map[string]func(r *rig, c api.Channel, name string) error{
		"agent": func(r *rig, c api.Channel, name string) error {
			_, err := r.EditOwnChannel(context.Background(), api.EditOwnChannelOptions{From: "ada", Channel: c.Name, Name: &name})
			return err
		},
		"window": func(r *rig, c api.Channel, name string) error {
			_, err := r.SaveChannel(context.Background(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: name, First: "ada", Members: []string{"ada", "linus"}})
			return err
		},
	}
	for _, kind := range providerKinds() {
		for by, do := range rename {
			t.Run(kind+"/"+by, func(t *testing.T) {
				r := newChannelRigOf(t, kind, "ada", "linus")
				c, err := r.named("launch")
				if err != nil {
					t.Fatal(err)
				}
				r.post(t, c, "hello")
				seat := r.wokeWith(t, c, "ada", "hello")
				r.turn(seat, "", stateDone)
				r.settle(t, c)
				old := filepath.Join(r.homeOf("ada"), "CHANNEL-launch.md")
				if err := os.WriteFile(old, []byte("kept\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := do(r, c, "Melhorias UI"); err != nil {
					t.Fatal(err)
				}
				moved := filepath.Join(r.homeOf("ada"), "CHANNEL-Melhorias UI.md")
				if got, err := os.ReadFile(moved); err != nil || string(got) != "kept\n" {
					t.Errorf("notes after the rename: %q, %v", got, err)
				}
				if _, err := os.Stat(old); !os.IsNotExist(err) {
					t.Errorf("old notes file still there: %v", err)
				}
				if label := r.db.SessionLabel(seat); label != "ada #Melhorias UI" {
					t.Errorf("seat label %q", label)
				}
				r.post(t, c, "again")
				seat = r.wokeWith(t, c, "ada", "again")
				sent := r.f.sent(seat)
				if !strings.Contains(sent[len(sent)-1], moved) {
					t.Errorf("the next wake lacks %q:\n%s", moved, sent[len(sent)-1])
				}
			})
		}
	}
}

func TestRenamingAChannelOverwritesNoNotes(t *testing.T) {
	r := newChannelRig(t, "ada", "linus")
	c, err := r.named("launch")
	if err != nil {
		t.Fatal(err)
	}
	old, taken := r.channelFile("ada", "launch"), r.channelFile("ada", "ship")
	for path, text := range map[string]string{old: "launch\n", taken: "ship\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "ship", First: "ada", Members: []string{"ada", "linus"}}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{old: "launch\n", taken: "ship\n"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", path, got, err)
		}
	}
}

func TestAChannelNameNeverLeavesTheBotsHome(t *testing.T) {
	r := newChannelRig(t, "ada", "linus")
	home := r.homeOf("ada")
	for name, want := range map[string]string{
		"NEW_UI":     "CHANNEL-NEW_UI.md",
		"../../x":    "CHANNEL-..-..-x.md",
		`a\b:c*d?`:   "CHANNEL-a-b-c-d-.md",
		`"<v1|v2>".`: "CHANNEL---v1-v2--..md",
	} {
		if got := r.channelFile("ada", name); got != filepath.Join(home, want) {
			t.Errorf("%q: notes at %s, want %s in the home", name, got, want)
		}
	}
}

// A channel named before names were made safe keeps the notes file it has.
func TestNotesOfAnOlderNameStayWhereTheyAre(t *testing.T) {
	r := newChannelRig(t, "ada", "linus")
	old := filepath.Join(r.homeOf("ada"), "CHANNEL-bugs?.md")
	if err := os.WriteFile(old, []byte("kept\n"), 0o600); err != nil {
		t.Skipf("this filesystem never held that name: %v", err)
	}
	if got := r.channelFile("ada", "bugs?"); got != old {
		t.Errorf("notes at %s, want %s", got, old)
	}
}

func TestNamesThatShareANotesFileAreTaken(t *testing.T) {
	r := newChannelRig(t, "ada", "linus")
	if _, err := r.named("front/back"); err != nil {
		t.Fatal(err)
	}
	other, err := r.named("ship")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"front/back", "Front-Back", "front:back"} {
		if _, err := r.named(name); err == nil {
			t.Errorf("%q was saved beside front/back", name)
		}
		if _, err := r.EditOwnChannel(t.Context(), api.EditOwnChannelOptions{From: "ada", Channel: other.ID, Name: &name}); err == nil {
			t.Errorf("ship was renamed to %q beside front/back", name)
		}
	}
}
