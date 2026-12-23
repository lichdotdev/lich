package main

import (
	"regexp"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// confirmAnswer is what ssh takes to go on past a yes-or-no question
// (api.ServerQuestion.Confirm).
const confirmAnswer = "yes"

var (
	// fingerprintLine is the line OpenSSH names a new host's key on:
	// "ED25519 key fingerprint is SHA256:….".
	fingerprintLine = regexp.MustCompile(`(?m)^(\S+) key fingerprint is (\S+?)\.?\s*$`)
	// passwordPrompt is OpenSSH's password question, "ana@host's password: ".
	passwordPrompt = regexp.MustCompile(`^(\S+)'s password:\s*$`)
)

// serverAsk is a question ssh asks while it connects, as a dialog: trusting a
// host key seen for the first time, or a secret to type.
type serverAsk struct {
	dialog   ui.DialogState
	server   string
	q        api.ServerQuestion
	open     bool
	focus    bool
	answered map[string]bool
	secret   widget.Editor
	cancel   ui.Clickable
	ok       ui.Clickable
}

// askText is how a question reads: its title, the line under it, and what
// ssh said that the person must see (a key's fingerprint, ssh's own prompt).
func askText(name string, q api.ServerQuestion) (title, description, detail string) {
	if q.Confirm {
		detail = q.Prompt
		if m := fingerprintLine.FindStringSubmatch(q.Prompt); m != nil {
			detail = m[1] + " " + m[2]
		}
		return i18n.T("servers.ask.trustTitle", i18n.Args{"name": name}), i18n.T("servers.ask.trustDescription"), detail
	}
	if m := passwordPrompt.FindStringSubmatch(q.Prompt); m != nil {
		return i18n.T("servers.ask.passwordTitle", i18n.Args{"who": m[1]}), "", ""
	}
	return i18n.T("servers.ask.secretTitle", i18n.Args{"name": name}), "", strings.TrimSpace(q.Prompt)
}

// pendingQuestion is the first question a server asks that the window has
// not answered yet.
func pendingQuestion(list []backend.Server, answered map[string]bool) (backend.Server, bool) {
	for _, s := range list {
		if s.Question != nil && !answered[s.Question.ID] {
			return s, true
		}
	}
	return backend.Server{}, false
}

func (u *window) layoutServerAsk(gtx C, th *ui.Theme) {
	a := &u.servers.ask
	if a.answered == nil {
		a.answered = map[string]bool{}
	}
	s, asking := pendingQuestion(u.model.remotes.all(), a.answered)
	if asking && (!a.open || a.q.ID != s.Question.ID) {
		a.server, a.q, a.open, a.focus = s.Name, *s.Question, true, true
		a.secret.SetText("")
	}
	if !asking {
		a.open = false
	}
	if !a.open && !a.dialog.Animating(gtx) {
		return
	}
	a.secret.Mask, a.secret.SingleLine = '•', true
	switch {
	case (submitted(gtx, &a.secret) || a.ok.Clicked(gtx)) && a.open:
		answer := a.secret.Text()
		if a.q.Confirm {
			answer = confirmAnswer
		}
		u.answerServer(api.AnswerServerOptions{ID: a.q.ID, Answer: answer})
	case a.cancel.Clicked(gtx) && a.open:
		u.answerServer(api.AnswerServerOptions{ID: a.q.ID, Cancel: true})
	}
	u.drawServerAsk(gtx, th)
}

func (u *window) drawServerAsk(gtx C, th *ui.Theme) {
	a := &u.servers.ask
	title, description, detail := askText(a.server, a.q)
	on := th.On(th.Popover)
	cancel := on.Button(&a.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	ok := on.Button(&a.ok, i18n.T("servers.ask.connect"))
	ok.Keys = "↵"
	if a.q.Confirm {
		ok = on.Button(&a.ok, i18n.T("servers.ask.trust"))
	}
	d := th.Dialog(&a.dialog, a.open, title, description)
	d.Body = func(gtx C) D {
		var children []layout.FlexChild
		if detail != "" {
			children = append(children, layout.Rigid(on.Text(ui.TextXS, detail).Mono().Wrapped().Layout))
		}
		if !a.q.Confirm {
			// the gap is between ssh's words and the field: a password has none
			if detail != "" {
				children = append(children, ui.VGap(2))
			}
			children = append(children, layout.Rigid(on.Input(&a.secret, "").Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	d.Actions = []layout.Widget{cancel.Layout, ok.Layout}
	if d.Layout(gtx) && a.open {
		u.answerServer(api.AnswerServerOptions{ID: a.q.ID, Cancel: true})
	}
	if a.focus && a.open && !a.q.Confirm {
		gtx.Execute(key.FocusCmd{Tag: &a.secret})
		a.focus = false
	}
}

// answerServer sends the answer off the frame and closes the question; the
// event takes it off the server once ssh has it.
func (u *window) answerServer(opts api.AnswerServerOptions) {
	a := &u.servers.ask
	a.answered[opts.ID], a.open = true, false
	a.secret.SetText("")
	go func() { u.logErr("answer ssh", u.client.AnswerServer(u.ctx, opts)) }()
}

// serverOutdated asks before Update ends the sessions a server of another
// lich version runs, while "Open folder on" waits on that server.
type serverOutdated struct {
	dialog ui.DialogState
	// declined is the server whose question was answered, until it leaves
	// outdated: Update takes it there, and a refused one closes the dialog.
	declined string
	cancel   ui.Clickable
	update   ui.Clickable
}

// outdatedBody says what Update ends on s.
func outdatedBody(s backend.Server) string {
	if s.Sessions == api.ServerSessionsUnknown {
		return i18n.T("servers.outdated.bodyUnknown", i18n.Args{"name": s.Name, "version": s.Version})
	}
	return i18n.T("servers.outdated.body", i18n.Args{"name": s.Name, "version": s.Version, "count": s.Sessions})
}

func (u *window) layoutServerOutdated(gtx C, th *ui.Theme) {
	c, o := &u.servers.outdated, &u.servers.open
	s := u.serverOf(o.id)
	if s.State != api.ServerOutdated {
		c.declined = ""
	}
	open := o.open && s.State == api.ServerOutdated && c.declined != o.id
	if !open && !c.dialog.Animating(gtx) {
		return
	}
	if c.update.Clicked(gtx) && open {
		c.declined, o.installed, o.at = o.id, false, ""
		u.connectServer(o.id, u.client.UpdateServer)
	}
	if c.cancel.Clicked(gtx) && open {
		c.declined, o.open = o.id, false
	}
	on := th.On(th.Popover)
	cancel := on.Button(&c.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	update := on.Button(&c.update, i18n.T("servers.outdated.update"))
	update.Variant = ui.VariantDestructive
	d := th.Dialog(&c.dialog, open, i18n.T("servers.outdated.title", i18n.Args{"name": s.Name}), outdatedBody(s))
	d.Actions = []layout.Widget{cancel.Layout, update.Layout}
	if d.Layout(gtx) && open {
		c.declined, o.open = o.id, false
	}
}
