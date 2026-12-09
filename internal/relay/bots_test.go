package relay

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestPeersCarryABotsRole(t *testing.T) {
	t.Parallel()
	svc := newRelay(editorWorkspace("/src/lich", "/src/lich-wt"), newFakeTerminal("s1", "s2", "s3"), nil)
	svc.SetRoles(func(id string) string {
		if id == "s2" {
			return "Builder"
		}
		return ""
	})
	peers, err := svc.Peers(t.Context(), PeersOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range peers {
		if want := map[bool]string{true: "Builder"}[p.ID == "s2"]; p.Role != want {
			t.Errorf("%s role = %q, want %q", p.Label, p.Role, want)
		}
	}
}

func TestNoticeEnvelopeForBots(t *testing.T) {
	t.Parallel()
	got := Notice(TopicRoutine, "due", Element{Tag: "prompt", Text: "look"})
	if !strings.Contains(got, `topic="routine"`) || !strings.Contains(got, "<prompt>look</prompt>") {
		t.Fatalf("notice = %q", got)
	}
}

func TestRoutineNoticeIsTitledWithItsName(t *testing.T) {
	t.Parallel()
	got := RoutineNotice("Heart & beat", "due", Element{Tag: "prompt", Text: "look"})
	if !strings.Contains(got, `topic="routine"`) || !strings.Contains(got, `title="Heart &amp; beat"`) || !strings.Contains(got, "<summary>due</summary>") {
		t.Fatalf("notice = %q", got)
	}
}

// A bot's files go to a chat as the person's attachments go, and to a
// terminal as their paths under the text with each copy's notice.
func TestDeliverFilesReachesAChatAndATerminal(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("chat", "tui")
	term.openChat("chat", acked)
	svc := newRelay(editorWorkspace("/src/lich", "/src/lich-wt"), term, nil)
	files := []api.DropAttachment{{Path: "/copies/chat/shot.png", Notice: "a copy of shot.png"}}

	if err := svc.DeliverFiles("chat", "look", files); err != nil {
		t.Fatal(err)
	}
	term.mu.Lock()
	handed := term.takes["chat"].files
	term.mu.Unlock()
	if len(handed) != 1 || !reflect.DeepEqual(handed[0], files) {
		t.Fatalf("chat handed %+v, want the files", handed)
	}
	assertNotTyped(t, term, "chat")

	if err := svc.DeliverFiles("tui", "look", files); err != nil {
		t.Fatal(err)
	}
	if typed := term.written("tui"); !strings.Contains(typed, "look") || !strings.Contains(typed, "/copies/chat/shot.png") || !strings.Contains(typed, "a copy of shot.png") {
		t.Fatalf("typed %q, want the text, the path and its notice", typed)
	}
}
