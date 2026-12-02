package browser

import "testing"

func TestKeyNamedAcceptsNamedKeysAndAliases(t *testing.T) {
	cases := []struct {
		in   string
		want domKey
	}{
		{"Enter", domKey{"Enter", "Enter"}},
		{"return", domKey{"Enter", "Enter"}},
		{"Tab", domKey{"Tab", "Tab"}},
		{"Esc", domKey{"Escape", "Escape"}},
		{"Escape", domKey{"Escape", "Escape"}},
		{"Arrow-Down", domKey{"ArrowDown", "ArrowDown"}},
		{"arrow_up", domKey{"ArrowUp", "ArrowUp"}},
		{"Space", domKey{" ", "Space"}},
		{"  ENTER  ", domKey{"Enter", "Enter"}},
	}
	for _, c := range cases {
		got, err := keyNamed(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("%q → %q, want %q", c.in, got, c.want)
		}
	}
}

func TestKeyNamedRejectsUnknownAndEmpty(t *testing.T) {
	if _, err := keyNamed(""); err == nil {
		t.Fatal("empty key was allowed")
	}
	if _, err := keyNamed("Ctrl+C"); err == nil {
		t.Fatal("chord was allowed")
	}
	if _, err := keyNamed("hello"); err == nil {
		t.Fatal("text was allowed through press")
	}
}
