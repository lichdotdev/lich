package main

import "flag"

var (
	flagChannels  = flag.Bool("channels", false, "open the project's Channels screen at start, for -shot")
	flagBotDialog = flag.String("bot-dialog", "", "open the bot dialog of this session (its id) at start, for -shot")
)

// botsShot opens the Channels screen or a bot dialog where the flags ask.
func (u *window) botsShot() {
	if *flagChannels {
		u.toggleChannels()
	}
	if *flagBotDialog == "" {
		return
	}
	if sv, ok := u.model.sessionViewOf(*flagBotDialog); ok {
		bot, isBot := u.model.bots.of(*flagBotDialog)
		u.sidebar.bot.show(sv, bot, isBot)
	}
}
