package api

import (
	"strings"
	"unicode"
)

var (
	ChannelsList     = define[None, []Channel]("channels.List")
	ChannelsSave     = define[SaveChannelOptions, Channel]("channels.Save")
	ChannelsDelete   = define[ChannelIDOptions, None]("channels.Delete")
	ChannelsMessages = define[ChannelMessagesOptions, []ChannelMessage]("channels.Messages")
	ChannelsPost     = define[ChannelPostOptions, None]("channels.Post")
	// ChannelsDiff reads one file's diff of a worked line's changes.
	ChannelsDiff        = define[ChannelDiffOptions, ChannelDiff]("channels.Diff")
	ChannelsMarkRead    = define[MarkChannelReadOptions, None]("channels.MarkRead")
	ChannelsReorder     = define[ReorderChannelOptions, Channel]("channels.Reorder")
	ChannelsEditMembers = define[EditChannelMembersOptions, Channel]("channels.EditMembers")
	// ChannelsEdit is the person renaming a channel or changing its topic.
	ChannelsEdit = define[EditChannelOptions, Channel]("channels.Edit")

	// The agent's side: From is the calling agent's session, which must be a
	// member of the channel it names. Send and Handoff answer with what the
	// caller had not read before its message: a bot sees what it raced with.
	ChannelsOwn     = define[FromOptions, []Channel]("channels.Own")
	ChannelsSend    = define[ChannelSendOptions, ChannelPosted]("channels.Send")
	ChannelsRead    = define[ChannelReadOptions, []ChannelMessage]("channels.Read")
	ChannelsHandoff = define[ChannelHandoffOptions, ChannelPosted]("channels.Handoff")
	// CreateOwn opens a channel in the caller's project; EditOwn changes one
	// the caller is a member of. Both name sessions by label or id.
	ChannelsCreateOwn = define[CreateOwnChannelOptions, Channel]("channels.CreateOwn")
	ChannelsEditOwn   = define[EditOwnChannelOptions, Channel]("channels.EditOwn")
)

// The kinds a channel message is.
const (
	MessagePost    = "post"
	MessageHandoff = "handoff"
	// MessagePaused is lich stopping a request that handed tasks on too many
	// times; it has no author and no text.
	MessagePaused = "paused"
	// MessageWorked is a woken member's turn in its seat ending, Seconds long;
	// it has no text and wakes nobody.
	MessageWorked = "worked"
	// MessageJoined and MessageLeft are Author coming into the channel or going
	// out of it, AuthorLabel its name then. They wake nobody and are not
	// unread for the person; the members read them with their next wake.
	MessageJoined = "joined"
	MessageLeft   = "left"
)

// Channel is a thread shared by bots of one project and the person.
// Members are in the order they answer the person, one at a time; First is the
// first of them, the one a message from the person that names nobody
// addresses, "" for a channel with no member. Unread counts what the person
// has not seen: the ones past PersonRead, the id of the last message they
// have. LastAt is its newest line, else when it was made. LastText is
// the markdown of its newest post or handoff, cut past what a row shows of it,
// and LastAuthor who wrote it, "" for the person.
type Channel struct {
	ID         string          `json:"id"`
	ProjectID  string          `json:"projectId"`
	Name       string          `json:"name"`
	Topic      string          `json:"topic"`
	First      string          `json:"first"`
	Members    []ChannelMember `json:"members"`
	Unread     int             `json:"unread"`
	PersonRead int64           `json:"personRead"`
	LastAt     int64           `json:"lastAt"`
	LastText   string          `json:"lastText"`
	LastAuthor string          `json:"lastAuthor"`
}

// MarkChannelReadOptions marks channel ID read for the person up to message
// UpTo, the last one their window showed.
type MarkChannelReadOptions struct {
	ID   string `json:"id"`
	UpTo int64  `json:"upTo"`
}

// ChannelMember is a bot in a channel. Unread counts the messages it has
// not read, the number its wake envelope carries.
type ChannelMember struct {
	SessionID string `json:"sessionId"`
	Label     string `json:"label"`
	Unread    int    `json:"unread"`
	// Seat is the session the member talks in this channel from, its own
	// conversation apart from the member's session; "" until it is first woken.
	Seat string `json:"seat"`
	// WaitingOnPerson is whether its last post here left it waiting on the
	// person (waiting_on) and nothing has ended that wait yet.
	WaitingOnPerson bool `json:"waitingOnPerson"`
	// WaitPost is the post that left it waiting on the person, and WaitText
	// what that post says, on its own lines, cut with "…" when long.
	WaitPost int64  `json:"waitPost,omitempty"`
	WaitText string `json:"waitText,omitempty"`
}

// ChannelMessage is one line of a channel. Author is "" for the person. A
// handoff names the task and the member it went To. Files are the message's
// attachments, the person's or an agent's, copies kept under the channel's own
// drop directory.
type ChannelMessage struct {
	ID          int64    `json:"id"`
	ChannelID   string   `json:"channelId"`
	Author      string   `json:"author"`
	AuthorLabel string   `json:"authorLabel"`
	At          int64    `json:"at"`
	Kind        string   `json:"kind"`
	Text        string   `json:"text"`
	To          string   `json:"to"`
	Seconds     int64    `json:"seconds,omitempty"`
	Files       []string `json:"files,omitempty"`
	// ReplyTo is the message this one answers, nil for a message of its own.
	ReplyTo *ChannelQuote `json:"replyTo,omitempty"`
	// Changes are the files the turn of a worked line changed, nil for none.
	Changes []ChannelChange `json:"changes,omitempty"`
}

// ChannelChange is one file a turn changed, its path relative to the seat's
// checkout when it lies inside it, and the lines it gained and lost.
type ChannelChange struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// ChannelDiffOptions names a file of a worked line's changes: the channel, the
// line's id and the file's path as the line names it.
type ChannelDiffOptions struct {
	ID        string `json:"id"`
	MessageID int64  `json:"messageId"`
	Path      string `json:"path"`
}

// ChannelDiff is one file's diffs, one per edit of the turn. Unplaced says
// their line numbers are not the file's, Cut that lich kept only part of them.
type ChannelDiff struct {
	Diffs    []string `json:"diffs"`
	Unplaced bool     `json:"unplaced,omitempty"`
	Cut      bool     `json:"cut,omitempty"`
}

// ChannelQuote is the message of the same channel a reply answers, read from
// the stored original: its Author ("" the person), the name it had then and its
// Text's markdown, cut past what a window draws of it, its first file's name
// as code when it has no text.
type ChannelQuote struct {
	ID          int64  `json:"id"`
	Author      string `json:"author"`
	AuthorLabel string `json:"authorLabel"`
	Text        string `json:"text"`
}

// ChannelIDOptions names a channel.
type ChannelIDOptions struct {
	ID string `json:"id"`
}

// SaveChannelOptions writes a channel: a new one when its ID is "". Members
// are session ids; the ones already in the channel keep their order, new ones
// go after them, and First, when set, goes to the front. On an existing channel
// Members replaces who is in it: change one already made with EditMembers, so
// nothing done meanwhile is undone.
type SaveChannelOptions struct {
	ID        string   `json:"id"`
	ProjectID string   `json:"projectId"`
	Name      string   `json:"name"`
	Topic     string   `json:"topic"`
	First     string   `json:"first"`
	Members   []string `json:"members"`
}

// EditChannelMembersOptions brings Add in and takes Remove out of the members
// channel ID has when the write happens. Remove wins, and one member stays.
type EditChannelMembersOptions struct {
	ID     string   `json:"id"`
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// EditChannelOptions changes channel ID: a nil Name or Topic keeps it, "" as
// Topic removes it.
type EditChannelOptions struct {
	ID    string  `json:"id"`
	Name  *string `json:"name,omitempty"`
	Topic *string `json:"topic,omitempty"`
}

// ReorderChannelOptions sets the order a channel's members answer the person
// in: Members is every member's session id, each once.
type ReorderChannelOptions struct {
	ID      string   `json:"id"`
	Members []string `json:"members"`
}

// ChannelPage is how many messages a page holds when no Limit asks for
// another: a shorter one reached the thread's first.
const ChannelPage = 100

// ChannelMessagesOptions pages a channel, oldest first, the Limit messages
// before Before (0 for the newest).
type ChannelMessagesOptions struct {
	ID     string `json:"id"`
	Before int64  `json:"before"`
	Limit  int    `json:"limit"`
}

// ChannelPostOptions is the person writing in a channel, with Attachments
// uploaded to the channel's own folder (/drop?channel=); any other path is refused.
type ChannelPostOptions struct {
	ID          string           `json:"id"`
	Text        string           `json:"text"`
	Attachments []DropAttachment `json:"attachments,omitempty"`
}

// ChannelSendOptions is an agent posting in a channel it is a member of,
// named by Channel (its name, with or without #, or its id). Files are
// absolute paths of the agent's own files, copied into the channel's folder
// and kept on the message as the person's attachments are. WaitingOn names
// whom the post leaves the agent waiting on: a member's label, or "person";
// empty ends any wait its earlier post declared. ReplyTo is the id of the post
// or handoff of the channel it answers, 0 for none; a member answered that way
// is addressed as if named with @.
type ChannelSendOptions struct {
	From      string   `json:"from"`
	Channel   string   `json:"channel"`
	Text      string   `json:"text"`
	Files     []string `json:"files,omitempty"`
	WaitingOn string   `json:"waitingOn,omitempty"`
	ReplyTo   int64    `json:"replyTo,omitempty"`
}

// ChannelReadOptions reads what the calling agent has not read yet, or with
// Before the messages before that id, read or not, marking nothing.
type ChannelReadOptions struct {
	From    string `json:"from"`
	Channel string `json:"channel"`
	Before  int64  `json:"before,omitempty"`
}

// ChannelPosted is what an agent's post answers: the newest of what it had
// not read, and how many older unread ones were left out.
type ChannelPosted struct {
	Missed []ChannelMessage `json:"missed,omitempty"`
	Older  int              `json:"older,omitempty"`
}

// ChannelHandoffOptions passes a task to a member, who is woken with it.
type ChannelHandoffOptions struct {
	From    string `json:"from"`
	Channel string `json:"channel"`
	Task    string `json:"task"`
	To      string `json:"to"`
}

// CreateOwnChannelOptions is an agent opening a channel in its own project.
// Members and First name sessions by label or id, in the order they answer;
// the caller joins too, after them, unless StayOut, and First "" is the first
// member named.
type CreateOwnChannelOptions struct {
	From    string   `json:"from"`
	Name    string   `json:"name"`
	Topic   string   `json:"topic"`
	First   string   `json:"first"`
	Members []string `json:"members"`
	StayOut bool     `json:"stayOut"`
}

// EditOwnChannelOptions is a member changing its channel, named by Channel as
// ChannelSendOptions names it. A nil Name or Topic keeps it; First moves that
// member to the front, and nil or "" keeps the order. Add and Remove name
// sessions by label or id, added ones going last.
type EditOwnChannelOptions struct {
	From    string   `json:"from"`
	Channel string   `json:"channel"`
	Name    *string  `json:"name,omitempty"`
	Topic   *string  `json:"topic,omitempty"`
	First   *string  `json:"first,omitempty"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
}

// ChannelNameLimit is the most characters a channel name has.
const ChannelNameLimit = 40

// ChannelName is a typed channel name as lich keeps it: no leading #, no
// spaces around, one between words. A line break, a tab or any other control
// character inside it stays, for the backend to refuse.
func ChannelName(raw string) string {
	name := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	return strings.Join(strings.FieldsFunc(name, func(r rune) bool { return unicode.Is(unicode.Zs, r) }), " ")
}

// ChannelFileName is the notes file a bot keeps about a channel, one path
// element on Linux, macOS and Windows. The extension keeps a name's trailing
// dot or space off the file name's end, which Windows would drop.
func ChannelFileName(name string) string {
	safe := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	return "CHANNEL-" + safe + ".md"
}

// SameChannel is whether two names are one channel's: they would share a notes
// file where a filesystem ignores case.
func SameChannel(a, b string) bool {
	return strings.EqualFold(ChannelFileName(a), ChannelFileName(b))
}
