package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// pixelIs is whether the last frame painted want at p, a step of rounding
// either way.
func pixelIs(t *testing.T, r *frameRig, p image.Point, want color.NRGBA) bool {
	t.Helper()
	got := renderRig(t, r).RGBAAt(p.X, p.Y)
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 1 }
	return near(got.R, want.R) && near(got.G, want.G) && near(got.B, want.B)
}

// The diff of an edit to allow stands in the well, as an edit's in the
// conversation does.
func TestThePermissionsDiffStandsInTheWell(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "fix it"},
		{ID: "p1", Kind: api.ItemPermission, Turn: 1, Permission: &backend.ChatPermission{
			Tool: backend.ChatToolCall{Name: "Edit", Title: "total.go", State: api.ToolPending,
				Diff: "diff --git a/total.go b/total.go\n--- a/total.go\n+++ b/total.go\n@@ -1,2 +1,2 @@\n package main\n-var a = 1\n+var a = 2\n"},
			Options: []api.ChatPermitOption{{ID: "yes", Kind: api.PermitAllowOnce}},
		}},
	})
	r.settle(t)
	// the well's ground is nowhere else between the file's line and the
	// composer: the chat stands on the island's Surface
	x, img := r.size.X/2, renderRig(t, r)
	for y := labelBox(t, r, "total.go").Min.Y; y < composerBox(t, r).Min.Y; y++ {
		if got := img.RGBAAt(x, y); got.R == r.theme.Background.R && got.G == r.theme.Background.G {
			return
		}
	}
	t.Errorf("no row of the permission's diff stands on the well, %v", r.theme.Background)
}

// A question's Send is white, as Continue is.
func TestAQuestionsSendIsPrimary(t *testing.T) {
	open := api.ChatAsk{Header: "Name", Text: "What name?"}
	for name, ask := range map[string]api.ChatAsk{"written beside the options": askFruit, "an ask with no options": open} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := chatFrames(t, api.ViewChat)
			u.model.chat.history("s1", []backend.ChatItem{
				{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"},
				{ID: "q1", Kind: api.ItemQuestion, Turn: 1, Question: &backend.ChatQuestion{Questions: []api.ChatAsk{ask}}},
			})
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
			r.frames(3)
			u.chats.pane("s1").quiz("q1", []api.ChatAsk{ask}).others[0].SetText("Kiwi")
			r.frames(30)
			send := labelBox(t, r, i18n.T("chat.composer.send"))
			// left of the words, inside the button's padding
			if at := image.Pt(send.Min.X-4, (send.Min.Y+send.Max.Y)/2); !pixelIs(t, r, at, r.theme.Primary) {
				t.Errorf("Send's fill at %v is %v, want Primary", at, renderRig(t, r).RGBAAt(at.X, at.Y))
			}
		})
	}
}

// The time under an answer, and how long a command took before one, are set as
// the time under the person's message is.
func TestEveryTimeUnderAMessageIsSetAlike(t *testing.T) {
	u, r := stampFrames(t)
	at := novDay(18, 14, 32)
	p := u.chats.pane("s1")
	size := func(w func(gtx C) D) image.Point {
		return w(layout.Context{Ops: new(op.Ops), Now: r.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(400, 100)}}).Size
	}
	stamp := func(text string) image.Point {
		return size(func(gtx C) D { return u.chatStampText(gtx, r.theme, p, backend.ChatItem{ID: "u1"}, r.now, text) })
	}
	answer := size(func(gtx C) D {
		return u.chatAnswerStamp(gtx, r.theme, p, backend.ChatItem{ID: "a1", At: at}, "Claude Code")
	})
	if want := stamp(clockFor(r, at)); answer != want {
		t.Errorf("an answer's time is %v, want the message's %v", answer, want)
	}
	row := chatRow{item: backend.ChatItem{At: at}, call: &backend.ChatToolCall{Ended: at + 3000}}
	took := size(func(gtx C) D { return chatCommandTook(gtx, r.theme, row) })
	if want := stamp("3s · "); took != want {
		t.Errorf("the command's run time is %v, want the message's %v", took, want)
	}
}
