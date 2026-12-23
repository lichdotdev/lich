package project

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// The detail carries when the pull request was opened and, on github.com, the
// author's picture by login: gh's author has none, and asking would cost a call.
func TestPullRequestDetailCarriesItsOpening(t *testing.T) {
	t.Parallel()
	view := func(url, author string) []byte {
		return []byte(`{"number":7,"state":"OPEN","createdAt":"2026-01-02T03:04:05Z","url":"` + url + `","author":` + author + `}`)
	}
	const dot = "https://github.com/o/r/pull/7"
	for _, c := range []struct{ name, url, author, avatar string }{
		{"a user", dot, `{"login":"ana"}`, "https://avatars.githubusercontent.com/ana?s=96"},
		{"a bot", dot, `{"login":"app/dependabot","is_bot":true}`, ""},
		{"a deleted account", dot, `{"login":""}`, ""},
		{"an enterprise instance", "https://git.example.com/o/r/pull/7", `{"login":"ana"}`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			gh := &fakeGH{out: view(c.url, c.author)}
			pr, err := withGH(gh).PullRequestDetail(t.Context(), api.NumberOptions{Path: "/repo"})
			if err != nil {
				t.Fatal(err)
			}
			if pr.CreatedAt != "2026-01-02T03:04:05Z" || pr.Avatar != c.avatar {
				t.Errorf("opened %q with picture %q, want picture %q", pr.CreatedAt, pr.Avatar, c.avatar)
			}
			if pr.Avatar != "" && !isAvatarURL(pr.Avatar) {
				t.Errorf("the window could not read %q", pr.Avatar)
			}
			if gh.calls != 1 {
				t.Errorf("gh calls = %d, want 1", gh.calls)
			}
		})
	}
}

// With checks the lookup that marks the required ones runs anyway, and GitHub
// answers it with the picture, bots and enterprise instances included.
func TestPullRequestDetailTakesThePictureFromTheChecksLookup(t *testing.T) {
	t.Parallel()
	view := []byte(`{"number":7,"state":"OPEN","url":"https://git.example.com/o/r/pull/7","author":{"login":"ana"},"statusCheckRollup":[{"name":"test","status":"IN_PROGRESS"}]}`)
	answer := []byte(`{"data":{"repository":{"pullRequest":{"author":{"avatarUrl":"https://avatars.git.example.com/u/1?s=96"}}}}}`)
	gh := &fakeGH{outs: [][]byte{view, answer}}
	pr, err := withGH(gh).PullRequestDetail(t.Context(), api.NumberOptions{Path: "/repo"})
	if err != nil {
		t.Fatal(err)
	}
	if pr.Avatar != "https://avatars.git.example.com/u/1?s=96" || gh.calls != 2 {
		t.Errorf("picture %q after %d calls", pr.Avatar, gh.calls)
	}
}
