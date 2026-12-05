package main

import (
	"image"
	"reflect"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func TestModelRuns(t *testing.T) {
	same := func(text string) []modelRun { return []modelRun{{text: text}} }
	changed := func(requested, running string) []modelRun {
		return []modelRun{{text: "Opened on "}, {text: requested, name: true}, {text: ", running "}, {text: running, name: true}}
	}
	cases := []struct {
		name, requested, running string
		want                     []modelRun
	}{
		{"default birth", "", "claude-opus-5-5", same("opus 5.5")},
		{"alias", "opus", "claude-opus-5-5", same("opus 5.5")},
		{"alias with context suffix", "sonnet[1m]", "claude-sonnet-5-5", same("sonnet 5.5")},
		{"snapshot suffix", "claude-haiku-4-5", "claude-haiku-4-5-20251001", same("haiku 4.5")},
		{"full id", "gpt-5.5", "gpt-5.5", same("gpt-5.5")},
		{"alias of another family", "sonnet", "claude-opus-5-5", changed("sonnet", "opus 5.5")},
		{"another version", "claude-opus-4-8", "claude-opus-5-5", changed("opus 4.8", "opus 5.5")},
		{"codex switch", "gpt-5.2", "gpt-5.5", changed("gpt-5.2", "gpt-5.5")},
	}
	for _, c := range cases {
		if got := modelRuns(c.requested, c.running); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: modelRuns(%q, %q) = %+v, want %+v", c.name, c.requested, c.running, got, c.want)
		}
	}
}

func TestTheTooltipNamesTheFolderOnlyAwayFromTheProjectsOwn(t *testing.T) {
	at := func(stored, shown string) sessionView {
		sv := sessionView{path: "/src/app", shown: shown}
		if stored != "" {
			sv.Path, sv.path = stored, stored
		}
		return sv
	}
	for _, c := range []struct {
		sv   sessionView
		want string
	}{
		{at("", "/src/app"), ""},
		{at("", "/src/app/internal/api"), "internal/api"},
		{at("", "/src/app-two"), "/src/app-two"},
		{at("", "/tmp"), "/tmp"},
		{at("/wt/queue", "/wt/queue"), "queue"},
		{at("/wt/queue", "/wt/queue/native"), "queue/native"},
		{at(`C:\wt\queue`, `C:\wt\queue\native`), `queue\native`},
	} {
		if got := tipFolder(&c.sv); got != c.want {
			t.Errorf("stored %q shown %q: folder %q, want %q", c.sv.Path, c.sv.shown, got, c.want)
		}
	}
}

func TestTheTooltipSaysWhatTheSessionIsDoing(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark}
	shell := sessionView{Kind: "shell"}
	for _, c := range []struct {
		sv   sessionView
		word string
		age  time.Duration
	}{
		{sessionView{status: statusBusy, age: 42 * time.Second, aged: true}, "Working", 42 * time.Second},
		{sessionView{status: statusWaiting, age: 3 * time.Minute, aged: true}, "Waiting on you", 3 * time.Minute},
		{sessionView{status: statusDone, unread: true, idle: time.Minute, idled: true}, "Done", time.Minute},
		{sessionView{status: statusDone, idle: 2 * time.Hour, idled: true}, "Idle", 2 * time.Hour},
		{sessionView{}, "Idle", 0},
		{shell, "", 0},
	} {
		word, _, age, aged := statusWord(th, &c.sv)
		if word != c.word || age != c.age || aged != (c.age > 0) {
			t.Errorf("%q: says %q for %v (%v), want %q for %v", c.sv.status, word, age, aged, c.word, c.age)
		}
	}
}

// The row marks a session off the project's base branch with a glyph, and the
// branch's name is the tooltip's alone.
func TestTheRowMarksASessionOffTheBaseBranch(t *testing.T) {
	base := &backend.BaseStatus{Base: "origin/main"}
	worktree := backend.Session{Path: "/wt/queue"}
	for _, c := range []struct {
		name string
		sv   sessionView
		want bool
	}{
		{"on main", sessionView{git: backend.DiffStats{Branch: "main"}, base: base}, false},
		{"another branch", sessionView{git: backend.DiffStats{Branch: "feat"}, base: base}, true},
		{"no remote to tell", sessionView{git: backend.DiffStats{Branch: "feat"}}, false},
		{"a worktree", sessionView{Session: worktree, git: backend.DiffStats{Branch: "feat"}}, true},
		{"no repository", sessionView{Session: worktree}, false},
	} {
		if got := c.sv.offBase(); got != c.want {
			t.Errorf("%s: off the base %v, want %v", c.name, got, c.want)
		}
		s := newSidebar(&ui.Root{})
		c.sv.Label = "Docs"
		r := newFrameRig(image.Pt(300, 40), func(gtx C, th *ui.Theme) { s.cardBody(gtx, th, &c.sv, nil, false) })
		r.frame()
		if b := c.sv.git.Branch; b != "" && r.shows(b) {
			t.Errorf("%s: the row drew the branch's name", c.name)
		}
	}
}
