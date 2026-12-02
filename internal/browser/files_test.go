package browser

import (
	"errors"
	"slices"
	"testing"
)

func TestFileSinkPicksInTheInputsMode(t *testing.T) {
	errPick := errors.New("no zenity")
	for _, c := range []struct {
		name      string
		watching  bool
		multiple  bool
		one       string
		many      []string
		err       error
		want      []string
		wantTitle string
	}{
		{"one file", true, false, "/a.png", nil, nil, []string{"/a.png"}, chooseFileTitle},
		{"many files", true, true, "", []string{"/a.png", "/b.png"}, nil, []string{"/a.png", "/b.png"}, chooseFilesTitle},
		{"canceled", true, false, "", nil, nil, nil, chooseFileTitle},
		{"picker failed", true, false, "", nil, errPick, nil, chooseFileTitle},
		{"no pane shows the page", false, false, "/a.png", nil, nil, nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newService(nil, nil, nil, idleAfter)
			var title string
			s.SetPicker(func(tt string) (string, error) { title = tt; return c.one, c.err },
				func(tt string) ([]string, error) { title = tt; return c.many, c.err })
			got, err := s.fileSink(&session{watching: c.watching})(c.multiple)
			if !errors.Is(err, c.err) || !slices.Equal(got, c.want) || title != c.wantTitle {
				t.Fatalf("got %v, %v under title %q; want %v, %v under %q", got, err, title, c.want, c.err, c.wantTitle)
			}
		})
	}
}

func TestFileSinkWithoutAPickerLeavesTheInput(t *testing.T) {
	s := newService(nil, nil, nil, idleAfter)
	if got, err := s.fileSink(&session{watching: true})(false); got != nil || err != nil {
		t.Fatalf("got %v, %v; want nothing", got, err)
	}
}
