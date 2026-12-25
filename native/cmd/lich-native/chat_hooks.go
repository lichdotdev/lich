package main

import (
	"cmp"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// hookKey names a hook in the detail: Codex's own key, or what tells
// Claude Code's apart.
func hookKey(h api.ChatHook) string {
	if h.Key != "" {
		return h.Key
	}
	return h.Event + "|" + h.Matcher + "|" + h.Source + "|" + h.Command
}

// hookActions is what the detail offers on h, of what its provider takes:
// trusting one not trusted as it is now, turning one on or off, nothing on
// an organization's.
func hookActions(h api.ChatHook, l api.ChatHookList) []string {
	var acts []string
	add := func(a string, ok bool) {
		if ok && slices.Contains(l.Actions, a) {
			acts = append(acts, a)
		}
	}
	untrusted := h.Trust == api.HookUntrusted || h.Trust == api.HookModified
	add(api.HookTrust, untrusted && !h.Managed)
	add(api.HookEnable, h.Off && !untrusted && !h.Managed)
	add(api.HookDisable, !h.Off && !h.Managed)
	return acts
}

func hookActLabel(a string) string {
	switch a {
	case api.HookTrust:
		return i18n.T("chat.hooks.act.trust")
	case api.HookEnable:
		return i18n.T("chat.plugins.act.enable")
	}
	return i18n.T("chat.plugins.act.disable")
}

func hookUntrusted(h api.ChatHook) bool {
	return h.Trust == api.HookUntrusted || h.Trust == api.HookModified
}

// hookItems is the hooks: those waiting for the person's trust first, then the
// rest under the event that runs them.
func (u *window) hookItems(p *chatPane, id string) []panelItem {
	t := &p.tools
	t.mu.Lock()
	l := t.set.hooks
	t.mu.Unlock()
	hooks := raise(t, l.Hooks, hookKey, hookUntrusted)
	items := make([]panelItem, 0, len(hooks))
	event := ""
	for _, h := range hooks {
		it := u.hookItem(p, id, l, h)
		if !t.raised[hookKey(h)] && h.Event != event {
			event = h.Event
			it.heading, it.file = cmp.Or(h.Summary, h.Event), ""
			if h.Summary != "" {
				it.file = h.Event
			}
		}
		items = append(items, it)
	}
	return items
}

func (u *window) hookItem(p *chatPane, id string, l api.ChatHookList, h api.ChatHook) panelItem {
	t := &p.tools
	key, row := hookKey(h), "hook|"+hookKey(h)
	busy := t.waiting(row)
	act := func(a string) func() {
		return func() {
			u.toolsCall(p, id, row, func() error {
				return u.client.For(id).ChatHookAct(u.ctx, api.ChatHookActOptions{ID: id, Key: h.Key, Action: a, Hash: h.Hash})
			})
		}
	}
	it := panelItem{key: key, more: hookMore(h, l)}
	acts := hookActions(h, l)
	if slices.Contains(acts, api.HookTrust) {
		it.buttons = []panelButton{{id: row + "|" + api.HookTrust, label: hookActLabel(api.HookTrust), variant: ui.VariantSecondary, busy: busy, run: act(api.HookTrust)}}
	}
	if slices.Contains(l.Actions, api.HookEnable) || slices.Contains(l.Actions, api.HookDisable) {
		turn := api.HookDisable
		if h.Off {
			turn = api.HookEnable
		}
		// The slot stands whether or not the hook takes it now, so what trusting
		// one brings never lands where the Trust button was.
		tg := &panelToggle{id: row, on: !h.Off, live: slices.Contains(acts, turn), tip: hookActLabel(turn), run: act(turn)}
		switch {
		case h.Managed:
			tg.tip = i18n.T("chat.hooks.managed")
		case !tg.live:
			_, tg.tip = hookState(h)
		}
		it.toggle = tg
	}
	it.body = hookBody(h, it.toggle != nil, h.Off || hookStopped(l, h))
	return it
}

// hookBody is a hook's line: what it runs, the tools it is for, or why it
// waits for the person, and where it is configured, "Off" there on one that
// is off and has no switch to say so. faded mutes one that does not run.
func hookBody(h api.ChatHook, switched, faded bool) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		name := th.Text(ui.TextXS, cleanLine(cmp.Or(h.Label, h.Command))).Mono()
		if faded {
			name = name.Muted()
		}
		desc := th.Text(ui.TextXS, h.Matcher).Muted()
		if hookUntrusted(h) {
			_, state := hookState(h)
			desc = th.Text(ui.TextXS, state).In(th.ToneWait)
		}
		meta := hookSourceLabel(h)
		if h.Off && !switched {
			meta = i18n.T("chat.hooks.state.off")
		}
		return panelBody(name, desc, meta)(gtx, th)
	}
}

// hookState is whether a hook runs, and in words.
func hookState(h api.ChatHook) (runs bool, words string) {
	switch {
	case h.Trust == api.HookModified:
		return false, i18n.T("chat.hooks.state.modified")
	case h.Trust == api.HookUntrusted:
		return false, i18n.T("chat.hooks.state.untrusted")
	case h.Off:
		return false, i18n.T("chat.hooks.state.off")
	}
	return true, i18n.T("chat.hooks.state.on")
}

func hookSourceLabel(h api.ChatHook) string {
	if h.Plugin != "" {
		return h.Plugin
	}
	return permSourceLabel(h.Source)
}

// hookMore is a hook unfolded: whether it runs, when, what it runs and where
// it is configured, and where it is changed for a provider that changes its
// hooks only in their files.
func hookMore(h api.ChatHook, l api.ChatHookList) func(th *ui.Theme) []layout.Widget {
	return func(th *ui.Theme) []layout.Widget {
		var lines []layout.Widget
		text := func(label, value string, mono bool) {
			if value == "" {
				return
			}
			s := th.Text(ui.TextXS, value).Wrapped()
			if mono {
				s = s.Mono()
			}
			lines = append(lines, panelFact(th, label, s.Layout))
		}
		_, state := hookState(h)
		if hookStopped(l, h) && !hookUntrusted(h) {
			state = i18n.T("chat.hooks.state.off")
		}
		text(i18n.T("chat.tools.fact.status"), state, false)
		text(i18n.T("chat.hooks.fact.event"), h.Event, false)
		text(i18n.T("chat.hooks.fact.matcher"), h.Matcher, true)
		text(i18n.T("chat.hooks.fact.condition"), h.Condition, true)
		text(i18n.T("chat.hooks.fact.type"), h.Type, false)
		text(i18n.T("chat.hooks.fact.runs"), h.Command, true)
		if h.Timeout > 0 {
			text(i18n.T("chat.hooks.fact.timeout"), i18n.T("chat.hooks.seconds", i18n.Args{"count": h.Timeout}), false)
		}
		text(i18n.T("chat.permissions.fact.source"), hookSourceLabel(h), false)
		note := ""
		switch {
		case len(l.Actions) == 0:
			note = i18n.T("chat.hooks.readOnly")
		case h.Managed:
			note = i18n.T("chat.hooks.managed")
		}
		if note != "" {
			lines = append(lines, func(gtx C) D { return th.Text(ui.TextXS, note).Muted().Wrapped().Layout(gtx) })
		}
		return lines
	}
}

// hooksView is the /hooks panel.
func (u *window) hooksView(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	t := &p.tools
	t.mu.Lock()
	l := t.set.hooks
	t.mu.Unlock()
	if !l.Reported {
		return toolsEmpty(gtx, th, toolsTitle(t.kind), i18n.T("chat.hooks.none", i18n.Args{"provider": u.providerName(sv)}))
	}
	items := u.hookItems(p, sv.ID)
	var empty []layout.Widget
	if len(items) == 0 {
		empty = append(empty, func(gtx C) D { return toolsNote(gtx, th, i18n.T("chat.hooks.noHooks")) })
	}
	var notes []string
	if len(l.Errors) > 0 {
		notes = append(notes, i18n.T("chat.permissions.skipped", i18n.Args{"files": strings.Join(l.Errors, "; ")}))
	}
	head := func(gtx C) D { return toolsHead(gtx, th, i18n.T("chat.hooks.title"), "", nil) }
	if l.Blocked != "" {
		// why none of them runs, before any reads as running
		title, note := head, toolsFootNote(th, hooksBlockedNote(l.Blocked))
		head = func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title), layout.Rigid(note))
		}
	}
	return u.itemList(gtx, th, t, head, items, empty, footNotes(th, notes))
}

func hooksBlockedNote(why string) string {
	switch why {
	case api.HooksOffByPolicy:
		return i18n.T("chat.hooks.blocked.policy")
	case api.HooksManagedOnly:
		return i18n.T("chat.hooks.blocked.managedOnly")
	case api.HooksSafeMode:
		return i18n.T("chat.hooks.blocked.safeMode")
	case api.HooksBareMode:
		return i18n.T("chat.hooks.blocked.bareMode")
	}
	return i18n.T("chat.hooks.blocked.off")
}

// hookStopped is whether nothing runs h whatever its own state: managed-only
// still runs the organization's.
func hookStopped(l api.ChatHookList, h api.ChatHook) bool {
	return l.Blocked != "" && !(l.Blocked == api.HooksManagedOnly && h.Managed)
}
