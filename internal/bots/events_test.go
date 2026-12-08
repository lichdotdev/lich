package bots

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// fakeForge is the forge boundary: it answers every look with news and
// counts the looks.
type fakeForge struct {
	mu    sync.Mutex
	news  []api.ForgeNews
	err   error
	looks int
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
	if len(got) != 1 || !strings.Contains(got[0], "#2 pr (ada) u") || strings.Contains(got[0], "#1 ") {
		t.Fatalf("delivered %q, want one wake with #2 alone", got)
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
