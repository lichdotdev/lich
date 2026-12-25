package markdown

import (
	"slices"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/text"

	"github.com/lichdotdev/lich/native/ui"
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
