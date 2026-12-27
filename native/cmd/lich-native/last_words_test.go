package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// saidBackend answers LastTurnSaid with said, or fails while said is "fail".
// A held read waits on hold.
type saidBackend struct {
	mu    sync.Mutex
	said  string
	reads int
	hold  chan struct{}
}

func (f *saidBackend) set(said string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.said = said
}

func (f *saidBackend) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func (f *saidBackend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	var result any
	if strings.HasSuffix(r.URL.Path, api.TerminalLastTurnSaid.Name) {
		f.mu.Lock()
		f.reads++
		said, hold := f.said, f.hold
		f.hold = nil
		f.mu.Unlock()
		if hold != nil {
			<-hold
		}
		if said == "fail" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		result = api.LastSaid{Text: said}
	}
	_ = json.NewEncoder(w).Encode(result)
}

// wordsModel is a model with sessions a1 (on screen) and a2 of kind.
func wordsModel(t *testing.T, kind, said string) (*model, *saidBackend) {
	t.Helper()
	f := &saidBackend{said: said}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	m := modelOn("a")
	m.client = clientOf(srv)
	p, i := m.sessionAt("a2")
	p.Sessions[i].Kind = kind
	return m, f
}

func applyTurn(t *testing.T, m *model, id, state string) {
	t.Helper()
	if err := m.applyStatus(t.Context(), statusEv(t, statusEvent{ID: id, State: state})); err != nil {
		t.Fatal(err)
	}
}

func waitWords(t *testing.T, m *model, id, want string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); m.lastWords(id) != want; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("words of %s are %q, want %q", id, m.lastWords(id), want)
		}
	}
}

// readLanded waits out the read of id's current turn.
func readLanded(t *testing.T, m *model, id string) {
	t.Helper()
	_, _ = m.finishedSaid(t.Context(), id)
}

// bellDrawn is the bell's panel over m's queue, settled, and its height.
func bellDrawn(m *model) (*frameRig, *int) {
	b := &bellMenu{rows: map[string]*ui.Clickable{}, dismiss: map[string]*ui.Clickable{}, tips: map[string]*ui.Tooltip{}, said: m.lastWords}
	height := new(int)
	r := newFrameRig(image.Pt(320, 600), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		*height = b.content(gtx, th, new(ui.Root), m.notifications()).Size.Y
	})
	r.frames(2)
	return r, height
}

// tooltipDrawn is session id's tooltip, settled, and its height.
func tooltipDrawn(t *testing.T, m *model, id string) (*frameRig, *int) {
	t.Helper()
	height := new(int)
	r := newFrameRig(image.Pt(300, 600), func(gtx C, th *ui.Theme) {
		sv, ok := m.sessionViewOf(id)
		if !ok {
			t.Fatalf("no session %s", id)
		}
		gtx.Constraints.Min = image.Point{}
		*height = sessionTooltip(th, &sv)(gtx).Size.Y
	})
	r.frames(2)
	return r, height
}

func TestAFinishedTurnShowsWhatItSaidForEveryProvider(t *testing.T) {
	const said = "## Done\n\nThe **docs** open on `hover`."
	const plain = "The docs open on hover."
	for _, kind := range bellKinds {
		t.Run(kind, func(t *testing.T) {
			// Cursor CLI has no conversation lich reads: the backend says nothing.
			answer, want, row := said, plain, "alpha · "+plain
			if kind == "cursor" {
				answer, want, row = "", "", "alpha"
			}
			m, f := wordsModel(t, kind, answer)
			applyTurn(t, m, "a2", statusBusy)
			applyTurn(t, m, "a2", statusDone)
			readLanded(t, m, "a2")

			if r, _ := bellDrawn(m); !r.shows(row) {
				t.Errorf("the bell draws no %q:\n%s", row, r.drawn())
			}
			if r, _ := tooltipDrawn(t, m, "a2"); r.shows(plain) != (want != "") {
				t.Errorf("tooltip, want %q:\n%s", want, r.drawn())
			}
			if n := f.count(); n != 1 {
				t.Errorf("%d reads of one turn, want 1", n)
			}
		})
	}
}

func TestAFailedReadLeavesTheRowAsItWas(t *testing.T) {
	m, f := wordsModel(t, "claude", "fail")
	applyTurn(t, m, "a2", statusDone)
	readLanded(t, m, "a2")
	if r, _ := bellDrawn(m); !r.shows("alpha") {
		t.Errorf("the row changed:\n%s", r.drawn())
	}
	bellDrawn(m)
	if n := f.count(); n != 1 {
		t.Errorf("%d reads, want the failure kept until the next turn", n)
	}
}

func TestALongAnswerTakesTwoLinesAtMost(t *testing.T) {
	// heights are the bell's and the tooltip's with a turn that said said.
	heights := func(t *testing.T, said string) (bell, tip int) {
		t.Helper()
		m, _ := wordsModel(t, "claude", said)
		applyTurn(t, m, "a2", statusDone)
		readLanded(t, m, "a2")
		if line := m.lastWords("a2"); strings.ContainsAny(line, "\n|") || strings.Contains(line, "```") {
			t.Errorf("marks or breaks left in %q", line)
		}
		_, b := bellDrawn(m)
		_, h := tooltipDrawn(t, m, "a2")
		return *b, *h
	}
	// A line of TextXS is 16px in the rig.
	const line = 16
	bell, tip := heights(t, "Ok.")
	for name, said := range map[string]string{
		"prose":     strings.Repeat("many words here ", 200),
		"long word": strings.Repeat("x", 900),
		"report":    "## Report\n\n| file | what |\n|---|---|\n| a | changed |\n\n" + strings.Repeat("y", 200),
		"code":      "```go\n" + strings.Repeat("func a() {}\n", 40) + "```",
		"link":      "[" + strings.Repeat("a link ", 40) + "](https://example.com/" + strings.Repeat("p", 300) + ")",
	} {
		b, h := heights(t, said)
		if b != bell+line || h != tip+line {
			t.Errorf("%s: bell %d and tooltip %d, want one line over %d and %d", name, b, h, bell, tip)
		}
	}
}

func TestANewTurnHidesTheOldWordsAndDropsALateRead(t *testing.T) {
	m, f := wordsModel(t, "claude", "first turn")
	applyTurn(t, m, "a2", statusDone)
	waitWords(t, m, "a2", "first turn")

	applyTurn(t, m, "a2", statusBusy)
	if got := m.lastWords("a2"); got != "" {
		t.Errorf("a running turn shows %q", got)
	}
	if r, _ := tooltipDrawn(t, m, "a2"); r.shows("first turn") {
		t.Error("the tooltip of a running turn shows the previous one's words")
	}

	// The second turn's read hangs until the third turn has started.
	hold := make(chan struct{})
	f.mu.Lock()
	f.said, f.hold = "second turn", hold
	f.mu.Unlock()
	applyTurn(t, m, "a2", statusDone)
	m.mu.Lock()
	late := m.status.wordsOf("a2")
	m.mu.Unlock()
	m.lastWords("a2")
	for f.count() < 2 {
		time.Sleep(time.Millisecond)
	}
	applyTurn(t, m, "a2", statusBusy)
	f.set("third turn")
	applyTurn(t, m, "a2", statusDone)
	waitWords(t, m, "a2", "third turn")
	close(hold)
	_, _ = m.readWords(t.Context(), "a2", late)
	if got := m.lastWords("a2"); got != "third turn" {
		t.Errorf("a late read left %q", got)
	}
}

func TestARestoredTurnIsReadWhenFirstDrawn(t *testing.T) {
	m, f := wordsModel(t, "claude", "from before")
	m.mu.Lock()
	m.status.restoreUnread([]string{"a2"})
	m.mu.Unlock()
	m.notifications()
	m.sessionViewOf("a2")
	if n := f.count(); n != 0 {
		t.Fatalf("%d reads before anything was drawn", n)
	}
	waitWords(t, m, "a2", "from before")
}

func TestWaitingRowsAndProgramReportsSayNothingNew(t *testing.T) {
	m, f := wordsModel(t, "claude", "earlier words")
	applyTurn(t, m, "a2", statusWaiting)
	r, _ := bellDrawn(m)
	if !r.shows("alpha") || r.shows("alpha · earlier words") {
		t.Errorf("a waiting row changed:\n%s", r.drawn())
	}
	if err := m.applyStatus(t.Context(), statusEv(t, statusEvent{ID: "a2", State: statusDone, Program: true})); err != nil {
		t.Fatal(err)
	}
	if got := m.lastWords("a2"); got != "" || f.count() != 0 {
		t.Errorf("a program's done shows %q after %d reads", got, f.count())
	}
	if !slices.ContainsFunc(m.notifications(), func(n notification) bool { return n.ID == "a2" }) {
		t.Error("the row left the bell")
	}
}

func TestAServersFinishedTurnIsReadFromThatServer(t *testing.T) {
	f := &saidBackend{said: "from the box"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	m := modelOn("a")
	m.client = backend.New(backend.Runtime{Port: 1, Token: "tok"})
	id := backend.Key("box", "s9")
	if _, err := m.client.AddServer("box", runtimeOf(srv)); err != nil {
		t.Fatal(err)
	}
	applyTurn(t, m, id, statusDone)
	waitWords(t, m, id, "from the box")
}
