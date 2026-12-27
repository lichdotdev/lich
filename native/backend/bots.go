package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

// Bots is every bot with its routines and its run in flight.
func (c *Client) Bots(ctx context.Context) ([]api.Bot, error) {
	return callMethod(ctx, c, api.BotsList, api.None{})
}

// SetBotRole makes a session a bot, renames its role, or with "" ends it.
func (c *Client) SetBotRole(ctx context.Context, sessionID, role string) error {
	_, err := callMethod(ctx, c, api.BotsSetRole, api.SetBotRoleOptions{SessionID: sessionID, Role: role})
	return err
}

// SaveRoutine writes a routine, a new one when its ID is "".
func (c *Client) SaveRoutine(ctx context.Context, r api.Routine) (api.Routine, error) {
	return callMethod(ctx, c, api.BotsSaveRoutine, api.SaveRoutineOptions{Routine: r})
}

// DeleteRoutine removes a routine.
func (c *Client) DeleteRoutine(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.BotsDeleteRoutine, api.RoutineIDOptions{ID: id})
	return err
}

// SwitchRoutine turns a routine on or off.
func (c *Client) SwitchRoutine(ctx context.Context, id string, on bool) error {
	_, err := callMethod(ctx, c, api.BotsSwitchRoutine, api.SwitchRoutineOptions{ID: id, On: on})
	return err
}

// RunRoutineNow runs a routine at once when its session is free.
func (c *Client) RunRoutineNow(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.BotsRunNow, api.RoutineIDOptions{ID: id})
	return err
}

// BotRuns is a bot's history, newest first.
func (c *Client) BotRuns(ctx context.Context, sessionID string, limit int) ([]api.RoutineRun, error) {
	return callMethod(ctx, c, api.BotsRuns, api.BotRunsOptions{SessionID: sessionID, Limit: limit})
}

// BotFiles is what a bot's home holds: its notes and its skills.
func (c *Client) BotFiles(ctx context.Context, sessionID string) (api.BotFiles, error) {
	return callMethod(ctx, c, api.BotsFiles, api.SessionIDOptions{ID: sessionID})
}

// SetBotMCP switches one of the library's MCP servers for a bot's sessions
// born from now on.
func (c *Client) SetBotMCP(ctx context.Context, sessionID, name string, on bool) error {
	_, err := callMethod(ctx, c, api.BotsSetMCP, api.SetBotMCPOptions{SessionID: sessionID, Name: name, On: on})
	return err
}

// BotEnv is a bot's secrets: names and descriptions, never a value.
func (c *Client) BotEnv(ctx context.Context, sessionID string) (api.BotEnv, error) {
	return callMethod(ctx, c, api.BotsEnv, api.SessionIDOptions{ID: sessionID})
}

// SetBotEnv writes one secret of a bot.
func (c *Client) SetBotEnv(ctx context.Context, opts api.SetBotEnvOptions) error {
	_, err := callMethod(ctx, c, api.BotsSetEnv, opts)
	return err
}

// DeleteBotEnv removes one secret of a bot.
func (c *Client) DeleteBotEnv(ctx context.Context, opts api.BotEnvNameOptions) error {
	_, err := callMethod(ctx, c, api.BotsDeleteEnv, opts)
	return err
}

// SetBotGit sets which git actions a bot's sessions may run.
func (c *Client) SetBotGit(ctx context.Context, sessionID string, git api.BotGit) error {
	_, err := callMethod(ctx, c, api.BotsSetGit, api.SetBotGitOptions{SessionID: sessionID, Git: git})
	return err
}

// BotMemoryDiff is what a bot's notes and skills changed since the person
// last opened each.
func (c *Client) BotMemoryDiff(ctx context.Context, sessionID string) (api.BotMemoryDiff, error) {
	return callMethod(ctx, c, api.BotsMemoryDiff, api.SessionIDOptions{ID: sessionID})
}

// MarkBotMemorySeen takes the file at path, relative to the bot's home, as
// opened by the person.
func (c *Client) MarkBotMemorySeen(ctx context.Context, sessionID, path string) error {
	_, err := callMethod(ctx, c, api.BotsMarkMemorySeen, api.MarkBotMemorySeenOptions{SessionID: sessionID, Path: path})
	return err
}

// ResumeBot lifts a bot's pause.
func (c *Client) ResumeBot(ctx context.Context, sessionID string) error {
	_, err := callMethod(ctx, c, api.BotsResume, api.SessionIDOptions{ID: sessionID})
	return err
}

// SetBotLimit sets how many routine runs a bot starts per day.
func (c *Client) SetBotLimit(ctx context.Context, sessionID string, limit int) error {
	_, err := callMethod(ctx, c, api.BotsSetLimit, api.SetBotLimitOptions{SessionID: sessionID, DailyLimit: limit})
	return err
}

// SetBotSpendLimit sets what a bot spends per day, in the unit its Spend
// names; 0 is no limit.
func (c *Client) SetBotSpendLimit(ctx context.Context, sessionID string, limit float64, unit string) error {
	_, err := callMethod(ctx, c, api.BotsSetSpendLimit, api.SetBotSpendLimitOptions{SessionID: sessionID, Limit: limit, Unit: unit})
	return err
}

// SetBotLook sets the character a bot is drawn as, one of api.Looks.
func (c *Client) SetBotLook(ctx context.Context, sessionID, look string) error {
	_, err := callMethod(ctx, c, api.BotsSetLook, api.SetBotLookOptions{SessionID: sessionID, Look: look})
	return err
}

// SetBotRuntime moves a bot to a new session born on kind, model and effort.
func (c *Client) SetBotRuntime(ctx context.Context, o api.SetBotRuntimeOptions) error {
	_, err := callMethod(ctx, c, api.BotsSetRuntime, o)
	return err
}

// HandOverBot asks the chat a bot left to write it a handoff note.
func (c *Client) HandOverBot(ctx context.Context, sessionID string) error {
	_, err := callMethod(ctx, c, api.BotsHandOver, api.SessionIDOptions{ID: sessionID})
	return err
}

// Channels is every channel of the open projects.
func (c *Client) Channels(ctx context.Context) ([]api.Channel, error) {
	return callMethod(ctx, c, api.ChannelsList, api.None{})
}

// SaveChannel writes a channel, a new one when its ID is "".
func (c *Client) SaveChannel(ctx context.Context, o api.SaveChannelOptions) (api.Channel, error) {
	return callMethod(ctx, c, api.ChannelsSave, o)
}

// EditChannelMembers brings members in and takes members out.
func (c *Client) EditChannelMembers(ctx context.Context, o api.EditChannelMembersOptions) (api.Channel, error) {
	return callMethod(ctx, c, api.ChannelsEditMembers, o)
}

// ReorderChannel sets the order a channel's members answer the person in.
func (c *Client) ReorderChannel(ctx context.Context, o api.ReorderChannelOptions) (api.Channel, error) {
	return callMethod(ctx, c, api.ChannelsReorder, o)
}

// EditChannel renames a channel or changes its topic.
func (c *Client) EditChannel(ctx context.Context, o api.EditChannelOptions) error {
	_, err := callMethod(ctx, c, api.ChannelsEdit, o)
	return err
}

// DeleteChannel removes a channel and its thread.
func (c *Client) DeleteChannel(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.ChannelsDelete, api.ChannelIDOptions{ID: id})
	return err
}

// ChannelMessages is a page of a channel's thread, oldest first: the newest
// one when before is 0, else the one older than message before.
func (c *Client) ChannelMessages(ctx context.Context, id string, before int64) ([]api.ChannelMessage, error) {
	return callMethod(ctx, c, api.ChannelsMessages, api.ChannelMessagesOptions{ID: id, Before: before})
}

// ChannelDiff is one file's diffs of a worked line's changes.
func (c *Client) ChannelDiff(ctx context.Context, o api.ChannelDiffOptions) (api.ChannelDiff, error) {
	return callMethod(ctx, c, api.ChannelsDiff, o)
}

// PostChannel is the person writing in a channel.
func (c *Client) PostChannel(ctx context.Context, id, text string, files []Attachment) error {
	_, err := callMethod(ctx, c, api.ChannelsPost, api.ChannelPostOptions{ID: id, Text: text, Attachments: files})
	return err
}

// MarkChannelRead marks a channel read for the person up to message upTo.
func (c *Client) MarkChannelRead(ctx context.Context, id string, upTo int64) error {
	_, err := callMethod(ctx, c, api.ChannelsMarkRead, api.MarkChannelReadOptions{ID: id, UpTo: upTo})
	return err
}

// BotCatalog is the bot templates the catalog lists.
func (c *Client) BotCatalog(ctx context.Context) (api.BotCatalog, error) {
	return callMethod(ctx, c, api.BotsCatalog, api.None{})
}

// SetUpBot makes a session just born a bot, before its first turn.
func (c *Client) SetUpBot(ctx context.Context, o api.SetUpBotOptions) error {
	_, err := callMethod(ctx, c, api.BotsSetUp, o)
	return err
}

// CheckBotEvents fails with why a routine on one of events could not look at
// the checkout at path.
func (c *Client) CheckBotEvents(ctx context.Context, path string, events []string) error {
	_, err := callMethod(ctx, c, api.BotsCheckEvents, api.CheckBotEventsOptions{Path: path, Events: events})
	return err
}
