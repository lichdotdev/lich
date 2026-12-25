package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// fakeRefs is a refStore whose reads answer from maps and count themselves.
type fakeRefs struct {
	mu    sync.Mutex
	lists int
	reads []int
	list  []api.Ref
	known map[int]api.Ref
	at    time.Time
}

func newFakeRefStore(f *fakeRefs) *refStore {
	s := newRefStore(nil, func() {})
	s.now = func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.at }
	s.list = func(context.Context, string) ([]api.Ref, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.lists++
		return f.list, nil
	}
	s.read = func(_ context.Context, _ string, n int) (api.Ref, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reads = append(f.reads, n)
		if ref, ok := f.known[n]; ok {
			return ref, nil
		}
		return api.Ref{}, errors.New("not found")
	}
	return s
}

// settled waits for look to stop asking anything, then answers it.
func settled(t *testing.T, s *refStore, n int) (api.Ref, bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		s.mu.Lock()
		r := s.repos["/repo"]
		busy := r == nil || r.listing || r.nums[n] == nil || r.nums[n].asking || r.nums[n].at.IsZero()
		s.mu.Unlock()
		if !busy {
			return s.look("/repo", n)
		}
		s.look("/repo", n)
	}
	t.Fatalf("#%d never settled", n)
	return api.Ref{}, false
}

// The first number reads the list, which answers the numbers in it; one not
// in it is read alone, and a number that is neither stays unknown until stale.
func TestRefStoreReadsTheListFirstThenTheRest(t *testing.T) {
	f := &fakeRefs{
		list:  []api.Ref{{Number: 1296, Pull: true, State: api.RefMerged}},
		known: map[int]api.Ref{7: {Number: 7, State: api.RefDone}},
		at:    time.Unix(1000, 0),
	}
	s := newFakeRefStore(f)
	if ref, ok := settled(t, s, 1296); !ok || ref.State != api.RefMerged {
		t.Errorf("#1296 = %+v %v, want merged", ref, ok)
	}
	if ref, ok := settled(t, s, 7); !ok || ref.State != api.RefDone {
		t.Errorf("#7 = %+v %v, want done", ref, ok)
	}
	if _, ok := settled(t, s, 99); ok {
		t.Error("#99 names nothing and was found")
	}
	f.mu.Lock()
	if f.lists != 1 || len(f.reads) != 2 {
		t.Errorf("read the list %d times and %v alone, want once and [7 99]", f.lists, f.reads)
	}
	f.known[99] = api.Ref{Number: 99, State: api.RefOpen}
	f.at = f.at.Add(refStale)
	f.mu.Unlock()
	before := s.version("/repo")
	s.look("/repo", 99)
	if _, ok := settled(t, s, 99); !ok {
		t.Error("a stale miss is not read again")
	}
	if s.version("/repo") == before {
		t.Error("a number found moved no version")
	}
}

func TestRefMarkFollowsTheState(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark}
	for _, tc := range []struct {
		ref  api.Ref
		icon any
	}{
		{api.Ref{State: api.RefOpen}, icIssueOpen},
		{api.Ref{State: api.RefOpen, Pull: true}, icPROpen},
		{api.Ref{State: api.RefDraft, Pull: true}, icPRDraft},
		{api.Ref{State: api.RefMerged, Pull: true}, icPRMerged},
		{api.Ref{State: api.RefClosed, Pull: true}, icPRClosed},
		{api.Ref{State: api.RefDone}, icIssueDone},
		{api.Ref{State: api.RefNotPlanned}, icIssueNotPlanned},
	} {
		if got := refMark(th, tc.ref); got.Icon != tc.icon {
			t.Errorf("%+v wears %v", tc.ref, got.Icon)
		}
		if refStateLabel(tc.ref) == "" {
			t.Errorf("%+v has no label", tc.ref)
		}
	}
}

func TestAHashOpensAtTheStartOfAWord(t *testing.T) {
	for text, want := range map[string]string{
		"#":              "",
		"see #12":        "12",
		"see #hover":     "hover",
		"C#":             "-",
		"page/#1":        "-",
		"fix #12 please": "-",
	} {
		q, _, _, ok := refQuery(text, len([]rune(text)))
		if !ok {
			q = "-"
		}
		if q != want {
			t.Errorf("%q: query %q, want %q", text, q, want)
		}
	}
}

func TestRefMatchesByNumberOrTitle(t *testing.T) {
	refs := []api.Ref{{Number: 1297, Title: "Show states"}, {Number: 1296, Title: "Images in answers"}, {Number: 812, Title: "Hover docs"}}
	for query, want := range map[string][]int{
		"":      {1297, 1296, 812},
		"129":   {1297, 1296},
		"8":     {812},
		"hover": {812},
		"none":  nil,
	} {
		var got []int
		for _, r := range refMatches(refs, query) {
			got = append(got, r.Number)
		}
		if len(got) != len(want) {
			t.Errorf("%q: %v, want %v", query, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%q: %v, want %v", query, got, want)
			}
		}
	}
}

// "#" opens the repository's latest issues and pull requests, typing filters
// them, and Enter puts #number in place of what was typed, unsent.
func TestTheHashListOpensFiltersAndPicks(t *testing.T) {
	u, r, f, p := mentionFrames(t)
	f.mu.Lock()
	f.answers[api.ProjectReferences.Name] = []api.Ref{
		{Number: 1297, Pull: true, State: api.RefOpen, Title: "Show the state of references"},
		{Number: 812, State: api.RefOpen, Title: "Hover shows nothing"},
	}
	f.mu.Unlock()
	typeIn(r, p, "look at #")
	for deadline := time.Now().Add(5 * time.Second); !r.shows("Hover shows nothing"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no issues on #:\n%s", r.drawn())
		}
		r.frame()
	}
	typeIn(r, p, "look at #81")
	if !r.shows("Hover shows nothing") || r.shows("Show the state of references") {
		t.Fatalf("#81 lists more than #812:\n%s", r.drawn())
	}
	r.press(key.NameReturn)
	if got := p.editor.Text(); got != "look at #812 " {
		t.Errorf("Enter left %q", got)
	}
	r.frame()
	if r.shows("Hover shows nothing") {
		t.Error("the list stays open once the number is in")
	}
	if u.model.chat.isRunning("s1") {
		t.Error("Enter on the list holds a message to send")
	}
}

var refsListing = []api.Ref{
	{Number: 1297, Pull: true, State: api.RefOpen, Title: "Show the state of issues and PRs named in the chat", Author: "meopedevts", UpdatedAt: "2026-12-07T10:00:00Z"},
	{Number: 1296, Pull: true, State: api.RefMerged, Title: "feat(native): images an answer names in code show under it in the chat", Author: "meopedevts", UpdatedAt: "2026-12-07T09:00:00Z"},
	{Number: 1295, State: api.RefOpen, Title: "Chat: hover on a #number shows nothing", Author: "meopedevts", UpdatedAt: "2026-12-06T09:00:00Z"},
	{Number: 1293, Pull: true, State: api.RefDraft, Title: "Turn fold keeps the last tool call", Author: "meopedevts", UpdatedAt: "2026-12-05T09:00:00Z"},
	{Number: 1290, State: api.RefDone, Title: "Settings close button jumps on narrow windows", Author: "meopedevts", UpdatedAt: "2026-12-04T09:00:00Z"},
	{Number: 1280, Pull: true, State: api.RefClosed, Title: "An old attempt", Author: "meopedevts", UpdatedAt: "2026-12-03T09:00:00Z"},
}

// A conversation that names issues and pull requests draws them once the
// repository's list lands; the shots go where LICH_SHOT_DIR names a folder.
func TestRefShots(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	f.mu.Lock()
	f.answers = map[string]any{api.ProjectReferences.Name: refsListing}
	f.mu.Unlock()
	u.model.projects[0].Path = pathsCheckout
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "Can you take #1295 now? It came after #1296 was merged."}})
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 1,
		Text: "The bug came in with #1296 and is what #1295 reports.\n\nI opened #1297 with the fix, and the old attempt #1280 was closed. #99999 names nothing."}})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, ok := u.model.refs.look(pathsCheckout, 1297); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the repository's list never landed")
		}
		r.frame()
	}
	r.settle(t)
	if !strings.Contains(r.drawn(), "#1296") {
		t.Fatalf("the answer is not drawn:\n%s", r.drawn())
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		u.model.refs.mu.Lock()
		e := u.model.refs.repos[pathsCheckout].nums[99999]
		done := e != nil && !e.asking && !e.at.IsZero()
		u.model.refs.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("#99999 was never read")
		}
		r.frame()
	}
	if _, ok := u.model.refs.look(pathsCheckout, 99999); ok {
		t.Error("an empty answer for #99999 counts as found")
	}
	r.settle(t)
	writeShot(t, r, "refs-chat.png")
	p := u.chats.pane("s1")
	typeIn(r, p, "look at #129")
	r.settle(t)
	if !r.shows("Turn fold keeps the last tool call") {
		t.Fatalf("#129 lists nothing:\n%s", r.drawn())
	}
	writeShot(t, r, "refs-picker.png")
}

func TestRefStoreNamesTheCheckoutsRepository(t *testing.T) {
	s := newRefStore(nil, func() {})
	s.list = func(context.Context, string) ([]api.Ref, error) {
		return []api.Ref{{Number: 3, URL: "https://github.com/lichdotdev/lich/pull/3"}}, nil
	}
	before := s.version("/repo")
	if _, known := s.home("/repo"); known {
		t.Fatal("known before its list was read")
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.version("/repo") == before {
		if time.Now().After(deadline) {
			t.Fatal("the list never landed")
		}
		time.Sleep(time.Millisecond)
	}
	if repo, known := s.home("/repo"); repo != "lichdotdev/lich" || !known {
		t.Errorf("home = %q, %v", repo, known)
	}
}
