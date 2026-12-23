//go:build !windows

package bots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/project"
)

// The filters of the events that read more than the pull request itself, on
// the real forge reader with gh faked on PATH.
func TestPullRequestFiltersHoldOnEveryEvent(t *testing.T) {
	const pr = `[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true,"headRefOid":"abc",
	  "statusCheckRollup":[{"name":"test","status":"COMPLETED","conclusion":"FAILURE"}],
	  "comments":[{"id":"c1","author":{"login":"bo"},"body":"why?"}],
	  "latestReviews":[{"author":{"login":"bo"},"state":"APPROVED","submittedAt":"t1"}]}]`
	// Like gh, the fake answers only the fields it was asked for.
	fields := map[string]string{"baseRefName": `"baseRefName":"main",`, "labels": `"labels":[{"name":"bug"}],`, "isDraft": `"isDraft":true,`}
	for _, event := range []string{api.EventChecksFailed, api.EventPRComment, api.EventMyPRReviewed} {
		for name, c := range map[string]struct {
			filter api.RoutineFilter
			wakes  int
		}{
			"its base":      {api.RoutineFilter{Base: "main", Drafts: true}, 1},
			"another base":  {api.RoutineFilter{Base: "dev", Drafts: true}, 0},
			"its label":     {api.RoutineFilter{Label: "bug", Drafts: true}, 1},
			"another label": {api.RoutineFilter{Label: "p1", Drafts: true}, 0},
			"no drafts":     {api.RoutineFilter{}, 0},
		} {
			t.Run(event+"/"+name, func(t *testing.T) {
				dir := t.TempDir()
				list := filepath.Join(dir, "list.json")
				script := "#!/bin/sh\nout=$(cat '" + list + "')\n"
				for field, text := range fields {
					script += `case "$*" in *` + field + `*) ;; *) out=$(printf '%s' "$out" | sed 's/` + strings.NewReplacer("[", `\[`, "]", `\]`).Replace(text) + `//') ;; esac` + "\n"
				}
				script += `printf '%s' "$out"` + "\n"
				write(t, filepath.Join(dir, "gh"), script, 0o700)
				write(t, list, "[]", 0o600)
				t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

				r := newRig(t, "ada")
				r.bot(t, "ada")
				r.SetForge(project.New(nil))
				r.routine(t, "ada", api.Routine{Event: event, Every: api.EventEveryDefault, Filter: c.filter})
				r.advance(2 * time.Minute)
				write(t, list, pr, 0o600)
				r.advance(2 * time.Minute)
				if got := wakes(r); len(got) != c.wakes {
					t.Errorf("woke %d times, want %d: %q", len(got), c.wakes, got)
				}
			})
		}
	}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}
