package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// Channels returns every channel of an open project, with its members and
// what the person and each member have not read.
func (s *Service) Channels() ([]api.Channel, error) {
	rows, err := s.db.Query(
		`SELECT c.id, c.project_id, c.name, c.topic,
		        (SELECT COUNT(*) FROM channel_messages m WHERE m.channel_id = c.id AND m.id > c.person_read AND m.author != '' AND m.kind NOT IN ('worked', 'joined', 'left')),
		        c.person_read,
		        COALESCE((SELECT MAX(at) FROM channel_messages m WHERE m.channel_id = c.id), c.created_at),
		        COALESCE(last.text, ''), COALESCE(last.files, ''),
		        CASE WHEN COALESCE(last.author, '') = '' THEN '' ELSE last.author_label END
		   FROM channels c JOIN projects p ON p.id = c.project_id
		   LEFT JOIN channel_messages last ON last.id =
		        (SELECT MAX(id) FROM channel_messages m WHERE m.channel_id = c.id AND m.kind IN ('post', 'handoff'))
		  WHERE p.is_open = 1 ORDER BY c.name`)
	if err != nil {
		return nil, fmt.Errorf("query channels: %w", err)
	}
	var out []api.Channel
	for rows.Next() {
		var c api.Channel
		var text, files string
		var author sql.NullString
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Name, &c.Topic, &c.Unread, &c.PersonRead, &c.LastAt, &text, &files, &author); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan channel: %w", err)
		}
		c.LastText, c.LastAuthor = lastLine(text, files), author.String
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Members are read after the channels are drained: the store holds one
	// connection, and a query inside the loop would wait on the loop's own.
	for i := range out {
		if out[i].Members, err = s.channelMembers(out[i].ID); err != nil {
			return nil, err
		}
		if len(out[i].Members) > 0 {
			out[i].First = out[i].Members[0].SessionID
		}
	}
	return out, nil
}

// previewRunes is where the text of a channel's short previews, a row's last
// message and a reply's quote, is cut. The window renders it as markdown and
// cuts again to fit, so this has to fall far past what two lines of its widest
// column show, a long link's address included, so a mark the cut leaves open
// stays out of sight. Agents read the quote too, which keeps it short.
const previewRunes = 1000

// QuoteAnswered is text without the passages it quotes and the rules between
// its parts when it opens with a quote, or those passages when it says nothing
// of them.
func QuoteAnswered(text string) string {
	if !strings.HasPrefix(strings.TrimSpace(text), ">") {
		return text
	}
	var said, quoted []string
	for line := range strings.SplitSeq(text, "\n") {
		switch line = strings.TrimSpace(line); {
		case strings.HasPrefix(line, ">"):
			quoted = append(quoted, strings.TrimLeft(line, "> "))
		case line != "" && line != "---":
			said = append(said, line)
		}
	}
	if len(said) == 0 {
		said = quoted
	}
	return strings.Join(said, "\n")
}

// lastLine is a message as the sidebar's one short line reads it, files its column.
func lastLine(text, files string) string {
	return preview(text, filesIn(files))
}

// QuoteText is a message as a reply quotes it.
func QuoteText(text string, paths []string) string {
	return preview(text, paths)
}

// filesIn is the paths in a files column, none for a row that has none.
func filesIn(column string) []string {
	var paths []string
	if err := json.Unmarshal([]byte(column), &paths); err != nil {
		return nil
	}
	return paths
}

// preview is the markdown of a message's start: its text with the lines apart,
// else its first file's name, as code so no part of it reads as a mark.
func preview(text string, paths []string) string {
	said := strings.TrimSpace(QuoteAnswered(text))
	if said == "" && len(paths) > 0 {
		said = "`" + filepath.Base(paths[0]) + "`"
	}
	if runes := []rune(said); len(runes) > previewRunes {
		return string(runes[:previewRunes])
	}
	return said
}

func (s *Service) channelMembers(channelID string) ([]api.ChannelMember, error) {
	rows, err := s.db.Query(
		`SELECT cm.session_id, COALESCE(s.label, ''), cm.seat,
		        (SELECT COUNT(*) FROM channel_messages m WHERE m.channel_id = cm.channel_id AND m.id > cm.read_id AND m.author != cm.session_id AND m.kind != 'worked')
		   FROM channel_members cm LEFT JOIN sessions s ON s.id = cm.session_id
		  WHERE cm.channel_id = ? ORDER BY cm.position`, channelID)
	if err != nil {
		return nil, fmt.Errorf("query channel members: %w", err)
	}
	defer rows.Close()
	var out []api.ChannelMember
	for rows.Next() {
		var m api.ChannelMember
		if err := rows.Scan(&m.SessionID, &m.Label, &m.Seat, &m.Unread); err != nil {
			return nil, fmt.Errorf("scan channel member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MemberChange is what a write did to who is in a channel: Lines are the ones
// it wrote in the threads, in order, and Seats the ones its leavers held, read
// as they leave so none opened meanwhile is missed.
type MemberChange struct {
	Seats []string
	Lines []api.ChannelMessage
}

var (
	ErrNoMembers    = errors.New("a channel needs at least one member")
	ErrFirstOutside = errors.New("the first to answer has to be a member of the channel")
)

// SaveChannel writes a channel and sets its members to exactly members, in
// that order, keeping what a member that stays has read. First is not stored:
// it is the first member. A new channel's first members are no news, so it
// starts with an empty thread.
func (s *Service) SaveChannel(c api.SaveChannelOptions) (MemberChange, error) {
	var change MemberChange
	err := s.tx(func(tx *sql.Tx) error {
		var existed bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM channels WHERE id = ?)`, c.ID).Scan(&existed); err != nil {
			return fmt.Errorf("read channel %q: %w", c.Name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO channels (id, project_id, name, topic, created_at) VALUES (?, ?, ?, ?, unixepoch())
			 ON CONFLICT (id) DO UPDATE SET name = excluded.name, topic = excluded.topic`,
			c.ID, c.ProjectID, c.Name, c.Topic); err != nil {
			return fmt.Errorf("save channel %q: %w", c.Name, err)
		}
		return change.setMembers(tx, c.ID, c.Members, existed)
	})
	if err != nil {
		return MemberChange{}, err
	}
	return change, nil
}

// setMembers sets channelID's members to exactly members, in that order.
// Joining is noted only in a channel that existed.
func (c *MemberChange) setMembers(tx *sql.Tx, channelID string, members []string, existed bool) error {
	list := jsonList(members)
	if err := c.drop(tx, `channel_id = ? AND session_id NOT IN (SELECT value FROM json_each(?))`, channelID, list); err != nil {
		return err
	}
	if existed {
		if err := c.join(tx, channelID, list); err != nil {
			return err
		}
	}
	for i, id := range members {
		// A new member starts at the end of the thread: what was said before
		// it joined is there to read, not news to be woken for.
		if _, err := tx.Exec(
			`INSERT INTO channel_members (channel_id, session_id, read_id, position)
			 VALUES (?, ?, COALESCE((SELECT MAX(id) FROM channel_messages WHERE channel_id = ?), 0), ?)
			 ON CONFLICT DO UPDATE SET position = excluded.position`, channelID, id, channelID, i); err != nil {
			return fmt.Errorf("add channel member: %w", err)
		}
	}
	return nil
}

// ChannelEdit is what a change to channel ID names; the rest stays as it is
// when the write happens. Remove wins over Add, and First, when set, goes to
// the front.
type ChannelEdit struct {
	ID          string
	Name, Topic *string
	First       string
	Add, Remove []string
}

// EditChannel applies e to the channel as the store holds it, in one
// transaction, so two edits at once both hold.
func (s *Service) EditChannel(e ChannelEdit) (MemberChange, error) {
	var change MemberChange
	err := s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE channels SET name = COALESCE(?, name), topic = COALESCE(?, topic) WHERE id = ?`, e.Name, e.Topic, e.ID)
		if err != nil {
			return fmt.Errorf("edit channel: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, fmt.Errorf("no channel %q", e.ID))
		}
		// A channel every member left is still renamed and given a topic.
		if len(e.Add)+len(e.Remove) == 0 && e.First == "" {
			return nil
		}
		members, err := editedMembers(tx, e)
		if err != nil {
			return err
		}
		return change.setMembers(tx, e.ID, members, true)
	})
	if err != nil {
		return MemberChange{}, err
	}
	return change, nil
}

// editedMembers is the channel's members with e applied, in answer order.
func editedMembers(tx *sql.Tx, e ChannelEdit) ([]string, error) {
	var raw string
	if err := tx.QueryRow(`SELECT json_group_array(session_id) FROM
		(SELECT session_id FROM channel_members WHERE channel_id = ? ORDER BY position)`, e.ID).Scan(&raw); err != nil {
		return nil, fmt.Errorf("read channel members: %w", err)
	}
	var members []string
	if err := json.Unmarshal([]byte(raw), &members); err != nil {
		return nil, fmt.Errorf("read channel members: %w", err)
	}
	for _, id := range e.Add {
		if !slices.Contains(members, id) {
			members = append(members, id)
		}
	}
	members = slices.DeleteFunc(members, func(id string) bool { return slices.Contains(e.Remove, id) })
	if len(members) == 0 {
		return nil, ErrNoMembers
	}
	if e.First == "" {
		return members, nil
	}
	i := slices.Index(members, e.First)
	if i < 0 {
		return nil, ErrFirstOutside
	}
	return slices.Insert(slices.Delete(members, i, i+1), 0, e.First), nil
}

// drop takes out the members where matches, each with a line in its channel.
// One whose session is deleted is named as its last message there was.
func (c *MemberChange) drop(tx *sql.Tx, where string, args ...any) error {
	err := c.note(tx, api.MessageLeft, `SELECT channel_id, session_id, seat, COALESCE(
		(SELECT label FROM sessions WHERE id = session_id),
		(SELECT author_label FROM channel_messages m WHERE m.channel_id = channel_members.channel_id AND m.author = session_id ORDER BY m.id DESC LIMIT 1), '')
		FROM channel_members WHERE `+where+` ORDER BY channel_id, position`, args...)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM channel_members WHERE `+where, args...); err != nil {
		return fmt.Errorf("drop channel members: %w", err)
	}
	return nil
}

// join notes the ones of members, a JSON list, that channelID does not have yet.
func (c *MemberChange) join(tx *sql.Tx, channelID, members string) error {
	return c.note(tx, api.MessageJoined, `SELECT ?, s.id, '', s.label FROM json_each(?) j JOIN sessions s ON s.id = j.value
		WHERE s.id NOT IN (SELECT session_id FROM channel_members WHERE channel_id = ?) ORDER BY j.key`, channelID, members, channelID)
}

// note writes a line of kind for each member query answers with, as its
// channel, session, seat and label. One nothing names any more gets none.
func (c *MemberChange) note(tx *sql.Tx, kind, query string, args ...any) error {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return fmt.Errorf("query channel members: %w", err)
	}
	defer rows.Close()
	var lines []api.ChannelMessage
	for rows.Next() {
		m := api.ChannelMessage{At: now().Unix(), Kind: kind}
		var seat string
		if err := rows.Scan(&m.ChannelID, &m.Author, &seat, &m.AuthorLabel); err != nil {
			return fmt.Errorf("scan channel member: %w", err)
		}
		if seat != "" {
			c.Seats = append(c.Seats, seat)
		}
		if m.AuthorLabel != "" {
			lines = append(lines, m)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, m := range lines {
		if m.ID, err = insertMessage(tx, m); err != nil {
			return err
		}
		c.Lines = append(c.Lines, m)
	}
	return nil
}

// ReorderChannel sets the order of channelID's members, members naming each
// once, and nothing else of the channel.
func (s *Service) ReorderChannel(channelID string, members []string) error {
	return s.tx(func(tx *sql.Tx) error {
		for i, id := range members {
			if _, err := tx.Exec(`UPDATE channel_members SET position = ? WHERE channel_id = ? AND session_id = ?`, i, channelID, id); err != nil {
				return fmt.Errorf("reorder channel member: %w", err)
			}
		}
		return nil
	})
}

// SetSeat records the session member talks in channelID from. It fails for a
// session that is no member: its seat would belong to nobody.
func (s *Service) SetSeat(channelID, member, seat string) error {
	res, err := s.db.Exec(`UPDATE channel_members SET seat = ? WHERE channel_id = ? AND session_id = ?`, seat, channelID, member)
	if err != nil {
		return fmt.Errorf("set channel seat: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, fmt.Errorf("session %q is no member of channel %q", member, channelID))
	}
	return nil
}

// LeaveChannels takes member out of every channel.
func (s *Service) LeaveChannels(member string) (MemberChange, error) {
	var change MemberChange
	if err := s.tx(func(tx *sql.Tx) error { return change.drop(tx, `session_id = ?`, member) }); err != nil {
		return MemberChange{}, err
	}
	return change, nil
}

// SeatOf is the channel and member seat talks for, false for a session that
// is no channel's seat.
func (s *Service) SeatOf(seat string) (channelID, member string, ok bool, err error) {
	if seat == "" {
		return "", "", false, nil
	}
	err = s.db.QueryRow(`SELECT channel_id, session_id FROM channel_members WHERE seat = ?`, seat).Scan(&channelID, &member)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("read channel seat: %w", err)
	}
	return channelID, member, true, nil
}

// Seats are the seats member holds in every channel.
func (s *Service) Seats(member string) ([]string, error) {
	rows, err := s.db.Query(`SELECT seat FROM channel_members WHERE session_id = ? AND seat != ''`, member)
	if err != nil {
		return nil, fmt.Errorf("query channel seats: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var seat string
		if err := rows.Scan(&seat); err != nil {
			return nil, err
		}
		out = append(out, seat)
	}
	return out, rows.Err()
}

// ChannelExists is whether channel id is still there, which keeps a cleanup
// off its files. A failed read answers true, since deleting on a guess loses
// them.
func (s *Service) ChannelExists(id string) bool {
	var held bool
	if err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM channels WHERE id = ?)`, id).Scan(&held); err != nil {
		slog.Warn("channel exists", "channel", id, "err", err)
		return true
	}
	return held
}

// DeleteChannel removes a channel and its thread.
func (s *Service) DeleteChannel(id string) error {
	if _, err := s.db.Exec(`DELETE FROM channels WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete channel: %w", err)
	}
	return nil
}

// AddMessage appends m to its channel and returns its id. The person writes
// from the open channel, so their line marks it read; an agent can post
// without having read, and its unread count leaves its own lines out.
func (s *Service) AddMessage(m api.ChannelMessage) (int64, error) {
	var id int64
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		if id, err = insertMessage(tx, m); err != nil || m.Author != "" {
			return err
		}
		_, err = tx.Exec(`UPDATE channels SET person_read = ? WHERE id = ?`, id, m.ChannelID)
		return err
	})
	return id, err
}

func insertMessage(tx *sql.Tx, m api.ChannelMessage) (int64, error) {
	var replyTo int64
	if m.ReplyTo != nil {
		replyTo = m.ReplyTo.ID
	}
	res, err := tx.Exec(
		`INSERT INTO channel_messages (channel_id, author, author_label, at, kind, text, recipient, seconds, files, reply_to)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, m.ChannelID, m.Author, m.AuthorLabel, m.At, m.Kind, m.Text, m.To, m.Seconds, jsonList(m.Files), replyTo)
	if err != nil {
		return 0, fmt.Errorf("add channel message: %w", err)
	}
	return res.LastInsertId()
}

// selectMessages reads each line with the one it answers, q.
const selectMessages = `SELECT m.id, m.channel_id, m.author, m.author_label, m.at, m.kind, m.text, m.recipient, m.seconds, m.files,
	q.id, q.author, q.author_label, q.text, q.files
	FROM channel_messages m LEFT JOIN channel_messages q ON q.id = m.reply_to AND q.channel_id = m.channel_id`

func (s *Service) queryMessages(query string, args ...any) ([]api.ChannelMessage, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query channel messages: %w", err)
	}
	defer rows.Close()
	var out []api.ChannelMessage
	for rows.Next() {
		var m api.ChannelMessage
		var files string
		var quoted sql.NullInt64
		var author, label, text, quotedFiles sql.NullString
		if err := rows.Scan(&m.ID, &m.ChannelID, &m.Author, &m.AuthorLabel, &m.At, &m.Kind, &m.Text, &m.To, &m.Seconds, &files,
			&quoted, &author, &label, &text, &quotedFiles); err != nil {
			return nil, fmt.Errorf("scan channel message: %w", err)
		}
		if err := json.Unmarshal([]byte(files), &m.Files); err != nil {
			return nil, fmt.Errorf("read a channel message's files: %w", err)
		}
		if len(m.Files) == 0 {
			m.Files = nil
		}
		if quoted.Valid {
			m.ReplyTo = &api.ChannelQuote{ID: quoted.Int64, Author: author.String, AuthorLabel: label.String,
				Text: QuoteText(text.String, filesIn(quotedFiles.String))}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Messages is a page of a channel, oldest first: the limit messages before
// id before, or the newest when before is 0.
func (s *Service) Messages(channelID string, before int64, limit int) ([]api.ChannelMessage, error) {
	if before == 0 {
		before = 1<<63 - 1
	}
	out, err := s.queryMessages(selectMessages+`
		WHERE m.channel_id = ? AND m.id < ? ORDER BY m.id DESC LIMIT ?`, channelID, before, limit)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if err != nil {
		return nil, err
	}
	return out, s.addChanges(out)
}

// TakeUnread returns what a member has not read, at most limit of the oldest,
// and marks the thread read up to the last of them: the next take goes on
// from there.
func (s *Service) TakeUnread(channelID, sessionID string, limit int) ([]api.ChannelMessage, error) {
	out, err := s.queryMessages(selectMessages+`
		WHERE m.channel_id = ? AND m.kind != 'worked' AND m.id > (SELECT read_id FROM channel_members WHERE channel_id = ? AND session_id = ?)
		ORDER BY m.id LIMIT ?`, channelID, channelID, sessionID, limit)
	if err != nil || len(out) == 0 {
		return out, err
	}
	return out, s.MarkRead(channelID, sessionID, out[len(out)-1].ID)
}

// Unread is the newest limit messages a member has not read, oldest first,
// leaving them unread. Its own are not among them: lich posts a member's final
// message for it without marking the thread read, which would skip what
// others posted before.
func (s *Service) Unread(channelID, sessionID string, limit int) ([]api.ChannelMessage, error) {
	out, err := s.queryMessages(selectMessages+`
		WHERE m.channel_id = ? AND m.kind != 'worked' AND m.author != ? AND m.id > (SELECT read_id FROM channel_members WHERE channel_id = ? AND session_id = ?)
		ORDER BY m.id DESC LIMIT ?`, channelID, sessionID, channelID, sessionID, limit)
	slices.Reverse(out)
	return out, err
}

// CountUnread is how many messages a member has not read, its own left out as
// Unread leaves them.
func (s *Service) CountUnread(channelID, sessionID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM channel_messages
		WHERE channel_id = ? AND kind != 'worked' AND author != ? AND id > (SELECT read_id FROM channel_members WHERE channel_id = ? AND session_id = ?)`,
		channelID, sessionID, channelID, sessionID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count channel unread: %w", err)
	}
	return n, nil
}

// MarkRead marks a member's thread read up to message upTo, never back.
func (s *Service) MarkRead(channelID, sessionID string, upTo int64) error {
	_, err := s.db.Exec(`UPDATE channel_members SET read_id = MAX(read_id, ?) WHERE channel_id = ? AND session_id = ?`,
		upTo, channelID, sessionID)
	if err != nil {
		return fmt.Errorf("mark channel read: %w", err)
	}
	return nil
}

// MarkPersonRead marks a channel read for the person up to message upTo,
// never back.
func (s *Service) MarkPersonRead(channelID string, upTo int64) error {
	_, err := s.db.Exec(`UPDATE channels SET person_read = MAX(person_read, ?) WHERE id = ?`, upTo, channelID)
	if err != nil {
		return fmt.Errorf("mark channel read: %w", err)
	}
	return nil
}

// jsonList is ids as a JSON array, for json_each: one bound parameter for a
// list of any length.
func jsonList(ids []string) string {
	if ids == nil {
		ids = []string{}
	}
	raw, _ := json.Marshal(ids) // a []string always marshals
	return string(raw)
}
