package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func gitRefsBackend(t *testing.T) *backend.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		var out any
		switch strings.TrimPrefix(r.URL.Path, "/rpc/") {
		case "project.GitRefs":
			out = backend.GitRefs{Head: "aaaaaaaaaaaa", Stamp: "1", Refs: []backend.GitRef{
				{Name: "main", Kind: backend.GitRefLocal, Head: true}, {Name: "feature", Kind: backend.GitRefLocal}}}
		case "project.GitAuthors":
			out = []string{"me", "someone only the second page holds"}
		case "project.GitLog":
			out = backend.GitLogPage{Commits: []backend.GitCommit{{Hash: "aaaaaaaaaaaa", Author: "me", Subject: "first"}}}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return backend.New(backend.Runtime{Port: port, Token: "tok"})
}

// gitPickerRig is the panel with its branches open over a checkout on main, a
// session working in it when here is set.
func gitPickerRig(t *testing.T, client *backend.Client, here *sessionView) (*frameRig, *gitPanel) {
	t.Helper()
	r := newFrameRig(image.Pt(1200, 800), nil)
	var root ui.Root
	g := newGitPanel(t.Context(), client, &root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	in := gitPanelInput{path: "/repo", here: here, cur: backend.DiffStats{Branch: "main", Upstream: "origin/main"}}
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			g.layout(gtx, th, in)
			g.layoutDialogs(gtx, th)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.waitFor(t, "first")
	r.pressLabel(t, "main")
	r.waitFor(t, "feature")
	return r, g
}

func TestBranchMenuButtonOpensTheMenuWithoutGoingToTheBranch(t *testing.T) {
	b := &gitWorkBackend{}
	r, g := gitPickerRig(t, b.client(t), nil)
	row := r.at(t, "feature")
	r.hover(row)
	more := r.smallestClickIn(t, image.Rect(int(row.X), int(row.Y)-rowReach, r.size.X, int(row.Y)+rowReach))
	r.queueClick(more)
	r.frame()
	if !g.picker.rows["refs/heads/feature"].menu.Opened() {
		t.Fatal("the click missed the branch's menu button")
	}
	r.waitFor(t, "Show its history")
	if n := b.called("project.GitCheckout"); n != 0 {
		t.Errorf("the menu button checked the branch out")
	}
	r.queueClick(r.glyphAt(t, "Show its history"))
	r.settle(t)
	if g.filter.ref != "refs/heads/feature" || g.picker.panel.Opened() {
		t.Errorf("log narrowed to %q, panel open %v; want feature and shut", g.filter.ref, g.picker.panel.Opened())
	}
}

func TestPickingABranchChecksItOut(t *testing.T) {
	b := &gitWorkBackend{}
	r, g := gitPickerRig(t, b.client(t), nil)
	r.queueClick(r.at(t, "feature"))
	r.frame()
	var got api.GitCheckoutOptions
	b.asked(t, "project.GitCheckout", &got)
	if got.Branch != "feature" || g.picker.panel.Opened() {
		t.Fatalf("checked out %+v, panel open %v", got, g.picker.panel.Opened())
	}
}

func TestPickingABranchUnderASessionAsksFirst(t *testing.T) {
	b := &gitWorkBackend{}
	here := &sessionView{}
	here.ID, here.Label = "s1", "Refine the panel"
	r, _ := gitPickerRig(t, b.client(t), here)
	r.queueClick(r.at(t, "feature"))
	r.waitFor(t, "Switch Refine the panel to feature?")
	if n := b.called("project.GitCheckout"); n != 0 {
		t.Fatal("switched the branch under a session without asking")
	}
}

func TestANameNoBranchHasMakesItAndGoesToIt(t *testing.T) {
	b := &gitWorkBackend{}
	r, g := gitPickerRig(t, b.client(t), nil)
	g.picker.field.SetText("fix/new")
	r.waitFor(t, "Create fix/new")
	r.queueClick(r.at(t, "Create fix/new"))
	r.frame()
	var made api.GitCreateBranchOptions
	b.asked(t, "project.GitCreateBranch", &made)
	var went api.GitCheckoutOptions
	b.asked(t, "project.GitCheckout", &went)
	if made.Name != "fix/new" || made.From != "HEAD" || went.Branch != "fix/new" {
		t.Fatalf("made %+v, went to %+v", made, went)
	}
}
