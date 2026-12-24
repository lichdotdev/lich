package botenv

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

const fakeValue = "fake-value-3f9a"

func set(t *testing.T, s *Store, id, name, description, value string) {
	t.Helper()
	if err := s.Set(id, name, description, value); err != nil {
		t.Fatal(err)
	}
}

func environ(t *testing.T, s *Store, id string) []string {
	t.Helper()
	env, err := s.Environ(id)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestSetKeepsTheValueADescriptionEditLeavesOut(t *testing.T) {
	s := New(t.TempDir())
	set(t, s, "a", "B_TOKEN", "", "one")
	set(t, s, "a", "A_TOKEN", "the staging API", "two")
	set(t, s, "b", "A_TOKEN", "", "other bot")
	set(t, s, "a", "B_TOKEN", "billing", "")
	if got, want := environ(t, s, "a"), []string{"A_TOKEN=two", "B_TOKEN=one"}; !slices.Equal(got, want) {
		t.Errorf("Environ = %q, want %q", got, want)
	}
	set(t, s, "a", "B_TOKEN", "billing", "three")
	if got, want := environ(t, s, "a"), []string{"A_TOKEN=two", "B_TOKEN=three"}; !slices.Equal(got, want) {
		t.Errorf("Environ = %q, want %q", got, want)
	}
	vars, err := s.List("a")
	if want := []api.BotEnvVar{{Name: "A_TOKEN", Description: "the staging API"}, {Name: "B_TOKEN", Description: "billing"}}; err != nil || !slices.Equal(vars, want) {
		t.Errorf("List = %+v, %v; want %+v", vars, err, want)
	}
	if err := s.Delete("a", "A_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("a", "NOT_THERE"); err != nil {
		t.Errorf("deleting one already gone: %v", err)
	}
	if got := environ(t, s, "a"); !slices.Equal(got, []string{"B_TOKEN=three"}) {
		t.Errorf("Environ after a delete = %q", got)
	}
	if got := environ(t, s, "b"); !slices.Equal(got, []string{"A_TOKEN=other bot"}) {
		t.Errorf("another bot's Environ = %q", got)
	}
}

// Nothing refused repeats what was typed: the error is logged, and a key is
// easily pasted in the wrong field.
func TestSetRefusesAndNeverRepeatsWhatWasTyped(t *testing.T) {
	s := New(t.TempDir())
	set(t, s, "a", "API_TOKEN", "", "one")
	long := strings.Repeat("x", api.BotEnvValueMax+1)
	for name, tc := range map[string]struct{ name, description, value string }{
		"no name":               {"", "", fakeValue},
		"a value for a name":    {fakeValue, "", fakeValue},
		"a leading digit":       {"1TOKEN", "", fakeValue},
		"a long name":           {strings.Repeat("A", api.BotEnvNameMax+1), "", fakeValue},
		"lich's":                {"LICH_TOKEN", "", fakeValue},
		"the system's":          {"Path", "", fakeValue},
		"the loader's":          {"LD_PRELOAD", "", fakeValue},
		"macOS's loader's":      {"DYLD_INSERT_LIBRARIES", "", fakeValue},
		"a provider's profile":  {"CLAUDE_CONFIG_DIR", "", fakeValue},
		"two lines":             {"OTHER", "a\nb", fakeValue},
		"a long description":    {"OTHER", strings.Repeat("d", api.BotEnvDescriptionMax+1), fakeValue},
		"a long value":          {"OTHER", "", fakeValue + long},
		"a NUL":                 {"OTHER", "", fakeValue + "\x00"},
		"new and no value":      {"OTHER", "", ""},
		"another case of a one": {"Api_Token", "", fakeValue},
	} {
		err := s.Set("a", tc.name, tc.description, tc.value)
		if err == nil {
			t.Errorf("%s was taken", name)
		} else if strings.Contains(err.Error(), fakeValue) || strings.HasPrefix(tc.name, "LICH_") && strings.Contains(err.Error(), tc.name) {
			t.Errorf("%s: the error repeats what was typed: %v", name, err)
		}
	}
	if got := environ(t, s, "a"); !slices.Equal(got, []string{"API_TOKEN=one"}) {
		t.Errorf("a refused write changed the file: %q", got)
	}
}

func TestSetHoldsABotToItsLimit(t *testing.T) {
	s := New(t.TempDir())
	for i := range api.BotEnvMax {
		set(t, s, "a", "V_"+string(rune('A'+i)), "", "x")
	}
	if err := s.Set("a", "ONE_MORE", "", "x"); err == nil {
		t.Error("one past the limit was taken")
	}
	set(t, s, "a", "V_A", "", "still editable")
	set(t, s, "b", "ONE_MORE", "", "x")
}

func TestTheFileIsTheOwnersAlone(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	set(t, s, "a", "API_TOKEN", "", fakeValue)
	path := filepath.Join(dir, fileName)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", info.Mode().Perm())
	}
	if err := s.Delete("a", "API_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file outlived its last variable: %v", err)
	}
}

// A dev lich runs on a database of its own, whose bots are not the installed
// one's: sweeping the same file would erase them.
func TestADevLichKeepsAFileOfItsOwn(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LICH_DEV", "")
	installed := New(dir)
	set(t, installed, "a", "API_TOKEN", "", "one")
	t.Setenv("LICH_DEV", "1")
	if err := New(dir).Sweep(func() ([]string, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if got := environ(t, installed, "a"); len(got) != 1 {
		t.Error("a dev lich swept the installed one's variables")
	}
}

func TestSweepErasesWhatNoBotHolds(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	set(t, s, "kept", "API_TOKEN", "", "one")
	set(t, s, "gone", "API_TOKEN", "", fakeValue)
	partial := filepath.Join(dir, fileName+".123.tmp")
	if err := os.WriteFile(partial, []byte(fakeValue), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Sweep(func() ([]string, error) { return nil, errors.New("the database is locked") }); err == nil {
		t.Error("a failed read of the bots went unsaid")
	}
	if len(environ(t, s, "gone")) != 1 {
		t.Fatal("a failed read of the bots erased a variable")
	}
	if err := s.Sweep(func() ([]string, error) { return []string{"kept"}, nil }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil || strings.Contains(string(raw), fakeValue) {
		t.Errorf("the file still holds the value of a bot that is gone (%v)", err)
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Errorf("a partial write was left behind: %v", err)
	}
	if len(environ(t, s, "kept")) != 1 {
		t.Error("the sweep took a bot's variables")
	}
}

func TestADamagedFileIsNeitherQuotedNorOverwritten(t *testing.T) {
	for name, damaged := range map[string]string{
		"cut short": `{"a":[{"name":"API_TOKEN","value":"` + fakeValue,
		"null":      `null`,
		// The decoder's own error quotes a byte of this one.
		"a value out of its quotes": `{"a":[{"name":"API_TOKEN","value":` + fakeValue + `}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, fileName)
			if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
				t.Fatal(err)
			}
			s := New(dir)
			_, listed := s.List("a")
			want := path + " does not hold the bots' variables: repair it, or delete it and set them again"
			for call, err := range map[string]error{
				"List": listed, "Set": s.Set("a", "OTHER", "", "x"), "Delete": s.Delete("a", "API_TOKEN"),
				"Sweep": s.Sweep(func() ([]string, error) { return nil, nil }),
			} {
				if err == nil || err.Error() != want {
					t.Errorf("%s = %v, want %q and nothing of the file", call, err, want)
				}
			}
			if raw, _ := os.ReadFile(path); string(raw) != damaged {
				t.Error("the damaged file was written over")
			}
		})
	}
}
