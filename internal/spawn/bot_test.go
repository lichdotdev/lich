package spawn

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// botCaller is the workspace with a caller that works for a bot and was filed
// by hand under "Apps": the case that would pull its sessions into a folder.
func botCaller(t *testing.T) (*Service, *fakeSessions, *fakeEvents) {
	t.Helper()
	svc, sessions, _, _, events := newService(t)
	sessions.underBot = map[string]bool{"s1": true}
	sessions.projects[0].Sessions[0].Folder = "Apps"
	return svc, sessions, events
}

// A session a bot opens stays under the bot, whichever way it was opened.
func TestABotsSessionIsFiledInNoFolder(t *testing.T) {
	for name, open := range map[string]struct {
		call    func(t *testing.T, svc *Service) (Session, error)
		ignored bool
	}{
		"open": {call: func(t *testing.T, svc *Service) (Session, error) {
			return svc.Open(t.Context(), OpenOptions{From: "s1"})
		}},
		"open with a folder": {ignored: true, call: func(t *testing.T, svc *Service) (Session, error) {
			return svc.Open(t.Context(), OpenOptions{From: "s1", Folder: "Infra"})
		}},
		"subagent": {call: func(t *testing.T, svc *Service) (Session, error) {
			return svc.OpenSubagent(t.Context(), OpenSubagentOptions{From: "s1"})
		}},
		"handoff": {call: func(t *testing.T, svc *Service) (Session, error) {
			return svc.Handoff(t.Context(), HandoffOptions{From: "s1"})
		}},
		"seat": {call: func(t *testing.T, svc *Service) (Session, error) {
			return svc.OpenSeat(t.Context(), "s1", "seat")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			svc, sessions, events := botCaller(t)

			opened, err := open.call(t, svc)
			if err != nil {
				t.Fatal(err)
			}
			if opened.Folder != "" || sessions.rows[0].folder != "" || len(sessions.folders) != 0 {
				t.Errorf("folder %q, rows %+v, filed %v; want no folder and the caller left alone",
					opened.Folder, sessions.rows, sessions.folders)
			}
			if opened.FolderIgnored != open.ignored {
				t.Errorf("FolderIgnored = %v, want %v", opened.FolderIgnored, open.ignored)
			}
			for _, e := range events.events {
				if e.name == api.SessionsFiledEvent.Name {
					t.Errorf("announced a filing: %+v", e.data)
				}
			}
		})
	}
}

// A subagent of a bot with no folder does not create one named after the bot.
func TestOpenSubagentOfAnUnfiledBotCreatesNoFolder(t *testing.T) {
	svc, sessions, _, _, _ := newService(t)
	sessions.underBot = map[string]bool{"s1": true}

	opened, err := svc.OpenSubagent(t.Context(), OpenSubagentOptions{From: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if opened.Folder != "" || len(sessions.folders) != 0 {
		t.Errorf("folder %q, filed %v; want none", opened.Folder, sessions.folders)
	}
}

// A fork of a filed session joins its folder, unless the caller works for a bot.
func TestAForkOfABotIsFiledInNoFolder(t *testing.T) {
	for name, underBot := range map[string]bool{"bot": true, "not a bot": false} {
		t.Run(name, func(t *testing.T) {
			svc, sessions, _, _, _ := newService(t)
			sessions.projects[0].Sessions[0].Kind = "claude"
			sessions.projects[0].Sessions[0].ProviderSessionID = "conv-1"
			sessions.underBot = map[string]bool{"s1": underBot}
			sessions.projects[0].Sessions[0].Folder = "Apps"

			opened, err := svc.Open(t.Context(), OpenOptions{From: "s1", Fork: true})
			if err != nil {
				t.Fatal(err)
			}
			want := "Apps"
			if underBot {
				want = ""
			}
			if opened.Folder != want {
				t.Errorf("folder %q, want %q", opened.Folder, want)
			}
		})
	}
}

// A bot moved to another runtime is the same card carrying on: it stays where
// the person put it.
func TestAMovedBotKeepsItsFolder(t *testing.T) {
	svc, _, _ := botCaller(t)

	opened, err := svc.OpenSeatOn(t.Context(), SeatOptions{Member: "s1", Label: "moved", Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if opened.Folder != "Apps" {
		t.Errorf("folder %q, want the bot's own", opened.Folder)
	}
}

func TestABotDoesNotFileABotsSession(t *testing.T) {
	for name, tc := range map[string]struct {
		underBot map[string]bool
		from     string
		folder   string
		ignored  bool
	}{
		"bot files a bot's session":   {underBot: map[string]bool{"s1": true, "s2": true}, from: "s1", folder: "Apps", ignored: true},
		"bot takes one out":           {underBot: map[string]bool{"s1": true, "s2": true}, from: "s1"},
		"bot files another's session": {underBot: map[string]bool{"s1": true}, from: "s1", folder: "Apps"},
		"session files a bot's":       {underBot: map[string]bool{"s2": true}, from: "s1", folder: "Apps"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, sessions, events := filer(t)
			sessions.underBot = tc.underBot

			filed, err := svc.File(t.Context(), FileOptions{From: tc.from, Target: "shared-a", Project: "lich", Folder: tc.folder})
			if err != nil {
				t.Fatal(err)
			}
			if filed.FolderIgnored != tc.ignored {
				t.Fatalf("FolderIgnored = %v, want %v", filed.FolderIgnored, tc.ignored)
			}
			if tc.ignored && (filed.Folder != "Apps" || len(sessions.folders) != 0 || len(events.events) != 0) {
				t.Errorf("filed %+v, wrote %v, events %+v; want the session where it was", filed, sessions.folders, events.events)
			}
			if !tc.ignored && sessions.folders["s2"] != tc.folder {
				t.Errorf("wrote %v, want s2 under %q", sessions.folders, tc.folder)
			}
		})
	}
}
