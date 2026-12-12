//go:build darwin

package sandbox

import (
	"slices"
	"strings"
	"testing"
)

func testSpec() Spec {
	return Spec{
		Home:      "/Users/u",
		Cwd:       "/Users/u/work/repo",
		GitCommon: "/Users/u/work/main/.git",
		Write:     []string{"/Users/u/.claude"},
		Read:      []string{"/Users/u/.config"},
	}
}

// lineOf is the index of the first profile line containing needle, or -1.
func lineOf(profile, needle string) int {
	return slices.IndexFunc(strings.Split(profile, "\n"), func(line string) bool {
		return strings.Contains(line, needle)
	})
}

// The last matching rule wins in SBPL, so the two denials have to come before
// the paths they carve exceptions out of. Reversed, the profile parses, runs,
// and confines nothing.
func TestProfileDeniesBeforeItAllows(t *testing.T) {
	profile := seatbeltProfile(testSpec())

	denyWrite := lineOf(profile, "(deny file-write*)")
	denyRead := lineOf(profile, `(deny file-read* (subpath "/Users/u")`)
	if denyWrite < 0 || denyRead < 0 {
		t.Fatalf("a denial is missing:\n%s", profile)
	}
	for _, allowed := range []string{"/Users/u/.config", "/Users/u/.claude", "/Users/u/work/repo"} {
		at := lineOf(profile, allowed)
		if at < 0 {
			t.Errorf("%s is in no rule:\n%s", allowed, profile)
			continue
		}
		if at < denyWrite || at < denyRead {
			t.Errorf("%s is allowed at line %d, before a denial (%d, %d)", allowed, at, denyWrite, denyRead)
		}
	}
}

// Readable is written before writable, so a path in both ends up writable.
func TestProfileGivesTheCheckoutWriteAccess(t *testing.T) {
	profile := seatbeltProfile(testSpec())
	read := lineOf(profile, "(allow file-read* (subpath")
	write := lineOf(profile, "(allow file-read* file-write* (subpath")
	if read < 0 || write < 0 {
		t.Fatalf("an allowance is missing:\n%s", profile)
	}
	if write < read {
		t.Errorf("the writable rule at %d is overridden by the read-only rule at %d", write, read)
	}
	if !strings.Contains(profile, `file-write* (subpath "/Users/u/work/repo")`) {
		t.Errorf("the checkout is not writable:\n%s", profile)
	}
	if !strings.Contains(profile, `(subpath "/Users/u/work/main/.git")`) {
		t.Errorf("the git common directory is not writable:\n%s", profile)
	}
}

// A directory name is something the user typed. A quote in one would close the
// string and continue the policy as code.
func TestProfileEscapesPaths(t *testing.T) {
	spec := testSpec()
	spec.Cwd = `/Users/u/we"ird\path`
	profile := seatbeltProfile(spec)
	if !strings.Contains(profile, `(subpath "/Users/u/we\"ird\\path")`) {
		t.Errorf("a quote or backslash reached the policy unescaped:\n%s", profile)
	}
}

// An operation list with no subpaths is a syntax error, and a profile that
// fails to parse takes the session with it.
func TestProfileOmitsEmptyRules(t *testing.T) {
	profile := seatbeltProfile(Spec{Home: "/Users/u", Cwd: "/Users/u/work/repo"})
	if strings.Contains(profile, "(allow file-read*)") {
		t.Errorf("an empty rule reached the policy:\n%s", profile)
	}
	for line := range strings.SplitSeq(profile, "\n") {
		if strings.HasSuffix(line, "*") {
			t.Errorf("rule %q names no path:\n%s", line, profile)
		}
	}
}

func TestWrapPassesTheProfileAndTheCommand(t *testing.T) {
	if !Available() {
		t.Skip("sandbox-exec is not installed")
	}
	bin, args, err := Wrap(testSpec(), "claude", []string{"--model", "opus"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != seatbeltBin {
		t.Fatalf("Wrap ran %q, want %q", bin, seatbeltBin)
	}
	if len(args) < 4 || args[0] != "-p" {
		t.Fatalf("no inline profile in %v", args)
	}
	want := []string{"claude", "--model", "opus"}
	if got := args[2:]; !slices.Equal(got, want) {
		t.Errorf("command = %v, want %v", got, want)
	}
}

// The last rule wins, so what Read gave and Hidden takes back has to be denied
// after the read allowance and before the session's own paths are allowed back.
func TestProfileHidesBetweenReadAndTheSessionsOwn(t *testing.T) {
	spec := testSpec()
	spec.Hidden = []string{"/Users/u/.config/lich"}
	spec.Session = []string{"/Users/u/.config/lich/plugin"}
	spec.Write = append(spec.Write, "/Users/u/.config/lich/profiles/work")
	profile := seatbeltProfile(spec)

	read := lineOf(profile, `(allow file-read* (subpath "/Users/u/.config")`)
	hidden := lineOf(profile, `(deny file-read* file-write* (subpath "/Users/u/.config/lich")`)
	own := lineOf(profile, `(subpath "/Users/u/.config/lich/plugin")`)
	writable := lineOf(profile, `(subpath "/Users/u/.config/lich/profiles/work")`)
	if read < 0 || hidden < 0 || own < 0 || writable < 0 {
		t.Fatalf("a rule is missing:\n%s", profile)
	}
	if !(read < hidden && hidden < own && hidden < writable) {
		t.Errorf("rules out of order (read %d, hidden %d, own %d, writable %d):\n%s", read, hidden, own, writable, profile)
	}
}

// A checkout on the home allows everything under it, so what Hidden denied is
// denied again after it, and the session's own paths in there allowed again.
func TestProfileHidesAgainAfterACheckoutAroundIt(t *testing.T) {
	spec := testSpec()
	spec.Cwd = "/Users/u"
	spec.Hidden = []string{"/Users/u/.config/lich"}
	spec.Session = []string{"/Users/u/.config/lich/plugin"}
	spec.Write = append(spec.Write, "/Users/u/.config/lich/artifacts/s1")
	lines := strings.Split(strings.TrimSpace(seatbeltProfile(spec)), "\n")

	want := []string{
		`(deny file-read* file-write* (subpath "/Users/u/.config/lich"))`,
		`(allow file-read* (subpath "/Users/u/.config/lich/plugin"))`,
		`(allow file-read* file-write* (subpath "/Users/u/.config/lich/artifacts/s1"))`,
	}
	if got := lines[len(lines)-len(want):]; !slices.Equal(got, want) {
		t.Errorf("the profile ends on\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
