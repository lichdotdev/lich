package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// keyNames are the members of a payload that name a project, session,
// checkout or service of the backend that sent it.
type keyNames []string

var (
	sessionKeys  = keyNames{"id"}
	projectKeys  = keyNames{"id", "path", "activeSessionId", "originSessionId"}
	serviceKeys  = keyNames{"id", "projectId"}
	turnKeys     = keyNames{"id", "cwd"}
	ownerKeys    = keyNames{"owner"}
	sessionIDKey = keyNames{"sessionId"}
)

// serverEvents is every /events message a server's lich sends that the window
// applies, with what in its payload names that server's things. A message not
// listed is about the window or this machine (a theme, an extension, a
// profile, the app update, closing the window) and is only taken from the
// window's own backend.
var serverEvents = map[string]keyNames{
	api.SessionStatusEvent.Name: sessionKeys, api.SessionUsageEvent.Name: sessionKeys,
	api.SessionTitleEvent.Name: sessionKeys, api.SessionTouchedEvent.Name: sessionKeys,
	api.SessionAgentEvent.Name: sessionKeys, api.SessionConversationEvent.Name: sessionKeys,
	api.SessionSandboxEvent.Name: sessionKeys, api.SessionMCPEvent.Name: sessionKeys,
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
	api.SessionOpenedEvent.Name:    {"id", "projectId", "path", "originSessionId"},
	api.SessionClosedEvent.Name:    {"id", "projectId", "activeId"},
	api.SessionsFiledEvent.Name:    {"projectId", "ids"}, api.SessionsColoredEvent.Name: {"projectId", "ids"},
	api.ProjectAddedEvent.Name: {"id", "path"}, api.ProjectOpenedEvent.Name: projectKeys,
	api.ProjectClosedEvent.Name: {"id"}, api.ProjectsReorderedEvent.Name: {"ids"},
	api.PullRequestChangedEvent.Name: {"path"}, api.BranchPullRequestEvent.Name: {"path"},
	api.ForgeEvent.Name: {"path"}, api.ThreadFixesEvent.Name: {"path"},
	api.ServicesEvent.Name: serviceKeys, api.ServiceRevealEvent.Name: {"id"},
	api.SessionPullRequestsEvent.Name: {"session"}, api.ArtifactsEvent.Name: sessionIDKey,
	api.ChatItemEvent.Name: sessionIDKey, api.ChatTurnEvent.Name: sessionIDKey,
	api.ChatOptionsEvent.Name: sessionIDKey, api.ChatCommandsEvent.Name: sessionIDKey,
	api.ChatShellsEvent.Name: sessionIDKey, api.ChatWorkflowsEvent.Name: sessionIDKey,
	api.ChatSuggestionEvent.Name: sessionIDKey, api.ShowCodeEvent.Name: sessionIDKey,
	api.CodexHookUntrustedEvent.Name: sessionIDKey,
	api.BrowserStateEvent.Name:       ownerKeys, api.BrowserAgentEvent.Name: ownerKeys,
	api.BrowserDownloadEvent.Name: {"owner", "path"},
}

// keyEvent is ev from server's lich as the window applies it: its names and
// payload keyed, false for a message the window takes only from its own
// backend.
func keyEvent(server string, ev backend.Event) (backend.Event, bool, error) {
	for _, prefix := range []string{api.TerminalExitEvents.Prefix, api.BrowserFrameEvents.Prefix} {
		if id, ok := strings.CutPrefix(ev.Name, prefix); ok {
			ev.Name = prefix + backend.Key(server, id)
			return ev, true, nil
		}
	}
	names, ok := serverEvents[ev.Name]
	if !ok {
		return ev, false, nil
	}
	data, err := keyJSON(server, ev.Data, names)
	if err != nil {
		return ev, true, fmt.Errorf("%s: %w", ev.Name, err)
	}
	ev.Data = data
	return ev, true, nil
}

// keyed is v, a result server's lich answered, with every member names
// lists, at any depth, read as a key of server; the window's own backend's
// ("" server) as it is.
func keyed[T any](server string, v T, names keyNames) (T, error) {
	if server == "" {
		return v, nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return v, err
	}
	if data, err = keyJSON(server, data, names); err != nil {
		return v, err
	}
	var out T
	err = json.Unmarshal(data, &out)
	return out, err
}

// keyJSON is data with every member names lists, at any depth, read as a key
// of server: a string as backend.Key, a list of strings each. An empty string
// stays empty: it names nothing, or the project's own directory.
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
			return backend.Key(server, v)
		}
	case []any:
		for i := range v {
			v[i] = keyMember(server, v[i])
		}
	}
	return v
}
