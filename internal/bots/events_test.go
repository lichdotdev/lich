package bots

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/store"
)

// fakeForge is the forge boundary: it answers every look with news and
// counts the looks.
type fakeForge struct {
	mu       sync.Mutex
	news     []api.ForgeNews
	err      error
	looks    int
	detailed int

	writers   []string
	branch    string
	accessErr error
	unnamed   error
	asked     int
}

func (f *fakeForge) WritersSupported(_, event string) error {
	if event == api.EventRunFinished {
		return f.unnamed
	}
	return nil
}

func (f *fakeForge) Writers(string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	return f.writers, f.accessErr
}

func (f *fakeForge) DefaultBranch(string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	return f.branch, f.accessErr
}

func (f *fakeForge) access(err error, writers ...string) {
	f.mu.Lock()
	f.accessErr, f.writers = err, writers
	f.mu.Unlock()
}

func (f *fakeForge) Events(string, string) ([]api.ForgeNews, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.looks++
	return append([]api.ForgeNews(nil), f.news...), f.err
}

func (f *fakeForge) EventSupported(_, event string) error {
	if event == api.EventPRComment {
		return errors.New("GitLab has none")
	}
	return nil
}

// Detailed marks what it was handed, so a test sees which news it filled.
func (f *fakeForge) Detailed(_, _ string, news []api.ForgeNews) []api.ForgeNews {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detailed += len(news)
	out := slices.Clone(news)
	for i := range out {
		out[i].Detail = "detailed"
	}
	return out
}

func (f *fakeForge) set(news ...api.ForgeNews) {
	f.mu.Lock()
	f.news = news
	f.mu.Unlock()
}

// wakes are the routine notices the bot got, past the notice that made it one.
func wakes(r *rig) []string {
	var out []string
	for _, m := range r.f.sent("ada") {
		if strings.Contains(m, `topic="routine"`) {
			out = append(out, m)
		}
	}
	return out
}

func pr(n int, base string, draft bool, labels ...string) api.ForgeNews {
	return api.ForgeNews{Key: string(rune('0' + n)), Number: n, Title: "pr", URL: "u", Author: "ada", Base: base, Draft: draft, Labels: labels}
}

func eventRig(t *testing.T, filter api.RoutineFilter) (*rig, *fakeForge) {
	t.Helper()
	r := newRig(t, "ada")
	r.bot(t, "ada")
	ff := &fakeForge{}
	r.SetForge(ff)
	r.routine(t, "ada", api.Routine{Event: api.EventPROpened, Every: api.EventEveryDefault, Filter: filter})
	return r, ff
}

func TestEventRoutineWakesOnlyOnNews(t *testing.T) {
	r, ff := eventRig(t, api.RoutineFilter{})
	ff.set(pr(1, "main", false))
	r.advance(2 * time.Minute)
	if got := wakes(r); len(got) != 0 {
		t.Fatalf("the first look woke the bot with %q; it only learns what is there", got)
	}
	r.advance(2 * time.Minute)
	if got := wakes(r); len(got) != 0 {
		t.Fatalf("nothing new woke the bot: %q", got)
	}
	ff.set(pr(2, "main", false), pr(1, "main", false))
	r.advance(2 * time.Minute)
	got := wakes(r)
	if len(got) != 1 || !strings.Contains(got[0], "#2 pr (ada) u | detailed") || strings.Contains(got[0], "#1 ") {
		t.Fatalf("delivered %q, want one wake with #2 alone, detailed", got)
	}
	if ff.detailed != 1 {
		t.Fatalf("the forge filled in %d news, want the one that woke the bot", ff.detailed)
	}
	r.turn("ada", "reviewed", stateDone)
	r.advance(2 * time.Minute)
	if got := wakes(r); len(got) != 1 {
		t.Fatalf("seen news woke the bot again: %d wakes", len(got))
	}
}

func TestEventRoutineFiltersAndWaitsForABusyBot(t *testing.T) {
	r, ff := eventRig(t, api.RoutineFilter{Base: "main", Label: "bug"})
	r.advance(2 * time.Minute)
	ff.set(pr(1, "dev", false, "bug"), pr(2, "main", false), pr(3, "main", true, "bug"), pr(4, "main", false, "bug"))
	r.f.set(&r.f.busy, "ada", true)
	r.advance(2 * time.Minute)
	if got := wakes(r); len(got) != 0 {
		t.Fatalf("a busy bot was woken: %q", got)
	}
	r.f.set(&r.f.busy, "ada", false)
	r.advance(2 * time.Minute)
	got := wakes(r)
	if len(got) != 1 || !strings.Contains(got[0], "#4 ") || strings.Contains(got[0], "#1 ") || strings.Contains(got[0], "#2 ") || strings.Contains(got[0], "#3 ") {
		t.Fatalf("delivered %q, want #4 alone: other base, no label and a draft filtered out", got)
	}
}

func TestEventRoutineLooksOnceForRoutinesDueTogether(t *testing.T) {
	r, ff := eventRig(t, api.RoutineFilter{})
	r.routine(t, "ada", api.Routine{Name: "second", Event: api.EventPROpened, Every: api.EventEveryDefault})
	r.advance(2 * time.Minute)
	if ff.looks != 1 {
		t.Fatalf("two routines due together looked %d times, want once", ff.looks)
	}
}

func TestEventRoutineFailsOnAForgeError(t *testing.T) {
	r, ff := eventRig(t, api.RoutineFilter{})
	ff.err = errors.New("gh: not logged in")
	r.advance(2 * time.Minute)
	runs := r.runs(t, "ada")
	if len(runs) != 1 || runs[0].Outcome != api.RunFailed || !strings.Contains(runs[0].Summary, "not logged in") {
		t.Fatalf("runs %+v, want one failed run naming the forge's error", runs)
	}
}

func TestEventRoutineValidation(t *testing.T) {
	r, _ := eventRig(t, api.RoutineFilter{})
	for name, rt := range map[string]api.Routine{
		"unknown event":       {Event: "nope", Every: 2},
		"no interval":         {Event: api.EventPROpened},
		"a clock":             {Event: api.EventPROpened, Every: 2, Clock: "09:00"},
		"a check":             {Event: api.EventPROpened, Every: 2, Check: "true"},
		"forge cannot answer": {Event: api.EventPRComment, Every: 2},
	} {
		rt.SessionID, rt.Name, rt.Prompt = "ada", "x", "p"
		if _, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt}); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
}

// A review asked again on the same head is not news; a pull request that
// leaves the open list and comes back is, as it always was.
func TestEventRoutineRemembersWhatLeftTheListOnlyForReviews(t *testing.T) {
	for _, c := range []struct {
		event string
		wakes int
	}{{api.EventReviewRequested, 0}, {api.EventPROpened, 1}} {
		r := newRig(t, "ada")
		r.bot(t, "ada")
		ff := &fakeForge{}
		r.SetForge(ff)
		r.routine(t, "ada", api.Routine{Event: c.event, Every: api.EventEveryDefault})
		ff.set(pr(1, "main", false))
		r.advance(2 * time.Minute)
		ff.set()
		r.advance(2 * time.Minute)
		ff.set(pr(1, "main", false))
		r.advance(2 * time.Minute)
		if got := wakes(r); len(got) != c.wakes {
			t.Errorf("%s: an item that left the list and came back woke the bot %d times, want %d", c.event, len(got), c.wakes)
		}
	}
}

func TestUnseenKeepsAtMostSeenKept(t *testing.T) {
	seen := make([]string, seenKept)
	for i := range seen {
		seen[i] = fmt.Sprint("old", i)
	}
	keys, fresh := unseen(store.StoredRoutine{Event: api.EventReviewRequested, Seen: seen}, []api.ForgeNews{{Key: "new"}})
	if len(fresh) != 1 || len(keys) != seenKept || keys[0] != "new" || keys[seenKept-1] != fmt.Sprint("old", seenKept-2) {
		t.Fatalf("keys %d (first %q, last %q), fresh %d; want the new key first and the oldest dropped",
			len(keys), keys[0], keys[len(keys)-1], len(fresh))
	}
}

// A finished run is narrowed by its workflow, by name or file, and by its own
// branch, a tag run's tag: every conclusion wakes the bot, which reads it in
// the news.
func TestRunFinishedFilterAndLine(t *testing.T) {
	run := func(key, workflow, branch, conclusion string) api.ForgeNews {
		return api.ForgeNews{Key: key, Number: 12, Title: "v1.2.0", URL: "r", Labels: []string{workflow, workflow + ".yml"},
			Conclusion: conclusion, HeadBranch: branch, HeadSHA: "abc", Detail: workflow + " " + conclusion}
	}
	news := []api.ForgeNews{run("1", "release", "v1.2.0", "success"), run("2", "release", "main", "failure"), run("3", "ci", "main", "failure")}
	for _, c := range []struct {
		filter api.RoutineFilter
		want   []string
	}{
		{api.RoutineFilter{}, []string{"1", "2", "3"}},
		{api.RoutineFilter{Label: "release"}, []string{"1", "2"}},
		{api.RoutineFilter{Label: "release.yml"}, []string{"1", "2"}},
		{api.RoutineFilter{Label: "failure"}, nil},
		{api.RoutineFilter{Base: "main"}, []string{"2", "3"}},
		{api.RoutineFilter{Base: "v1.2.0"}, []string{"1"}},
		{api.RoutineFilter{Base: "dev"}, nil},
		{api.RoutineFilter{Base: "main", Label: "release.yml"}, []string{"2"}},
	} {
		_, fresh := unseen(store.StoredRoutine{Event: api.EventRunFinished, Filter: c.filter}, news)
		var got []string
		for _, n := range fresh {
			got = append(got, n.Key)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("filter %+v: %v, want %v", c.filter, got, c.want)
		}
	}
	if got := newsLines(news[1:2]); got != "#12 v1.2.0 r main@abc | release failure" {
		t.Errorf("line %q: a run has no author to name, and names its branch and commit", got)
	}
}

type seenWrites struct {
	Store
	n atomic.Int32
}

func (w *seenWrites) SetRoutineSeen(id string, keys []string) error {
	w.n.Add(1)
	return w.Store.SetRoutineSeen(id, keys)
}

// A look records what it saw only when the set of keys changed: the first
// look and one an item left write, an unchanged or reordered list does not.
func TestEventRoutineWritesSeenOnlyWhenItChanges(t *testing.T) {
	r, ff := eventRig(t, api.RoutineFilter{})
	w := &seenWrites{Store: r.db}
	r.Service.store = w
	for _, c := range []struct {
		name  string
		news  []api.ForgeNews
		write int32
	}{
		{"first look", []api.ForgeNews{pr(1, "main", false), pr(2, "main", false)}, 1},
		{"unchanged", []api.ForgeNews{pr(1, "main", false), pr(2, "main", false)}, 1},
		{"reordered", []api.ForgeNews{pr(2, "main", false), pr(1, "main", false)}, 1},
		{"one left", []api.ForgeNews{pr(2, "main", false)}, 2},
	} {
		ff.set(c.news...)
		r.advance(2 * time.Minute)
		if got := w.n.Load(); got != c.write {
			t.Fatalf("%s: %d writes so far, want %d", c.name, got, c.write)
		}
	}
}
