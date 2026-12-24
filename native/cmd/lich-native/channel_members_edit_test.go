package main

import (
	"image"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A check in the popover sends that change alone: a member removed elsewhere
// while it was open stays out.
func TestACheckSendsOnlyWhatWasChecked(t *testing.T) {
	u, r, f := channelFrames(t)
	bots := []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "forge", Kind: "codex", Label: "Forge"},
		{ID: "scout", Kind: "opencode", Label: "Scout"},
	}
	c := api.Channel{ID: "c1", ProjectID: "p", Name: "launch", First: "atlas", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas"}, {SessionID: "forge", Label: "Forge"},
	}}
	pick(u.channels.picks, "atlas").Value = true
	pick(u.channels.picks, "forge").Value = true
	r.size = image.Pt(300, 300)
	r.draw = func(gtx C, th *ui.Theme) { u.memberPicks(gtx, th, c, bots) }
	r.settle(t)
	c.Members = c.Members[:1]
	// the list the rows scroll in takes clicks itself, so aim at the label
	r.click(t, r.glyphAt(t, "Scout"))
	body := f.waitCall(t, "channels.EditMembers")
	if !strings.Contains(body, `"add":["scout"]`) || strings.Contains(body, "forge") || strings.Contains(body, "atlas") {
		t.Fatalf("the check sent %s", body)
	}
}

// A channel keeps a member: the box of its only one does not uncheck.
func TestTheOnlyMemberStaysChecked(t *testing.T) {
	u, r, _ := channelFrames(t)
	bots := []backend.Session{{ID: "atlas", Kind: "claude", Label: "Atlas"}}
	c := api.Channel{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "atlas", Label: "Atlas"}}}
	pick(u.channels.picks, "atlas").Value = true
	r.size = image.Pt(300, 200)
	r.draw = func(gtx C, th *ui.Theme) { u.memberPicks(gtx, th, c, bots) }
	r.settle(t)
	r.click(t, r.at(t, "Atlas"))
	if !pick(u.channels.picks, "atlas").Value {
		t.Fatal("the only member was unchecked")
	}
}
