package bots

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

func TestHomeSlug(t *testing.T) {
	for _, tc := range []struct{ label, want string }{
		{"Reviewer", "reviewer"},
		{"  Team Lead!! ", "team-lead"},
		{"ação/QA_bot", "a-o-qa-bot"},
		{"日本語", "bot"},
		{"", "bot"},
		{strings.Repeat("a", 39) + " b", strings.Repeat("a", 39)},
	} {
		if got := homeSlug(tc.label); got != tc.want {
			t.Errorf("homeSlug(%q) = %q, want %q", tc.label, got, tc.want)
		}
	}
}

func TestUniqueHome(t *testing.T) {
	for _, tc := range []struct {
		taken []string
		want  string
	}{
		{nil, "ada"},
		{[]string{"ada"}, "ada-2"},
		{[]string{"ada", "ada-2", "ada-3"}, "ada-4"},
		{[]string{"ada-2"}, "ada"},
	} {
		if got := uniqueHome("ada", tc.taken); got != tc.want {
			t.Errorf("uniqueHome(%v) = %q, want %q", tc.taken, got, tc.want)
		}
	}
}

func TestFrontMatter(t *testing.T) {
	for _, tc := range []struct{ doc, name, desc string }{
		{"---\nname: release\ndescription: Cut a release\n---\nbody", "release", "Cut a release"},
		{"---\r\nname: \"quoted\"\r\ndescription: 'single'\r\n---\r\n", "quoted", "single"},
		{"---\nname: a\n---\ndescription: after the block\n", "a", ""},
		{"name: no block\n", "", ""},
		{"", "", ""},
	} {
		name, desc := frontMatter(tc.doc)
		if name != tc.name || desc != tc.desc {
			t.Errorf("frontMatter(%q) = %q, %q; want %q, %q", tc.doc, name, desc, tc.name, tc.desc)
		}
	}
}

func writeSkill(t *testing.T, home, dir, doc string) {
	t.Helper()
	path := filepath.Join(home, skillsDir, dir, skillFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsNote(t *testing.T) {
	lang := prompt.Lang("en")
	if got := skillsNote("", lang); got != "" {
		t.Fatalf("no home gave %q", got)
	}
	for _, tc := range []struct {
		skills int
		want   []string
		absent []string
	}{
		{0, []string{"no skills yet"}, []string{"\n- "}},
		{2, []string{"- s00: does s00", "- s01: does s01"}, []string{"more in that folder"}},
		{skillListLimit + 3, []string{fmt.Sprintf("- s%02d", skillListLimit-1), "and 3 more in that folder"}, []string{fmt.Sprintf("s%02d", skillListLimit)}},
	} {
		home := t.TempDir()
		for i := range tc.skills {
			writeSkill(t, home, fmt.Sprintf("s%02d", i), fmt.Sprintf("---\nname: s%02d\ndescription: does s%02d\n---\n", i, i))
		}
		got := skillsNote(home, lang)
		if !strings.Contains(got, filepath.Join(home, skillsDir)) {
			t.Errorf("%d skills: note lacks the folder:\n%s", tc.skills, got)
		}
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%d skills: note lacks %q:\n%s", tc.skills, w, got)
			}
		}
		for _, a := range tc.absent {
			if strings.Contains(got, a) {
				t.Errorf("%d skills: note holds %q:\n%s", tc.skills, a, got)
			}
		}
	}
}

// Two bots named alike get two homes, named after the label they had when
// they became bots, and a rename moves neither.
func TestBotHomesAreUniqueAndStay(t *testing.T) {
	r := newRig(t, "ada", "ada2")
	if _, err := r.db.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "ada2", Label: "ada"}); err != nil {
		t.Fatal(err)
	}
	r.bot(t, "ada")
	r.bot(t, "ada2")
	first, second := r.homeOf("ada"), r.homeOf("ada2")
	if filepath.Base(first) != "ada" || filepath.Base(second) != "ada-2" {
		t.Fatalf("homes %q and %q", first, second)
	}
	if filepath.Dir(first) != filepath.Join(r.root, "p1") {
		t.Fatalf("home %q is outside the project's folder", first)
	}
	if _, err := os.Stat(filepath.Join(first, instructionsFile)); err != nil {
		t.Fatalf("instructions not in the home: %v", err)
	}
	if _, err := r.db.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "ada", Label: "grace"}); err != nil {
		t.Fatal(err)
	}
	if got := r.homeOf("ada"); got != first {
		t.Fatalf("rename moved the home to %q", got)
	}
	// The notice is delivered off the call that made the bot.
	eventually(t, "the notice delivered", func() bool { return len(r.f.sent("ada")) > 0 })
	sent := r.f.sent("ada")
	if len(sent) == 0 || !strings.Contains(sent[0], filepath.Join(first, skillsDir)) {
		t.Fatalf("becoming a bot names no skills folder:\n%q", sent)
	}
}

// A seat shares its member's files key before its agent starts, and that is
// how the sandbox finds the home it must write.
// HomeOf became SpawnOf's home, which answers the spawn's bot in one read.
func TestSpawnOfHomeReachesTheSeat(t *testing.T) {
	r := newRig(t, "ada", "seat", "other")
	r.bot(t, "ada")
	if err := r.db.SetSessionFilesKey("seat", "ada"); err != nil {
		t.Fatal(err)
	}
	home := r.homeOf("ada")
	for _, tc := range []struct{ session, want string }{
		{"ada", home},
		{"seat", home},
		{"other", ""},
	} {
		if got, _ := r.SpawnOf(tc.session); got != tc.want {
			t.Errorf("SpawnOf(%s) home = %q, want %q", tc.session, got, tc.want)
		}
	}
	if _, err := os.Stat(home); err != nil {
		t.Fatalf("SpawnOf left no home directory: %v", err)
	}
}

func TestFilesListsNotesThenSkills(t *testing.T) {
	r := newRig(t, "ada", "other")
	r.bot(t, "ada")
	home := r.homeOf("ada")
	for _, name := range []string{"CHANNEL-launch.md", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(home, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeSkill(t, home, "release", "---\nname: Release\ndescription: Cut one\n---\n")
	writeSkill(t, home, "bare", "no front matter")
	got, err := r.Files(t.Context(), api.SessionIDOptions{ID: "ada"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range got.Files {
		names = append(names, f.Name)
	}
	if want := []string{instructionsFile, memoryFile, "CHANNEL-launch.md"}; strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("files %v, want %v", names, want)
	}
	want := []api.BotSkill{
		{Name: "bare", Path: filepath.Join(home, skillsDir, "bare", skillFile)},
		{Name: "Release", Description: "Cut one", Path: filepath.Join(home, skillsDir, "release", skillFile)},
	}
	if fmt.Sprint(got.Skills) != fmt.Sprint(want) {
		t.Fatalf("skills %+v, want %+v", got.Skills, want)
	}
	if _, err := r.Files(t.Context(), api.SessionIDOptions{ID: "other"}); err == nil {
		t.Fatal("a session that is no bot listed files")
	}
}
