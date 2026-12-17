package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// New channel with n bots, the first picked of them checked, drawn.
func newChannelDrawn(t *testing.T, n, picked int) *frameRig {
	t.Helper()
	u := &window{model: &model{}}
	u.channels = newChannelsScreen()
	names := []string{"Atlas", "Forge", "Scout", "Edvaldo", "Cleber", "Da Vinci", "Issues", "Josias", "Clarice", "Gerson"}
	var bots []backend.Session
	for i, name := range names[:n] {
		bots = append(bots, backend.Session{ID: name, Label: name, Kind: "claude"})
		u.model.bots.list = append(u.model.bots.list, api.Bot{SessionID: name, Role: "Team lead", Look: api.Looks[i%len(api.Looks)]})
	}
	d := &u.channels.newChannel
	d.show("p1", bots)
	for _, b := range bots[:picked] {
		d.member[b.ID].Value = true
	}
	r := newFrameRig(image.Pt(500, 760), func(gtx C, th *ui.Theme) { u.layoutChannelDialog(gtx, th) })
	for range 3 {
		r.frame()
		r.now = r.now.Add(time.Second)
	}
	return r
}

// With no bot to pick there is nothing to fill: the dialog leads to New bot.
// First is asked only once there is a choice to make.
func TestNewChannelShowsWhatItsBotsAllow(t *testing.T) {
	for _, tc := range []struct {
		name          string
		bots, picked  int
		want, notWant []string
	}{
		{"no bot", 0, 0, []string{"New bot"}, []string{"Create"}},
		{"none picked", 3, 0, []string{"Create"}, []string{"New bot"}},
		{"one picked", 3, 1, []string{"Create"}, []string{"Answers your messages"}},
		{"two picked", 3, 2, []string{"Create", "Answers your messages"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newChannelDrawn(t, tc.bots, tc.picked)
			drawn := r.drawn()
			for _, w := range tc.want {
				if !strings.Contains(drawn, w) {
					t.Errorf("drew no %s:\n%s", w, drawn)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(drawn, w) {
					t.Errorf("drew %s:\n%s", w, drawn)
				}
			}
		})
	}
}
