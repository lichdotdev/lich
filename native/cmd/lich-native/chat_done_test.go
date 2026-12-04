package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

func TestATurnsLineSaysHowItEndedAndWhen(t *testing.T) {
	for _, c := range []struct {
		reason string
		took   time.Duration
		want   string
	}{
		{"end_turn", 64 * time.Second, "Worked for 1m 4s"},
		{"max_tokens", 48 * time.Second, "Worked for 48s"},
		{"", 753 * time.Millisecond, "Worked"},
		{stopCancelled, 41 * time.Second, "Stopped after 41s"},
		{stopCancelled, 0, "Stopped"},
		{stopError, 12 * time.Second, "Failed after 12s"},
		{stopError, 0, "Failed"},
	} {
		if got := chatDoneLabel(c.reason, c.took); got != c.want {
			t.Errorf("a turn that stopped for %q after %v reads %q, want %q", c.reason, c.took, got, c.want)
		}
	}
}

// The files' head says how many, in the plural the language takes.
func TestTheFilesHeadCountsThem(t *testing.T) {
	if got := chatFilesCount(3); got != "Changed 3 files" {
		t.Errorf("3 files read %q", got)
	}
	defer i18n.SetCurrent(i18n.EN)
	i18n.SetCurrent(i18n.RU)
	if got := chatFilesCount(2); got != "Изменено 2 файла" {
		t.Errorf("two files in Russian read %q, want its few form", got)
	}
}

func TestTheStoreTiesATurnEndToTheTurnItClosed(t *testing.T) {
	var s chatStore
	s.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1}, {ID: "u2", Kind: api.ItemUser, Turn: 2}})
	s.turn(api.ChatTurn{SessionID: "s1", Running: true})
	s.turn(api.ChatTurn{SessionID: "s1", StopReason: "cancelled", Changes: &api.ChatTurnChanges{Files: 1}})
	if end, ok := s.endOf("s1", 2); !ok || end.StopReason != "cancelled" || end.Changes.Files != 1 {
		t.Errorf("turn 2 ended %+v, %v, want the event's end", end, ok)
	}
	if _, ok := s.endOf("s1", 1); ok {
		t.Error("turn 1, which no event closed, has an end")
	}
	s.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1}})
	if _, ok := s.endOf("s1", 2); ok {
		t.Error("an end outlived the history read over it")
	}
	s.turn(api.ChatTurn{SessionID: "other", StopReason: "end_turn"})
	if _, ok := s.endOf("other", 0); ok {
		t.Error("a conversation the window never heard has an end")
	}
}
