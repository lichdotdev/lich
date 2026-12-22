package main

import (
	"testing"

	"github.com/lichdotdev/lich/native/ui"
)

// gitFrames is the stage under the balloons, which Changes takes over, in the
// order body lays them out.
func gitFrames(t *testing.T) (*window, *frameRig) {
	t.Helper()
	r := newFrameRig(rigWindow, nil)
	_, client := newSidebarBackend(t)
	u := &window{ctx: t.Context(), client: client, model: newModel(nil, r.invalidate), settings: new(settingsScreen)}
	u.git = newGitPanel(u.ctx, client, &u.root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	u.footer = newFooter(u.ctx, client, &u.root, newFooterUsage(), newPlanQuota(quotaReader(client), r.invalidate), r.invalidate)
	u.footer.git, u.footer.dock = u.git, new(dock)
	u.pulls, u.usageView, u.extension = new(pullsScreen), new(usageScreen), new(extensionScreen)
	v := stageView{in: busySession()}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.footer.frame(gtx, v.in)
			u.actGit(gtx, v)
			if u.git.open {
				return D{Size: gtx.Constraints.Max}
			}
			u.footer.layoutBalloons(gtx, th, gtx.Dp(balloonInset))
			return D{Size: gtx.Constraints.Max}
		})
	}
	return u, r
}

func TestBranchBalloonOpensChangesInTheFrameThatTookTheClick(t *testing.T) {
	u, r := gitFrames(t)
	r.clickLabel(t, "main")
	if !u.git.open {
		t.Fatal("the click missed the branch")
	}
}
