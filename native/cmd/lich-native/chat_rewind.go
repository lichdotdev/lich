package main

import (
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Edit from here takes the conversation back to before one of the person's
// messages and hands its text to the composer, unsent. A strip under the
// message says what leaves and asks first.

// chatRewind is Edit from here on message item, kept while its strip, or the
// line saying the agent refused, is under it.
type chatRewind struct {
	item            backend.ChatItem
	cancel, confirm ui.Clickable
	confirmTip      ui.Tooltip
	files           ui.Bool
	// preview is what the files would go back to, nil while it is counted;
	// stale is that a turn ran since, so it is counted again.
	preview *api.ChatRewindPreview
	counted chan *api.ChatRewindPreview
	stale   bool
	// offered is that a count checked the files' box once: from then on it is
	// as the person left it.
	offered bool
	// filesStay is that the rewind was asked for before the files changed
	// since were counted, which leaves them alone.
	filesStay bool
	// done is where the rewind asked for answers, nil until it is.
	done chan rewindEnd
	// unanswered is that the rewind was asked for and no answer came: the
	// message may be out of the conversation, and is nowhere but here then.
	unanswered bool
	// refused is what the line says in the strip's place once the agent
	// refused, "" while the strip asks.
	refused string
	// reveal asks for the strip, just opened, to be scrolled into view once
	// it is drawn: the frame that opens it is laid out without it.
	reveal, drawn bool
}

// rewindEnd is how a rewind went: got when err is nil.
type rewindEnd struct {
	got api.ChatRewound
	err error
}

func (r *chatRewind) busy() bool { return r.done != nil }

// asks is whether the strip is up, asking or waiting for its answer.
func (r *chatRewind) asks() bool { return r != nil && r.refused == "" }

// rewinds reports whether session, of provider kind, can go back to an earlier
// message: its backend lists the kind.
func (s *chatStore) rewinds(session, kind string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.rewindKinds[backend.ServerOf(session)], kind)
}

// rewindBlocked is why session sv cannot go back now, "" when it can.
func (u *window) rewindBlocked(sv sessionView) string {
	switch {
	case chatWorking(sv, u.model.chat.isRunning(sv.ID)):
		return i18n.T("chat.rewind.working")
	case sv.background:
		return i18n.T("chat.rewind.background")
	}
	return ""
}

// rewindEntry is Edit from here in message it's menu, under a separator; none
// where the provider cannot go back.
func (u *window) rewindEntry(p *chatPane, sv sessionView, it backend.ChatItem) []ui.MenuEntry {
	if !u.model.chat.rewinds(sv.ID, sv.Kind) {
		return nil
	}
	why := u.rewindBlocked(sv)
	return []ui.MenuEntry{
		{Kind: ui.MenuSeparator},
		{Label: i18n.T("chat.rewind.edit"), Shortcut: why, Disabled: why != "", OnClick: func() { u.openRewind(p, sv.ID, it) }},
	}
}

// openRewind puts the strip under message it and counts the files, unless
// another rewind is on its way.
func (u *window) openRewind(p *chatPane, id string, it backend.ChatItem) {
	if p.rewind != nil && p.rewind.busy() {
		return
	}
	p.rewind = &chatRewind{item: it, reveal: true}
	u.countRewind(p.rewind, id)
	u.model.invalidate()
}

// countRewind asks what the files changed since r's message would go back to.
func (u *window) countRewind(r *chatRewind, id string) {
	counted := make(chan *api.ChatRewindPreview, 1)
	r.preview, r.counted, r.stale = nil, counted, false
	go func() {
		got, err := u.client.For(id).ChatRewindFiles(u.ctx, id, r.item.Turn)
		if err != nil {
			log.Printf("chat rewind files of %s: %v", id, err)
		}
		counted <- &got
		u.model.invalidate()
	}()
}

// shutRewind takes the strip, or the refusal, away and reports whether there
// was one to take: not one whose rewind is on its way.
func (p *chatPane) shutRewind() bool {
	if p.rewind == nil || p.rewind.busy() {
		return false
	}
	p.rewind = nil
	return true
}

// rewindActs runs the strip before it is drawn: its clicks, the count and the
// rewind landing.
func (u *window) rewindActs(gtx C, p *chatPane, sv sessionView) {
	r := p.rewind
	if r == nil {
		return
	}
	if r.busy() {
		select {
		case end := <-r.done:
			p.rewind = nil
			u.endRewind(gtx.Now, p, sv, r, end)
		default:
		}
		return
	}
	i := rewindAt(u.model.chat.of(sv.ID), r.item)
	blocked := u.rewindBlocked(sv) != ""
	// Another window went back past it, or the chat is on another
	// conversation.
	if i < 0 || r.refused != "" && blocked {
		p.rewind = nil
		if i < 0 && r.unanswered {
			p.restore(rewoundMessage(r.item.Text, r.item.Files))
			p.undo.Reset()
		}
		return
	}
	if r.refused != "" {
		return
	}
	if r.reveal && p.list.ScrollToEnd {
		// The strip opens under the message, which stays where it was pressed
		// though the list was at its end.
		p.list.Position.BeforeEnd = true
	}
	select {
	case r.preview = <-r.counted:
		if r.preview.Restorable && !r.offered {
			r.files.Value, r.offered = true, true
		}
	default:
	}
	if blocked {
		r.stale = true
	} else if r.stale {
		u.countRewind(r, sv.ID)
	}
	switch {
	case r.cancel.Clicked(gtx):
		p.rewind = nil
	case r.confirm.Clicked(gtx) && !blocked:
		u.confirmRewind(r, sv.ID)
	}
}

// rewindAt is where message it is in items, -1 once it is not: a conversation
// read again numbers its messages anew, so the id alone may name another.
func rewindAt(items []backend.ChatItem, it backend.ChatItem) int {
	return slices.IndexFunc(items, func(o backend.ChatItem) bool { return o.ID == it.ID && o.Text == it.Text })
}

// confirmRewind asks for the rewind, with the files only once they were
// counted and their box is checked.
func (u *window) confirmRewind(r *chatRewind, id string) {
	done := make(chan rewindEnd, 1)
	r.done = done
	r.filesStay = r.preview == nil && filesChangedFrom(u.model.chat.of(id), r.item.Turn)
	files := r.preview != nil && r.preview.Restorable && r.files.Value
	client := u.client.For(id)
	go func() {
		var end rewindEnd
		end.got, end.err = client.ChatRewind(u.ctx, id, r.item.Turn, files)
		if end.err != nil {
			log.Printf("chat rewind of %s: %v", id, end.err)
			if !rewindRefused(end.err) {
				// It may have gone back all the same: the conversation tells.
				if items, err := client.ChatHistory(u.ctx, id); err != nil {
					log.Printf("chat history of %s: %v", id, err)
				} else {
					u.model.chat.history(id, items)
				}
			}
		}
		done <- end
		u.model.invalidate()
	}()
}

// rewindRefused is whether err is the backend's own answer, which it gives
// only when nothing changed, rather than an answer that never came.
func rewindRefused(err error) bool {
	_, ok := errors.AsType[*backend.RemoteError](err)
	return ok
}

// endRewind lands a rewind: the message goes to the composer ahead of what is
// written there, and what failed is said in the conversation. Cut part way,
// the message is still in the conversation, which the backend has the window
// read again.
func (u *window) endRewind(now time.Time, p *chatPane, sv sessionView, r *chatRewind, end rewindEnd) {
	switch {
	case end.err != nil && rewindRefused(end.err):
		r.done, r.refused = nil, i18n.T("chat.rewind.refused", i18n.Args{"reason": raiseFirst(strings.TrimRight(backend.ErrorText(end.err), ". \n"))})
		p.rewind = r
		return
	case end.err != nil:
		r.done, r.unanswered = nil, true
		p.rewind = r
		u.chatFailed(end.err)
		return
	case end.got.Partial == "":
		u.model.chat.rewound(sv.ID, r.item)
		p.list.Position.BeforeEnd = false
		p.restore(rewoundMessage(end.got.Text, end.got.Files))
		p.undo.Reset()
	}
	u.model.chat.noteRewind(sv.ID, rewindNote(r, end.got, i18n.Args{"provider": u.providerName(sv), "time": rewindTime(r.item, now)}))
}

// rewindNote is what the conversation says of a rewind that did not go as
// asked, "" for one that did. args name the provider and the message.
func rewindNote(r *chatRewind, got api.ChatRewound, args i18n.Args) string {
	var lines []string
	stay := r.filesStay
	switch {
	case got.Partial != "":
		lines = append(lines, i18n.T("chat.rewind.partial", args))
		stay = stay || r.files.Value
	case got.NotStarted != "":
		lines = append(lines, i18n.T("chat.rewind.notStarted", args))
		stay = stay || got.Failed != ""
	case got.Failed != "":
		lines = append(lines, i18n.T("chat.rewind.filesFailed", args))
	}
	if stay {
		lines = append(lines, i18n.T("chat.rewind.filesStay"))
	}
	return strings.Join(lines, "\n")
}

func rewoundMessage(text string, files []string) chatMessage {
	m := chatMessage{text: text}
	for _, path := range files {
		m.files = append(m.files, backend.Attachment{Path: path})
	}
	return m
}

// rewindTime names message it by its time, or by its words where nobody
// reported one.
func rewindTime(it backend.ChatItem, now time.Time) string {
	if it.At <= 0 {
		return "“" + chatShort(cleanLine(it.Text)) + "”"
	}
	return datedClock(time.UnixMilli(it.At).In(now.Location()), now)
}

// rewound takes message it and all after it out of session id's conversation,
// ahead of the history the backend has the window read again: one already read
// no longer holds it.
func (s *chatStore) rewound(id string, it backend.ChatItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := rewindAt(s.items[id], it)
	if i < 0 {
		return
	}
	s.items[id] = slices.Clone(s.items[id][:i])
	delete(s.lent, id)
	delete(s.suggestion, id)
	for turn := range s.ends[id] {
		if turn >= it.Turn {
			delete(s.ends[id], turn)
		}
	}
}

// chatRewindNoteID names the row of a rewind's note.
const chatRewindNoteID = "rewind-note"

// noteRewind puts note last in session id's conversation, "" taking the one
// before it away.
func (s *chatStore) noteRewind(id, note string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rewindNotes == nil {
		s.rewindNotes = map[string]string{}
	}
	s.rewindNotes[id] = note
	s.putRewindNote(id)
}

// putRewindNote draws session id's note after what its conversation holds.
// s.mu is held.
func (s *chatStore) putRewindNote(id string) {
	list := slices.DeleteFunc(slices.Clone(s.items[id]), func(it backend.ChatItem) bool { return it.ID == chatRewindNoteID })
	if note := s.rewindNotes[id]; note != "" {
		// Of no turn: in the last one it would stand over the files that turn
		// changed.
		list = append(list, backend.ChatItem{ID: chatRewindNoteID, Kind: api.ItemNotice, Text: note})
	}
	if s.items == nil {
		s.items = map[string][]backend.ChatItem{}
	}
	s.items[id] = list
	delete(s.lent, id)
}
