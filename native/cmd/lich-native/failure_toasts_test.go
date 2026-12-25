package main

import (
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// refusingBackend answers every call with HTTP 500 and the reason it is given.
func refusingBackend(t *testing.T) (*backend.Client, *atomic.Value) {
	t.Helper()
	reason := new(atomic.Value)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, reason.Load().(string), http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	at, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(at.Port())
	return backend.New(backend.Runtime{Port: port, Token: "tok"}), reason
}

// Two targets that fail for different reasons under one fixed title both stay
// up, and the same failure again updates the toast that is up.
func TestFailuresUnderOneTitleDoNotEraseEachOther(t *testing.T) {
	merge := func(commit bool) func(*testing.T, *window, *frameRig, string) {
		return func(t *testing.T, u *window, r *frameRig, target string) {
			p, err := newReviewPanel(u.client, &u.root, new(commentStore), *flagFont, unit.Sp(*flagSize), r.invalidate, func(n ui.Toast) { u.toaster.Show(n) })
			if err != nil {
				t.Fatal(err)
			}
			p.target = target
			p.endMerge(commit)
		}
	}
	sites := []struct {
		title string
		raise func(t *testing.T, u *window, r *frameRig, target string)
	}{
		{"chat.view.failed", func(_ *testing.T, u *window, _ *frameRig, target string) { u.answerChat(target, "item", "yes") }},
		{"chat.switch.failed", func(_ *testing.T, u *window, _ *frameRig, target string) { u.switchView(target, api.ViewTerminal) }},
		{"diff.commentBatch.sendFailed", func(_ *testing.T, u *window, _ *frameRig, target string) {
			ts := &terminals{client: u.client, toaster: &u.toaster, byID: map[string]*termView{}, invalidate: func() {}}
			ts.submitter(target)(api.RequestOptions{}, func(error) {})
		}},
		{"git.merge.abortFailed", merge(false)},
		{"git.merge.commitFailed", merge(true)},
		{"sidebar.scheduleDialog.failed", func(t *testing.T, u *window, r *frameRig, target string) {
			d := new(scheduleDialog)
			d.show(sessionView{ID: target})
			d.prompt.SetText("go")
			d.when.SetText("2h")
			d.save.Click()
			r.draw = func(gtx C, th *ui.Theme) {
				d.layout(t.Context(), gtx, th, u.client, func(n ui.Toast) { u.toaster.Show(n) })
			}
			r.frame()
		}},
	}
	for _, site := range sites {
		t.Run(site.title, func(t *testing.T) {
			u, r, _ := chatFrames(t, api.ViewChat)
			client, reason := refusingBackend(t)
			u.client = client
			shown := make(chan struct{}, 8)
			u.toaster.Invalidate = func() { shown <- struct{}{} }
			for _, f := range []struct{ target, reason string }{
				{"/one", "the first reason"}, {"/two", "the second reason"}, {"/one", "the first reason"},
			} {
				reason.Store(f.reason)
				site.raise(t, u, r, f.target)
				select {
				case <-shown:
				case <-time.After(settleTimeout):
					t.Fatalf("no toast for %s", f.reason)
				}
			}
			r.size = image.Pt(1200, 800)
			r.draw = func(gtx C, th *ui.Theme) {
				stack := th.Toaster(&u.toaster)
				stack.Expand = true
				stack.Layout(gtx)
			}
			r.frames(5)
			up := 0
			for _, n := range r.nodes() {
				if n.Desc.Label == i18n.T(site.title) {
					up++
				}
			}
			if drawn := r.drawn(); up != 2 || !strings.Contains(drawn, "the first reason") || !strings.Contains(drawn, "the second reason") {
				t.Errorf("%d toasts up, want one for each reason:\n%s", up, drawn)
			}
		})
	}
}
