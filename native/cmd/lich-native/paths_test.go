package main

import (
	"testing"

	"github.com/lichdotdev/lich/native/backend"
)

func TestShortPathKeepsTheLastThreeParts(t *testing.T) {
	cases := []struct{ path, want string }{
		{"/home/u/try/lich-playground", "~/try/lich-playground"},
		{"/home/u", "~"},
		{"/home/u/.local/share/lich/worktrees/e48f04f46a4a/calm-raven", "…worktrees/e48f04f46a4a/calm-raven"},
		{"/srv/a/b/c", "…a/b/c"},
		{`C:\Users\u\.local\share\lich\worktrees\e48f\calm-raven`, `…worktrees\e48f\calm-raven`},
		{`C:\Users\u\code\lich`, `~\code\lich`},
	}
	for _, c := range cases {
		if got := shortPath(c.path); got != c.want {
			t.Errorf("shortPath(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

// A path on a server is shown as that machine's path, never with the key that
// names the server around it.
func TestAServersPathShowsAsItsOwn(t *testing.T) {
	key := backend.Key("box", "/home/u/src/a/b/c")
	if got := displayPath(key); got != "~/src/a/b/c" {
		t.Errorf("displayPath = %q", got)
	}
	if got := shortPath(key); got != "…a/b/c" {
		t.Errorf("shortPath = %q", got)
	}
}

// root's home reads as "~", a folder that only starts with its name does not.
func TestOnlyRootsOwnHomeReadsShort(t *testing.T) {
	for path, want := range map[string]string{"/root": "~", "/root/x": "~/x", "/root-data": "/root-data", "/root-data/x": "/root-data/x"} {
		if got := displayPath(path); got != want {
			t.Errorf("displayPath(%q) = %q, want %q", path, got, want)
		}
	}
}
