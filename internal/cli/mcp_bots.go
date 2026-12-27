package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/bots"
	"github.com/lichdotdev/lich/internal/prompt"
)

// weekdays maps the names a routine's days are written with to their numbers.
var weekdays = map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}

func parseDays(raw string) ([]int, error) {
	var days []int
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		d, ok := weekdays[part[:min(3, len(part))]]
		if !ok {
			return nil, fmt.Errorf("day %q is not one of sun, mon, tue, wed, thu, fri, sat", part)
		}
		days = append(days, d)
	}
	return days, nil
}

// botTools are bots and channels as MCP tools, appended to mcpTools.
var botTools = []mcpTool{
	{
		Name: "set_bot_role",
		Description: "Make the session you run in a bot with a role (\"Team lead\", \"Builder\"), rename that role, " +
			"or with an empty role stop being one. A bot is woken by routines (schedule_routine) and keeps " +
			"INSTRUCTIONS.md and MEMORY.md in its own home folder. Called from a channel, it sets the role of the " +
			"member you answer as, and cannot empty it. Without a role you leave every channel you are in, and a " +
			"role taken again does not bring you back.",
		Schema: schema(map[string]any{"role": property("string", "The role, one line. Empty to stop being a bot.")}, "role"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			_, err := callMethod(ctx, c, api.BotsSetOwnRole, api.SetOwnRoleOptions{From: c.sessionID(), Role: args.text("role")}, shortCall)
			return "Done.", err
		},
	},
	{
		Name: "create_bot",
		Description: "Create a separate bot in your project: a new session with a name and a role, in the project's " +
			"own checkout, with a home of its own for INSTRUCTIONS.md and MEMORY.md. It runs on your agent, model " +
			"and effort unless you name others, in your profile when the agent is the same. Returns its label and id.",
		Schema: schema(map[string]any{
			"name":         property("string", "The bot's name, the label of its session."),
			"role":         property("string", "Its role, one line."),
			"look":         property("string", "The character it is drawn as: "+strings.Join(api.Looks, ", ")+". Omit for the one the project uses least."),
			"kind":         property("string", "The agent it runs on. Omit for yours."),
			"model":        property("string", "The model, in that agent's own spelling. Omit for the default."),
			"effort":       property("string", "The reasoning effort, in that agent's own spelling. Omit for the default."),
			"instructions": property("string", "Text for the bot's INSTRUCTIONS.md, under its role."),
		}, "name", "role"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			r, err := callMethod(ctx, c, api.BotsCreateOwn, api.CreateBotOptions{
				From: c.sessionID(), Name: args.text("name"), Role: args.text("role"), Look: args.text("look"),
				Kind: args.text("kind"), Model: args.text("model"), Effort: args.text("effort"), Instructions: args.text("instructions"),
			}, shortCall)
			if err != nil {
				return "", err
			}
			return encodeJSON(r)
		},
	},
	{
		Name: bots.ToolSaveRoutine,
		Description: "Add or change a routine of the bot you run as: a prompt lich types at you again and again, " +
			"every N minutes or at a clock time, optionally only on some days and, for every N minutes, inside active hours. Give " +
			"every_minutes or at, not both. A check command, when given, runs first in your checkout: exit 0 " +
			"wakes you with its output, exit 1 skips the run quietly, anything else is a failure. With event, " +
			"lich looks at the repository's GitHub or GitLab every every_minutes (2 suggested) and wakes you " +
			"only on something new, the news in the notice; an event routine takes no at and no check. You may " +
			"change a routine the person set, to keep it working; it stays theirs. With model or effort, it runs in a " +
			"session of its own born on them, with your home and memory but not this conversation: a cheaper model " +
			"for a routine check, a stronger one for real work. Needs a role first (set_bot_role).",
		Schema: schema(map[string]any{
			"id":            property("string", "The routine to change, from list_routines. Omit to add one."),
			"name":          property("string", "A short name for the routine."),
			"every_minutes": property("number", "Repeat every N minutes, at least 5."),
			"at":            property("string", "Or run at this clock time, HH:MM."),
			"days":          property("string", "Comma-separated days: mon,tue,wed,thu,fri,sat,sun. Omit for every day."),
			"active_from":   property("string", "With every_minutes: start of the hours it may run in, HH:MM. Give with active_to. Ignored with at."),
			"active_to":     property("string", "With every_minutes: end of the hours it may run in, HH:MM, later than active_from. Ignored with at."),
			"prompt":        property("string", "What to do when it runs. Capped at 8 KB."),
			"check":         property("string", "A shell command run first; see the description."),
			"event": property("string", "Wake on a forge event instead of a schedule: "+strings.Join(api.RoutineEvents, ", ")+
				". GitLab answers pr_opened, pr_merged, review_requested, issue_opened and run_finished."),
			"base":   property("string", "With event: only pull requests into this branch; for run_finished, only runs on this branch, or on this tag. "+api.BranchDefault+" is the repository's default branch, whatever its name."),
			"label":  property("string", "With event: only pull requests or issues with this label; for run_finished, only runs of this workflow, by name or file (release.yml). Every conclusion wakes you unless failed is set; it is in the news."),
			"drafts": property("boolean", "With event: let draft pull requests wake you too."),
			"writers": property("boolean", "With event: wake only on what people with write access to the repository wrote (for run_finished, on runs they started). "+
				"Omit to keep what the routine has; a new one starts with it on, except on pr_opened, issue_opened and a GitLab run_finished, which names nobody. Turn it off only when the person asked for strangers' items."),
			"failed": property("boolean", "With event run_finished: only runs that failed, timed out or could not start; a cancelled one is not. Omit to keep what the routine has, off on a new one."),
			"model":  property("string", "The model it runs on, in your provider's own spelling. Omit for yours."),
			"effort": property("string", "The reasoning effort it runs on, in your provider's own spelling. Omit for yours."),
		}, "name", "prompt"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			days, err := parseDays(args.text("days"))
			if err != nil {
				return "", err
			}
			every := 0
			if n := args.optionalInt("every_minutes"); n != nil {
				every = *n
			}
			r, err := callMethod(ctx, c, api.BotsSaveOwnRoutine, api.SaveOwnRoutineOptions{From: c.sessionID(), Routine: api.Routine{
				ID: args.text("id"), Name: args.text("name"), Every: every, Clock: args.text("at"), Days: days,
				ActiveFrom: args.text("active_from"), ActiveTo: args.text("active_to"), Prompt: args.text("prompt"), Check: args.text("check"),
				Event:  args.text("event"),
				Filter: api.RoutineFilter{Base: args.text("base"), Label: args.text("label"), Drafts: args.flag("drafts")},
				Model:  args.text("model"), Effort: args.text("effort"),
			}, Writers: args.optionalFlag("writers"), Failed: args.optionalFlag("failed")}, shortCall)
			if err != nil {
				return "", err
			}
			return encodeJSON(r)
		},
	},
	{
		Name:        "list_routines",
		Description: "The routines of the bot you run as, each with its id and when it runs next (unix seconds). One with off set was switched off by the person, and only they switch it on.",
		Schema:      schema(map[string]any{}),
		ReadOnly:    true,
		Run: func(ctx context.Context, c *client, _ mcpArgs) (string, error) {
			rs, err := callMethod(ctx, c, api.BotsOwnRoutines, api.FromOptions{From: c.sessionID()}, shortCall)
			if err != nil {
				return "", err
			}
			if len(rs) == 0 {
				return "No routines.", nil
			}
			return encodeJSON(rs)
		},
	},
	{
		Name:        "delete_routine",
		Description: "Remove a routine you added. One the person set only they can remove; change it with schedule_routine instead.",
		Schema:      schema(map[string]any{"id": property("string", "The routine's id, from list_routines.")}, "id"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			_, err := callMethod(ctx, c, api.BotsDeleteOwnRoutine, api.OwnRoutineIDOptions{From: c.sessionID(), ID: args.text("id")}, shortCall)
			return "Removed.", err
		},
	},
	{
		Name: bots.ToolQuiet,
		Description: "Call this in a turn a routine started when nothing in it needs the person: the run is " +
			"recorded as quiet and nobody is notified. Without it, how the turn ends reaches the person as news. " +
			"Never call it in a reply to the person or a channel wake.",
		Schema: schema(map[string]any{}),
		Run: func(ctx context.Context, c *client, _ mcpArgs) (string, error) {
			_, err := callMethod(ctx, c, api.BotsQuiet, api.FromOptions{From: c.sessionID()}, shortCall)
			return "This run stays quiet.", err
		},
	},
	{
		Name: "list_channels",
		Description: "The lich channels you are a member of: threads shared with other bots and the person, " +
			"each with its members (by label) and how many messages each has not read.",
		Schema:   schema(map[string]any{}),
		ReadOnly: true,
		Run: func(ctx context.Context, c *client, _ mcpArgs) (string, error) {
			chans, err := callMethod(ctx, c, api.ChannelsOwn, api.FromOptions{From: c.sessionID()}, shortCall)
			if err != nil {
				return "", err
			}
			if len(chans) == 0 {
				return "You are in no channel.", nil
			}
			return encodeJSON(chans)
		},
	},
	{
		Name: "create_channel",
		Description: "Open a lich channel in your project: a thread shared with the bots you name and the " +
			"person. Only bots can be members. You join it too unless stay_out, which you must set while you are no bot. Returns the channel.",
		Schema: schema(map[string]any{
			"name":     property("string", "One line of up to 40 characters, spaces allowed, with or without #, that no other channel of the project has."),
			"topic":    property("string", "What the channel is for, one line."),
			"members":  listProperty("The bots to add, by label (as list_sessions names them, each with its role) or id, in the order they answer the person."),
			"first":    property("string", "The member who answers the person first. Omit for the first one named."),
			"stay_out": property("boolean", "Open it without joining it yourself."),
		}, "name"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			ch, err := callMethod(ctx, c, api.ChannelsCreateOwn, api.CreateOwnChannelOptions{From: c.sessionID(),
				Name: args.text("name"), Topic: args.text("topic"), First: args.text("first"),
				Members: args.list("members"), StayOut: args.flag("stay_out")}, shortCall)
			if err != nil {
				return "", err
			}
			return encodeJSON(ch)
		},
	},
	{
		Name: "edit_channel",
		Description: "Change a channel you are a member of: add or remove members, rename it, or change its topic " +
			"or who answers first. What you leave out stays as it is. Members answer the person one at a time, " +
			"in order; added ones go last, and removing the first member makes the next one first. The channel's thread " +
			"says who joined or left, and the members read it when they next wake: nobody is woken for it. Returns the channel.",
		Schema: schema(map[string]any{
			"channel": property("string", "The channel's name, with or without #."),
			"name":    property("string", "Its new name: one line of up to 40 characters, spaces allowed."),
			"topic":   property("string", "Its new topic; empty to clear it."),
			"first":   property("string", "The member to move to the front of the order, by label or id."),
			"add":     listProperty("Bots to add, by label or id."),
			"remove":  listProperty("Members to take out, by label or id."),
		}, "channel"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			ch, err := callMethod(ctx, c, api.ChannelsEditOwn, api.EditOwnChannelOptions{From: c.sessionID(),
				Channel: args.text("channel"), Name: args.optionalText("name"), Topic: args.optionalText("topic"),
				First: args.optionalText("first"), Add: args.list("add"), Remove: args.list("remove")}, shortCall)
			if err != nil {
				return "", err
			}
			return encodeJSON(ch)
		},
	},
	{
		Name: bots.ToolChannelPost,
		Description: "Write in a channel you are a member of. Every other member reads it, but only the ones you " +
			"name with @ are woken now and told you expect their answer; the rest read it when they next wake. Prefer this to send_to_session when the others in the " +
			"channel should see the exchange. It answers with what was posted there since you last read: check " +
			"it, and correct yourself in the channel if it already said what you posted. A line of kind left there is a member " +
			"who no longer reads the channel: do not name them with @. Attach screenshots and other " +
			"files with files: the channel shows them as it shows the person's, so post them there rather than pasting their paths.",
		Schema: schema(channelPostProperties(nil), "channel", "text"),
		Run:    postInChannel,
	},
	{
		Name: bots.ToolChannelReply,
		Description: "Answer one message of a channel you are a member of: lich quotes the original above your text, so never " +
			"quote it by hand. A member you answer is woken as if named with @; answering the person or yourself wakes nobody. " +
			"Otherwise it behaves as channel_post.",
		Schema: schema(channelPostProperties(map[string]any{
			"message_id": property("integer", "The id of the post or handoff you answer, as a wake's <message>, channel_read or a post's answer gives it."),
		}), "channel", "message_id", "text"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			if id := args.optionalInt("message_id"); id == nil || *id <= 0 {
				return "", errors.New("message_id is the id of the message you answer; to write without answering one, use " + bots.ToolChannelPost)
			}
			return postInChannel(ctx, c, args)
		},
	},
	{
		Name: bots.ToolChannelRead,
		Description: "Read what you have not read in a channel (at most the oldest 50), and mark it read. " +
			"With before, read instead the 50 messages before that id, read or not, marking nothing. A line of kind " +
			"joined or left is a member coming in or going out: one who left no longer reads the channel or answers.",
		Schema: schema(map[string]any{
			"channel": property("string", "The channel's name, with or without #."),
			"before":  property("integer", "A message id: read the messages before it."),
		}, "channel"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			var before int64
			if b := args.optionalInt("before"); b != nil {
				before = int64(*b)
			}
			msgs, err := callMethod(ctx, c, api.ChannelsRead, api.ChannelReadOptions{From: c.sessionID(), Channel: args.text("channel"), Before: before}, shortCall)
			if err != nil {
				return "", err
			}
			if len(msgs) == 0 {
				return "Nothing unread.", nil
			}
			return encodeJSON(msgs)
		},
	},
	{
		Name: "channel_handoff",
		Description: "Pass a task to another member of a channel: a message naming them, which every member " +
			"reads, and that member alone is woken and told you expect it done. It answers with what was posted there since you " +
			"last read.",
		Schema: schema(map[string]any{
			"channel": property("string", "The channel's name, with or without #."),
			"to":      property("string", "The member's label, as list_channels names it."),
			"task":    property("string", "What they should do."),
		}, "channel", "to", "task"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			missed, err := callMethod(ctx, c, api.ChannelsHandoff, api.ChannelHandoffOptions{From: c.sessionID(),
				Channel: args.text("channel"), To: args.text("to"), Task: args.text("task")}, shortCall)
			if err != nil {
				return "", err
			}
			return postedOver(c.lang(), "Handed over.", missed)
		},
	},
}

// channelPostProperties is what channel_post takes, with extra's beside it.
func channelPostProperties(extra map[string]any) map[string]any {
	out := map[string]any{
		"channel": property("string", "The channel's name, with or without #."),
		"text":    property("string", "The message. Capped at 8 KB."),
		"files":   listProperty(fmt.Sprintf("Absolute paths of files to attach, at most %d regular files. They are copied into the channel.", bots.MaxAgentFiles)),
		"waiting_on": property("string", "Whom this post leaves you waiting on: a member's label, or "+bots.WaitPerson+" for the person. "+
			"A member is woken as if named with @. When nothing comes from them for a while, you are woken to chase it. "+
			"Leave it out when you wait on nobody: it ends the wait your earlier post set."),
	}
	maps.Copy(out, extra)
	return out
}

// postInChannel is channel_post and channel_reply, which adds message_id.
func postInChannel(ctx context.Context, c *client, args mcpArgs) (string, error) {
	var replyTo int64
	if id := args.optionalInt("message_id"); id != nil {
		replyTo = int64(*id)
	}
	missed, err := callMethod(ctx, c, api.ChannelsSend, api.ChannelSendOptions{From: c.sessionID(), Channel: args.text("channel"),
		Text: args.text("text"), Files: args.list("files"), WaitingOn: args.text("waiting_on"), ReplyTo: replyTo}, shortCall)
	if err != nil {
		return "", err
	}
	return postedOver(c.lang(), "Posted.", missed)
}

// postedOver is what a post answers: done, then what the channel said that
// the poster had not read, which it may have just repeated.
func postedOver(lang prompt.Lang, done string, posted api.ChannelPosted) (string, error) {
	if len(posted.Missed) == 0 {
		return done, nil
	}
	list, err := encodeJSON(posted.Missed)
	if err != nil {
		return "", err
	}
	words := prompt.For(lang)
	text := done + " " + words.ChannelPostMissed
	if posted.Older > 0 {
		text += " " + fmt.Sprintf(words.ChannelOlder, posted.Older, bots.ToolChannelRead, posted.Missed[0].ID)
	}
	return text + "\n" + list, nil
}
