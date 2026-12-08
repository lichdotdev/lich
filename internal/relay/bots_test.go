package relay

import (
	"strings"
	"testing"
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
