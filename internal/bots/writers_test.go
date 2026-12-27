package bots

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func by(n api.ForgeNews, who string) api.ForgeNews {
	n.Author = who
	return n
}

// whoRig is a bot with a routine on event that has had its first, empty look.
func whoRig(t *testing.T, event string, filter api.RoutineFilter, ff *plainForge) *rig {
	t.Helper()
	r := newRig(t, "ada")
	r.bot(t, "ada")
	r.SetForge(ff)
	r.routine(t, "ada", api.Routine{Event: event, Every: api.EventEveryDefault, Filter: filter})
	r.advance(2 * time.Minute)
	return r
}

func TestOnlyWritersWakeTheBotOnEveryEvent(t *testing.T) {
	for _, event := range api.RoutineEvents {
		t.Run(event, func(t *testing.T) {
			ff := &plainForge{fakeForge{writers: []string{"Ada"}}}
			r := whoRig(t, event, api.RoutineFilter{Writers: true}, ff)
			items := func(names ...string) (news []api.ForgeNews) {
				for i, who := range names {
					n := by(pr(i+1, "main", false), who)
					if event == api.EventRunFinished {
						// A run's author is nobody; who it answers to is Starter.
						n.Author, n.Starter = "", who
					}
					news = append(news, n)
				}
				return news
			}
			ff.set(items("mallory", "ada", "", "dependabot[bot]")...)
			got := nextWake(t, r)
			if !strings.Contains(got, "#2 ") || strings.Contains(got, "#1 ") || strings.Contains(got, "#3 ") || strings.Contains(got, "#4 ") {
				t.Fatalf("woke with %q, want ada's alone", got)
			}
			if got := nextWake(t, r); got != "" {
				t.Fatalf("woke again on what it saw or a stranger wrote: %q", got)
			}
		})
	}
}

// A stranger given write access later is news then, as an issue labelled later is.
func TestAStrangersItemStaysUnseen(t *testing.T) {
	ff := &plainForge{fakeForge{writers: []string{"ada"}}}
	r := whoRig(t, api.EventPRComment, api.RoutineFilter{Writers: true}, ff)
	ff.set(comment(1, "hi"))
	if got := nextWake(t, r); got != "" {
		t.Fatalf("a stranger woke the bot: %q", got)
	}
	ff.access(nil, "ada", "bo")
	r.advance(factFor)
	if got := wakes(r); len(got) != 1 || !strings.Contains(got[0], "(bo)") {
		t.Fatalf("woke %q, want bo's comment once bo can push", got)
	}
}

// Who has write access is one read a while, whatever the strangers write, and
// none for a look with nothing new.
func TestWritersAreReadOnceAWhile(t *testing.T) {
	ff := &plainForge{fakeForge{writers: []string{"ada"}}}
	r := whoRig(t, api.EventPRComment, api.RoutineFilter{Writers: true}, ff)
	if ff.asked != 0 {
		t.Fatalf("an empty look asked %d times", ff.asked)
	}
	ff.set(comment(1, "a"), comment(2, "b"))
	for range 4 {
		nextWake(t, r)
	}
	if ff.asked != 1 {
		t.Fatalf("four looks over two strangers' comments asked %d times, want 1", ff.asked)
	}
}

func TestNothingWakesWhenLichCannotTell(t *testing.T) {
	for name, c := range map[string]struct {
		event  string
		filter api.RoutineFilter
		says   string
	}{
		"who can push":       {api.EventPRComment, api.RoutineFilter{Writers: true}, "who has write access"},
		"the default branch": {api.EventRunFinished, api.RoutineFilter{Base: api.BranchDefault}, "default branch"},
	} {
		t.Run(name, func(t *testing.T) {
			ff := &plainForge{fakeForge{accessErr: errors.New("Must have push access"), branch: "main"}}
			r := newRig(t, "ada")
			r.bot(t, "ada")
			r.SetForge(ff)
			n := comment(1, "hi")
			n.HeadBranch = "main"
			r.routine(t, "ada", api.Routine{Event: c.event, Every: api.EventEveryDefault, Filter: c.filter})
			ff.access(nil, "bo")
			r.advance(2 * time.Minute)
			ff.access(errors.New("Must have push access"))
			r.advance(factFor)
			ff.set(n)
			before := len(r.runs(t, "ada"))
			if got := nextWake(t, r); got != "" {
				t.Fatalf("woke with %q", got)
			}
			runs := r.runs(t, "ada")
			if len(runs) == before || runs[0].Outcome != api.RunFailed || !strings.Contains(runs[0].Summary, c.says) || !strings.Contains(runs[0].Summary, "Must have push access") {
				t.Fatalf("runs %+v, want a failed one saying why", runs)
			}
			ff.access(nil, "bo")
			if got := nextWake(t, r); !strings.Contains(got, "#1 ") {
				t.Fatalf("once lich can tell, woke with %q, want the item it had not marked as seen", got)
			}
		})
	}
}

func TestOnlyFailedRunsWakeTheBot(t *testing.T) {
	for conclusion, want := range map[string]bool{
		"failure": true, "timed_out": true, "startup_failure": true, "failed": true,
		"success": false, "cancelled": false, "canceled": false, "skipped": false, "neutral": false, "action_required": false, "stale": false, "": false,
	} {
		n := api.ForgeNews{Key: "1", Conclusion: conclusion}
		if got := passes(api.EventRunFinished, api.RoutineFilter{Failed: true}, n); got != want {
			t.Errorf("%q: passes %v, want %v", conclusion, got, want)
		}
		if !passes(api.EventRunFinished, api.RoutineFilter{}, n) {
			t.Errorf("%q: held back with the box off", conclusion)
		}
	}
}

func TestDefaultBranchFollowsTheRepository(t *testing.T) {
	ff := &plainForge{fakeForge{branch: "trunk"}}
	r := whoRig(t, api.EventRunFinished, api.RoutineFilter{Base: api.BranchDefault}, ff)
	run := func(n int, branch string, fork bool) api.ForgeNews {
		item := pr(n, "", false)
		item.HeadBranch, item.Fork = branch, fork
		return item
	}
	ff.set(run(1, "main", false), run(2, "trunk", false), run(3, "trunk", true))
	got := nextWake(t, r)
	if !strings.Contains(got, "#2 ") || strings.Contains(got, "#1 ") || strings.Contains(got, "#3 ") {
		t.Fatalf("woke with %q, want the run on the repository's own trunk alone", got)
	}
}

// The bot's own save names what it changes; what it leaves out of who wakes it
// stays, and a new routine starts as the window's form does.
func TestABotsEditKeepsWhoWakesIt(t *testing.T) {
	yes, no := true, false
	r := newRig(t, "ada")
	r.bot(t, "ada")
	ff := &plainForge{}
	r.SetForge(ff)
	save := func(id, event string, writers, failed *bool) api.Routine {
		t.Helper()
		got, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "ada", Writers: writers, Failed: failed,
			Routine: api.Routine{ID: id, Name: "n", Prompt: "p", Event: event, Every: 2}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for event, want := range map[string]bool{api.EventPRComment: true, api.EventRunFinished: true, api.EventPROpened: false, api.EventIssueOpened: false} {
		if got := save("", event, nil, nil).Filter; got.Writers != want || got.Failed {
			t.Errorf("a new routine on %s starts as %+v, want writers %v", event, got, want)
		}
	}
	made := save("", api.EventRunFinished, nil, &yes)
	if got := save(made.ID, api.EventRunFinished, nil, nil).Filter; !got.Writers || !got.Failed {
		t.Errorf("an edit that names neither left %+v", got)
	}
	if got := save(made.ID, api.EventPROpened, nil, nil).Filter; !got.Writers {
		t.Error("another event dropped who wakes it")
	}
	if got := save(made.ID, api.EventRunFinished, &no, &no).Filter; got.Writers || got.Failed {
		t.Errorf("an edit that names both left %+v", got)
	}
	if got := save(made.ID, api.EventRunFinished, nil, nil).Filter; got.Writers {
		t.Error("an old routine, open to everyone, was narrowed by an edit")
	}
	if _, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "ada",
		Routine: api.Routine{ID: "nope", Name: "n", Prompt: "p", Event: api.EventPRComment, Every: 2}}); err == nil {
		t.Error("saved a routine there is none of")
	}

	ff.unnamed = errors.New("GitLab names nobody")
	if got := save("", api.EventRunFinished, nil, nil).Filter; got.Writers {
		t.Error("a new routine asks who started a run the forge names nobody on")
	}
	rt := api.Routine{SessionID: "ada", Name: "n", Prompt: "p", Event: api.EventRunFinished, Every: 2, Filter: api.RoutineFilter{Writers: true}}
	if _, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt}); err == nil {
		t.Error("saved a routine that could never wake")
	}
}
