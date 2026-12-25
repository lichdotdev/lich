package main

import (
	"strings"
	"testing"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

const permitTwoFiles = "--- a/pkg/a.go\n+++ b/pkg/a.go\n@@ -1 +1 @@\n-a\n+b\n--- a/pkg/b.go\n+++ b/pkg/b.go\n@@ -1 +1,2 @@\n c\n+d\n"

// askedCall is a turn whose call t waits on, or was answered by, chosen.
func askedCall(t backend.ChatToolCall, options []api.ChatPermitOption, chosen string) []backend.ChatItem {
	asked := t
	asked.State = api.ToolPending
	return []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"},
		{ID: "t1", Kind: api.ItemTool, Turn: 1, Tool: &t},
		{ID: "p1", Kind: api.ItemPermission, Turn: 1, Permission: &backend.ChatPermission{Tool: asked, Options: options, Chosen: chosen}},
	}
}

// The conversation says a call once: nothing while it waits, the call once
// allowed, and one Denied line in its place once rejected, on every chat path.
func TestAnAskedCallIsSaidOnce(t *testing.T) {
	for name, s := range permitShapes {
		for _, c := range []struct{ what, chosen, state, want string }{
			{"waiting", "", api.ToolPending, ""},
			{"allowed", s.allow, api.ToolDone, "t1"},
			{"denied", s.reject, api.ToolFailed, "p1"},
		} {
			t.Run(name+"/"+c.what, func(t *testing.T) {
				items := askedCall(backend.ChatToolCall{Name: "Bash", Title: "gopls version", State: c.state}, s.options, c.chosen)
				var got []string
				for _, it := range withoutAsks(items)[1:] {
					got = append(got, it.ID)
				}
				if strings.Join(got, ",") != c.want {
					t.Errorf("the conversation holds %v, want %q", got, c.want)
				}
			})
		}
	}
	always := askedCall(backend.ChatToolCall{Name: "Bash", Title: "x", State: api.ToolFailed}, permitShapes["acp"].options, "never")
	if got := withoutAsks(always); len(got) != 2 || got[1].ID != "p1" {
		t.Errorf("a reject_always is not drawn as denied: %v", got)
	}
}

// A permission the provider withdrew, or a stop dismissed, waits on nobody: its
// box leaves, and the call tells how it ended.
func TestADismissedPermissionLeaves(t *testing.T) {
	items := askedCall(backend.ChatToolCall{Name: "Bash", Title: "gopls version", State: api.ToolFailed}, permitShapes["claude"].options, "")
	items[2].Permission.Tool.State = api.ToolFailed
	if permissionWaiting(items) != nil {
		t.Error("a dismissed permission still waits")
	}
	if got := withoutAsks(items); len(got) != 2 || got[1].ID != "t1" {
		t.Errorf("the conversation holds %v, want the message and the call", got)
	}
}

// Several waiting are answered in the order they came: a new one never takes
// the place of the one under the pointer.
func TestTheFirstPermissionStaysUntilAnswered(t *testing.T) {
	u, r, _ := permitFrames(t, backend.ChatPermission{Options: permitShapes["claude"].options})
	second := backend.ChatPermission{Tool: backend.ChatToolCall{Name: "Bash", Title: "git push", State: api.ToolPending}, Options: permitShapes["claude"].options}
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "p2", Kind: api.ItemPermission, Turn: 1, Permission: &second}})
	r.settle(t)
	if r.shows("git push") || !r.shows("src/total.ts") {
		t.Fatalf("the second permission took the first's place:\n%s", r.drawn())
	}
	first := *permissionWaiting(u.model.chat.of("s1"))
	answered := *first.Permission
	answered.Chosen = api.PermitAllowOnce
	first.Permission = &answered
	u.model.chat.apply(api.ChatItemUpdate{SessionID: "s1", Item: first})
	r.settle(t)
	if !r.shows("git push") {
		t.Errorf("the second permission did not come:\n%s", r.drawn())
	}
}

// The box says who asks for what, each provider's tool names alike.
func TestWhatAPermissionAsks(t *testing.T) {
	for _, c := range []struct {
		tool backend.ChatToolCall
		want string
	}{
		{backend.ChatToolCall{Name: "Bash"}, "Agent asks to run a command"},
		{backend.ChatToolCall{Name: "shell"}, "Agent asks to run a command"},
		{backend.ChatToolCall{Name: "execute"}, "Agent asks to run a command"},
		{backend.ChatToolCall{Name: "edit"}, "Agent asks to edit a file"},
		{backend.ChatToolCall{Name: "apply_patch", Diff: permitTwoFiles}, "Agent asks to edit 2 files"},
		{backend.ChatToolCall{Name: "WebFetch"}, "Agent asks to use WebFetch"},
		{backend.ChatToolCall{Name: codexPermissionsTool}, "Agent asks for more access"},
	} {
		if got := permitAsks("Agent", &c.tool, len(permitFiles(&c.tool))); got != c.want {
			t.Errorf("%s: %q, want %q", c.tool.Name, got, c.want)
		}
	}
}

// What is approved is read whole: each line of a command, each file of a patch,
// and the answers stay in view under a long one.
func TestAPermissionShowsAllItAsksAbout(t *testing.T) {
	long := "--- /dev/null\n+++ b/long.go\n@@ -0,0 +1,300 @@\n" + strings.Repeat("+line\n", 300)
	for _, c := range []struct {
		name  string
		tool  backend.ChatToolCall
		shows []string
	}{
		{"command", backend.ChatToolCall{Name: "Bash", Title: "go vet ./... &&\ngit push"}, []string{"go vet ./... &&\ngit push"}},
		{"patch", backend.ChatToolCall{Name: "apply_patch", Title: "pkg/a.go, pkg/b.go", Diff: permitTwoFiles}, []string{"a.go", "b.go"}},
		{"long", backend.ChatToolCall{Name: "Write", Title: "long.go", Diff: long}, []string{"long.go"}},
		{"long-command", backend.ChatToolCall{Name: "Bash", Title: strings.Repeat("echo line\n", 200)}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, r, _ := chatFrames(t, api.ViewChat)
			r.theme.Code = godemirror.DarkTheme
			c.tool.State = api.ToolPending
			u.model.chat.history("s1", askedCall(c.tool, permitShapes["claude"].options, ""))
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
			r.settle(t)
			writeShot(t, r, "chat-permit-"+c.name+".png")
			if !r.showsAll(append(c.shows, "Allow", "Always allow", "Deny")...) {
				t.Errorf("not all of it shows:\n%s", r.drawn())
			}
			if top := r.at(t, "Deny").Y; top < 0 || int(top) > r.size.Y {
				t.Errorf("Deny is out of the window, at %v", top)
			}
		})
	}
}

// A denied call reads as a call's line, its file by its path in the checkout.
func TestADeniedCallSaysSo(t *testing.T) {
	for _, tool := range []backend.ChatToolCall{{Name: "Bash", Title: "gopls version"}, {Name: "Edit", Title: "pkg/a.go", Diff: permitTwoFiles}} {
		u, r, _ := chatFrames(t, api.ViewChat)
		tool.State = api.ToolFailed
		u.model.chat.history("s1", askedCall(tool, permitShapes["claude"].options, api.PermitRejectOnce))
		u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
		r.frames(30) // the live line never settles
		writeShot(t, r, "chat-permit-denied-"+tool.Name+".png")
		// a file is its name, then its folder
		named := []string{"Denied", tool.Title}
		if tool.Diff != "" {
			named = []string{"Denied", "a.go", "pkg"}
		}
		if !r.showsAll(named...) || r.shows("Allow") {
			t.Errorf("no Denied line:\n%s", r.drawn())
		}
	}
}
