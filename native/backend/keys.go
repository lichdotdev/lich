package backend

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// keyNames are the members of a payload that name a project, session,
// checkout or service of the backend that sent it, or an absolute path on its
// machine. A path relative to a checkout (a changed file, a search match) is
// not one: it means the same on every machine.
type keyNames []string

var (
	sessionKeys   = keyNames{"id"}
	projectKeys   = keyNames{"id", "path", "activeSessionId", "originSessionId"}
	serviceKeys   = keyNames{"id", "projectId"}
	ownerKeys     = keyNames{"owner", "path"}
	sessionIDKeys = keyNames{"sessionId"}
	pathKeys      = keyNames{"path"}
	// A channel and its messages are ids of their server: the channel's own,
	// its project and the sessions it names.
	channelKeys = keyNames{"id", "projectId", "first", "sessionId", "seat"}
	messageKeys = keyNames{"channelId", "author", "to"}
)

// serverEvents is every /events message a server's lich sends that its
// client delivers, with what in its payload names that server's things. A
// message not listed is about the window or this machine (a theme, an
// extension, the app update, closing the window): only the window's own
// backend speaks for those.
var serverEvents = map[string]keyNames{
	api.SessionStatusEvent.Name: sessionKeys, api.SessionUsageEvent.Name: sessionKeys,
	api.SessionTitleEvent.Name: sessionKeys, api.SessionTouchedEvent.Name: sessionKeys,
	api.SessionAgentEvent.Name: sessionKeys, api.SessionConversationEvent.Name: sessionKeys,
	api.SessionCutEvent.Name: sessionKeys, api.SessionBackgroundEvent.Name: sessionKeys, api.SessionSandboxEvent.Name: sessionKeys, api.SessionMCPEvent.Name: sessionKeys,
	api.SessionBroughtEvent.Name: sessionKeys, api.SessionLimitEvent.Name: sessionKeys,
	api.SessionProfileOfferEvent.Name: sessionKeys, api.SessionProfileEvent.Name: sessionKeys,
	api.SessionTodoEvent.Name: sessionKeys, api.SessionFocusEvent.Name: sessionKeys,
	api.SessionInboxEvent.Name: sessionKeys, api.SessionScheduleEvent.Name: sessionKeys,
	api.SessionScheduleByEvent.Name: sessionKeys, api.SessionWatchEvent.Name: sessionKeys,
	api.SessionWatchStoppedEvent.Name: sessionKeys, api.SessionRelayEvent.Name: sessionKeys,
	api.SessionViewEvent.Name: sessionKeys, api.ScheduleForfeitedEvent.Name: nil,
	api.SessionCwdEvent.Name:       {"id", "cwd"},
	api.SessionDuplicateEvent.Name: {"id", "heldBy"},
	api.RelayStalledEvent.Name:     {"id", "targetId"},
	api.SessionAwaitingEvent.Name:  {"id", "on"},
	api.SessionOpenedEvent.Name:    {"id", "projectId", "path", "originSessionId"},
	api.SessionClosedEvent.Name:    {"id", "projectId", "activeId"},
	api.SessionsFiledEvent.Name:    {"projectId", "ids"}, api.SessionsColoredEvent.Name: {"projectId", "ids"},
	api.ProjectAddedEvent.Name: {"id", "path"}, api.ProjectOpenedEvent.Name: projectKeys,
	api.ProjectClosedEvent.Name: {"id"}, api.ProjectsReorderedEvent.Name: {"ids"},
	api.PullRequestChangedEvent.Name: pathKeys, api.BranchPullRequestEvent.Name: pathKeys,
	api.WorktreesEvent.Name: pathKeys,
	api.ForgeEvent.Name:     pathKeys, api.ThreadFixesEvent.Name: pathKeys,
	api.ServicesEvent.Name: serviceKeys, api.ServiceRevealEvent.Name: {"id"},
	api.SessionPullRequestsEvent.Name: {"session"}, api.ArtifactsEvent.Name: {"sessionId", "path"},
	api.ChatItemEvent.Name: sessionIDKeys, api.ChatTurnEvent.Name: sessionIDKeys,
	api.ChatOptionsEvent.Name: sessionIDKeys, api.ChatCommandsEvent.Name: sessionIDKeys,
	api.ChatShellsEvent.Name: sessionIDKeys, api.ChatWorkflowsEvent.Name: sessionIDKeys, api.ChatSubagentsEvent.Name: sessionIDKeys,
	api.ChatSuggestionEvent.Name: sessionIDKeys, api.ShowCodeEvent.Name: sessionIDKeys,
	api.CodexHookUntrustedEvent.Name: sessionIDKeys,
	api.SubagentVetoEvent.Name:       {"sessionId", "id"},
	api.LibraryChangedEvent.Name:     nil, api.SubagentCardsChangedEvent.Name: nil,
	api.ProfileChangedEvent.Name: nil, api.ClaudeProfileLoginEvent.Name: nil,
	api.CodexProfileLoginEvent.Name: nil, api.ProviderInstallEvent.Name: nil,
	api.BrowserStateEvent.Name: ownerKeys, api.BrowserAgentEvent.Name: ownerKeys,
	api.BrowserDownloadEvent.Name: ownerKeys,
	api.BotsEvent.Name:            sessionIDKeys, api.BotRunEvent.Name: sessionIDKeys,
	api.BotMemoryEvent.Name: sessionIDKeys, api.BotEnvEvent.Name: sessionIDKeys, api.BotMovedEvent.Name: {"from", "to"},
	api.ChannelsEvent.Name: channelKeys, api.ChannelMessageEvent.Name: messageKeys,
	api.ChannelDeliveriesEvent.Name: deliveryKeys,
}

var deliveryKeys = keyNames{"channelId", "memberId", "sessionId"}

// serverEventFamilies are the messages that carry a session id in their name.
var serverEventFamilies = []string{api.TerminalExitEvents.Prefix, api.BrowserFrameEvents.Prefix}

// serverResults is every RPC method whose result names a server's things,
// with what in it does. Any other result holds nothing a server owns, or is
// about this machine and asked only of the window's own backend.
var serverResults = map[string]keyNames{
	api.StoreLoadState.Name:             projectKeys,
	api.StoreReopenSession.Name:         projectKeys,
	api.StoreReopenWorktreeSession.Name: projectKeys,
	api.StoreRecentProjects.Name:        {"id", "path"},
	api.StoreClosedSessions.Name:        {"id", "projectId", "projectPath", "path"},
	api.StoreExternalSessions.Name:      {"projectId", "projectPath", "path"},
	api.ProjectHome.Name:                {"id", "path"}, api.ProjectOpen.Name: {"id", "path"},
	api.ProjectRelocate.Name:            {"id", "path"},
	api.ProjectRelocateTo.Name:          {"id", "path"},
	api.ProjectFolders.Name:             {"id", "path"},
	api.TerminalTurnStates.Name:         {"id", "cwd"},
	api.ChatBackgroundWork.Name:         {"id"},
	api.TerminalSearchTranscripts.Name:  {"id"},
	api.ServicesList.Name:               serviceKeys,
	api.ProjectThreadFixes.Name:         pathKeys,
	api.ProjectSessionPullRequests.Name: {"session"},
	api.ProjectChannelDeliveries.Name:   deliveryKeys,
	api.ProjectShowCode.Name:            sessionIDKeys,
	api.ProjectCreateWorktree.Name:      pathKeys, api.ProjectCreateWorktreeFromPR.Name: pathKeys,
	api.ProjectWorktrees.Name: pathKeys, api.ProjectListCheckouts.Name: pathKeys, api.ProjectListBranches.Name: pathKeys,
	api.ArtifactList.Name: {"sessionId", "path"}, api.ArtifactAttach.Name: pathKeys,
	api.ArtifactFolder.Name: pathKeys,
	api.DropAttach.Name:     pathKeys,
	api.SubagentVetoed.Name: {"sessionId", "id"},
	api.LibraryList.Name:    {"paths", "dir"},
	api.ChatAgents.Name:     pathKeys, api.ChatNewAgent.Name: pathKeys,
	api.ChatMemory.Name: pathKeys, api.ChatPermissions.Name: {"path", "cwd"},
	api.BrowserRunning.Name: ownerKeys, api.BrowserList.Name: ownerKeys,
	api.BrowserAttach.Name: ownerKeys, api.BrowserShow.Name: ownerKeys,
	api.BrowserOpen.Name: ownerKeys, api.BrowserNavigate.Name: ownerKeys,
	api.BrowserInfo.Name: ownerKeys, api.BrowserClick.Name: ownerKeys,
	api.BrowserPress.Name: ownerKeys, api.BrowserTabAction.Name: ownerKeys,
	api.BrowserAnswerDialog.Name: ownerKeys,
	api.BotsList.Name:            sessionIDKeys, api.BotsRuns.Name: sessionIDKeys, api.BotsSaveRoutine.Name: sessionIDKeys,
	api.BotsEnv.Name:      sessionIDKeys,
	api.ChannelsList.Name: channelKeys, api.ChannelsSave.Name: channelKeys, api.ChannelsEditMembers.Name: channelKeys, api.ChannelsMessages.Name: messageKeys,
}

// keyEvent is ev as c delivers it: its name and payload keyed, false for a
// message only the window's own backend speaks for.
func (c *Client) keyEvent(ev Event) (Event, bool) {
	if c.server == "" {
		return ev, true
	}
	for _, prefix := range serverEventFamilies {
		if id, ok := strings.CutPrefix(ev.Name, prefix); ok {
			ev.Name = prefix + c.key(id)
			return ev, true
		}
	}
	names, ok := serverEvents[ev.Name]
	if !ok {
		return ev, false
	}
	data, err := keyJSON(c.server, ev.Data, names)
	if err != nil {
		return ev, false
	}
	ev.Data = data
	return ev, true
}

// keyResult is the result of method as c's callers read it.
func (c *Client) keyResult(method string, data []byte) ([]byte, error) {
	if c.server == "" {
		return data, nil
	}
	return keyJSON(c.server, data, serverResults[method])
}

// keyJSON is data with every member names lists, at any depth, read as a key
// of server: a string as Key, a list of strings each. An empty string stays
// empty: it names nothing, or the project's own directory.
func keyJSON(server string, data []byte, names keyNames) ([]byte, error) {
	if len(names) == 0 {
		return data, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(keyValue(server, v, names))
}

func keyValue(server string, v any, names keyNames) any {
	switch v := v.(type) {
	case map[string]any:
		for name, member := range v {
			if slices.Contains(names, name) {
				v[name] = keyMember(server, member)
			} else {
				v[name] = keyValue(server, member, names)
			}
		}
	case []any:
		for i := range v {
			v[i] = keyValue(server, v[i], names)
		}
	}
	return v
}

func keyMember(server string, v any) any {
	switch v := v.(type) {
	case string:
		if v != "" {
			return Key(server, v)
		}
	case []any:
		for i := range v {
			v[i] = keyMember(server, v[i])
		}
	}
	return v
}
