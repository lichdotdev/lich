package store

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A preview is markdown for the window to read: its lines stay apart and the
// cut falls far enough that no mark a row shows is left open.
func TestAChannelPreviewKeepsItsMarksWhole(t *testing.T) {
	link := "[the log](https://x.dev/" + strings.Repeat("a", 600) + ") is **ready**"
	for name, c := range map[string]struct {
		text  string
		files []string
		want  string
	}{
		"lines":           {"## Done\n\n- one\n- two\n", nil, "## Done\n\n- one\n- two"},
		"long link first": {link, nil, link},
		"a file alone":    {"", []string{"/drop/__init__.py"}, "`__init__.py`"},
		"nothing":         {" \n ", nil, ""},
	} {
		if got := QuoteText(c.text, c.files); got != c.want {
			t.Errorf("%s: quoted %q, want %q", name, got, c.want)
		}
		svc := botTestStore(t)
		if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "team", Members: []string{"s1"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", At: 10, Kind: api.MessagePost, Text: c.text, Files: c.files}); err != nil {
			t.Fatal(err)
		}
		chans, err := svc.Channels()
		if err != nil || len(chans) != 1 {
			t.Fatalf("channels = %v, %v", chans, err)
		}
		if chans[0].LastText != c.want {
			t.Errorf("%s: the row's %q, want %q", name, chans[0].LastText, c.want)
		}
	}
}
