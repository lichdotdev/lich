package api

import "time"

var (
	ServersList       = define[None, []Server]("servers.List")
	ServersSave       = define[SaveServerOptions, Server]("servers.Save")
	ServersDelete     = define[ServerIDOptions, None]("servers.Delete")
	ServersConnect    = define[ServerIDOptions, ServerConnection]("servers.Connect")
	ServersDisconnect = define[ServerIDOptions, None]("servers.Disconnect")
	ServersStop       = define[ServerIDOptions, None]("servers.Stop")
	// ServersUpdate replaces a lich of another version running on a server,
	// ending its sessions, and connects: what Connect stops short of.
	ServersUpdate   = define[ServerIDOptions, ServerConnection]("servers.Update")
	ServersSSHHosts = define[None, []SSHHost]("servers.SSHHosts")
	// ServersAsk is how `lich ssh-askpass`, the program ssh runs for a
	// question, hands the question to the backend and waits for the answer.
	ServersAsk    = define[ServerAskOptions, ServerAnswer]("servers.Ask")
	ServersAnswer = define[AnswerServerOptions, None]("servers.Answer")
)

// The states of a Server's connection, in the order a connect walks them.
// Failed and reconnecting carry ssh's error; reconnecting is a connection that
// was ready and dropped, which the backend dials again on its own. Outdated is
// a connect that stopped because the server runs another lich version with
// sessions on it (or sessions it could not count): replacing it ends them, so
// only Update does.
const (
	ServerDisconnected = "disconnected"
	ServerConnecting   = "connecting"
	ServerSignedIn     = "signed-in"
	ServerInstalling   = "installing"
	ServerStarting     = "starting"
	ServerReady        = "ready"
	ServerFailed       = "failed"
	ServerReconnecting = "reconnecting"
	ServerOutdated     = "outdated"
)

// ServerSessionsUnknown is an outdated Server's Sessions when the lich running
// there could not say how many it runs.
const ServerSessionsUnknown = -1

// ServerQuestionTimeout is how long a question ssh asks waits for its answer
// before the connect fails: the backend gives up after it, and `lich
// ssh-askpass` waits a little longer for that refusal to come back.
const ServerQuestionTimeout = 2 * time.Minute

// ServerIDOptions names a server by its id.
type ServerIDOptions struct {
	ID string `json:"id"`
}

// ServerConfig is a server as the user saved it. Destination is what ssh is
// given, as typed: a Host from ~/.ssh/config, or [user@]host[:port].
type ServerConfig struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Destination string `json:"destination"`
	// Seen is when lich last reached the server, and the lich version it ran
	// there; zero for one never reached.
	Seen ServerSeen `json:"seen,omitzero"`
	// Reconnect is a server left connected when lich last closed, which lich
	// connects again when it starts.
	Reconnect bool `json:"-"`
}

// ServerSeen is the last time a server was ready, and its lich version then.
type ServerSeen struct {
	At      time.Time `json:"at"`
	Version string    `json:"version"`
}

// SaveServerOptions writes a server: a new one when ID is "", the one ID names
// otherwise. An empty Name takes the destination.
type SaveServerOptions struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Destination string `json:"destination"`
}

// Server is a server and where its connection is. Received and Total count
// the bytes of an install while State is installing. Port and Token are set
// while it is ready: the loopback port on this machine that reaches the lich
// running there, and that lich's token. Version and Sessions are set while it
// is outdated: the version running there and the sessions it runs, or
// ServerSessionsUnknown. Question is what ssh is asking now.
type Server struct {
	ServerConfig
	State    string          `json:"state"`
	Version  string          `json:"version,omitempty"`
	Sessions int             `json:"sessions,omitempty"`
	Received int64           `json:"received,omitempty"`
	Total    int64           `json:"total,omitempty"`
	Error    string          `json:"error,omitempty"`
	Port     int             `json:"port,omitempty"`
	Token    string          `json:"token,omitempty"`
	Question *ServerQuestion `json:"question,omitempty"`
}

// ServerConnection is how the window reaches the lich on a server: the
// loopback port on this machine forwarded to it, and its token.
type ServerConnection struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// ServerQuestion is a question ssh asks while it connects, worded by ssh.
// Confirm is a yes-or-no question (a host key seen for the first time), which
// is answered "yes" to go on; anything else is a secret to type.
type ServerQuestion struct {
	ID      string `json:"id"`
	Prompt  string `json:"prompt"`
	Confirm bool   `json:"confirm"`
}

// ServerAskOptions is one question from ssh. Key is the one the backend handed
// the ssh it started, which is how it knows the question is its own.
type ServerAskOptions struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt"`
}

// ServerAnswer is what is typed back to ssh.
type ServerAnswer struct {
	Answer string `json:"answer"`
}

// AnswerServerOptions answers question ID; Cancel refuses it, which fails the
// connect.
type AnswerServerOptions struct {
	ID     string `json:"id"`
	Answer string `json:"answer"`
	Cancel bool   `json:"cancel"`
}

// SSHHost is a Host entry of ~/.ssh/config, with the user and host name it
// sets when it sets them.
type SSHHost struct {
	Name     string `json:"name"`
	User     string `json:"user,omitempty"`
	HostName string `json:"hostName,omitempty"`
}
