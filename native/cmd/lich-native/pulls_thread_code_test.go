package main

import (
	"testing"

	"github.com/lichdotdev/lich/native/backend"
)

// A thread's code starts at its first line: the lines of the file above the
// hunk take no row, having nothing to expand them.
func TestThreadCodeStartsAtTheHunk(t *testing.T) {
	u, r := pullsDetailShown(t)
	height := func(id, hunk string) int {
		thread := backend.PRReviewThread{ID: id, Path: "a.go", Comments: []backend.PRThreadComment{{DiffHunk: hunk}}}
		return u.pulls.view.threadCode(fitContext(600), r.theme, u.pulls, thread).Size.Y
	}
	top := height("top", "@@ -1,2 +1,2 @@\n ctx\n-old\n+new")
	deep := height("deep", "@@ -40,2 +40,2 @@\n ctx\n-old\n+new")
	if top == 0 || deep != top {
		t.Errorf("the code of a hunk at line 40 is %dpx tall, one at line 1 %dpx", deep, top)
	}
}
