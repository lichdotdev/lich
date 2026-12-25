package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A member called with @ is marked, matched as the backend matches it, never
// inside code, a link or an address, and what is copied stays @name.
func TestMentions(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(gofont.Collection()))}
	names := []string{"Bots", "Bots Engineer", "ada", "a_b c"}
	cases := []struct {
		name, src string
		want      []string
		read      string
	}{
		{"the longest name", "ask @Bots Engineer, then @bots", []string{"Bots Engineer", "bots"}, "ask @Bots Engineer, then @bots"},
		{"a whole word only", "@adam and @ada_x and @ada2", nil, "@adam and @ada_x and @ada2"},
		{"punctuation ends it", "(@ada) @ada: @Ada.", []string{"ada", "ada", "Ada"}, "(@ada) @ada: @Ada."},
		{"a name the parser cuts", "hi @a_b c now", []string{"a_b c"}, "hi @a_b c now"},
		{"in bold, a list and a table", "**@ada**\n\n- @ada\n\n| x |\n|---|\n| @ada |", []string{"ada", "ada", "ada"}, ""},
		{"never in code", "`@ada` and\n\n```\n@ada\n```", nil, ""},
		{"never in a link or an address", "[@ada](https://x.dev) https://x.dev/@ada me@ada.com me@ada dir/@ada", nil, ""},
		{"a member that left stays written", "@cleber hi", nil, "@cleber hi"},
	}
	for _, tc := range cases {
		blocks := renderBlocks(th, tc.src)
		markMentions(th, blocks, names)
		var got []string
		read := ""
		eachCell(blocks, func(c *markdownCell) {
			for _, d := range c.decor {
				if d.mention != "" {
					got = append(got, d.mention)
				}
			}
			read += c.visibleText(0, len([]rune(c.cellText())))
		})
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: marked %q, want %q", tc.name, got, tc.want)
		}
		if tc.read != "" && read != tc.read {
			t.Errorf("%s: copies %q, want %q", tc.name, read, tc.read)
		}
	}
}

// A mention, a file and a link share a line: each is drawn with its own mark,
// only the file and the link open, and the copy gives all three as written.
func TestAMentionAFileAndALinkShareALine(t *testing.T) {
	r := newSelectRig(t, "@ada `lib/app.go` https://www.x.io/a")
	var faces, files []string
	r.mentions = &Mentions{Names: []string{"ada"}, Face: func(_ C, _ *ui.Theme, name string, _ unit.Dp) { faces = append(faces, name) }}
	r.paths = &Paths{Link: func(string) bool { return true }, Open: func(p string) { files = append(files, p) }, Version: 1}
	r.frame()
	cell := r.cell(0)
	if !slices.Equal(faces, []string{"ada"}) {
		t.Errorf("faces drawn %q, want ada's", faces)
	}
	var marks []*icons.Icon
	for _, d := range cell.decor {
		if d.icon != nil {
			marks = append(marks, d.icon)
		}
	}
	if !slices.Equal(marks, []*icons.Icon{icFile, icGlobe}) {
		t.Errorf("marks %v, want the file's and the link's", marks)
	}
	at := func(word string) f32.Point {
		before, _, ok := strings.Cut(cell.cellText(), word)
		if !ok {
			t.Fatalf("%q is not drawn in %q", word, cell.cellText())
		}
		return r.runeAt(utf8.RuneCountInString(before))
	}
	for _, word := range []string{"ada", "app.go", "x.io"} {
		r.at += time.Second
		r.click(at(word), 0)
		r.frame()
	}
	if !slices.Equal(files, []string{"lib/app.go"}) || !slices.Equal(r.opened, []string{"https://www.x.io/a"}) {
		t.Errorf("opened files %q and links %q", files, r.opened)
	}
	r.at += time.Second
	for range 3 {
		r.click(at("ada"), 0)
	}
	if got, want := r.copied(), "@ada lib/app.go https://www.x.io/a"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}
