package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// The new pull request the Changes screen opens: what it starts from, and the
// call that opens it without pushing or prompting.

const (
	// GitHub's own limits, the tighter of the two forges'.
	maxPRTitle = 256
	maxPRBody  = 65536
	// maxTemplateBytes bounds a file of the repository read into a form.
	maxTemplateBytes = 32 << 10
	// maxForgeWords bounds what of a tool's stderr reaches the screen.
	maxForgeWords = 300
	// originRefs is where the branches a pull request can go into are read.
	originRefs = "refs/remotes/" + publishRemote + "/"
)

// toolRefusal is a failure no table names. The message is the usual one; said
// is what the tool wrote, for the one screen that shows the forge's own words.
type toolRefusal struct{ message, said string }

func (r toolRefusal) Error() string { return r.message }

func prBranch(path string) (string, error) {
	out, ok := gitQuiet(path, "symbolic-ref", "--quiet", "--short", "HEAD")
	if !ok {
		return "", errors.New("HEAD is not on a branch.")
	}
	return strings.TrimSpace(out), nil
}

// prBases is origin's branches but branch itself.
func prBases(path, branch string) []string {
	out, _ := gitQuiet(path, "for-each-ref", "--format=%(refname)", originRefs)
	bases := []string{}
	for _, ref := range splitLines(out) {
		if name := strings.TrimPrefix(ref, originRefs); name != "HEAD" && name != branch {
			bases = append(bases, name)
		}
	}
	return bases
}

// defaultBase is the base the branch is configured to merge into, else the
// repository's default branch.
func defaultBase(path, branch string, bases []string) string {
	configured, _ := gitQuiet(path, "config", "--get", "branch."+branch+".gh-merge-base")
	head, _ := gitQuiet(path, "symbolic-ref", originRefs+"HEAD")
	for _, name := range []string{configured, strings.TrimPrefix(strings.TrimSpace(head), originRefs), "main", "master"} {
		if name = strings.TrimSpace(name); slices.Contains(bases, name) {
			return name
		}
	}
	return ""
}

// PullRequestForm reads what a new pull request of the branch at opts.Path
// starts from.
func (s *Service) PullRequestForm(_ context.Context, opts api.PullRequestFormOptions) (api.PullRequestForm, error) {
	branch, err := prBranch(opts.Path)
	if err != nil {
		return api.PullRequestForm{}, err
	}
	form := api.PullRequestForm{Base: opts.Base, Bases: prBases(opts.Path, branch)}
	if !slices.Contains(form.Bases, form.Base) {
		form.Base = defaultBase(opts.Path, branch, form.Bases)
	}
	if form.Base != "" {
		out, _ := gitQuiet(opts.Path, "rev-list", "--count", originRefs+form.Base+"..HEAD")
		form.Commits, _ = strconv.Atoi(strings.TrimSpace(out))
	}
	form.Template = prTemplate(opts.Path, s.forgeOf(opts.Path).kind())
	return form, nil
}

// templateSpot is a folder a forge reads its default description from, and
// the file's name there, in any case.
type templateSpot struct{ dir, name string }

func templateSpots(forge string) []templateSpot {
	if forge == api.ForgeGitLab {
		return []templateSpot{{".gitlab/merge_request_templates", "default.md"}}
	}
	const name = "pull_request_template.md"
	return []templateSpot{{".github", name}, {".", name}, {"docs", name}}
}

// prTemplate is the repository's description template, "" for none. Read
// through an os.Root: a link in the repository must not put a file from
// outside it into a description.
func prTemplate(dir, forge string) string {
	top, _ := CheckoutRoots(dir)
	root, err := os.OpenRoot(top)
	if err != nil {
		return ""
	}
	defer root.Close()
	for _, spot := range templateSpots(forge) {
		entries, _ := fs.ReadDir(root.FS(), spot.dir)
		for _, e := range entries {
			if !e.Type().IsRegular() || !strings.EqualFold(e.Name(), spot.name) {
				continue
			}
			f, err := root.Open(path.Join(spot.dir, e.Name()))
			if err != nil {
				return ""
			}
			defer f.Close()
			data, _ := io.ReadAll(io.LimitReader(f, maxTemplateBytes))
			return strings.TrimSpace(strings.ToValidUTF8(string(data), ""))
		}
	}
	return ""
}

// BranchWork is what the branch at dir holds over base: its commits' messages,
// oldest first, the diff they make, and the repository's template.
func (s *Service) BranchWork(dir, base string) (log, diff, template string, err error) {
	branch, err := prBranch(dir)
	if err != nil {
		return "", "", "", err
	}
	if !slices.Contains(prBases(dir, branch), base) {
		return "", "", "", fmt.Errorf("origin has no branch %q.", base)
	}
	log, err = readGit(dir, "log", "--reverse", "--format=- %s%n%n%b", originRefs+base+"..HEAD")
	if err != nil {
		return "", "", "", err
	}
	diff, err = readGit(dir, "diff", "--no-color", "--no-ext-diff", originRefs+base+"...HEAD")
	if err != nil {
		return "", "", "", err
	}
	return strings.TrimSpace(log), diff, prTemplate(dir, s.forgeOf(dir).kind()), nil
}

// checkPullRequest refuses what must not be published: the person confirmed a
// pull request of this branch as origin holds it now.
func checkPullRequest(opts api.NewPullRequestOptions) error {
	branch, err := prBranch(opts.Path)
	switch {
	case err != nil:
		return err
	case branch != opts.Branch:
		return fmt.Errorf("The checkout is on %s now, not %s.", branch, opts.Branch)
	case opts.Title == "":
		return errors.New("A pull request needs a title.")
	case utf8.RuneCountInString(opts.Title) > maxPRTitle:
		return fmt.Errorf("The title is longer than %d characters.", maxPRTitle)
	case utf8.RuneCountInString(opts.Body) > maxPRBody:
		return fmt.Errorf("The description is longer than %d characters.", maxPRBody)
	case !slices.Contains(prBases(opts.Path, branch), opts.Base):
		return fmt.Errorf("origin has no branch %q to merge into.", opts.Base)
	}
	out, ok := gitQuiet(opts.Path, "rev-list", "--count", originRefs+branch+"..HEAD")
	if !ok || strings.TrimSpace(out) != "0" {
		return errors.New("Push the branch first: origin does not have all of its commits.")
	}
	return nil
}

// SubmitPullRequest opens a pull request of the branch on its forge. It
// publishes, so it runs once: a failure that is not the forge's refusal is
// followed by a look for the pull request, which a lost answer leaves behind.
func (s *Service) SubmitPullRequest(_ context.Context, opts api.NewPullRequestOptions) (api.NewPullRequest, error) {
	opts.Title = strings.Join(strings.Fields(opts.Title), " ")
	if err := checkPullRequest(opts); err != nil {
		return api.NewPullRequest{}, err
	}
	forge := s.forgeOf(opts.Path)
	got, err := forge.openPullRequest(opts.Path, opts)
	if err != nil {
		if got, err = s.foundAfter(opts, forge, err); err != nil {
			return api.NewPullRequest{}, err
		}
	}
	s.announcePullRequest(opts, got)
	return got, nil
}

// foundAfter is the pull request a failed call opened all the same, else the
// failure as the screen says it.
func (s *Service) foundAfter(opts api.NewPullRequestOptions, f forge, failed error) (api.NewPullRequest, error) {
	said := failed
	if r, ok := errors.AsType[toolRefusal](failed); ok {
		if words := forgeWords(r.said); words != "" {
			name := "GitHub"
			if f.kind() == api.ForgeGitLab {
				name = "GitLab"
			}
			said = fmt.Errorf("%s refused it: %s", name, words)
		}
	}
	if strings.Contains(strings.ToLower(said.Error()), "already exists") {
		return api.NewPullRequest{}, said
	}
	pr, err := s.BranchPullRequest(opts.Path)
	if err != nil || pr == nil || pr.State != prOpen || pr.HeadRefName != opts.Branch {
		return api.NewPullRequest{}, said
	}
	return api.NewPullRequest{Number: pr.Number, URL: pr.URL}, nil
}

// announcePullRequest tells the store of the pull request just opened, ahead
// of the forge read that confirms it.
func (s *Service) announcePullRequest(opts api.NewPullRequestOptions, got api.NewPullRequest) {
	pr := &PullRequest{Number: got.Number, URL: got.URL, Title: opts.Title, State: prOpen, IsDraft: opts.Draft,
		HeadRefName: opts.Branch, BaseRefName: opts.Base}
	s.prs.record(opts.Path, pr)
	if s.emit != nil {
		events.Send(s.emit, api.BranchPullRequestEvent, api.BranchPullRequest{Path: opts.Path, PR: pr})
	}
	s.reportPRWrite(opts.Path, got.Number)
}

// forgeWords is the sentence a forge refused with, out of what its CLI wrote:
// GitLab's JSON message, else gh's lines without their prefixes.
func forgeWords(said string) string {
	var words []string
	for _, line := range splitLines(said) {
		var body struct {
			Message any `json:"message"`
		}
		if json.Unmarshal([]byte(line), &body) == nil && body.Message != nil {
			if list, ok := body.Message.([]any); ok && len(list) > 0 {
				body.Message = list[0]
			}
			words = []string{fmt.Sprint(body.Message)}
			break
		}
		line = strings.TrimPrefix(line, "pull request create failed: ")
		line = strings.TrimPrefix(line, "GraphQL: ")
		words = append(words, strings.TrimSuffix(line, " (createPullRequest)"))
	}
	text := []rune(strings.Join(words, " "))
	return string(text[:min(len(text), maxForgeWords)])
}

// withBodyFile runs call with data in a file of its own, so no description
// rides on a command line.
func withBodyFile(data []byte, call func(file string) ([]byte, error)) ([]byte, error) {
	f, err := os.CreateTemp("", "lich-pr-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return nil, err
	}
	return call(f.Name())
}

// openPullRequest names the head, which is what keeps gh from pushing or
// forking on its own.
func (g githubForge) openPullRequest(path string, opts api.NewPullRequestOptions) (api.NewPullRequest, error) {
	out, err := withBodyFile([]byte(opts.Body), func(file string) ([]byte, error) {
		args := []string{"pr", "create", "--base=" + opts.Base, "--head=" + opts.Branch, "--title=" + opts.Title, "--body-file=" + file}
		if opts.Draft {
			args = append(args, "--draft")
		}
		return g.s.gh(prCreateTimeout, path, args...)
	})
	if err != nil {
		return api.NewPullRequest{}, err
	}
	lines := splitLines(string(out))
	if len(lines) > 0 {
		url := lines[len(lines)-1]
		if n, err := strconv.Atoi(url[strings.LastIndexByte(url, '/')+1:]); err == nil {
			return api.NewPullRequest{Number: n, URL: url}, nil
		}
	}
	return api.NewPullRequest{}, errUnreadableAnswer(fmt.Errorf("gh pr create answered %q", out))
}

// openPullRequest goes through the API: glab's own create takes the
// description on its command line alone.
func (g gitlabForge) openPullRequest(path string, opts api.NewPullRequestOptions) (api.NewPullRequest, error) {
	title := opts.Title
	if opts.Draft {
		title = "Draft: " + title
	}
	data, err := json.Marshal(map[string]string{"source_branch": opts.Branch, "target_branch": opts.Base,
		"title": title, "description": opts.Body})
	if err != nil {
		return api.NewPullRequest{}, err
	}
	out, err := withBodyFile(data, func(file string) ([]byte, error) {
		return g.run(prCreateTimeout, path, "api", "--method", "POST", "projects/:fullpath/merge_requests",
			"--input", file, "-H", "Content-Type: application/json")
	})
	if err != nil {
		return api.NewPullRequest{}, err
	}
	var mr glabMR
	if err := json.Unmarshal(out, &mr); err != nil || mr.IID == 0 {
		return api.NewPullRequest{}, errUnreadableGitLab(fmt.Errorf("create answered %q: %w", out, err))
	}
	return api.NewPullRequest{Number: mr.IID, URL: mr.WebURL}, nil
}
