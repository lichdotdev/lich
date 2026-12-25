package markdown

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// brokenRoom is what is wrong with the rooms around c's inline code, "" for
// nothing: each run is a strut, the room before, its code and the room after.
func brokenRoom(c *markdownCell) string {
	next := roomStrut
	text := 0
	for i, d := range c.decor {
		switch {
		case d.room == roomNone && next == roomTrail:
			if !c.code[i] {
				return fmt.Sprintf("span %d %q stands inside a run and is no code", i, c.spans[i].Content)
			}
			text++
		case d.room == roomNone && next == roomStrut:
			if c.code[i] {
				return fmt.Sprintf("code %q stands outside a run", c.spans[i].Content)
			}
		case d.room != next || d.room == roomTrail && text == 0:
			return fmt.Sprintf("span %d is room %d, want %d", i, d.room, next)
		case d.room == roomStrut:
			next, text = roomLead, 0
		case d.room == roomLead:
			next = roomTrail
		default:
			next = roomStrut
		}
	}
	if next != roomStrut {
		return "a run is left open"
	}
	return ""
}

// layRooms lays src out at each width as a chat does and as a pull request's
// description does, and reports a panic or a run of code left in pieces.
func layRooms(th *ui.Theme, src string, widths []int) (why string) {
	defer func() {
		if e := recover(); e != nil {
			why = fmt.Sprint("panic: ", e)
		}
	}()
	chat := Links{
		Open:     func(string) {},
		Root:     new(ui.Root),
		Paths:    listing("src/main.go"),
		Refs:     &Refs{Look: func(int) (RefMark, bool) { return RefMark{}, true }},
		Mentions: &Mentions{Names: []string{"Atlas"}, Face: func(C, *ui.Theme, string, unit.Dp) {}},
	}
	for _, l := range []Links{chat, {Open: func(string) {}}} {
		cache := Cache{}
		for _, width := range widths {
			gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(width, 4000)}}
			cache.LayoutLinks(gtx, th, "k", src, l)
		}
		for _, c := range cache["k"].cells {
			if broken := brokenRoom(c); broken != "" {
				return broken
			}
		}
	}
	return ""
}

func TestInlineCodeKeepsItsRoomsWholeWhereverItStands(t *testing.T) {
	th := markdownTheme()
	texts := map[string]string{
		"words open an address in code":   "[example.com/`docs`/x](https://example.org) [see `a` or `b`](https://example.com)",
		"two codes side by side":          "[`example.com`<b>`docs`](https://example.com/docs) `a`<b>`b`",
		"a path alone on its line":        "`\nsrc/main.go` and `src/main.go\n` and\n`\nsrc/main.go\n`",
		"code cut by an escaped pipe":     "| [`example.com\\|x`/docs](https://example.com/docs) |\n|---|\n| `src/main.go` |",
		"code ends a link elsewhere":      "[example.com/`docs`](https://example.org)",
		"code opens a link":               "See [`https://example.com`/docs](https://example.com/docs)",
		"code opens a link to a domain":   "Docs: [`example.com`/docs](https://example.com/docs).",
		"code opens a pull's address":     "[`github.com/a/b`/pull/3](https://github.com/a/b/pull/3)",
		"code inside an address":          "[example.com/`docs`/x](https://example.com/docs/x)",
		"code ends a link":                "[example.com/`docs`](https://example.com/docs)",
		"two codes in an address":         "[`example.com`/`docs`](https://example.com/docs)",
		"code in a link of words":         "[the `docs` page](https://example.com/docs)",
		"a link all code":                 "[`example.com/docs`](https://example.com/docs)",
		"a pull's address in code":        "[`https://github.com/a/c/pull/3`](https://github.com/a/c/pull/3)",
		"a link all code elsewhere":       "[`https://google.com`](https://example.org)",
		"a path in a link":                "[`src/main.go:42`](https://example.com) and [see `src/main.go`](https://example.com)",
		"an address opening on a path":    "[`example.com/src/main.go`?a](https://example.com/src/main.go?a)",
		"a path":                          "read `src/main.go:42` and `other/x.go` now",
		"a space in code":                 "a ` ` b [` `](https://example.com) c",
		"a line break in code":            "a `\n` b [`\n`example.com](https://example.com)",
		"backticks alone":                 "a `` b [``](https://example.com) c ``` `",
		"struck and bold around":          "~~**[`example.com`/docs](https://example.com/docs)**~~ and **`x`** ~~`y`~~",
		"in a heading":                    "## See [`example.com`/docs](https://example.com/docs) `x`",
		"in a list":                       "- [`example.com`/docs](https://example.com/docs)\n  - `a b c`",
		"in a table":                      "| a | `b` |\n|---|--:|\n| [`example.com`/docs](https://example.com/docs) | `src/main.go` |",
		"in a quote with a name and a #3": "> @Atlas see #3 in `x` [`example.com`/#3](https://example.com/#3)",
	}
	for name, src := range texts {
		for _, widths := range [][]int{{600, 90, 600}, {40, 41, 57}} {
			if why := layRooms(th, src, widths); why != "" {
				t.Errorf("%s at %v: %s\n%q", name, widths, why, src)
				break
			}
		}
		// as it streams in, cut after every rune
		for i := range src {
			if why := layRooms(th, src[:i], []int{150}); why != "" {
				t.Errorf("%s, streamed: %s\n%q", name, why, src[:i])
				break
			}
		}
	}
}
