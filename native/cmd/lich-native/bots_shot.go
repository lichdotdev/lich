package main

import (
	"flag"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var (
	flagChannel = flag.String("channel", "", "open this channel (its id, or its name in the shown project) at start, for -shot")
	flagBotTab  = flag.String("bot-tab", "", "open the dock's Bot tab on this session (its id) at start, for -shot")
	flagBotForm = flag.Bool("bot-form", false, "with -bot-tab, open New routine, for -shot")
	flagBotKind = flag.String("bot-kind", "", "with -bot-form or -bot-page when, what wakes the routine (an event, every or at), for -shot")
	flagBotPage = flag.String("bot-page", "", "with -bot-tab, open its settings, its newest run (run), its first routine (routine), with its newest run unfolded (report), with its schedule changed (when) or asked to leave with that (ask), or the first one off (off), for -shot")
	flagBotOpen = flag.String("bot-unfold", "", "with -bot-page settings, unfold this note's diff (MEMORY.md), for -shot")
	flagNewChan = flag.Bool("new-channel", false, "open New channel at start, for -shot")
	flagNewBot  = flag.Bool("new-bot", false, "open New bot at start, for -shot")
	flagBotDock = flag.Bool("bot-dock", false, "open the dock on its Bot tab at start, for -shot")
)

func (u *window) newBotTab() *botTab {
	return &botTab{
		bots: &u.model.bots, artifacts: u.dock.artifacts, client: u.client.For, ctx: u.ctx, invalidate: u.model.invalidate,
		fail: func(err error) {
			u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: backend.ErrorText(err)})
		},
		session: u.model.sessionViewOf,
		gitLab: func(id string) bool {
			sv, ok := u.model.sessionViewOf(id)
			return ok && u.model.forges.gitLab(sv.path)
		},
		channels: u.model.channels.withMember, looks: u.model.looksOf, thread: u.model.channels.thread, readThread: u.readThread, seatOf: u.model.channels.seatOf,
		open: u.openSession, rename: func(id, name string) { go renameSession(u.ctx, u.client, u.toaster.Show, id, name) }, newBot: u.newBotHere, nextLook: u.nextLook, openMCPSettings: u.showMCPSettings, libraryReads: u.model.library.generation, providers: u.model.providers, logins: u.model.loggedIn,
		codeFont: u.codeFontOf, md: markdown.Cache{},
		link:   func(url string) { openLink(u.client, func(t ui.Toast) { u.toaster.Show(t) }, url) },
		corner: func(gtx C, th *ui.Theme, sv *sessionView) D { d, _ := u.sidebar.statusCorner(gtx, th, sv); return d },
	}
}

// showBotTab puts session id on the stage with the dock on its Bot tab.
func (u *window) showBotTab(id string) {
	sv, ok := u.model.sessionViewOf(id)
	if !ok {
		return
	}
	u.openSession(sv.projectID, id)
	u.dock.show(dockBot)
	u.model.invalidate()
}

// botsShot opens the channel or the Bot tab the flags ask for.
func (u *window) botsShot() {
	if *flagBotTab != "" {
		u.showBotTab(*flagBotTab)
		if *flagBotForm {
			u.dock.bot.form.start(api.Routine{})
			if *flagBotKind != "" {
				u.dock.bot.form.pick(*flagBotKind)
			}
			u.dock.bot.id = *flagBotTab
		}
		u.dock.bot.openForShot(*flagBotTab, *flagBotPage, *flagBotOpen)
	}
	if *flagNewChan {
		u.newChannelHere()
	}
	if *flagNewBot {
		u.newBotHere()
	}
	if *flagBotDock {
		u.dock.show(dockBot)
	}
	if *flagChannel == "" {
		return
	}
	p, ok := u.model.project()
	if !ok {
		return
	}
	for _, c := range u.model.channels.of(p.ID) {
		if c.ID == *flagChannel || c.Name == *flagChannel {
			u.openChannel(c.ID)
		}
	}
}

// newestRun is the last run of bot id, or of one of its routines, 0 for none.
func (t *botTab) newestRun(id, routine string) int64 {
	runs, _ := t.client(id).BotRuns(t.ctx, id, botHistory)
	for _, r := range runs {
		if routine == "" || r.RoutineID == routine {
			return r.ID
		}
	}
	return 0
}

// openForShot puts the tab of bot id on page, with the note unfold unfolded;
// the page is kept when the tab follows the bot on screen.
func (t *botTab) openForShot(id, page, unfold string) {
	bot, _ := t.bots.of(id)
	if page != "" {
		t.follow(id, bot)
	}
	switch page {
	case "settings":
		t.openSettings()
	case "run":
		t.opened = t.newestRun(id, "")
	case "routine", "report", "when", "ask", "off":
		for _, r := range bot.Routines {
			if r.Off == (page == "off") {
				t.openForm(r)
				break
			}
		}
		if page == "when" || page == "ask" {
			t.form.value.SetText("1h")
			t.form.whenOpen = page == "when"
		}
		if page == "when" && *flagBotKind != "" {
			t.form.pick(*flagBotKind)
		}
		if page == "report" {
			t.opened = t.newestRun(id, t.form.editing)
		}
		if page == "ask" {
			t.form.leave(nil)
		}
	}
	if unfold != "" {
		t.memory.open = map[string]*chatEditDiff{unfold: new(chatEditDiff)}
	}
}
