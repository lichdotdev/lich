// Package scope is what a confined session may ask of lich's loopback
// listener. A session running in the sandbox is handed a token minted for it
// alone (internal/terminal), never the launch-wide one, and every request made
// with it is held to this policy: an allowlist of RPC methods, and on the
// methods that name their caller, the rule that the caller is the session the
// token was minted for.
//
// Deny by default. The list is derived from what a confined agent legitimately
// does through lich-plugin's hooks, the `lich` CLI and `lich mcp`: talk to the
// sessions around it, open and steer sessions (which come out confined too,
// internal/spawn), drive its own browser, read the project's services and its
// cost. Everything that runs a command on the machine outside the sandbox
// (services.Start and the other service writes), moves a setting
// (store.SetSetting), types into another session's PTY (terminal.Write), hands
// the backend a host path, or belongs to the window alone is out.
//
// The relay is allowed and held to a second rule where the method resolves
// its target (Target): text a confined session puts at another session's
// prompt is carried out by that session as its task, so the target has to be
// confined too, or the message is terminal.Write under another name. A reply
// goes to anyone, since the recipient reads it as a result.
//
// Opening a session, and changing or closing one, a folder or a project, is held
// to a third (Project): in the caller's own project only. So is raw text at a
// prompt (relay.Submit, relay.Insert), which can be a command. Reading others
// and messages, which arrive in lich's envelope, are not.
package scope

import (
	"context"
	"fmt"
	"strings"
)

type callerKey struct{}

// With marks ctx as a request made with a scoped token minted for session.
func With(ctx context.Context, session string) context.Context {
	return context.WithValue(ctx, callerKey{}, session)
}

// Session is the confined session a request was made by, "" for the window,
// the command line outside a sandbox and every other holder of the launch
// token.
func Session(ctx context.Context) string {
	session, _ := ctx.Value(callerKey{}).(string)
	return session
}

// allowed is every RPC method a scoped token may call, with the JSON field of
// its options that names the calling session: "" when the method takes none.
// A field named here must equal the token's session, so a confined agent
// cannot speak as another session to the relay, open a browser on another
// session's checkout or file its workers under someone else.
var allowed = map[string]string{
	"relay.Peers":        "from",
	"relay.Self":         "from",
	"relay.Send":         "from",
	"relay.SendPrivate":  "from",
	"relay.SendSubagent": "from",
	"relay.Wait":         "",
	"relay.Collect":      "from",
	"relay.CollectNow":   "from",
	"relay.Reply":        "from",
	"relay.Insert":       "from",
	"relay.Focus":        "from",
	"relay.Focused":      "",
	"relay.Submit":       "",
	"relay.ScheduleSelf": "from",

	"spawn.Open":         "from",
	"spawn.OpenSubagent": "from",
	"spawn.Handoff":      "from",
	"spawn.Close":        "from",
	"spawn.CloseProject": "from",
	"spawn.Control":      "from",
	"spawn.Worktrees":    "from",
	"spawn.Folders":      "from",
	"spawn.File":         "from",
	"spawn.RenameFolder": "from",
	"spawn.ColorFolder":  "from",
	"spawn.Rename":       "from",
	"spawn.Project":      "from",

	// The session's own browser. A local file it opens is served from its
	// own checkout only (internal/preview), without what the sandbox
	// hides there, and a screenshot is saved there or in its artifact folder.
	"browser.Open":         "id",
	"browser.Info":         "id",
	"browser.Click":        "id",
	"browser.Type":         "id",
	"browser.Press":        "id",
	"browser.Screenshot":   "id",
	"browser.Navigate":     "id",
	"browser.Reload":       "id",
	"browser.Back":         "id",
	"browser.Forward":      "id",
	"browser.Scroll":       "id",
	"browser.List":         "id",
	"browser.Close":        "id",
	"browser.Eval":         "id",
	"browser.Tabs":         "id",
	"browser.TabAction":    "id",
	"browser.AnswerDialog": "id",

	// Refused outside the session's own checkout (project.ShowCode), where what
	// the sandbox hides is a missing file.
	"project.ShowCode": "id",
	// A read of the session's own pull request, as the gh it already runs
	// with the project's token could make.
	"project.CheckLog": "id",

	// Reads only: a service's command runs on the machine, outside the
	// sandbox, so starting, stopping or editing one stays with the window.
	"services.List":       "",
	"services.Output":     "",
	"services.LiveOutput": "",

	// A handoff waits for its successor's prompt, so the id is the successor's.
	"terminal.Ready":     "",
	"store.CostTotals":   "",
	"system.Diagnostics": "",
	"themes.List":        "",
	"themes.Selection":   "",
	"themes.Select":      "",
	// Whether the session's own provider opens cards, for its MCP
	// instructions.
	"subagent.CardsOn": "id",
}

// Allows reports whether a scoped token may call method at all.
func Allows(method string) bool {
	_, ok := allowed[method]
	return ok
}

// CallerField is the options field that must name the calling session, "" when
// the method has none.
func CallerField(method string) string {
	return allowed[method]
}

// Refusal is the error a confined session reads when it calls a method its
// token does not cover.
func Refusal(method string) string {
	return fmt.Sprintf(
		"%s is not something a confined session may ask of lich: this session's token is "+
			"scoped to the sandbox it runs in, and the call would act on the machine outside it",
		method,
	)
}

// Impersonation is the error for an allowed method whose options name another
// session as the caller.
func Impersonation(method, claimed, session string) string {
	return fmt.Sprintf(
		"%s was called as session %q, and this token belongs to session %q: a confined "+
			"session speaks for itself only",
		method, claimed, session,
	)
}

// Method is the RPC method a request path names, "" for anything that is not
// an RPC.
func Method(path string) string {
	method, ok := strings.CutPrefix(path, "/rpc/")
	if !ok {
		return ""
	}
	return method
}

// Target refuses a confined caller a session that is not itself confined, for
// a method that puts text at the target's prompt: the receiving agent carries
// a message out as its task, so a confined session writing "run X" into an
// unconfined card is terminal.Write under another name. confined is the
// target's row (store.SessionConfined). A reply is not held to this: the
// recipient reads it as a result, and it is how a confined worker reports to
// an unconfined parent.
func Target(ctx context.Context, label string, confined bool) error {
	if Session(ctx) == "" || confined {
		return nil
	}
	return fmt.Errorf(
		"%q does not run in the sandbox, and a confined session may only put text at the "+
			"prompt of another confined session: what it asked for would run on the machine "+
			"outside its sandbox. Answer with a reply instead, which the recipient reads as a result",
		label,
	)
}

// Force refuses a confined caller the force that removes a checkout with
// uncommitted work: the checkout is outside its sandbox, and what the force
// discards exists nowhere else.
func Force(ctx context.Context, force bool) error {
	if Session(ctx) == "" || !force {
		return nil
	}
	return fmt.Errorf(
		"a confined session may not force a close: the checkout it would remove is outside " +
			"its sandbox, and the uncommitted work there exists nowhere else. Close it without force",
	)
}

// Project refuses a confined caller every project but the one its session is
// in, for a call that opens or changes something there: the checkout it opens a
// session in is mounted writable, so a project it chose would be its way out of
// the sandbox, and the rest of the workspace is the person's. own is whether name resolved to
// that project. The message is the same whatever name turned out to be, or it
// would tell which folders exist.
func Project(ctx context.Context, name string, own bool) error {
	if Session(ctx) == "" || own {
		return nil
	}
	if name == "" {
		return fmt.Errorf(
			"a confined session may only open and change things in its own project, and this one is in " +
				"no project lich has open. Ask the person to open the project, or to do it themselves",
		)
	}
	return fmt.Errorf(
		"%q is not this session's own project, and a confined session may only open and change "+
			"things there: the rest is outside its sandbox. Leave the project out, or ask the "+
			"person to do it",
		name,
	)
}
