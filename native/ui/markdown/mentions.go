package markdown

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/x/richtext"

	"github.com/lichdotdev/lich/native/ui"
)

// Mentions makes the @names a body writes in prose a face and the name: Face
// draws name's, side square. What is selected and copied stays @name.
type Mentions struct {
	Names []string
	Face  func(gtx C, th *ui.Theme, name string, side unit.Dp)
}

const (
	// mentionRoom is what a face stands in: two figure spaces and a no-break
	// space, none of which a line breaks after, so the face stays by its name.
	mentionRoom = "\u2007\u2007\u00a0"
	// mentionSide is a face's side.
	mentionSide = 18
)

// markMentions cuts each @name of prose into a span of its own, the @ given
// way to the room of a face. Code, links and addresses are left as written.
func markMentions(th *ui.Theme, blocks []markdownBlock, names []string) {
	// the longest name first: "@Bots Engineer" is not a member called Bots
	names = slices.SortedStableFunc(slices.Values(names), func(a, b string) int { return len(b) - len(a) })
	for i := range blocks {
		b := &blocks[i]
		if b.panel {
			continue
		}
		if b.prose != nil {
			b.prose.markMentions(th, names)
		}
		if b.table != nil {
			for _, row := range b.table.rows {
				for _, c := range row {
					c.markMentions(th, names)
				}
			}
		}
		if b.list != nil {
			for j := range b.list.items {
				markMentions(th, b.list.items[j].blocks, names)
			}
		}
		markMentions(th, b.blocks, names)
	}
}

// plain is whether span i of c is prose a name may be written in.
func (c *markdownCell) plain(i int) bool {
	return !c.code[i] && c.decor[i] == decoration{} && !c.spans[i].Interactive
}

func (c *markdownCell) markMentions(th *ui.Theme, names []string) {
	var spans []richtext.SpanStyle
	var code []bool
	var decor []decoration
	add := func(i int, content string, d decoration) {
		s := c.spans[i].DeepCopy()
		s.Content = content
		if d.mention != "" {
			s.Color, s.Font.Weight = th.Foreground, font.Medium
		}
		spans, code, decor = append(spans, s), append(code, c.code[i]), append(decor, d)
	}
	before := ' '
	for i := 0; i < len(c.spans); i++ {
		text := c.spans[i].Content
		if !c.plain(i) {
			add(i, text, c.decor[i])
			before, _ = utf8.DecodeLastRuneInString(text)
			continue
		}
		// the parser cuts prose where it likes: a name may run across spans
		for i+1 < len(c.spans) && c.plain(i+1) && c.spans[i+1].Font == c.spans[i].Font && c.spans[i+1].Color == c.spans[i].Color && c.spans[i+1].Size == c.spans[i].Size {
			i++
			text += c.spans[i].Content
		}
		done := 0
		for _, m := range findMentions(text, before, names) {
			if m.at > done {
				add(i, text[done:m.at], decoration{})
			}
			done = m.at + 1 + len(m.name)
			add(i, mentionRoom+m.name, decoration{mention: m.name, lead: utf8.RuneCountInString(mentionRoom)})
		}
		if done < len(text) {
			add(i, text[done:], decoration{})
		}
		before, _ = utf8.DecodeLastRuneInString(text)
	}
	c.spans, c.code, c.decor = spans, code, decor
}

// mention is an @name in a text: where its @ stands, and the name as written.
type mention struct {
	at   int
	name string
}

// findMentions are the names text calls with @, before being the rune it
// follows: an @ inside a word or after a path's mark is an address.
func findMentions(text string, before rune, names []string) []mention {
	var found []mention
	for at := 0; at < len(text); at++ {
		if text[at] != '@' {
			continue
		}
		prev := before
		if at > 0 {
			prev, _ = utf8.DecodeLastRuneInString(text[:at])
		}
		name := mentionAt(text[at+1:], names)
		if name == "" || wordRune(prev) || strings.ContainsRune("./-+@", prev) {
			continue
		}
		found = append(found, mention{at, name})
		at += len(name)
	}
	return found
}

// mentionAt is the name text opens with as a whole word, as written there, ""
// for none; the backend matches it so (internal/bots mentioned).
func mentionAt(text string, names []string) string {
	for _, name := range names {
		if name == "" || len(text) < len(name) || !strings.EqualFold(text[:len(name)], name) {
			continue
		}
		if next, _ := utf8.DecodeRuneInString(text[len(name):]); !wordRune(next) {
			return text[:len(name)]
		}
	}
	return ""
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
