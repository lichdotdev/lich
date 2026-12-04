package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A reply stands in by an avatar, under the comment that opens its thread, and
// takes the width left.
func TestRepliesStandInFromTheCommentTheyAnswer(t *testing.T) {
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Constraints{Max: image.Pt(400, 1000)}}
	var widths []int
	entry := func(height int) layout.Widget {
		return func(gtx C) D {
			widths = append(widths, gtx.Constraints.Max.X)
			return D{Size: image.Pt(gtx.Constraints.Max.X, height)}
		}
	}
	in := gtx.Dp(authorAvatarSize + authorAvatarGap)
	for _, c := range []struct {
		name   string
		talk   []layout.Widget
		widths []int
		height int
	}{
		{"one comment", []layout.Widget{entry(40)}, []int{400}, 40},
		{"two replies", []layout.Widget{entry(40), entry(60), entry(30)}, []int{400, 400 - in, 400 - in}, 130 + 2*gtx.Dp(replyGap)},
	} {
		t.Run(c.name, func(t *testing.T) {
			widths = nil
			got := replyTree(gtx, testTheme().On(ui.Dark.Sidebar), c.talk)
			if got.Size != image.Pt(400, c.height) {
				t.Errorf("size = %v, want 400x%d", got.Size, c.height)
			}
			if !slices.Equal(widths, c.widths) {
				t.Errorf("widths = %v, want %v", widths, c.widths)
			}
		})
	}
}

// Whatever stands beside the avatar, its line is as tall as the avatar: the ⋯
// that shows under the pointer moves nothing.
func TestEntryHeadIsAsTallAsTheAvatar(t *testing.T) {
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Constraints{Max: image.Pt(400, 1000)}}
	tall := func(h int) layout.Widget { return func(gtx C) D { return D{Size: image.Pt(24, h)} } }
	for _, end := range []int{0, 24} {
		if got := entryHead(gtx, tall(20), tall(end)).Size; got != image.Pt(400, gtx.Dp(authorAvatarSize)) {
			t.Errorf("with %d at its end the line is %v", end, got)
		}
	}
}

// The field under a thread is where its reply is written: a click opens the
// box in its place, Cancel puts it back.
func TestClickingTheReplyFieldOpensTheBox(t *testing.T) {
	u, r := pullsFrames(t)
	u.pulls.openPR(7)
	waitFor(t, "the pull request", func() bool { r.frame(); return u.pulls.store.conversation("/repo", 7).val != nil })
	u.pulls.view.tabs.Selected = int(tabConversation)
	r.frame()
	r.clickLabel(t, i18n.T("pulls.reviewThread.reply"))
	r.frame()
	if !u.pulls.view.talk.replying["T1"] {
		t.Fatal("the click opened no box")
	}
	r.clickLabel(t, i18n.T("common.action.cancel"))
	r.frame()
	if u.pulls.view.talk.replying["T1"] {
		t.Error("Cancel left the box open")
	}
}
