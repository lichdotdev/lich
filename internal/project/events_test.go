package project

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestGitHubEvents(t *testing.T) {
	t.Parallel()
	prs := `[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","labels":[{"name":"bug"}],"isDraft":true}]`
	for _, c := range []struct {
		event, call, out string
		want             api.ForgeNews
	}{
		{api.EventPROpened, "pr list --state open --limit 30 --json " + prEventFields, prs,
			api.ForgeNews{Key: "7", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true}},
		{api.EventPRMerged, "pr list --state merged --limit 30 --json " + prEventFields, prs,
			api.ForgeNews{Key: "7", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true}},
		{api.EventReviewRequested, "pr list --state open --search review-requested:@me --limit 30 --json " + prEventFields, prs,
			api.ForgeNews{Key: "7", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Labels: []string{"bug"}, Draft: true}},
		{api.EventIssueOpened, "issue list --state open --limit 30 --json number,title,url,author,labels",
			`[{"number":3,"title":"Crash","url":"u3","author":{"login":"bo"},"labels":[{"name":"p1"}]}]`,
			api.ForgeNews{Key: "3", Number: 3, Title: "Crash", URL: "u3", Author: "bo", Labels: []string{"p1"}}},
		{api.EventChecksFailed, "pr list --state open --limit 30 --json number,title,url,author,baseRefName,headRefOid,statusCheckRollup",
			`[{"number":7,"title":"Add login","url":"u7","author":{"login":"ada"},"baseRefName":"main","headRefOid":"abc",
			  "statusCheckRollup":[{"name":"test","status":"COMPLETED","conclusion":"FAILURE","detailsUrl":"j1"},{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}]}]`,
			api.ForgeNews{Key: "7:abc:test", Number: 7, Title: "Add login", URL: "u7", Author: "ada", Base: "main", Detail: "test j1"}},
		{api.EventPRComment, "pr list --state open --limit 30 --json number,title,url,comments",
			`[{"number":7,"title":"Add login","url":"u7","comments":[{"id":"c1","author":{"login":"bo"},"body":"why?\nmore","url":"cu"},
			  {"id":"c2","author":{"login":"me"},"body":"mine","viewerDidAuthor":true}]}]`,
			api.ForgeNews{Key: "7:c1", Number: 7, Title: "Add login", URL: "cu", Author: "bo", Detail: "why?"}},
		{api.EventMyPRReviewed, "pr list --state open --author @me --limit 30 --json number,title,url,latestReviews",
			`[{"number":7,"title":"Add login","url":"u7","latestReviews":[{"author":{"login":"bo"},"state":"CHANGES_REQUESTED","submittedAt":"t1"},
			  {"author":{"login":"cy"},"state":"COMMENTED","submittedAt":"t2"}]}]`,
			api.ForgeNews{Key: "7:bo:CHANGES_REQUESTED:t1", Number: 7, Title: "Add login", URL: "u7", Author: "bo", Detail: "CHANGES_REQUESTED"}},
	} {
		gh := &fakeGH{out: []byte(c.out)}
		got, err := githubForge{s: withGH(gh)}.events("/w", c.event)
		if err != nil {
			t.Fatalf("%s: %v", c.event, err)
		}
		if call := strings.Join(gh.args, " "); call != c.call {
			t.Errorf("%s: gh %q, want %q", c.event, call, c.call)
		}
		if len(got) != 1 || !eventEqual(got[0], c.want) {
			t.Errorf("%s: events %+v, want [%+v]", c.event, got, c.want)
		}
	}
}

func TestGitLabEvents(t *testing.T) {
	t.Parallel()
	mrs := `[{"iid":4,"title":"Fix","web_url":"w4","author":{"username":"ada"},"target_branch":"main","labels":["bug"],"draft":false}]`
	glab := newFakeGLab().
		on("mr list --per-page 30 -F json", []byte(mrs)).
		on("mr list --per-page 30 -F json --merged", []byte(mrs)).
		on("mr list --per-page 30 -F json --reviewer=@me", []byte(mrs)).
		on("issue list --per-page 30 -F json", []byte(`[{"iid":9,"title":"Bug","web_url":"w9","author":{"username":"bo"},"labels":["p1"]}]`))
	f := gitlabForge{run: glab.run}
	mr := api.ForgeNews{Key: "4", Number: 4, Title: "Fix", URL: "w4", Author: "ada", Base: "main", Labels: []string{"bug"}}
	for event, want := range map[string]api.ForgeNews{
		api.EventPROpened: mr, api.EventPRMerged: mr, api.EventReviewRequested: mr,
		api.EventIssueOpened: {Key: "9", Number: 9, Title: "Bug", URL: "w9", Author: "bo", Labels: []string{"p1"}},
	} {
		got, err := f.events("/w", event)
		if err != nil || len(got) != 1 || !eventEqual(got[0], want) {
			t.Errorf("%s: %+v, %v; want [%+v]", event, got, err, want)
		}
	}
	for _, event := range []string{api.EventChecksFailed, api.EventPRComment, api.EventMyPRReviewed, "nope"} {
		if _, err := f.events("/w", event); err == nil {
			t.Errorf("%s: GitLab answered an event lich cannot read there", event)
		}
	}
}

func eventEqual(a, b api.ForgeNews) bool {
	return slices.Equal(a.Labels, b.Labels) && a.Key == b.Key && a.Number == b.Number && a.Title == b.Title &&
		a.URL == b.URL && a.Author == b.Author && a.Base == b.Base && a.Draft == b.Draft && a.Detail == b.Detail
}
