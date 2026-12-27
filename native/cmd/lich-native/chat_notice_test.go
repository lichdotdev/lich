package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// failedTurn is a turn that failed with nothing done, 12 seconds in.
func failedTurn(notice backend.ChatItem) []backend.ChatItem {
	notice.ID, notice.Kind, notice.Turn, notice.At = "notice-1", api.ItemNotice, 1, 13000
	return []backend.ChatItem{{ID: "user-1", Kind: api.ItemUser, Turn: 1, Text: "use the same tooltip", At: 1000}, notice}
}

func overloaded(again bool) []backend.ChatItem {
	return failedTurn(backend.ChatItem{Notice: api.NoticeTurnFailed, Text: "The model is overloaded.", Detail: "The model is overloaded.", Again: again})
}

func (r *frameRig) calls(f *chatBackend, method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return !strings.HasPrefix(c, method+" ") }))
}

// A failed turn is one row, the time and the reason, with Send again only
// where the backend offers it.
func TestAFailedTurnIsOneRowThatSendsAgain(t *testing.T) {
	failed := i18n.T("chat.done.failedAfter", i18n.Args{"time": chatElapsed(12e9)})
	again := i18n.T("chat.notice.sendAgain")
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", overloaded(false))
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: stopError})
	r.settle(t)
	if !r.showsAll(failed, "The model is overloaded.") || r.shows(again) {
		t.Fatalf("a failed turn with no offer:\n%s", r.drawn())
	}
	if n := strings.Count(r.drawn(), failed); n != 1 {
		t.Errorf("the failure is said %d times:\n%s", n, r.drawn())
	}
	u.model.chat.history("s1", overloaded(true))
	r.settle(t)
	r.pressLabel(t, again)
	f.waitCall(t, api.ChatSendAgain.Name)
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	if r.shows(again) {
		t.Errorf("Send again stands while a turn runs:\n%s", r.drawn())
	}
}

// A notice of no kind, from an older server, or of one this window does not
// know, is read whole.
func TestANoticeOfAnUnknownKindDrawsItsWholeText(t *testing.T) {
	for _, kind := range []string{"", "some-kind-of-tomorrow"} {
		u, r, _ := chatFrames(t, api.ViewChat)
		u.model.chat.history("s1", failedTurn(backend.ChatItem{Notice: kind, Text: "Something odd: it broke.", Detail: "it broke."}))
		r.settle(t)
		if !r.shows("Something odd: it broke.") {
			t.Errorf("kind %q:\n%s", kind, r.drawn())
		}
	}
}

func TestANoticeSaysWhatHappenedInTheWindowsLanguage(t *testing.T) {
	defer i18n.SetCurrent(i18n.EN)
	i18n.SetCurrent(i18n.PtBR)
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", failedTurn(backend.ChatItem{Notice: api.NoticeNotResumed,
		Text: "The conversation did not come back: gone.", Detail: "gone."}))
	r.settle(t)
	if !r.showsAll(i18n.T("chat.notice.notResumed"), "gone.") {
		t.Errorf("the notice is not worded:\n%s", r.drawn())
	}
}

// The login row stands over the box for the profile the session runs in, goes
// once that login is done, and Send again then stands on the failed row.
func TestTheLoginRowGoesWhenTheProfileLogsIn(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	b := &profileBackend{}
	c := b.client(t)
	u.settings = newSettingsScreen(t.Context(), c, &u.root, r.invalidate)
	book := newProfileBook(claudeProfileProvider, c, func() {}, newPlanQuota(quotaReader(c), func() {}))
	u.settings.providers.claude.bind(book, nil)
	if err := book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	u.model.projects[0].Sessions[0].Profile = "work"
	u.model.chat.history("s1", failedTurn(backend.ChatItem{Notice: api.NoticeNotLoggedIn, Text: "Not logged in · Please run /login", Detail: "Not logged in · Please run /login", Login: true, Again: true}))
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: stopError})
	r.settle(t)
	logIn, again := i18n.T("settings.settingsProfilesView.logIn"), i18n.T("chat.notice.sendAgain")
	title := i18n.T("chat.notice.notLoggedIn", i18n.Args{"provider": "claude"})
	if !r.showsAll(title, logIn, i18n.T("chat.notice.loginDetail")) || r.shows(again) || r.shows("Not logged in · Please run /login") {
		t.Fatalf("logged out:\n%s", r.drawn())
	}
	// Crush has no profiles to log in to: what it asked for is all there is.
	u.model.projects[0].Sessions[0].Kind = "crush"
	r.settle(t)
	if !r.shows("Not logged in · Please run /login") || r.shows(logIn) {
		t.Fatalf("with no Log in:\n%s", r.drawn())
	}
	u.model.projects[0].Sessions[0].Kind = claudeKind
	book.signedIn("other")
	r.settle(t)
	if !r.shows(logIn) {
		t.Fatalf("another profile's login took the row away:\n%s", r.drawn())
	}
	book.signedIn("work")
	r.settle(t)
	if r.shows(logIn) || r.shows(title) || !r.shows(again) {
		t.Errorf("logged in:\n%s", r.drawn())
	}
}

func TestChatNoticeShots(t *testing.T) {
	for _, light := range []bool{false, true} {
		scheme := map[bool]string{false: "dark", true: "light"}[light]
		for name, items := range map[string][]backend.ChatItem{
			"failed": overloaded(true),
			"says": failedTurn(backend.ChatItem{Notice: api.NoticeNotResumed, Text: "x",
				Detail: "The agent no longer has it, so a new one starts."}),
		} {
			u, r := envelopeRig(t, items)
			if light {
				r.theme.Palette, r.theme.Surface = ui.Light, ui.Light.Background
			}
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: stopError})
			r.frames(3)
			writeShot(t, r, "shot-notice-"+name+"-"+scheme+".png")
		}
	}
}
