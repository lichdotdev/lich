package main

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// notification is a row of the bell's queue: a session's, its ID the
// session, or a post's that left a bot waiting on the person.
type notification struct {
	pendingStatus
	// sessionLabel names the row: the session, or a bot and its channel.
	projectID, projectName, sessionLabel string
	// host is the name of the server the session runs on, "" for a local one.
	host string
	// ask is what waits, "" when nobody said; look is the bot's face, "" for
	// a session that is no bot.
	ask, look string
	// line is a post's first line as it reads, for the row's second line.
	line string
	// channelID is the channel a click opens, at message post or with seat's
	// request over the composer; "" opens the session.
	channelID, seat string
	post            int64
}

// under is the row's second line: the project, then the first line of what it
// asks, which the tooltip has whole.
func (n notification) under() string {
	line := n.line
	if line == "" {
		line, _, _ = strings.Cut(n.ask, "\n")
	}
	if line == "" {
		return n.projectName
	}
	return n.projectName + " · " + line
}

// bellPost prefixes the ID of a post's row, which no session's starts with.
const bellPost = "post\x00"

// notifications is the bell's queue, what waits first: the sessions waiting
// or holding an unread finished turn and the posts waiting on the person. Left
// out are the session in focus and what waits in the channel on screen, which
// show it already, and a channel seat's finished turn, which the channel's
// unread count says.
func (m *model) notifications() []notification {
	m.mu.Lock()
	defer m.mu.Unlock()
	focused := ""
	if m.shownProject() != nil {
		focused = m.active
	}
	onScreen := ""
	if m.servicesOn && m.channelsOn {
		onScreen = m.channel
	}
	var out []notification
	// at is where each row's session stands in the order statuses first came.
	at := map[string]int{}
	for i, id := range m.status.order {
		at[id] = i
	}
	rank := map[string]int{}
	place := func(n notification, session string) {
		i, ok := at[session]
		if !ok {
			i = len(at)
		}
		rank[n.ID] = i
		out = append(out, n)
	}
	for _, item := range m.status.pending() {
		p, i := m.sessionAt(item.ID)
		if p == nil || item.ID == focused {
			continue
		}
		n := m.bellRow(*p, item)
		n.sessionLabel = p.Sessions[i].Label
		if c, member, ok := m.channels.seatOf(item.ID); ok {
			if item.Status != statusWaiting || c.ID == onScreen {
				continue
			}
			n.sessionLabel = i18n.T("tabs.notificationsButton.inChannel", i18n.Args{"name": member.Label, "channel": c.Name})
			n.look = m.lookOf(member.SessionID)
			if p.Sessions[i].View == api.ViewChat {
				n.channelID, n.seat = c.ID, item.ID
			}
		} else if r, ok := m.bots.ofRoutineSeat(item.ID); ok {
			n.look = m.lookOf(r.SessionID)
		} else {
			n.look = m.lookOf(item.ID)
		}
		if item.Status == statusWaiting {
			n.ask = m.status.reason(item.ID)
		}
		place(n, item.ID)
	}
	for _, c := range m.channels.all() {
		i := slices.IndexFunc(m.projects, func(p backend.Project) bool { return p.ID == c.ProjectID })
		if i < 0 || c.ID == onScreen {
			continue
		}
		for _, member := range c.Members {
			// A seat blocked on a request has its row already.
			if !member.WaitingOnPerson || m.status.status(member.Seat) == statusWaiting {
				continue
			}
			id := bellPost + c.ID + "/" + member.SessionID + "/" + strconv.FormatInt(member.WaitPost, 10)
			if m.bellDismissed[id] {
				continue
			}
			n := m.bellRow(m.projects[i], pendingStatus{ID: id, Status: statusWaiting})
			n.sessionLabel = i18n.T("tabs.notificationsButton.inChannel", i18n.Args{"name": member.Label, "channel": c.Name})
			n.ask, n.look = markdownMarks.Replace(member.WaitText), m.lookOf(member.SessionID)
			n.line = m.channels.askedLine(member.WaitText)
			n.channelID, n.post = c.ID, member.WaitPost
			place(n, member.Seat)
		}
	}
	slices.SortStableFunc(out, func(a, b notification) int {
		return cmp.Or(
			cmp.Compare(boolRank(a.Status != statusWaiting), boolRank(b.Status != statusWaiting)),
			cmp.Compare(rank[a.ID], rank[b.ID]))
	})
	return out
}

// bellRow is item's row in project p, named by nothing yet.
func (m *model) bellRow(p backend.Project, item pendingStatus) notification {
	n := notification{pendingStatus: item, projectID: p.ID, projectName: p.Name}
	if server := backend.ServerOf(p.ID); server != "" {
		n.host = m.serverName(server)
	}
	return n
}

// lookOf is the face of session id's bot, "" for a session that is none.
func (m *model) lookOf(id string) string {
	bot, _ := m.bots.of(id)
	return bot.Look
}

// dismiss takes a row out of the bell's queue; dismissing a finished turn
// reads it. A post's row stays gone until another post declares a wait.
func (m *model) dismiss(ctx context.Context, id string) {
	m.mu.Lock()
	read := false
	if strings.HasPrefix(id, bellPost) {
		if m.bellDismissed == nil {
			m.bellDismissed = map[string]bool{}
		}
		m.bellDismissed[id] = true
	} else {
		read = m.status.dismiss(id)
	}
	m.mu.Unlock()
	if read {
		m.markRead(ctx, id)
	}
}

// openNotification routes a queue row: to its channel, at the post or with the
// seat's request over the composer, or to its session.
func (u *window) openNotification(n notification) {
	if n.channelID == "" {
		u.openSession(n.projectID, n.ID)
		return
	}
	if !u.model.setActiveProject(n.projectID) {
		return
	}
	u.saveScreen(n.projectID)
	if n.seat != "" {
		if u.channels.ask.shown == nil {
			u.channels.ask.shown = map[string]string{}
		}
		u.channels.ask.shown[n.channelID] = n.seat
	}
	u.openChannel(n.channelID)
	if n.post != 0 {
		u.quotedClick(n.channelID, n.post)
	}
}
