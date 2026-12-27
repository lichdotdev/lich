package api

var (
	ProjectPullRequestForm     = define[PullRequestFormOptions, PullRequestForm]("project.PullRequestForm")
	ProjectSubmitPullRequest   = define[NewPullRequestOptions, NewPullRequest]("project.SubmitPullRequest")
	ProjectGitWritePullRequest = define[GitWritePullRequestOptions, GitWrittenPullRequest]("project.GitWritePullRequest")
)

// PrintProviders are the providers whose print mode writes commit messages
// and pull requests (internal/commitmsg).
var PrintProviders = []string{"claude", "codex", "omp", "opencode"}

// PullRequestFormOptions reads what a new pull request of the branch at Path
// starts from, into Base, the default one for "".
type PullRequestFormOptions struct {
	Path string `json:"path"`
	Base string `json:"base"`
}

// PullRequestForm is what a new pull request starts from. Bases are origin's
// branches but the checked out one, Commits how many the branch holds over
// Base, Template the repository's own description.
type PullRequestForm struct {
	Base     string   `json:"base"`
	Bases    []string `json:"bases"`
	Commits  int      `json:"commits"`
	Template string   `json:"template"`
}

// NewPullRequestOptions opens a pull request of Branch, checked out at Path,
// into Base. It pushes nothing.
type NewPullRequestOptions struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Draft  bool   `json:"draft"`
}

// NewPullRequest is the pull request that was opened.
type NewPullRequest struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
}

// GitWritePullRequestOptions asks an agent for the title and description of
// the branch's commits over Base: the provider of session SessionID, or Kind
// with none.
type GitWritePullRequestOptions struct {
	Path      string `json:"path"`
	Base      string `json:"base"`
	Kind      string `json:"kind"`
	ProjectID string `json:"projectId"`
	SessionID string `json:"sessionId"`
}

// GitWrittenPullRequest is what the agent wrote, having read Read of the
// Total lines of the branch's diff.
type GitWrittenPullRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Read  int    `json:"read"`
	Total int    `json:"total"`
}
