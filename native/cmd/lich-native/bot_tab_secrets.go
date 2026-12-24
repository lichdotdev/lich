package main

import (
	"io"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// valueLineBreak stands for a line break in the value's field, which is one line
// and would turn a pasted break into a space: a PEM key keeps its lines.
const valueLineBreak = "\u2028"

// botSecrets is what the settings' Secrets hold between frames.
type botSecrets struct {
	form *secretForm
	add  ui.Clickable
	rows map[string]*ui.Clickable
	// drawn is whether this frame laid the settings out (endFrame).
	drawn bool
	// readErr is why the list could not be read; under botTab.mu.
	readErr string
}

// secretForm is the one secret being added or changed. Closing it drops it
// whole, so nothing typed, undo history included, outlives it.
type secretForm struct {
	// of is the name being changed, "" for a new secret; shown the description
	// the field was last filled with.
	of, shown                  string
	name, description, value   widget.Editor
	remove, cancel, save, drop ui.Clickable
	// asking is whether Remove waits for its answer.
	asking bool
	focus  *widget.Editor
	// reveal asks for one scroll that brings the card into view: it opened or
	// grew. height is what it last drew, why the refusal it last had.
	reveal bool
	height int
	why    string
	// busy is a call in flight; done and err, its answer, are under botTab.mu.
	busy, done bool
	err        string
}

func newSecretForm(of, description string) *secretForm {
	f := &secretForm{of: of, shown: description, reveal: true}
	for _, e := range f.editors() {
		e.SingleLine, e.Submit = true, true
	}
	f.value.Mask = '•'
	f.description.MaxLen = api.BotEnvDescriptionMax
	f.description.SetText(description)
	f.focus = &f.name
	if of != "" {
		f.focus = &f.description
		f.name.SetText(of)
	}
	return f
}

func (f *secretForm) editors() []*widget.Editor {
	return []*widget.Editor{&f.name, &f.description, &f.value}
}

func (f *secretForm) clickables() []*ui.Clickable {
	return []*ui.Clickable{&f.cancel, &f.save, &f.remove, &f.drop}
}

// holdsKeys is whether a field or button of the form has the keys.
func (f *secretForm) holdsKeys(gtx C) bool {
	if f == nil {
		return false
	}
	for _, e := range f.editors() {
		if gtx.Focused(e) {
			return true
		}
	}
	for _, c := range f.clickables() {
		if c.Focused(gtx) {
			return true
		}
	}
	return false
}

// endFrame drops the draft of a secret once a frame goes by without the
// settings on screen.
func (t *botTab) endFrame() {
	if t == nil {
		return
	}
	if !t.secrets.drawn {
		t.secrets.form = nil
	}
	t.secrets.drawn = false
}

func (t *botTab) readSecrets(c *backend.Client, id string) {
	why := ""
	if err := t.bots.readEnv(t.ctx, c, id); err != nil {
		why = backend.ErrorText(err)
	}
	t.mu.Lock()
	if t.id == id {
		t.secrets.readErr = why
	}
	t.mu.Unlock()
	t.invalidate()
}

func (t *botTab) secretRow(name string) *ui.Clickable {
	if t.secrets.rows == nil {
		t.secrets.rows = map[string]*ui.Clickable{}
	}
	return clickable(t.secrets.rows, name)
}

// handleSecrets runs the clicks and keys of the list and of its form.
func (t *botTab) handleSecrets(gtx C, id string) {
	env, ok := t.bots.envOf(id)
	if !ok {
		return
	}
	if t.secrets.add.Clicked(gtx) {
		t.secrets.form = newSecretForm("", "")
	}
	for _, v := range env.Vars {
		if t.secretRow(v.Name).Clicked(gtx) {
			if f := t.secrets.form; f != nil && f.of == v.Name {
				t.secrets.form = nil
			} else {
				t.secrets.form = newSecretForm(v.Name, v.Description)
			}
		}
	}
	f := t.secrets.form
	if f == nil || !t.answered(f) || !t.followSecret(gtx, f, env) {
		return
	}
	submitted := f.events(gtx)
	if why := f.refused(env); why != f.why {
		f.why, f.reveal = why, f.reveal || why != ""
	}
	cancel := f.cancel.Clicked(gtx)
	switch {
	case cancel && f.asking:
		f.asking = false
	case cancel:
		t.secrets.form = nil
	case f.remove.Clicked(gtx):
		f.asking, f.reveal = true, true
	case f.drop.Clicked(gtx) && f.asking && !f.busy:
		opts := api.BotEnvNameOptions{SessionID: id, Name: f.of}
		t.callSecret(f, id, func(c *backend.Client) error { return c.DeleteBotEnv(t.ctx, opts) })
	case (f.save.Clicked(gtx) || submitted) && f.canSave(env):
		opts := api.SetBotEnvOptions{
			SessionID: id, Name: strings.TrimSpace(f.name.Text()), Description: strings.TrimSpace(f.description.Text()),
			Value: strings.ReplaceAll(f.value.Text(), valueLineBreak, "\n"),
		}
		t.callSecret(f, id, func(c *backend.Client) error { return c.SetBotEnv(t.ctx, opts) })
	}
}

// answered takes the answer of f's call, and reports whether f stays open.
func (t *botTab) answered(f *secretForm) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !f.done {
		return true
	}
	f.busy, f.done = false, false
	if f.err == "" {
		t.secrets.form = nil
		return false
	}
	f.reveal = true
	return true
}

// followSecret closes f once another client removed what it changes, and fills
// an untouched description with a new one.
func (t *botTab) followSecret(gtx C, f *secretForm, env api.BotEnv) bool {
	if f.of == "" || f.busy {
		return true
	}
	for _, v := range env.Vars {
		if v.Name != f.of {
			continue
		}
		if v.Description != f.shown && f.description.Text() == f.shown && !gtx.Focused(&f.description) {
			f.shown = v.Description
			f.description.SetText(v.Description)
		}
		return true
	}
	t.secrets.form = nil
	return false
}

// events takes the form's keys, and reports whether Enter saved it.
func (f *secretForm) events(gtx C) (submitted bool) {
	f.takeValueKeys(gtx)
	for _, e := range f.editors() {
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok && !f.asking {
				submitted = true
			}
		}
	}
	focused := []event.Tag{&f.name, &f.description, &f.value}
	for _, c := range f.clickables() {
		focused = append(focused, &c.Clickable)
	}
	for _, tag := range focused {
		if _, pressed := pressedKey(gtx, key.Filter{Focus: tag, Name: key.NameEscape}); !pressed {
			continue
		}
		if f.asking {
			f.asking = false
		} else {
			f.cancel.Click()
		}
	}
	return submitted
}

// takeValueKeys takes, before the value's editor sees them, the copy and cut
// that would carry the secret out of its field, and the paste, whose line
// breaks the editor would lose.
func (f *secretForm) takeValueKeys(gtx C) {
	for {
		ev, ok := gtx.Event(
			transfer.TargetFilter{Target: &f.value, Type: "application/text"},
			key.Filter{Focus: &f.value, Name: "C", Required: key.ModShortcut},
			key.Filter{Focus: &f.value, Name: "X", Required: key.ModShortcut},
		)
		if !ok {
			return
		}
		data, ok := ev.(transfer.DataEvent)
		if !ok {
			continue
		}
		r := data.Open()
		content, err := io.ReadAll(r)
		if err != nil || r.Close() != nil {
			continue
		}
		f.value.Insert(heldValue(string(content)))
	}
}

// heldValue is a pasted value as the field holds it. A single line copied with
// its break loses it; a text of several keeps every one.
func heldValue(pasted string) string {
	s := strings.ReplaceAll(pasted, "\r\n", "\n")
	if line := strings.TrimRight(s, "\n"); !strings.Contains(line, "\n") {
		return line
	}
	return strings.ReplaceAll(s, "\n", valueLineBreak)
}

// refused is why the name typed for a new secret cannot be one, an
// api.BotEnvName reason, "" when it can or nothing is typed.
func (f *secretForm) refused(env api.BotEnv) string {
	name := strings.TrimSpace(f.name.Text())
	if f.of != "" || name == "" || f.busy {
		return ""
	}
	return api.BotEnvNameRefusal(name, env.Vars)
}

// refusal is refused in the words under the field, for bot.
func (f *secretForm) refusal(env api.BotEnv, bot string) string {
	args := i18n.Args{"name": bot, "secret": strings.TrimSpace(f.name.Text()), "max": api.BotEnvNameMax}
	switch f.refused(env) {
	case api.BotEnvNameInvalid:
		return i18n.T("bots.tab.secretInvalid", args)
	case api.BotEnvNameReserved:
		return i18n.T("bots.tab.secretReserved", args)
	case api.BotEnvNameTaken:
		return i18n.T("bots.tab.secretTaken", args)
	}
	return ""
}

func (f *secretForm) canSave(env api.BotEnv) bool {
	if f.busy || f.asking || f.refused(env) != "" {
		return false
	}
	return f.of != "" || strings.TrimSpace(f.name.Text()) != "" && f.value.Len() > 0
}

// callSecret sends what to the backend of bot id as it stands now; the answer
// lands on f alone, which may have been left by then.
func (t *botTab) callSecret(f *secretForm, id string, what func(*backend.Client) error) {
	c := t.client(id)
	f.busy, f.err = true, ""
	go func() {
		why := ""
		if err := what(c); err != nil {
			why = backend.ErrorText(err)
		}
		t.mu.Lock()
		f.done, f.err = true, why
		t.mu.Unlock()
		t.invalidate()
	}()
}
