package browser

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestReadNamesTheConsoleErrorsSinceTheLastAnswerOnce(t *testing.T) {
	s, launch, _ := viewService(t)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	p := launch.pages[0]
	p.onConsoleError("Uncaught TypeError: x is undefined")
	p.onConsoleError("boom")
	info, err := s.Read(t.Context(), api.BrowserInfoOptions{ID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Uncaught TypeError: x is undefined", "boom"}
	if !reflect.DeepEqual(info.ConsoleErrors, want) || info.ConsoleErrorsMore != 0 {
		t.Fatalf("read reported %q (+%d), want %q", info.ConsoleErrors, info.ConsoleErrorsMore, want)
	}
	again, err := s.Read(t.Context(), api.BrowserInfoOptions{ID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.ConsoleErrors) != 0 {
		t.Fatalf("a second read repeated %q", again.ConsoleErrors)
	}
}

func TestClickAndPressAnswerWithTheConsoleErrorsTheyCaused(t *testing.T) {
	s, launch, _ := viewService(t)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	p := launch.pages[0]
	p.onClick = func() { p.onConsoleError("from click") }
	clicked, err := s.ClickAt(t.Context(), api.BrowserClickOptions{ID: "s", Selector: "#b"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(clicked.ConsoleErrors, []string{"from click"}) {
		t.Fatalf("click reported %q", clicked.ConsoleErrors)
	}
	p.onConsoleError("before press")
	pressed, err := s.PressKey(t.Context(), api.BrowserPressOptions{ID: "s", Key: "Enter"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pressed.ConsoleErrors, []string{"before press"}) {
		t.Fatalf("press reported %q", pressed.ConsoleErrors)
	}
}

func TestConsoleErrorsPastTheCapAreCountedNotKept(t *testing.T) {
	s, launch, _ := viewService(t)
	if _, err := s.Open("s", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	p := launch.pages[0]
	for i := range consoleErrorMax + 3 {
		p.onConsoleError(fmt.Sprintf("e%d", i))
	}
	info, err := s.Read(t.Context(), api.BrowserInfoOptions{ID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if len(info.ConsoleErrors) != consoleErrorMax || info.ConsoleErrors[0] != "e0" || info.ConsoleErrorsMore != 3 {
		t.Fatalf("read reported %q (+%d), want the first %d and 3 more", info.ConsoleErrors, info.ConsoleErrorsMore, consoleErrorMax)
	}
	again, err := s.Read(t.Context(), api.BrowserInfoOptions{ID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if again.ConsoleErrorsMore != 0 {
		t.Fatalf("the count of more errors was reported again: %d", again.ConsoleErrorsMore)
	}
}

func TestConsoleTextIsOneLineCutToItsLimit(t *testing.T) {
	long := strings.Repeat("é", consoleTextMax+10)
	got := consoleLine(long)
	if n := len([]rune(got)); n != consoleTextMax+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("cut to %d runes (%q...), want %d and an ellipsis", n, got[:8], consoleTextMax+1)
	}
	if got := consoleLine("  a\n\tb  c "); got != "a b c" {
		t.Fatalf("got %q, want the whitespace folded", got)
	}
}
