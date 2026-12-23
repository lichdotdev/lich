//go:build !windows

package terminal

import (
	"database/sql"
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
)

const (
	tookMark = `ticket="4b9bc94e"`
	// tookTask is a task's envelope as it sits inside a JSON string.
	tookTask = `<lich-notification kind=\"task\" ticket=\"4b9bc94e\">\n<prompt>x</prompt>`
)

// Every provider whose terminal conversation lich reads: a message its agent
// took is found in the shape that provider files it in. One still queued, or
// only quoted by the agent, is not.
func TestTookReadsEveryTranscript(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		kind string
		line string
		want bool
	}{
		"claude, a turn of its own":  {providers.Claude, `{"type":"user","message":{"content":"` + tookTask + `"}}`, true},
		"claude, joined into a turn": {providers.Claude, `{"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"` + tookTask + `"}}`, true},
		"claude, joined with an image": {providers.Claude,
			`{"type":"attachment","attachment":{"type":"queued_command","prompt":[{"type":"image"},{"type":"text","text":"` + tookTask + `"}]}}`, true},
		"claude, still queued":        {providers.Claude, `{"type":"queue-operation","operation":"enqueue","content":"` + tookTask + `"}`, false},
		"claude, another attachment":  {providers.Claude, `{"type":"attachment","attachment":{"type":"hook_success","content":"` + tookTask + `"}}`, false},
		"claude, a subagent's":        {providers.Claude, `{"type":"attachment","isSidechain":true,"attachment":{"type":"queued_command","prompt":"` + tookTask + `"}}`, false},
		"claude, quoted by the agent": {providers.Claude, `{"type":"assistant","message":{"content":[{"type":"text","text":"` + tookTask + `"}]}}`, false},
		"claude, printed by a tool":   {providers.Claude, `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + tookTask + `"}]}}`, false},
		"codex":                       {providers.Codex, `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + tookTask + `"}]}}`, true},
		"oh-my-pi":                    {providers.OMP, `{"type":"message","message":{"role":"user","content":[{"type":"text","text":"` + tookTask + `"}]}}`, true},
		"kiro":                        {providers.Kiro, `{"kind":"Prompt","data":{"content":[{"kind":"text","data":"` + tookTask + `"}]}}`, true},
		"antigravity":                 {providers.Antigravity, `{"type":"USER_INPUT","content":"<USER_REQUEST>\n` + tookTask + `"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "s.jsonl")
			writeLines(t, path, saidPad(searchTailBytes), tc.line, saidPad(searchTailBytes))
			src := usageSource{kind: tc.kind, path: path}
			if tc.kind == providers.Kiro {
				src.path = strings.TrimSuffix(path, "l")
			}
			if took, known := tookIn(src, tookMark); took != tc.want || !known {
				t.Errorf("tookIn = %v, %v, want %v, true", took, known, tc.want)
			}
			if took, known := tookIn(src, `ticket="ffffffff"`); took || !known {
				t.Errorf("tookIn of a message never read = %v, %v, want false, true", took, known)
			}
		})
	}
}

func TestTookReadsTheDatabases(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ kind, path, id, quote, insert string }{
		{providers.OpenCode, opencodeMessageDB(t), "ses_1",
			`INSERT INTO part VALUES ('p8','m2','ses_1',8,'{"type":"text","text":"` + tookTask + `"}')`,
			`INSERT INTO part VALUES ('p9','m1','ses_1',9,'{"type":"text","text":"` + tookTask + `"}')`},
		{providers.Crush, crushMessageDB(t), "crush-1",
			`INSERT INTO messages VALUES ('m8','crush-1','assistant','[{"type":"text","data":{"text":"` + tookTask + `"}}]',8,0)`,
			`INSERT INTO messages VALUES ('m9','crush-1','user','[{"type":"text","data":{"text":"` + tookTask + `"}}]',9,0)`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			src := usageSource{kind: tc.kind, path: tc.path, id: tc.id}
			insert := func(statement string) {
				t.Helper()
				db, err := sql.Open("sqlite", tc.path)
				if err != nil {
					t.Fatal(err)
				}
				_, err = db.Exec(statement)
				if closeErr := db.Close(); err != nil || closeErr != nil {
					t.Fatal(err, closeErr)
				}
			}
			insert(tc.quote)
			if took, known := tookIn(src, tookMark); took || !known {
				t.Errorf("quoted by the agent = %v, %v, want false, true", took, known)
			}
			insert(tc.insert)
			if took, known := tookIn(src, tookMark); !took || !known {
				t.Errorf("after = %v, %v, want true, true", took, known)
			}
		})
	}
}

// Crush files a paste of more than a few lines as an attachment, in base64
// beside an empty text part (measured on 0.100.0).
func TestTookReadsCrushsLongPaste(t *testing.T) {
	t.Parallel()
	path := crushMessageDB(t)
	src := usageSource{kind: providers.Crush, path: path, id: "crush-1"}
	attach := func(id, role, mime, data string) {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(`INSERT INTO messages VALUES (?,'crush-1',?,?,9,0)`, id, role,
			`[{"type":"text","data":{"text":""}},{"type":"binary","data":{"Path":"paste_1.txt","MIMEType":"`+mime+`","Data":"`+data+`"}},{"type":"finish","data":{"reason":"stop","time":0}}]`)
		if closeErr := db.Close(); err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
	paste := base64.StdEncoding.EncodeToString([]byte("<lich-notification kind=\"task\" " + tookMark + ">\n<prompt>x</prompt>"))
	attach("m7", "user", "image/png", "iVBORw0KGgo=")
	if took, known := tookIn(src, tookMark); took || !known {
		t.Errorf("beside an image = %v, %v, want false, true", took, known)
	}
	attach("m8", "user", "text/plain; charset=utf-8", paste)
	if took, known := tookIn(src, tookMark); !took || !known {
		t.Errorf("pasted = %v, %v, want true, true", took, known)
	}
	if took, known := tookIn(src, `ticket="ffffffff"`); took || !known {
		t.Errorf("another message = %v, %v, want false, true", took, known)
	}
	attach("m9", "user", "text/plain; charset=utf-8", "not base64")
	if took, known := tookIn(src, `ticket="ffffffff"`); took || known {
		t.Errorf("beside an attachment lich cannot read = %v, %v, want false, false", took, known)
	}
}

// opencode 2 files its messages in tables of its own.
func TestTookReadsOpencode2(t *testing.T) {
	plantOpencode2DB(t)
	if took, known := tookIn(opencode2Source(t, "ses_new"), "port the worktree hash"); !took || !known {
		t.Errorf("tookIn = %v, %v, want true, true", took, known)
	}
	if took, known := tookIn(opencode2Source(t, "ses_new"), "The worktree port is a hash."); took || !known {
		t.Errorf("tookIn of the agent's words = %v, %v, want false, true", took, known)
	}
}

// Where there is no conversation to read, lich does not claim to know.
func TestTookSaysWhenItCannotTell(t *testing.T) {
	writeTranscript(t, "uuid-1", strings.ReplaceAll(`{"type":"user","message":{"content":"TASK"}}`, "TASK", tookTask)+"\n")
	svc := New(stubBins{providerSession: "uuid-1"}, nil, events.New())
	if took, known := svc.Took("s1", tookMark); !took || !known {
		t.Errorf("Took = %v, %v, want true, true", took, known)
	}
	for name, src := range map[string]usageSource{
		"cursor":             {kind: providers.Cursor, path: "x"},
		"a missing file":     {kind: providers.Claude, path: filepath.Join(t.TempDir(), "none.jsonl")},
		"a missing database": {kind: providers.Crush, path: filepath.Join(t.TempDir(), "none.db"), id: "x"},
	} {
		if took, known := tookIn(src, tookMark); took || known {
			t.Errorf("%s: %v, %v, want false, false", name, took, known)
		}
	}
	for name, session := range map[string]string{"no conversation": "", "an unknown conversation": "uuid-none"} {
		if took, known := New(stubBins{providerSession: session}, nil, events.New()).Took("s1", tookMark); took || known {
			t.Errorf("%s: %v, %v, want false, false", name, took, known)
		}
	}
}
