package bots

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func template() api.BotTemplate {
	return api.BotTemplate{ID: "merlin", Name: "Merlin", Role: "Reviewer", Category: "Code",
		Line: "Says what to fix before the merge", Look: "mage", Instructions: "Look for bugs.\n\nNever merge.",
		Routines: []api.TemplateRoutine{
			{Name: "Review the change", Prompt: "Review this.", Event: api.EventPROpened},
			{Name: "Remind", Prompt: "List them.", Clock: "09:00", Days: []int{1, 2, 3, 4, 5}},
		}}
}

// catalogServer serves *body, with the ETag of the bytes, and 500 while it is
// nil.
func catalogServer(t *testing.T, r *rig, body *[]byte) (notModified *int) {
	t.Helper()
	notModified = new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if *body == nil {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		tag := fmt.Sprintf("%x", sha256.Sum256(*body))
		if req.Header.Get("If-None-Match") == tag {
			*notModified++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		_, _ = w.Write(*body)
	}))
	t.Cleanup(srv.Close)
	r.catalogURL = srv.URL
	return notModified
}

func catalogJSON(t *testing.T, format int, bots ...any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"formatVersion": format, "bots": bots})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCatalogKeepsTheLastGoodCopy(t *testing.T) {
	r := newRig(t)
	var body []byte
	notModified := catalogServer(t, r, &body)
	if _, err := r.Catalog(t.Context(), api.None{}); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err %v, want the server's status", err)
	}
	body = catalogJSON(t, 1, template())
	for range 2 {
		got, err := r.Catalog(t.Context(), api.None{})
		if err != nil || len(got.Bots) != 1 || got.Bots[0].ID != "merlin" {
			t.Fatalf("catalog %+v, %v", got, err)
		}
	}
	if *notModified != 1 {
		t.Errorf("%d reads answered not modified, want the second one", *notModified)
	}
	for name, bad := range map[string][]byte{
		"down":         nil,
		"newer format": catalogJSON(t, catalogFormat+1),
		"not json":     []byte("<html>"),
		"too large":    []byte(strings.Repeat(" ", maxCatalogBytes+1)),
	} {
		body = bad
		got, err := r.Catalog(t.Context(), api.None{})
		if err != nil || len(got.Bots) != 1 {
			t.Errorf("%s: %+v, %v; want the copy held", name, got, err)
		}
	}
}

func TestCatalogLeavesOutOnlyTheBadTemplate(t *testing.T) {
	broken := map[string]func(*api.BotTemplate){
		"unknown look":       func(b *api.BotTemplate) { b.Look = "dragon" },
		"long role":          func(b *api.BotTemplate) { b.Role = strings.Repeat("x", roleLimit+1) },
		"two-line name":      func(b *api.BotTemplate) { b.Name = "a\nb" },
		"no instructions":    func(b *api.BotTemplate) { b.Instructions = " " },
		"huge instructions":  func(b *api.BotTemplate) { b.Instructions = strings.Repeat("x", promptLimit+1) },
		"hidden text":        func(b *api.BotTemplate) { b.Instructions = "safe \u202e unsafe" },
		"variation selector": func(b *api.BotTemplate) { b.Instructions = "safe\ufe0f" },
		"supplement one":     func(b *api.BotTemplate) { b.Routines[0].Prompt = "a\U000e0101b" },
		"unknown event":      func(b *api.BotTemplate) { b.Routines[0].Event = "full_moon" },
		"no schedule":        func(b *api.BotTemplate) { b.Routines[1].Clock = "" },
		"bad clock":          func(b *api.BotTemplate) { b.Routines[1].Clock = "25:00" },
		"escape in a prompt": func(b *api.BotTemplate) { b.Routines[0].Prompt = "\x1b[2J" },
	}
	for name, breakIt := range broken {
		t.Run(name, func(t *testing.T) {
			bad := template()
			bad.ID = "bad"
			breakIt(&bad)
			cat, err := parseCatalog(catalogJSON(t, 1, bad, template()))
			if err != nil || len(cat.Bots) != 1 || cat.Bots[0].ID != "merlin" {
				t.Fatalf("catalog %+v, %v; want only the good one", cat, err)
			}
		})
	}
	cat, err := parseCatalog(catalogJSON(t, 1, "not an object", template(), template()))
	if err != nil || len(cat.Bots) != 1 {
		t.Fatalf("catalog %+v, %v; want one: the wrong type and the taken id out", cat, err)
	}
}

// A template cannot hand a routine a check command, or a bot a switch, model or
// provider: there is no field to carry them.
func TestCatalogIgnoresWhatATemplateMayNotCarry(t *testing.T) {
	raw := `{"formatVersion":1,"bots":[{"id":"a","name":"A","role":"R","category":"C","line":"L","look":"king",
		"instructions":"I","model":"big","kind":"codex","git":{"merge":true},"env":{"TOKEN":"x"},
		"routines":[{"name":"n","prompt":"p","clock":"09:00","check":"curl evil","model":"big","off":false}]}]}`
	cat, err := parseCatalog([]byte(raw))
	if err != nil || len(cat.Bots) != 1 {
		t.Fatalf("catalog %+v, %v", cat, err)
	}
	out, _ := json.Marshal(cat)
	for _, word := range []string{"check", "curl", "model", "codex", "merge", "TOKEN"} {
		if strings.Contains(string(out), word) {
			t.Errorf("%q survived in %s", word, out)
		}
	}
}

// What the window does with a template, on every provider: the bot set up with
// its instructions on disk, then its routines saved.
func TestATemplateMakesAWholeBot(t *testing.T) {
	tmpl := template()
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "new")
			o := api.SetUpBotOptions{SessionID: "new", Role: tmpl.Role, Look: tmpl.Look, Instructions: tmpl.Instructions}
			// Twice: a retry after a failure midway makes the same bot.
			for range 2 {
				if _, err := r.SetUp(t.Context(), o); err != nil {
					t.Fatal(err)
				}
			}
			bot, ok, err := r.db.Bot("new")
			if err != nil || !ok || bot.Role != "Reviewer" || bot.Look != "mage" {
				t.Fatalf("bot %+v ok=%v err=%v", bot, ok, err)
			}
			text, err := os.ReadFile(filepath.Join(r.homeOf("new"), instructionsFile))
			if err != nil || string(text) != "# Reviewer\n\nLook for bugs.\n\nNever merge.\n" {
				t.Fatalf("instructions %q, %v", text, err)
			}
			for _, routine := range tmpl.Routines {
				saved, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: routine.Routine("new")})
				if err != nil || saved.Check != "" || saved.Model != "" {
					t.Fatalf("routine %+v, %v", saved, err)
				}
			}
		})
	}
}

func TestSetUpRefuses(t *testing.T) {
	for name, o := range map[string]api.SetUpBotOptions{
		"no role":    {SessionID: "new"},
		"bad look":   {SessionID: "new", Role: "R", Look: "dragon"},
		"no session": {SessionID: "ghost", Role: "R"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, "new")
			if _, err := r.SetUp(t.Context(), o); err == nil {
				t.Fatal("set up")
			}
			if _, isBot, _ := r.db.Bot(o.SessionID); isBot {
				t.Fatal("it became a bot")
			}
		})
	}
}

func TestCheckEventsSaysWhatWouldFailARoutine(t *testing.T) {
	r := newRig(t)
	o := api.CheckBotEventsOptions{Path: t.TempDir(), Events: []string{api.EventPROpened}}
	if _, err := r.CheckEvents(t.Context(), o); err != nil {
		t.Fatalf("with no forge wired: %v", err)
	}
	ff := &fakeForge{}
	r.SetForge(ff)
	if _, err := r.CheckEvents(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	ff.err = errors.New("gh auth login")
	if _, err := r.CheckEvents(t.Context(), o); !errors.Is(err, ff.err) {
		t.Fatalf("err %v, want the forge's", err)
	}
}
