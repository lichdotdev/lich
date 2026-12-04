package main

import (
	"testing"

	"github.com/lichdotdev/lich/native/backend"
)

// A thread shows the last lines of GitHub's hunk, numbered as the hunk is.
func TestThreadPatchNumbersTheTailOfItsHunk(t *testing.T) {
	cases := []struct{ name, hunk, want string }{
		{"whole when short", "@@ -1,2 +1,2 @@ func x\n ctx\n-old\n+new", "--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n ctx\n-old\n+new\n"},
		{"its tail when long", "@@ -10,4 +20,6 @@\n a\n-b\n+c\n d\n+e\n+f\n g", "--- a/a.go\n+++ b/a.go\n@@ -12,2 +22,4 @@\n d\n+e\n+f\n g\n"},
		{"a side with no lines", "@@ -0,0 +1,2 @@\n+a\n+b", "--- a/a.go\n+++ b/a.go\n@@ -0,0 +1,2 @@\n+a\n+b\n"},
		{"no header", "+a\n+b", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := threadPatch("a.go", c.hunk)
			if got != c.want {
				t.Fatalf("patch = %q, want %q", got, c.want)
			}
			if got == "" {
				return
			}
			if files, err := parsePatchFiles(gitPatch(got)); err != nil || len(files) != 1 {
				t.Errorf("the diff view reads %d files of it: %v", len(files), err)
			}
		})
	}
}

// GitHub keeps CHANGES_REQUESTED until the reviewer moves, so the threads say
// whose move it is.
func TestReviewerStateFollowsTheThreads(t *testing.T) {
	th := testTheme()
	asked := backend.PRReviewer{Login: "lia", State: "CHANGES_REQUESTED"}
	cases := []struct {
		name        string
		r           backend.PRReviewer
		open, total int
		note        string
	}{
		{"open threads", asked, 2, 3, "2 of 3 threads open"},
		{"every thread resolved", asked, 0, 3, "all threads resolved"},
		{"no threads", asked, 0, 0, "requested changes"},
		{"not answered yet", backend.PRReviewer{Login: "rui"}, 2, 3, "review requested"},
		{"approved", backend.PRReviewer{Login: "rui", State: "APPROVED"}, 2, 3, "approved"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, note := reviewerState(th, c.r, c.open, c.total); note != c.note {
				t.Errorf("note = %q, want %q", note, c.note)
			}
		})
	}
}
