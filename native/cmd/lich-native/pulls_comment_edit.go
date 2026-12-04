package main

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icPullMore = icons.Lucide("ellipsis")

// commentKind is which of GitHub's three addresses a conversation entry's
// writes go to.
type commentKind uint8

const (
	threadComment commentKind = iota
	prComment
	reviewSummary
)

// commentTarget is what an entry's ⋯ acts on, with what GitHub lets the viewer
// do to it. lastInThread marks the thread comment whose delete takes the
// thread with it.
type commentTarget struct {
	kind         commentKind
	id           int64
	body         string
	canEdit      bool
	canDelete    bool
	lastInThread bool
}

// key addresses the target's widgets in the maps a thread's live in; a thread
// id never takes this shape.
func (t commentTarget) key() string { return fmt.Sprintf("%d:%d", t.kind, t.id) }

// commentEdit is an edit's write, carried to the window.
type commentEdit struct {
	target commentTarget
	body   string
}

func threadTarget(t backend.PRReviewThread, c backend.PRThreadComment) commentTarget {
	return commentTarget{
		kind: threadComment, id: c.ID, body: c.Body,
		canEdit: c.CanEdit, canDelete: c.CanDelete, lastInThread: len(t.Comments) == 1,
	}
}

// commentEntries is the ⋯ menu: Edit and Delete as far as GitHub allows them.
func (s *talkState) commentEntries(t commentTarget) []ui.MenuEntry {
	var entries []ui.MenuEntry
	if t.canEdit {
		entries = append(entries, ui.MenuEntry{Label: i18n.T("pulls.reviewThread.edit"), OnClick: func() { s.startEdit(t) }})
	}
	if t.canDelete {
		entries = append(entries, ui.MenuEntry{Label: i18n.T("pulls.reviewThread.delete"), Variant: ui.VariantDestructive, OnClick: func() {
			target := t
			s.deleting = &target
		}})
	}
	return entries
}

// isEditing takes the entry's Cancel and answers whether it is still being
// edited; the click is taken before anything reads the state, so the frame
// that took it draws the result.
func (s *talkState) isEditing(gtx C, t commentTarget) bool {
	if clickableOf(s.cancelClicks, t.key()).Clicked(gtx) {
		s.editing[t.key()] = false
	}
	return s.editing[t.key()]
}

func (s *talkState) startEdit(t commentTarget) {
	s.editing[t.key()] = true
	s.editorOf(t.key()).SetText(t.body)
	s.focusEdit = t.key()
}

// comment is an entry beside its author's avatar: head over content, with the
// ⋯ at the line's end only while the pointer is on the entry or its menu is
// open. content nil is an entry that says nothing more.
func (v *pullView) comment(gtx C, th *ui.Theme, p *pullsScreen, t commentTarget, who author, head, content layout.Widget) D {
	s := &v.talk
	over, ok := s.over[t.key()]
	if !ok {
		over = new(hoverArea)
		s.over[t.key()] = over
	}
	over.read(gtx)
	dims := p.withAvatar(gtx, th, who, func(gtx C) D {
		children := []layout.FlexChild{layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(authorAvatarSize)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, ui.Spanning(head)),
				layout.Rigid(func(gtx C) D { return v.commentMore(gtx, th, p, t, over.over) }),
			)
		})}
		if content != nil {
			children = append(children, ui.VGap(0.5), layout.Rigid(content))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	over.watch(gtx, image.Rectangle{Max: dims.Size})
	return dims
}

// commentMore is an entry's ⋯, drawing nothing while it has no say: nothing
// to offer, the entry being edited, or the pointer elsewhere.
func (v *pullView) commentMore(gtx C, th *ui.Theme, p *pullsScreen, t commentTarget, over bool) D {
	s := &v.talk
	entries := s.commentEntries(t)
	if len(entries) == 0 || s.editing[t.key()] {
		return D{}
	}
	menu, ok := s.menus[t.key()]
	if !ok {
		menu = new(ui.MenuState)
		s.menus[t.key()] = menu
	}
	if !over && !menu.Opened() {
		return D{}
	}
	return th.DropdownMenu(p.root, menu, entries).Layout(gtx, func(gtx C) D {
		b := th.Button(clickableOf(s.moreClicks, t.key()), "")
		b.Icon, b.Variant, b.Size = icPullMore, ui.VariantGhost, ui.SizeIconXS
		// No taller than the name's line, which it must not move.
		dims := v.withTip(gtx, th, p, "more:"+t.key(), i18n.T("pulls.reviewThread.more"), b.Layout)
		dims.Size.Y = min(dims.Size.Y, gtx.Dp(authorAvatarSize))
		return dims
	})
}

// threadComment is one comment of a thread, or the box editing it.
func (v *pullView) threadComment(gtx C, th *ui.Theme, p *pullsScreen, t commentTarget, c backend.PRThreadComment, act *pullsAction, now time.Time) D {
	content := th.Text(ui.TextSM, c.Body).Wrapped().Layout
	if v.talk.editing[t.key()] {
		content = func(gtx C) D { return v.editBox(gtx, th, t, act) }
	}
	return v.comment(gtx, th, p, t, author{c.Author, c.Avatar}, func(gtx C) D { return byline(gtx, th, c.Author, "", c.Date, now) }, content)
}

// editBox rewrites an entry in place; Save sends it as it stands. A review's
// verdict is not part of what GitHub lets an edit change, and the box says so.
func (v *pullView) editBox(gtx C, th *ui.Theme, t commentTarget, act *pullsAction) D {
	s := &v.talk
	key := t.key()
	ed := s.editorOf(key)
	if s.focusEdit == key {
		gtx.Execute(keyFocus(ed))
		s.focusEdit = ""
	}
	save := clickableOf(s.sendClicks, key)
	body := strings.TrimSpace(ed.Text())
	if (save.Clicked(gtx) || ctrlEnter(gtx, ed)) && body != "" {
		act.edit = &commentEdit{target: t, body: body}
	}
	box := writeBox{editor: ed, action: i18n.T("pulls.reviewThread.save"), send: save, cancel: clickableOf(s.cancelClicks, key), busy: v.busyNow() == "edit:"+key}
	if box.busy {
		box.action = i18n.T("pulls.reviewThread.saving")
	}
	if t.kind == reviewSummary {
		box.note = i18n.T("pulls.reviewThread.verdictStays")
	}
	return box.layout(gtx, th)
}

// editComment sends an edit to the address its kind lives at; the re-read
// comes back as PRChangedEvent.
func (u *window) editComment(path string, number int, e commentEdit) {
	v := &u.pulls.view
	key := e.target.key()
	u.prWrite("edit:"+key, func(err error) string {
		return i18n.T("pulls.reviewThread.editFailed", i18n.Args{"error": backend.ErrorText(err)})
	}, func() error {
		var err error
		switch e.target.kind {
		case threadComment:
			err = u.client.For(path).EditReviewComment(u.ctx, path, number, e.target.id, e.body)
		case prComment:
			err = u.client.For(path).EditPullRequestComment(u.ctx, path, number, e.target.id, e.body)
		case reviewSummary:
			err = u.client.For(path).EditReviewBody(u.ctx, path, number, e.target.id, e.body)
		}
		if err != nil {
			return err
		}
		v.onFrame(func() { v.talk.editing[key] = false })
		return nil
	})
}

// deleteComment removes a thread comment or a pull request comment; a review
// has no delete.
func (u *window) deleteComment(path string, number int, t commentTarget) {
	u.prWrite("delete:"+t.key(), func(err error) string {
		return i18n.T("pulls.reviewThread.deleteFailed", i18n.Args{"error": backend.ErrorText(err)})
	}, func() error {
		if t.kind == prComment {
			return u.client.For(path).DeletePullRequestComment(u.ctx, path, number, t.id)
		}
		return u.client.For(path).DeleteReviewComment(u.ctx, path, number, t.id)
	})
}

// layoutDeleteCommentDialog is the delete confirmation, laid out by the window
// ahead of its content so it takes Escape first.
func (u *window) layoutDeleteCommentDialog(gtx C, th *ui.Theme) {
	p := u.pulls
	s := &p.view.talk
	if s.deleting == nil && !s.deleteDialog.Animating(gtx) {
		return
	}
	if s.deleting != nil {
		s.deleteShown = *s.deleting
	}
	t := s.deleteShown
	switch {
	case s.deleteYes.Clicked(gtx) && s.deleting != nil && p.selected != 0:
		s.deleting = nil
		go u.deleteComment(p.project.Path, p.selected, t)
	case s.deleteNo.Clicked(gtx):
		s.deleting = nil
	}
	description := i18n.T("pulls.reviewThread.deleteGone")
	if t.lastInThread {
		description = i18n.T("pulls.reviewThread.deleteLast")
	}
	pop := th.On(th.Popover)
	d := th.Dialog(&s.deleteDialog, s.deleting != nil, i18n.T("pulls.reviewThread.deleteTitle"), description)
	confirm := pop.Button(&s.deleteYes, i18n.T("pulls.reviewThread.delete"))
	confirm.Variant = ui.VariantDestructive
	back := pop.Button(&s.deleteNo, i18n.T("common.action.cancel"))
	back.Variant = ui.VariantOutline
	d.Actions = []layout.Widget{back.Layout, confirm.Layout}
	d.Root = &u.root
	if d.Layout(gtx) {
		s.deleting = nil
	}
}
