package bots

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/drop"
)

// attachTo wires a real copies folder into r and puts a file in channel c's
// own folder, as the window's upload does.
func attachTo(t *testing.T, r *rig, c api.Channel, name, body string) (*drop.Service, string) {
	t.Helper()
	d := drop.New(t.TempDir(), nil)
	t.Cleanup(r.delivering.Wait)
	r.SetDrops(d)
	path, err := d.Save(drop.ChannelKey(c.ID), name, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return d, path
}

// An image the person attaches reaches the member it wakes, on every
// provider, as a copy in its seat's own copies, which a confined seat reads;
// the relay hands it to a chat as an attachment or types it as a path
// (internal/relay). The thread keeps the channel's file.
func TestAnAttachmentReachesTheWokenSeat(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			_, shot := attachTo(t, r, c, "shot.png", "png")
			if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Attachments: []api.DropAttachment{{Path: shot}}}); err != nil {
				t.Fatalf("Post: %v", err)
			}
			seat := r.seat(t, c, "ada")
			var got []api.DropAttachment
			eventually(t, "ada's seat handed the image", func() bool {
				r.f.mu.Lock()
				defer r.f.mu.Unlock()
				got = r.f.files[seat]
				return len(got) == 1
			})
			if got[0].Path == shot || filepath.Base(got[0].Path) != "shot.png" || got[0].Notice == "" {
				t.Errorf("seat got %+v, want its own copy of shot.png with its notice", got[0])
			}
			if b, err := os.ReadFile(got[0].Path); err != nil || string(b) != "png" {
				t.Errorf("the seat's copy reads %q (%v)", b, err)
			}
			if msgs := r.thread(t, c); len(msgs) == 0 || len(msgs[0].Files) != 1 || msgs[0].Files[0] != shot {
				t.Errorf("thread = %+v, want the message with its file", msgs)
			}
		})
	}
}

// A channel names only what was attached to it: a path anywhere else, another
// channel's file included, is refused before anything is posted. An agent
// calling the RPC cannot have lich copy a file of its choosing into a sandbox.
func TestAPostRefusesAFileTheChannelDoesNotHold(t *testing.T) {
	r, c := channelRig(t, "ada")
	other, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "other", Members: []string{"ada"}})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := attachTo(t, r, c, "shot.png", "x")
	foreign, err := d.Save(drop.ChannelKey(other.ID), "theirs.png", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(secret, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{secret, foreign} {
		if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "look", Attachments: []api.DropAttachment{{Path: path}}}); err == nil {
			t.Errorf("Post took %s", path)
		}
	}
	if msgs := r.thread(t, c); len(msgs) != 0 {
		t.Errorf("thread = %+v, want nothing posted", msgs)
	}
}

// Deleting a channel deletes the copies of its attachments.
func TestDeletingAChannelDeletesItsFiles(t *testing.T) {
	r, c := channelRig(t, "ada")
	_, shot := attachTo(t, r, c, "shot.png", "png")
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shot); !os.IsNotExist(err) {
		t.Errorf("the attachment outlived its channel: %v", err)
	}
}

// A wake whose files are refused still hands the seat its words, and the
// thread it carried is read; a file that cannot be copied is left out.
func TestAWakeGoesWithoutTheFilesThatFail(t *testing.T) {
	r, c := channelRig(t, "ada")
	d, shot := attachTo(t, r, c, "shot.png", "png")
	r.f.mu.Lock()
	r.f.failFiles = true
	r.f.mu.Unlock()
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "look", Attachments: []api.DropAttachment{{Path: shot}}}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, c, "ada", "look")
	eventually(t, "ada's thread read", func() bool {
		left, _ := r.db.Unread(c.ID, "ada", 10)
		return len(left) == 0
	})
	gone, err := d.Save(drop.ChannelKey(c.ID), "gone.png", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if got := r.seatFiles("ada", []api.ChannelMessage{{Files: []string{gone, shot}}}); len(got) != 1 || filepath.Base(got[0].Path) != "shot.png" {
		t.Errorf("seatFiles = %+v, want shot.png alone", got)
	}
}

// A wake that leaves older messages out marks them read with the rest and
// names where they end: channel_read with before takes them, each file as a
// copy the seat can read. (Contract change: they used to stay unread, and a
// member with a backlog was carried the same one by every wake.)
func TestOlderMessagesWaitForChannelRead(t *testing.T) {
	r, c := channelRig(t, "")
	_, shot := attachTo(t, r, c, "shot.png", "png")
	// The wakes these two messages start fail, so they stay unread.
	r.f.mu.Lock()
	r.f.failSend = true
	r.f.mu.Unlock()
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "the shot", Attachments: []api.DropAttachment{{Path: shot}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: strings.Repeat("x", wakeBudget+1)}); err != nil {
		t.Fatal(err)
	}
	r.settle(t, c)
	r.f.mu.Lock()
	r.f.failSend = false
	r.f.mu.Unlock()
	r.post(t, c, "@ada look")
	seat := r.wokeWith(t, c, "ada", "look")
	if sent := r.f.sent(seat); !strings.Contains(sent[0], ToolChannelRead) {
		t.Fatalf("the wake does not point at %s:\n%s", ToolChannelRead, sent[0])
	}
	if unread, _ := r.Read(t.Context(), api.ChannelReadOptions{From: seat, Channel: "launch"}); len(unread) != 0 {
		t.Fatalf("channel_read after the wake = %+v, want nothing unread", unread)
	}
	thread := r.thread(t, c)
	look := thread[len(thread)-1]
	if sent := r.f.sent(seat); !strings.Contains(sent[0], strconv.FormatInt(look.ID, 10)) {
		t.Fatalf("the wake does not name message %d:\n%s", look.ID, sent[0])
	}
	msgs, err := r.Read(t.Context(), api.ChannelReadOptions{From: seat, Channel: "launch", Before: look.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Text != "the shot" || msgs[1].Author != "linus" {
		t.Fatalf("channel_read before %d = %+v, want the two older ones", look.ID, msgs)
	}
	// The failed wakes above left copies too, so this one's name may carry a
	// suffix: the contract is a copy in the seat's own folder, not its name.
	if f := msgs[0].Files; len(f) != 1 || f[0] == shot || filepath.Base(filepath.Dir(f[0])) != seat || filepath.Ext(f[0]) != ".png" {
		t.Errorf("files = %v, want the seat's own copy of shot.png", f)
	}
}

// A file an agent posts with is copied into the channel's folder: the thread
// keeps the copy, never the agent's own path, and the member it names is
// woken with a copy of its own, on every provider.
func TestAnAgentsFileIsKeptAsTheChannelsOwn(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			d, _ := attachTo(t, r, c, "unused.png", "x")
			own := filepath.Join(t.TempDir(), "mockup.png")
			if err := os.WriteFile(own, []byte("png"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "@ada the mockup", Files: []string{own}}); err != nil {
				t.Fatalf("Send: %v", err)
			}
			msgs := r.thread(t, c)
			if len(msgs) != 1 || len(msgs[0].Files) != 1 || msgs[0].Files[0] == own || !d.ChannelFile(c.ID, msgs[0].Files[0]) {
				t.Fatalf("thread = %+v, want the message with a copy in the channel's folder", msgs)
			}
			seat := r.seat(t, c, "ada")
			eventually(t, "ada's seat handed the image", func() bool {
				r.f.mu.Lock()
				defer r.f.mu.Unlock()
				got := r.f.files[seat]
				return len(got) == 1 && filepath.Base(got[0].Path) == "mockup.png" && got[0].Path != msgs[0].Files[0]
			})
		})
	}
}

// An agent's post with a file it may not attach, or with more files than a
// message carries, is refused whole: nothing is posted.
func TestAnAgentsPostRefusesFilesPastTheGuards(t *testing.T) {
	r, c := channelRig(t, "ada")
	attachTo(t, r, c, "unused.png", "x")
	dir := t.TempDir()
	shot := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(shot, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, MaxAgentFiles+1)
	for i := range tooMany {
		tooMany[i] = shot
	}
	refused := map[string][]string{"folder": {dir}, "too many": tooMany}
	// Windows without developer mode makes no symlink.
	if link := filepath.Join(dir, "link.png"); os.Symlink(shot, link) == nil {
		refused["symlink"] = []string{link}
	}
	for name, files := range refused {
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "look", Files: files}); err == nil {
			t.Errorf("%s: Send took it", name)
		}
	}
	if msgs := r.thread(t, c); len(msgs) != 0 {
		t.Errorf("thread = %+v, want nothing posted", msgs)
	}
}

// Without a copies folder an agent's post with a file is refused.
func TestAnAgentsFileNeedsTheCopiesFolder(t *testing.T) {
	r, _ := channelRig(t, "ada")
	shot := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(shot, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "look", Files: []string{shot}}); err == nil {
		t.Error("Send took a file with no copies folder wired")
	}
}

// writeFile writes body at path, its folder made first.
func writeFile(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// channelFolder is what channel c's folder holds.
func channelFolder(t *testing.T, d *drop.Service, c api.Channel) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(drop.Dir(filepath.Dir(d.ConfigRoot())), drop.ChannelKey(c.ID)))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return entries
}

// A copy reaches confined seats, so an agent posts no file of lich's own: not
// another bot's notes, not the database or a token under lich's config, not
// through a link to them. Its own bot folder and its own artifacts folder,
// where its prints live, still post.
func TestAnAgentPostsNoneOfLichsOwnFiles(t *testing.T) {
	r, c := channelRig(t, "ada")
	d, _ := attachTo(t, r, c, "unused.png", "x")
	if r.homeOf("linus") == "" || r.homeOf("ada") == "" {
		t.Fatal("the rig's bots have no home")
	}
	mine := writeFile(t, filepath.Join(r.homeOf("linus"), "prints", "mockup.png"), "png")
	artifact := writeFile(t, filepath.Join(r.files("linus"), "page.png"), "png")
	for _, path := range []string{mine, artifact} {
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "look", Files: []string{path}}); err != nil {
			t.Errorf("Send refused %s: %v", path, err)
		}
	}
	theirs := writeFile(t, filepath.Join(r.homeOf("ada"), memoryFile), "secret")
	db := writeFile(t, filepath.Join(d.ConfigRoot(), "lich.db"), "secret")
	refused := []string{theirs, db}
	// Windows without developer mode makes no symlink.
	if link := filepath.Join(t.TempDir(), "cfg"); os.Symlink(d.ConfigRoot(), link) == nil {
		refused = append(refused, filepath.Join(link, "lich.db"))
	}
	before := len(channelFolder(t, d, c))
	for _, path := range refused {
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "look", Files: []string{path}}); err == nil {
			t.Errorf("Send took %s", path)
		}
	}
	if after := len(channelFolder(t, d, c)); after != before {
		t.Errorf("refused posts left %d copies", after-before)
	}
}

// A post refused after its files were copied, for its text or for a later
// file, takes the copies back out.
func TestARefusedAgentPostLeavesNoCopies(t *testing.T) {
	r, c := channelRig(t, "ada")
	d, _ := attachTo(t, r, c, "unused.png", "x")
	shot := writeFile(t, filepath.Join(t.TempDir(), "shot.png"), "png")
	before := len(channelFolder(t, d, c))
	for name, o := range map[string]api.ChannelSendOptions{
		"long text":  {Text: strings.Repeat("x", 9<<10), Files: []string{shot}},
		"later file": {Text: "look", Files: []string{shot, filepath.Join(t.TempDir(), "gone.png")}},
	} {
		o.From, o.Channel = "linus", "launch"
		if _, err := r.Send(t.Context(), o); err == nil {
			t.Errorf("%s: Send took it", name)
		}
	}
	if after := len(channelFolder(t, d, c)); after != before {
		t.Errorf("refused posts left %d copies", after-before)
	}
	if msgs := r.thread(t, c); len(msgs) != 0 {
		t.Errorf("thread = %+v, want nothing posted", msgs)
	}
}
