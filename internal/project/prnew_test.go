package project

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// publishedRepo is a clone on branch feat/x, pushed, two commits over main.
func publishedRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	origin, repo := filepath.Join(root, "origin.git"), filepath.Join(root, "repo")
	gitIn(t, root)("init", "--quiet", "--bare", "--initial-branch=main", origin)
	gitIn(t, root)("clone", "--quiet", origin, repo)
	git := gitIn(t, repo)
	git("checkout", "--quiet", "-B", "main")
	git("commit", "--quiet", "--allow-empty", "-m", "first")
	git("push", "--quiet", "-u", "origin", "main")
	git("remote", "set-head", "origin", "main")
	git("branch", "release")
	git("push", "--quiet", "origin", "release")
	git("checkout", "--quiet", "-b", "feat/x")
	putFile(t, filepath.Join(repo, "a.txt"), "a\n")
	git("add", "a.txt")
	git("commit", "--quiet", "-m", "add a", "-m", "the body of a")
	git("commit", "--quiet", "--allow-empty", "-m", "second")
	git("push", "--quiet", "-u", "origin", "feat/x")
	return repo
}

func putFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPullRequestForm(t *testing.T) {
	t.Parallel()
	repo := publishedRepo(t)
	s := withGH(&fakeGH{})
	form, err := s.PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo})
	if err != nil {
		t.Fatal(err)
	}
	if form.Base != "main" || form.Commits != 2 || !slices.Equal(form.Bases, []string{"main", "release"}) || form.Template != "" {
		t.Fatalf("form = %+v", form)
	}

	gitIn(t, repo)("config", "branch.feat/x.gh-merge-base", "release")
	if form, _ = s.PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo}); form.Base != "release" {
		t.Errorf("the configured base: %+v", form)
	}
	// The branch itself is never its own base.
	form, _ = s.PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo, Base: "feat/x"})
	if form.Base == "feat/x" {
		t.Errorf("offered itself as the base: %+v", form)
	}

	gitIn(t, repo)("checkout", "--quiet", "--detach")
	if _, err := s.PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo}); err == nil {
		t.Error("a detached HEAD has no pull request to open")
	}
}

func TestPullRequestTemplate(t *testing.T) {
	t.Parallel()
	for _, name := range []string{".github/PULL_REQUEST_TEMPLATE.md", ".github/pull_request_template.md",
		"pull_request_template.md", "docs/pull_request_template.md"} {
		repo := publishedRepo(t)
		putFile(t, filepath.Join(repo, name), "## What\n")
		form, err := withGH(&fakeGH{}).PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo})
		if err != nil || form.Template != "## What" {
			t.Errorf("%s: template %q, %v", name, form.Template, err)
		}
	}

	t.Run("a link out of the checkout is not read", func(t *testing.T) {
		repo := publishedRepo(t)
		secret := filepath.Join(t.TempDir(), "secret")
		putFile(t, secret, "token")
		if err := os.MkdirAll(filepath.Join(repo, ".github"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(secret, filepath.Join(repo, ".github", "pull_request_template.md")); err != nil {
			t.Skip("no symlinks here:", err)
		}
		form, _ := withGH(&fakeGH{}).PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo})
		if form.Template != "" {
			t.Errorf("read %q through a link", form.Template)
		}
	})

	t.Run("GitLab reads its own", func(t *testing.T) {
		repo := publishedRepo(t)
		gitIn(t, repo)("remote", "set-url", "origin", "https://gitlab.com/g/p.git")
		putFile(t, filepath.Join(repo, ".gitlab/merge_request_templates/Default.md"), "gl")
		putFile(t, filepath.Join(repo, ".github/pull_request_template.md"), "gh")
		form, _ := withGH(&fakeGH{}).PullRequestForm(t.Context(), api.PullRequestFormOptions{Path: repo})
		if form.Template != "gl" {
			t.Errorf("template %q", form.Template)
		}
	})
}

// ghCreate records the create call and the body file it named, and answers
// the reads that follow a failure.
type ghCreate struct {
	createOut  string
	createErr  error
	viewOut    string
	args, body []string
	creates    int
}

func (g *ghCreate) run(_ time.Duration, _, _ string, args ...string) ([]byte, error) {
	if len(args) > 1 && args[1] == "create" {
		g.creates++
		g.args = args
		for _, a := range args {
			if file, ok := strings.CutPrefix(a, "--body-file="); ok {
				data, err := os.ReadFile(file)
				if err != nil {
					return nil, err
				}
				g.body = append(g.body, string(data))
			}
		}
		return []byte(g.createOut), g.createErr
	}
	if g.viewOut == "" {
		return nil, errNoPullRequest
	}
	return []byte(g.viewOut), nil
}

func newPR(repo string) api.NewPullRequestOptions {
	return api.NewPullRequestOptions{Path: repo, Branch: "feat/x", Base: "main", Title: "Add a", Body: "why\n"}
}

func TestSubmitPullRequestArguments(t *testing.T) {
	t.Parallel()
	repo := publishedRepo(t)
	gh := &ghCreate{createOut: "Creating pull request\nhttps://github.com/o/r/pull/1280\n"}
	s := &Service{runner: gh.run}
	var heard []api.BranchPullRequest
	s.emit = func(name string, data any) {
		if name == api.BranchPullRequestEvent.Name {
			heard = append(heard, data.(api.BranchPullRequest))
		}
	}
	opts := newPR(repo)
	opts.Title = "  --web \"quoted\"\nsecond line  "
	opts.Body = "-F /etc/passwd\n" + strings.Repeat("long ", 20000)[:60000]
	opts.Draft = true
	got, err := s.SubmitPullRequest(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if got != (api.NewPullRequest{Number: 1280, URL: "https://github.com/o/r/pull/1280"}) {
		t.Errorf("answered %+v", got)
	}
	want := []string{"pr", "create", "--base=main", "--head=feat/x", `--title=--web "quoted" second line`}
	if !slices.Equal(gh.args[:5], want) || !slices.Contains(gh.args, "--draft") {
		t.Errorf("args = %q", gh.args)
	}
	if len(gh.body) != 1 || gh.body[0] != opts.Body {
		t.Errorf("the body did not arrive whole through the file")
	}
	for _, a := range gh.args {
		if strings.Contains(a, "passwd") {
			t.Errorf("the body is on the command line: %q", a)
		}
	}
	if len(heard) == 0 || heard[0].PR == nil || heard[0].PR.Number != 1280 || !heard[0].PR.IsDraft || heard[0].Path != repo {
		t.Errorf("the store heard %+v", heard)
	}
}

func TestSubmitPullRequestRefusals(t *testing.T) {
	t.Parallel()
	repo := publishedRepo(t)
	for name, change := range map[string]func(*api.NewPullRequestOptions){
		"no title":        func(o *api.NewPullRequestOptions) { o.Title = " \n " },
		"a long title":    func(o *api.NewPullRequestOptions) { o.Title = strings.Repeat("a", 300) },
		"a long body":     func(o *api.NewPullRequestOptions) { o.Body = strings.Repeat("a", 70000) },
		"no base":         func(o *api.NewPullRequestOptions) { o.Base = "" },
		"an unknown base": func(o *api.NewPullRequestOptions) { o.Base = "--web" },
		"itself":          func(o *api.NewPullRequestOptions) { o.Base = "feat/x" },
		"another branch":  func(o *api.NewPullRequestOptions) { o.Branch = "main" },
	} {
		gh := &ghCreate{}
		opts := newPR(repo)
		change(&opts)
		if _, err := (&Service{runner: gh.run}).SubmitPullRequest(t.Context(), opts); err == nil || gh.creates != 0 {
			t.Errorf("%s: err %v, %d creates", name, err, gh.creates)
		}
	}
}

func TestSubmitPullRequestWaitsForThePush(t *testing.T) {
	t.Parallel()
	repo := publishedRepo(t)
	gitIn(t, repo)("commit", "--quiet", "--allow-empty", "-m", "late")
	gh := &ghCreate{}
	_, err := (&Service{runner: gh.run}).SubmitPullRequest(t.Context(), newPR(repo))
	if err == nil || !strings.Contains(err.Error(), "Push") || gh.creates != 0 {
		t.Fatalf("err %v, %d creates", err, gh.creates)
	}
}

func TestSubmitPullRequestFailures(t *testing.T) {
	t.Parallel()
	repo := publishedRepo(t)
	open := `{"number":9,"url":"https://github.com/o/r/pull/9","state":"OPEN","headRefName":"feat/x"}`
	refused := func(stderr string) error {
		return ghFailure([]string{"pr", "create"}, stderr, errors.New("exit status 1"), nil)
	}

	t.Run("the forge's own words", func(t *testing.T) {
		gh := &ghCreate{createErr: refused("pull request create failed: GraphQL: No commits between main and feat/x (createPullRequest)\n")}
		_, err := (&Service{runner: gh.run}).SubmitPullRequest(t.Context(), newPR(repo))
		if err == nil || err.Error() != "GitHub refused it: No commits between main and feat/x" {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("one that already exists is not passed off as new", func(t *testing.T) {
		gh := &ghCreate{viewOut: open, createErr: refused(`a pull request for branch "feat/x" into branch "main" already exists:`)}
		_, err := (&Service{runner: gh.run}).SubmitPullRequest(t.Context(), newPR(repo))
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a timeout with the pull request there", func(t *testing.T) {
		gh := &ghCreate{viewOut: open, createErr: errors.New("GitHub did not answer in time.")}
		got, err := (&Service{runner: gh.run}).SubmitPullRequest(t.Context(), newPR(repo))
		if err != nil || got.Number != 9 || gh.creates != 1 {
			t.Fatalf("got %+v, %v, %d creates", got, err, gh.creates)
		}
	})
	t.Run("a timeout without it", func(t *testing.T) {
		gh := &ghCreate{createErr: errors.New("GitHub did not answer in time.")}
		_, err := (&Service{runner: gh.run}).SubmitPullRequest(t.Context(), newPR(repo))
		if err == nil || gh.creates != 1 {
			t.Fatalf("err %v, %d creates", err, gh.creates)
		}
	})
}

func TestSubmitMergeRequest(t *testing.T) {
	t.Parallel()
	repo := publishedRepo(t)
	gitIn(t, repo)("remote", "set-url", "origin", "https://gitlab.com/g/p.git")
	var args []string
	var sent map[string]string
	run := func(_ time.Duration, _ string, a ...string) ([]byte, error) {
		args = a
		data, err := os.ReadFile(a[slices.Index(a, "--input")+1])
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &sent); err != nil {
			return nil, err
		}
		return []byte(`{"iid":12,"web_url":"https://gitlab.com/g/p/-/merge_requests/12"}`), nil
	}
	s := &Service{glab: run, emit: func(string, any) {}}
	opts := newPR(repo)
	opts.Draft, opts.Title = true, "-x"
	got, err := s.SubmitPullRequest(t.Context(), opts)
	if err != nil || got.Number != 12 {
		t.Fatalf("%+v, %v", got, err)
	}
	if !slices.Equal(args[:4], []string{"api", "--method", "POST", "projects/:fullpath/merge_requests"}) {
		t.Errorf("args = %q", args)
	}
	want := map[string]string{"source_branch": "feat/x", "target_branch": "main", "title": "Draft: -x", "description": "why\n"}
	for k, v := range want {
		if sent[k] != v {
			t.Errorf("%s = %q, want %q", k, sent[k], v)
		}
	}

	refusal := func(_ time.Duration, _ string, a ...string) ([]byte, error) {
		if a[0] != "api" {
			return []byte("[]"), nil
		}
		return nil, glabFailure(a, "glab: HTTP 409\n"+`{"message":["Another open merge request already exists for this source branch: !3"]}`,
			errors.New("exit status 1"), nil)
	}
	_, err = (&Service{glab: refusal}).SubmitPullRequest(t.Context(), newPR(repo))
	if err == nil || err.Error() != "GitLab refused it: Another open merge request already exists for this source branch: !3" {
		t.Errorf("err = %v", err)
	}
}
