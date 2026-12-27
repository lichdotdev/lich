package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/lichdotdev/lich/api"
)

// gitlabPushes is the lowest GitLab access level that pushes to a repository,
// Developer (docs.gitlab.com/api/access_requests, "Valid access levels").
const gitlabPushes = 30

var errNoRunAuthor = errors.New("GitLab names nobody on a finished pipeline, so a routine on run_finished cannot wake only for people with write access")

// WritersSupported refuses an event whose news path's forge names nobody on.
func (s *Service) WritersSupported(path, event string) error {
	if event == api.EventRunFinished && s.forgeOf(path).kind() == api.ForgeGitLab {
		return errNoRunAuthor
	}
	return nil
}

// Writers is the logins of the people who can push to path's repository, read
// whole so that a stranger's news costs no call of its own.
// ErrNoPush is the forge not showing them to the account.
func (s *Service) Writers(path string) ([]string, error) {
	return s.forgeOf(path).writers(path)
}

// DefaultBranch is the default branch of path's repository on its forge.
func (s *Service) DefaultBranch(path string) (string, error) {
	return s.forgeOf(path).defaultBranch(path)
}

// writers does not go by an author's association: a member or a collaborator
// may only read. The filter keeps higher roles too (measured on
// lichdotdev/lich: its admin comes back).
func (g githubForge) writers(path string) ([]string, error) {
	out, err := g.s.gh(prReadTimeout, path, "api", "--paginate", "repos/{owner}/{repo}/collaborators?permission=push&per_page=100")
	if err != nil {
		return nil, err
	}
	type collaborator struct {
		ghLogin
		Permissions struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	people, err := pagesOf[collaborator](out)
	if err != nil {
		return nil, errUnreadableAnswer(err)
	}
	var logins []string
	for _, p := range people {
		if p.Permissions.Push {
			logins = append(logins, p.Login)
		}
	}
	return logins, nil
}

// writers counts members inherited from the project's groups.
func (g gitlabForge) writers(path string) ([]string, error) {
	out, err := g.run(prReadTimeout, path, "api", "--paginate", "projects/:id/members/all?per_page=100")
	if errors.Is(err, errGitLabForbidden) {
		return nil, ErrNoPush
	}
	if err != nil {
		return nil, err
	}
	type member struct {
		glabUser
		State       string `json:"state"`
		AccessLevel int    `json:"access_level"`
	}
	people, err := pagesOf[member](out)
	if err != nil {
		return nil, errUnreadableGitLab(err)
	}
	var logins []string
	for _, p := range people {
		if p.AccessLevel >= gitlabPushes && p.State == "active" {
			logins = append(logins, p.Username)
		}
	}
	return logins, nil
}

// pagesOf reads the arrays a paginated call prints: one with every page in it,
// or one a page, which is up to the CLI's version.
func pagesOf[T any](out []byte) ([]T, error) {
	var all []T
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var page []T
		switch err := dec.Decode(&page); {
		case errors.Is(err, io.EOF):
			return all, nil
		case err != nil:
			return nil, err
		}
		all = append(all, page...)
	}
}

func (g githubForge) defaultBranch(path string) (string, error) {
	out, err := g.s.gh(prReadTimeout, path, "api", "repos/{owner}/{repo}")
	if err != nil {
		return "", err
	}
	name, err := readDefaultBranch(out)
	if err != nil {
		return "", errUnreadableAnswer(err)
	}
	return name, nil
}

func (g gitlabForge) defaultBranch(path string) (string, error) {
	out, err := g.run(prReadTimeout, path, "api", "projects/:id")
	if err != nil {
		return "", err
	}
	name, err := readDefaultBranch(out)
	if err != nil {
		return "", errUnreadableGitLab(err)
	}
	return name, nil
}

func readDefaultBranch(out []byte) (string, error) {
	var repo struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(out, &repo); err != nil {
		return "", err
	}
	if repo.DefaultBranch == "" {
		return "", errors.New("the repository names no default branch")
	}
	return repo.DefaultBranch, nil
}
