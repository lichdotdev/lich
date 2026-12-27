package project

import (
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func TestWriters(t *testing.T) {
	t.Parallel()
	const ghCall, glabCall = "api --paginate repos/{owner}/{repo}/collaborators?permission=push&per_page=100", "api --paginate projects/:id/members/all?per_page=100"
	ghPage := `[{"login":"ada","permissions":{"push":true}},{"login":"reader","permissions":{"push":false}},{"login":"odd"}]`
	glPage := `[{"username":"ada","name":"mallory","state":"active","access_level":30},{"username":"owner","state":"active","access_level":50},
	  {"username":"reporter","state":"active","access_level":20},{"username":"gone","state":"blocked","access_level":40}]`
	for name, c := range map[string]struct {
		forge func(out string) forge
		out   string
		want  []string
	}{
		"github":           {ghFor(ghCall), ghPage, []string{"ada"}},
		"github two pages": {ghFor(ghCall), ghPage + `[{"login":"bo","permissions":{"push":true}}]`, []string{"ada", "bo"}},
		"gitlab":           {glabFor(glabCall), glPage, []string{"ada", "owner"}},
	} {
		if got, err := c.forge(c.out).writers("/w"); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, %v; want %v", name, got, err, c.want)
		}
		if got, err := c.forge(`{"message":"no"}`).writers("/w"); err == nil {
			t.Errorf("%s: an answer that is no list read as %v", name, got)
		}
	}
	if got, err := ghFor("another call")(ghPage).writers("/w"); err == nil {
		t.Errorf("a failed call read as %v", got)
	}
	if got, err := glabFor("another call")(glPage).writers("/w"); err == nil {
		t.Errorf("a failed call read as %v", got)
	}
}

func TestDefaultBranch(t *testing.T) {
	t.Parallel()
	for name, forge := range map[string]func(string) forge{
		"github": ghFor("api repos/{owner}/{repo}"), "gitlab": glabFor("api projects/:id"),
	} {
		if got, err := forge(`{"default_branch":"trunk"}`).defaultBranch("/w"); err != nil || got != "trunk" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		for _, bad := range []string{`{}`, `x`} {
			if got, err := forge(bad).defaultBranch("/w"); err == nil {
				t.Errorf("%s: %s read as %q", name, bad, got)
			}
		}
	}
	for name, f := range map[string]forge{"github": ghFor("another call")(""), "gitlab": glabFor("another call")("")} {
		if got, err := f.defaultBranch("/w"); err == nil {
			t.Errorf("%s: a failed call read as %q", name, got)
		}
	}
}

// A run on a fork answers to the fork's owner, whoever caused it or ran it
// again.
func TestWhoAFinishedRunAnswersTo(t *testing.T) {
	t.Parallel()
	const own = `"repository":{"full_name":"o/r","owner":{"login":"o"}},"head_branch":"main",`
	for name, c := range map[string]struct {
		run, starter string
		fork         bool
	}{
		"its own branch": {own + `"head_repository":{"full_name":"o/r","owner":{"login":"o"}},"actor":{"login":"ada"}`, "ada", false},
		"run again by a maintainer": {own + `"head_repository":{"full_name":"o/r","owner":{"login":"o"}},"actor":{"login":"app[bot]"},
		  "triggering_actor":{"login":"ada"}`, "app[bot]", false},
		"a fork, labelled by a maintainer": {own + `"head_repository":{"full_name":"mallory/r","owner":{"login":"mallory"}},"actor":{"login":"ada"}`, "mallory", true},
		"a deleted fork":                   {own + `"head_repository":null,"actor":{"login":"ada"}`, "", true},
	} {
		news, err := withGH(&fakeGH{out: []byte(`{"workflow_runs":[{` + c.run + `}]}`)}).Events("/w", api.EventRunFinished)
		if err != nil || len(news) != 1 || news[0].Starter != c.starter || news[0].Fork != c.fork {
			t.Errorf("%s: %+v, %v; want %q, fork %v", name, news, err, c.starter, c.fork)
		}
	}
}

func TestWritersSupported(t *testing.T) {
	t.Parallel()
	gitlab, _ := repoWithRemote(t, "origin", "https://gitlab.com/o/r.git")
	github, _ := repoWithRemote(t, "origin", "https://github.com/o/r.git")
	s := New(nil)
	for _, event := range api.RoutineEvents {
		if err := s.WritersSupported(github, event); err != nil {
			t.Errorf("GitHub %s: %v", event, err)
		}
		if err := s.WritersSupported(gitlab, event); (err != nil) != (event == api.EventRunFinished) {
			t.Errorf("GitLab %s: %v", event, err)
		}
	}
}

// ghFor and glabFor are a forge that answers call alone.
func ghFor(call string) func(string) forge {
	return func(out string) forge {
		f := newFakeGLab().on(call, []byte(out))
		return githubForge{s: &Service{runner: func(timeout time.Duration, dir, _ string, args ...string) ([]byte, error) {
			return f.run(timeout, dir, args...)
		}}}
	}
}

func glabFor(call string) func(string) forge {
	return func(out string) forge { return gitlabForge{run: newFakeGLab().on(call, []byte(out)).run} }
}
