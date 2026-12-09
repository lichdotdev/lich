package api

var (
	ChannelsList     = define[None, []Channel]("channels.List")
	ChannelsSave     = define[SaveChannelOptions, Channel]("channels.Save")
	ChannelsDelete   = define[ChannelIDOptions, None]("channels.Delete")
	ChannelsMessages = define[ChannelMessagesOptions, []ChannelMessage]("channels.Messages")
	ChannelsPost     = define[ChannelPostOptions, None]("channels.Post")
	ChannelsMarkRead = define[ChannelIDOptions, None]("channels.MarkRead")

	// The agent's side: From is the calling agent's session, which must be a
	// member of the channel it names.
	ChannelsOwn     = define[FromOptions, []Channel]("channels.Own")
	ChannelsSend    = define[ChannelSendOptions, None]("channels.Send")
	ChannelsRead    = define[ChannelReadOptions, []ChannelMessage]("channels.Read")
	ChannelsHandoff = define[ChannelHandoffOptions, None]("channels.Handoff")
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
)

// Channel is a thread shared by sessions of one project and the person. First
// is the member a message from the person that mentions nobody wakes, "" for
// none. Unread counts what the person has not seen.
type Channel struct {
	ID        string          `json:"id"`
	ProjectID string          `json:"projectId"`
	Name      string          `json:"name"`
	Topic     string          `json:"topic"`
	First     string          `json:"first"`
	Members   []ChannelMember `json:"members"`
	Unread    int             `json:"unread"`
	LastAt    int64           `json:"lastAt"`
}

// ChannelMember is a session in a channel. Unread counts the messages it has
// not read, the number its wake envelope carries.
type ChannelMember struct {
	SessionID string `json:"sessionId"`
	Label     string `json:"label"`
	Unread    int    `json:"unread"`
	// Seat is the session the member talks in this channel from, its own
	// conversation apart from the member's session; "" until it is first woken.
	Seat string `json:"seat"`
}

// ChannelMessage is one line of a channel. Author is "" for the person. A
// handoff names the task and the member it went To. Files are the paths of
// what the person attached, copies in the channel's own folder.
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
}

// ChannelIDOptions names a channel.
type ChannelIDOptions struct {
	ID string `json:"id"`
}

// SaveChannelOptions writes a channel: a new one when its ID is "". Members
// are session ids.
type SaveChannelOptions struct {
	ID        string   `json:"id"`
	ProjectID string   `json:"projectId"`
	Name      string   `json:"name"`
	Topic     string   `json:"topic"`
	First     string   `json:"first"`
	Members   []string `json:"members"`
}

// ChannelMessagesOptions pages a channel, oldest first, the Limit messages
// before Before (0 for the newest).
type ChannelMessagesOptions struct {
	ID     string `json:"id"`
	Before int64  `json:"before"`
	Limit  int    `json:"limit"`
}

// ChannelPostOptions is the person writing in a channel, with Files attached:
// paths the window got from the channel's own folder (drop.Attach, /drop).
type ChannelPostOptions struct {
	ID    string   `json:"id"`
	Text  string   `json:"text"`
	Files []string `json:"files,omitempty"`
}

// ChannelSendOptions is an agent posting in a channel it is a member of,
// named by Channel (its name, with or without #, or its id).
type ChannelSendOptions struct {
	From    string `json:"from"`
	Channel string `json:"channel"`
	Text    string `json:"text"`
}

// ChannelReadOptions reads what the calling agent has not read yet.
type ChannelReadOptions struct {
	From    string `json:"from"`
	Channel string `json:"channel"`
}

// ChannelHandoffOptions passes a task to a member, who is woken with it.
type ChannelHandoffOptions struct {
	From    string `json:"from"`
	Channel string `json:"channel"`
	Task    string `json:"task"`
	To      string `json:"to"`
}
