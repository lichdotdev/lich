package commitmsg

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// GitWritePullRequest asks the provider of session opts.SessionID, or the
// default one with none, for the title and description of what the branch
// holds over opts.Base, with the same arguments as a commit message.
func (s *Service) GitWritePullRequest(ctx context.Context, opts api.GitWritePullRequestOptions) (api.GitWrittenPullRequest, error) {
	var none api.GitWrittenPullRequest
	kind := s.kind(api.GitWriteMessageOptions{Kind: opts.Kind, SessionID: opts.SessionID})
	args, ok := printArgs[kind]
	if !ok {
		return none, fmt.Errorf("%s can't write pull requests.", providerName(kind))
	}
	log, diff, template, err := s.branchWork(opts.Path, opts.Base)
	if err != nil {
		return none, err
	}
	if log == "" {
		return none, errors.New("The branch has no commit to write about.")
	}
	log, _, _ = clipDiff(log)
	shown, read, total := clipDiff(diff)
	catalog := prompt.For(s.lang())
	text := fmt.Sprintf(catalog.PullRequestPrompt, log, shown)
	if template != "" {
		text += "\n\n" + fmt.Sprintf(catalog.PullRequestTemplate, template)
	}
	reply, err := s.call(ctx, opts.SessionID, opts.ProjectID, opts.Path, kind, args, text)
	if err != nil {
		return none, fmt.Errorf("%s could not write the pull request: %w", providerName(kind), err)
	}
	title, body := splitPullRequest(reply)
	if title == "" {
		return none, fmt.Errorf("%s wrote no title.", providerName(kind))
	}
	return api.GitWrittenPullRequest{Title: title, Body: body, Read: read, Total: total}, nil
}

// splitPullRequest reads a reply as a title line and the description under it,
// out of a code fence around the whole of it.
func splitPullRequest(reply string) (title, body string) {
	text := strings.TrimSpace(reply)
	if strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```") {
		_, text, _ = strings.Cut(text, "\n")
		text = strings.TrimSpace(strings.TrimSuffix(text, "```"))
	}
	title, body, _ = strings.Cut(text, "\n")
	title = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(title), "#"))
	return strings.Trim(title, quotes), strings.TrimSpace(body)
}
