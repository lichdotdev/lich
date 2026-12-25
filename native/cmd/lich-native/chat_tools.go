package main

import (
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// /mcp, /skills and /plugin are lich's own commands where the provider
// reports its MCP servers, skills and plugins (api.ChatMCP, api.ChatSkills,
// api.ChatPlugins): instead of reaching the agent as text they open a panel
// over the composer, the screen the provider's TUI opens for them.

const (
	chatMCPCommand    = "/mcp"
	chatSkillsCommand = "/skills"
	chatPluginCommand = "/plugin"
)

// chatToolKinds is the providers whose chat reports its MCP servers, skills
// and plugins; elsewhere the commands go to the agent as they always did.
var chatToolKinds = []string{claudeKind, codexKind}

// chatToolsPoll is how often an open panel reads a server still connecting
// again: the provider answers a reconnect before its state changes.
const chatToolsPoll = 2 * time.Second

// chatTools is one chat's /mcp, /skills or /plugin panel, shut while kind is
// "".
type chatTools struct {
	kind string
	// mu guards what the reads and the plugin actions answer, which land off
	// the frame.
	mu       sync.Mutex
	mcp      api.ChatMCPList
	skills   api.ChatSkillList
	plugins  api.ChatPluginList
	loaded   bool
	fetching bool
	// failed is why the read for a panel that shows nothing yet failed.
	failed string
	// again is the panel that asked for a read while one was running, which
	// may be another panel's or older than what asked.
	again string
	// gen counts the reads that landed, for what is kept from one.
	gen  int
	plug chatPlugins
	set  chatSettings
	mem  chatMemory
	// base is the box's length when the panel opened: typing past it shuts
	// the panel.
	base int
	// next is when a server still connecting is read again.
	next time.Time
	// focus hands the keys to the panel on the frame after it opens.
	focus bool
	// detail is the row the panel shows unfolded, "" for none; showTools
	// lists an unfolded server's tools.
	detail    string
	showTools bool
	// raised is the rows that needed the person since the panel opened.
	raised   map[string]bool
	switches map[string]*panelSwitch
	// tipsOf is the tooltip of each path shown cut short.
	tipsOf map[string]*ui.Tooltip
	// busy is the rows whose change the backend has not yet answered and read
	// back, and settle what the next read to start, or the next open, clears;
	// both guarded by mu.
	busy   map[string]bool
	settle []func()
	// md draws the text of an unfolded row that can be selected.
	md       markdown.Cache
	query    widget.Editor
	byTokens bool
	cursor   int
	moved    bool
	rows     []ui.Clickable
	tips     []ui.Tooltip
	back     ui.Clickable
	close    ui.Clickable
	motion   panelMotion
	sortBtn  ui.Clickable
	acts     map[string]*ui.Clickable
	list     widget.List
	// outside are the tags of the presses around the open panel, one per
	// band.
	outside [4]int
}

func (t *chatTools) open(kind string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kind, t.loaded, t.detail, t.showTools, t.cursor, t.moved, t.next, t.focus = kind, false, "", false, 0, true, time.Time{}, true
	t.base, t.failed = 0, ""
	if t.busy == nil {
		t.busy = map[string]bool{}
	}
	t.raised, t.md = nil, markdown.Cache{}
	t.query.SetText("")
	t.plug.reset()
	t.set.reset()
	t.mem.reset()
	// A change that ended while the panel was shut had no read to clear it
	// and say what it left, after the reset so it is still said. One still
	// running keeps its row busy.
	for _, done := range t.settle {
		done()
	}
	t.settle = nil
}

// openPanel opens a panel lich reads itself, with nothing to fetch. The box
// keeps what was typed: typing more shuts it.
func (p *chatPane) openPanel(kind string) {
	t := &p.tools
	t.open(kind)
	t.mu.Lock()
	t.loaded, t.base = true, p.editor.Len()
	t.mu.Unlock()
}

func (t *chatTools) shut() { t.kind, t.detail = "", "" }

func (t *chatTools) opened() bool { return t.kind != "" }

// act is the clickable of action a in the detail view.
func (t *chatTools) act(a string) *ui.Clickable {
	if t.acts == nil {
		t.acts = map[string]*ui.Clickable{}
	}
	c, ok := t.acts[a]
	if !ok {
		c = new(ui.Clickable)
		t.acts[a] = c
	}
	return c
}

// openTools opens the panel text names, and reports whether it named one the
// session's provider has.
func (u *window) openTools(p *chatPane, id, text string) bool {
	kind, kinds := "", chatToolKinds
	switch text {
	case chatMCPCommand, chatSkillsCommand, chatPluginCommand, chatPermissionsCommand, chatHooksCommand:
		kind = text
	case chatTasksCommand, chatBashesCommand:
		kind, kinds = chatTasksCommand, chatShellKinds
	case chatMemoryCommand, chatAgentsCommand:
		kind, kinds = text, chatMemoryKinds
	}
	sv, ok := u.model.sessionViewOf(id)
	if kind == "" || !ok || !slices.Contains(kinds, sv.Kind) {
		return false
	}
	p.editor.SetText("")
	p.undo.Reset()
	if kind == chatTasksCommand {
		u.openFirstShell(p, id)
		return true
	}
	p.tools.open(kind)
	u.fetchTools(p, id)
	return true
}

// fetchTools reads what the open panel shows; a failed read is a toast.
func (u *window) fetchTools(p *chatPane, id string) {
	t := &p.tools
	t.mu.Lock()
	kind := t.kind
	if t.fetching || kind == "" {
		t.again = kind
		t.mu.Unlock()
		return
	}
	t.fetching, t.failed = true, ""
	settle := t.settle
	t.settle = nil
	t.mu.Unlock()
	go func() {
		var (
			mcp     api.ChatMCPList
			skills  api.ChatSkillList
			plugins api.ChatPluginList
			perms   api.ChatPermissionList
			hooks   api.ChatHookList
			memory  api.ChatMemoryList
			agents  api.ChatAgentList
			err     error
		)
		switch kind {
		case chatMemoryCommand:
			memory, err = u.client.For(id).ChatMemory(u.ctx, id)
		case chatAgentsCommand:
			agents, err = u.client.For(id).ChatAgents(u.ctx, id)
		case chatMCPCommand:
			mcp, err = u.client.For(id).ChatMCP(u.ctx, id)
		case chatSkillsCommand:
			skills, err = u.client.For(id).ChatSkills(u.ctx, id)
		case chatPermissionsCommand:
			perms, err = u.client.For(id).ChatPermissions(u.ctx, id)
		case chatHooksCommand:
			hooks, err = u.client.For(id).ChatHooks(u.ctx, id)
		default:
			plugins, err = u.client.For(id).ChatPlugins(u.ctx, id)
		}
		t.mu.Lock()
		again := t.again != "" && t.again == t.kind
		t.fetching, t.again = false, ""
		if err == nil && t.kind == kind {
			t.mcp, t.skills, t.plugins, t.loaded = mcp, skills, plugins, true
			t.set.perms, t.set.hooks = perms, hooks
			t.mem.list, t.mem.agents = memory, agents
			t.gen++
		}
		if err != nil && t.kind == kind {
			t.failed = strings.TrimSpace(backend.ErrorText(err))
		}
		for _, done := range settle {
			done()
		}
		t.mu.Unlock()
		if again {
			u.fetchTools(p, id)
		}
		u.chatFailed(err)
		u.model.invalidate()
	}()
}

// toolsCall runs a change on the row key names and reads the panel again. The
// row takes no other until that read lands, so two quick clicks send one.
func (u *window) toolsCall(p *chatPane, id, key string, call func() error) {
	t := &p.tools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.busy[key] {
		return
	}
	t.busy[key] = true
	go func() {
		u.chatFailed(call())
		t.mu.Lock()
		t.settle = append(t.settle, func() { delete(t.busy, key) })
		t.mu.Unlock()
		u.fetchTools(p, id)
	}()
}

// waiting is whether the row key names is on its way to a new state.
func (t *chatTools) waiting(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.busy[key]
}

// pollTools reads the servers again while one is still connecting.
func (u *window) pollTools(gtx C, p *chatPane, id string) {
	t := &p.tools
	t.mu.Lock()
	connecting := t.kind == chatMCPCommand && t.loaded && slices.ContainsFunc(t.mcp.Servers, func(s api.ChatMCPServer) bool { return s.Status == api.MCPPending })
	idle := !t.fetching
	t.mu.Unlock()
	switch {
	case !connecting:
		t.next = time.Time{}
	case t.next.IsZero():
		t.next = gtx.Now.Add(chatToolsPoll)
	case !gtx.Now.Before(t.next) && idle:
		t.next = time.Time{}
		u.fetchTools(p, id)
		return
	}
	if !t.next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: t.next})
	}
}

// toolsActs runs the open panel's clicks and keys before the box reads its
// own, as the slash list's do: the rows with their buttons and switches, the
// sort and the tabs' forms.
func (u *window) toolsActs(gtx C, p *chatPane, id string) {
	t := &p.tools
	u.outsideActs(gtx, p)
	if !t.opened() {
		return
	}
	if t.close.Clicked(gtx) {
		t.shut()
		gtx.Execute(key.FocusCmd{Tag: &p.editor})
		return
	}
	t.md.SelectionKeys(gtx)
	open := t.detail
	rows, enter := u.panelActs(gtx, p, id)
	u.toolsKeys(gtx, p, id, rows, enter)
	// a row folded open or shut this frame changes how many rows there are
	if t.detail == open {
		t.cursor = min(t.cursor, max(rows-1, 0))
	}
}

// panelActs runs the open panel's clicks and gives how many rows the arrows
// walk and what Enter does on one.
func (u *window) panelActs(gtx C, p *chatPane, id string) (int, func(int)) {
	t := &p.tools
	t.mu.Lock()
	loaded := t.loaded
	t.mu.Unlock()
	sv, _ := u.model.sessionViewOf(id)
	switch {
	case !loaded:
		return 0, noRowEnter
	case t.kind == chatChildrenPanel:
		rows, enter := u.childrenActs(gtx, p, id)
		return t.rowClicks(gtx, rows, enter)
	case t.kind == chatWorkflowsPanel:
		rows, enter := u.workflowActs(gtx, p, id)
		return t.rowClicks(gtx, rows, enter)
	case t.kind == chatSkillsCommand && t.sortBtn.Clicked(gtx):
		t.byTokens = !t.byTokens
	case t.kind == chatPluginCommand:
		u.marketActs(gtx, p, id)
	case t.kind == chatAgentsCommand:
		u.agentFieldActs(gtx, p)
	}
	return t.itemActs(gtx, u.panelItems(p, sv))
}

// rowClicks runs the clicks of a panel whose rows do what Enter does.
func (t *chatTools) rowClicks(gtx C, rows int, enter func(int)) (int, func(int)) {
	t.ensureRows(rows)
	for i := range rows {
		if t.rows[i].Clicked(gtx) {
			t.cursor = i
			enter(i)
		}
	}
	return rows, enter
}

// panelItems is the rows of the open panel.
func (u *window) panelItems(p *chatPane, sv sessionView) []panelItem {
	switch p.tools.kind {
	case chatMCPCommand:
		return u.mcpItems(p, sv)
	case chatSkillsCommand:
		return u.skillItems(p, sv.ID)
	case chatPluginCommand:
		return u.pluginItems(p, sv.ID)
	case chatPermissionsCommand:
		return u.permissionItems(p, sv)
	case chatHooksCommand:
		return u.hookItems(p, sv.ID)
	case chatMemoryCommand:
		return u.memoryItems(p, sv)
	case chatAgentsCommand:
		return u.agentItems(p, sv)
	}
	return nil
}

// toolsKeys runs the panel's keys: the arrows walk its rows, Enter does the
// row under the cursor, Escape folds the row unfolded, then shuts the panel.
// A field of the panel takes them where it has one; elsewhere the box keeps
// the keyboard, as it does under the slash list.
func (u *window) toolsKeys(gtx C, p *chatPane, id string, rows int, enter func(i int)) {
	t := &p.tools
	var tag event.Tag = t.keyTag(p)
	var filters []event.Filter
	for _, name := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameEscape} {
		filters = append(filters, key.Filter{Focus: tag, Name: name})
	}
	if t.focus || !gtx.Focused(tag) {
		gtx.Execute(key.FocusCmd{Tag: tag})
		t.focus = false
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			t.cursor, t.moved = min(t.cursor+1, max(rows-1, 0)), true
		case key.NameUpArrow:
			t.cursor, t.moved = max(t.cursor-1, 0), true
		case key.NameEscape:
			u.theme.Overlays.Took(gtx, ev)
			if t.detail != "" {
				t.detail, t.showTools, t.focus = "", false, true
				continue
			}
			t.shut()
			gtx.Execute(key.FocusCmd{Tag: &p.editor})
			return
		default:
			if !u.submitSource(p, id, t.keyTag(p)) && !u.submitAgent(p, id, t.keyTag(p)) && t.cursor < rows {
				enter(t.cursor)
			}
		}
	}
}

// keyTag is the field that holds the panel's keys: the search of the skills
// and of the plugins on offer, the marketplace source on its tab, the fields
// of a form unfolded, and the box everywhere else.
func (t *chatTools) keyTag(p *chatPane) *widget.Editor {
	switch {
	case t.kind == chatAgentsCommand && t.detail == panelAddDetail:
		return t.memoryKeyTag(&p.editor)
	case t.kind == chatSkillsCommand:
		return &t.query
	case t.kind == chatPermissionsCommand && t.detail == panelAddDetail:
		return &t.set.rule
	case t.kind != chatPluginCommand:
		return &p.editor
	case t.plug.tabs.Selected == pluginTabDiscover:
		return &t.query
	case t.plug.tabs.Selected == pluginTabMarkets:
		return &t.plug.source
	}
	return &p.editor
}
