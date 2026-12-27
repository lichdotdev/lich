// stubBins lives in the Unix-only suite (terminal_test.go), so this rides the
// same tag.
//go:build !windows

package terminal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
)

// lateSaid is a conversation whose first turn is filed, and say which files the
// next answer the way its provider does.
type lateSaid struct {
	id, cwd string
	say     func(text string)
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func execDB(t *testing.T, path string, queries ...string) {
	t.Helper()
	// The turn's own readers hold the database while the answer lands.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

// fileConversation plants kind's conversation holding one answer, "old".
func fileConversation(t *testing.T, kind string) lateSaid {
	t.Helper()
	blankTranscriptDirs(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "omp"))
	t.Setenv(providers.KiroHomeVar, "")
	c := lateSaid{id: "conv-" + kind}
	jsonl := func(path, format string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		c.say = func(text string) { appendLine(t, path, fmt.Sprintf(format, text)) }
	}
	switch kind {
	case providers.Claude:
		jsonl(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-repo", c.id+".jsonl"),
			`{"type":"assistant","message":{"content":[{"type":"text","text":%q}]}}`)
	case providers.Codex:
		jsonl(filepath.Join(os.Getenv("CODEX_HOME"), "sessions", "2026", "08", "18", "rollout-now-"+c.id+".jsonl"),
			`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":%q}]}}`)
	case providers.OMP:
		jsonl(filepath.Join(home, "omp", "sessions", "--repo--", "1_"+c.id+".jsonl"),
			`{"type":"message","message":{"role":"assistant","content":[{"type":"text","text":%q}]}}`)
	case providers.Antigravity:
		jsonl(filepath.Join(home, ".gemini", "antigravity-cli", "brain", c.id, ".system_generated", "logs", "transcript.jsonl"),
			`{"type":"PLANNER_RESPONSE","source":"MODEL","content":%q}`)
	case providers.Kiro:
		meta := filepath.Join(home, ".kiro", "sessions", "cli", c.id+".json")
		jsonl(kiroTranscriptPath(meta), `{"kind":"AssistantMessage","version":1,"data":{"content":[{"kind":"text","data":%q}]}}`)
		appendLine(t, meta, "{}")
	case providers.OpenCode:
		path, _ := opencodeSessionDB()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		execDB(t, path,
			`CREATE TABLE session (id TEXT PRIMARY KEY)`,
			`INSERT INTO session VALUES ('`+c.id+`')`,
			`CREATE TABLE message (id INTEGER PRIMARY KEY, data TEXT)`,
			`CREATE TABLE part (message_id INTEGER, session_id TEXT, time_created INTEGER, data TEXT)`)
		n := 0
		c.say = func(text string) {
			n++
			execDB(t, path,
				fmt.Sprintf(`INSERT INTO message VALUES (%d, '{"role":"assistant"}')`, n),
				fmt.Sprintf(`INSERT INTO part VALUES (%d, '%s', %d, '{"type":"text","text":"%s"}')`, n, c.id, n, text))
		}
	case providers.Crush:
		c.cwd = t.TempDir()
		path, _ := crushSessionDB(c.cwd)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		execDB(t, path,
			`CREATE TABLE sessions (id TEXT PRIMARY KEY)`,
			`INSERT INTO sessions VALUES ('`+c.id+`')`,
			`CREATE TABLE messages (session_id TEXT, role TEXT, is_summary_message INTEGER, created_at INTEGER, parts TEXT)`)
		n := 0
		c.say = func(text string) {
			n++
			execDB(t, path, fmt.Sprintf(`INSERT INTO messages VALUES ('%s', 'assistant', 0, %d, '[{"type":"text","data":{"text":"%s"}}]')`, c.id, n, text))
		}
	default:
		// Cursor CLI files nothing lich reads.
		c.say = func(string) {}
	}
	c.say("old")
	return c
}

// flushRig is a service over one session in a terminal, its clock stopped, that
// records each wait for the transcript instead of sleeping it.
type flushRig struct {
	svc   *Service
	now   time.Time
	waits []time.Duration
	// onWait is what the provider writes while lich waits.
	onWait func()
}

func newFlushRig(kind string, c lateSaid) *flushRig {
	r := &flushRig{svc: New(stubBins{providerSession: c.id}, nil, events.New()), now: time.Unix(1000, 0)}
	r.svc.statuses.now = func() time.Time { return r.now }
	r.svc.spawns.Store("s1", spawn{kind: kind, cwd: c.cwd})
	r.svc.flushWait = func(_ context.Context, d time.Duration) error {
		r.waits = append(r.waits, d)
		if r.onWait != nil {
			r.onWait()
		}
		return nil
	}
	return r
}

func (r *flushRig) turn(states ...string) {
	for _, state := range states {
		r.svc.applyState(hookRequest{SessionID: "s1", State: state})
	}
}

func (r *flushRig) said(t *testing.T) string {
	t.Helper()
	got, err := r.svc.LastTurnSaid(t.Context(), api.SessionIDOptions{ID: "s1"})
	if err != nil {
		t.Fatalf("LastTurnSaid: %v", err)
	}
	return got.Text
}

func TestLastTurnSaidWaitsForTheAnswerATurnsEndRanAheadOf(t *testing.T) {
	for _, info := range providers.Registry {
		t.Run(info.ID, func(t *testing.T) {
			c := fileConversation(t, info.ID)
			r := newFlushRig(info.ID, c)
			r.turn(statusBusy, statusDone)
			r.onWait = func() { c.say("new") }
			r.now = r.now.Add(100 * time.Millisecond)

			want := "new"
			if info.ID == providers.Cursor {
				want = ""
			}
			if got := r.said(t); got != want {
				t.Errorf("LastTurnSaid = %q, want %q", got, want)
			}
			if len(r.waits) != 1 || r.waits[0] != turnEndFlushLag-100*time.Millisecond {
				t.Errorf("waited %v, want the rest of the lag once", r.waits)
			}
		})
	}
}

func TestLastTurnSaidReadsATurnLongOverAtOnce(t *testing.T) {
	for name, states := range map[string][]string{
		"over":    {statusBusy, statusDone},
		"running": {statusBusy},
		"none":    nil,
	} {
		t.Run(name, func(t *testing.T) {
			c := fileConversation(t, providers.Claude)
			r := newFlushRig(providers.Claude, c)
			r.turn(states...)
			r.now = r.now.Add(turnEndFlushLag)
			if got := r.said(t); got != "old" || len(r.waits) != 0 {
				t.Errorf("LastTurnSaid = %q after waits %v, want %q at once", got, r.waits, "old")
			}
		})
	}
}

func TestLastTurnSaidStopsWaitingWhenItsCallerLeaves(t *testing.T) {
	c := fileConversation(t, providers.Claude)
	r := newFlushRig(providers.Claude, c)
	r.svc.flushWait = sleepCtx
	r.turn(statusBusy, statusDone)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.svc.LastTurnSaid(ctx, api.SessionIDOptions{ID: "s1"}); !errors.Is(err, context.Canceled) {
		t.Errorf("LastTurnSaid = %v, want context.Canceled", err)
	}
}

func TestSleepCtxRunsOutItsTime(t *testing.T) {
	if err := sleepCtx(t.Context(), time.Millisecond); err != nil {
		t.Errorf("sleepCtx = %v", err)
	}
}
