package main

import (
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// chatPermit is the keys' target while a permission waits; shown is the last
// one they were handed to, scrolled the one list holds the scroll of.
type chatPermit struct {
	shown    string
	scrolled string
	list     widget.List
	motion   panelMotion
	// away is the keyboard standing elsewhere, the answers then wearing no key
	// cap. A chat's box takes the keys as it comes, so only a channel's sets it.
	away bool
}

// permitHeld is which of the box's tags has the keys, its own or an answer's
// button, nil for none.
func (p *chatPane) permitHeld(gtx C, it *backend.ChatItem) event.Tag {
	if gtx.Focused(&p.permit) {
		return &p.permit
	}
	for _, o := range it.Permission.Options {
		if c := p.answers[chatAnswer{it.ID, o.ID}]; c != nil && c.Focused(gtx) {
			return &c.Clickable
		}
	}
	return nil
}

// focusPermit hands the keys to a waiting permission when it comes, unless a
// message is being typed, and back to it when nothing of the chat holds them;
// a click on the composer keeps them there.
func (p *chatPane) focusPermit(gtx C, it *backend.ChatItem) {
	came := p.permit.shown != it.ID
	p.permit.shown = it.ID
	switch {
	case gtx.Focused(&p.permit):
	case came && p.editor.Len() == 0, !gtx.Focused(&p.editor):
		gtx.Execute(key.FocusCmd{Tag: &p.permit})
	}
}

// permitActs runs a waiting permission's keys: a digit answers with the
// provider's option of its number, Esc with its first one-time reject. Enter
// answers nothing.
func (u *window) permitActs(gtx C, p *chatPane, id string, it *backend.ChatItem) {
	event.Op(gtx.Ops, &p.permit)
	opts := it.Permission.Options
	focus := p.permitHeld(gtx, it)
	if focus == nil {
		focus = &p.permit
	}
	filters := []event.Filter{key.FocusFilter{Target: &p.permit}, key.Filter{Focus: focus, Name: key.NameEscape}}
	for d := 1; d <= permitDigits(it.Permission); d++ {
		filters = append(filters, key.Filter{Focus: focus, Name: key.Name(strconv.Itoa(d))})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			u.theme.Overlays.Took(gtx, ev)
			u.answerChat(id, it.ID, permitOption(it.Permission, api.PermitRejectOnce))
			continue
		}
		d, _ := strconv.Atoi(string(e.Name))
		u.answerChat(id, it.ID, opts[d-1].ID)
	}
}

// permitSuggested is the answer a permission's box fills, never an always:
// its first one-time allow, or its first one-time reject on a default-no ask.
func permitSuggested(p *backend.ChatPermission) string {
	if p.DefaultNo {
		return permitOption(p, api.PermitRejectOnce)
	}
	return permitOption(p, api.PermitAllowOnce)
}

// permitDigits is how many of p's answers a digit key reaches: none on a
// default-no ask, which no single key may allow.
func permitDigits(p *backend.ChatPermission) int {
	if p.DefaultNo {
		return 0
	}
	return min(len(p.Options), chatQuizDigits)
}
