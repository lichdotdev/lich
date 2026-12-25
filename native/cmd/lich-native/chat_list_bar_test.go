package main

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/input"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// listRows is the rows and the scrollbar of the list open over the box.
func listRows(r *frameRig) (rows, bars []image.Rectangle) {
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		switch {
		case n.Desc.Gestures&input.ClickGesture == 0:
		case b.Dy() == int(ui.RowHeight) && b.Dx() > 800:
			rows = append(rows, b)
		case b.Dx() <= int(ui.Space(2)) && b.Dy() > int(ui.RowHeight):
			bars = append(bars, b)
		}
	}
	// the list's own area is as wide as its bar's margin too, and a list of one
	// row is as tall as the row: the narrowest on a line is the row
	slices.SortFunc(rows, func(a, b image.Rectangle) int { return cmp.Or(a.Min.Y-b.Min.Y, a.Dx()-b.Dx()) })
	return slices.CompactFunc(rows, func(a, b image.Rectangle) bool { return a.Min.Y == b.Min.Y }), bars
}

// The scrollbar of a list over the box stands in the panel's margin: it covers
// no row, and a list that scrolls has rows as wide as one that does not.
func TestAListsScrollbarCoversNoRowNorNarrowsThem(t *testing.T) {
	var refs []api.Ref
	for i := range 30 {
		refs = append(refs, api.Ref{Number: 100 + i, Title: fmt.Sprintf("Ref %d", i)})
	}
	var files []string
	for i := range 30 {
		files = append(files, fmt.Sprintf("file%02d.go", i))
	}
	was := pathsListing
	t.Cleanup(func() { pathsListing = was })
	pathsListing = api.FileListing{Files: files}
	for name, c := range map[string]struct {
		long, short string
		frames      func(t *testing.T) (*frameRig, *chatPane)
	}{
		"slash": {"/", "/compact", func(t *testing.T) (*frameRig, *chatPane) {
			_, r, _, p := slashFrames(t)
			return r, p
		}},
		"at": {"@file", "@file07", func(t *testing.T) (*frameRig, *chatPane) {
			_, r, _, p := mentionFrames(t)
			return r, p
		}},
		"hash": {"#", "#107", func(t *testing.T) (*frameRig, *chatPane) {
			u, r, _ := chatFrames(t, api.ViewChat)
			u.model.projects[0].Path = pathsCheckout
			u.model.refs.list = func(context.Context, string) ([]api.Ref, error) { return refs, nil }
			u.model.refs.latest(pathsCheckout)
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
				if got, _ := u.model.refs.latest(pathsCheckout); len(got) > 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the refs never landed")
				}
			}
			return r, u.chats.pane("s1")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r, p := c.frames(t)
			typeIn(r, p, c.long)
			r.settle(t)
			rows, bars := listRows(r)
			if len(rows) < 5 || len(bars) == 0 {
				t.Fatalf("no scrolling list: %d rows, bars %v:\n%s", len(rows), bars, r.drawn())
			}
			for _, bar := range bars {
				if rows[0].Max.X > bar.Min.X {
					t.Errorf("the row %v runs under the bar %v", rows[0], bar)
				}
			}
			typeIn(r, p, c.short)
			r.settle(t)
			short, bars := listRows(r)
			if len(short) != 1 || len(bars) != 0 {
				t.Fatalf("want one row and no bar: %v, %v:\n%s", short, bars, r.drawn())
			}
			if short[0].Min.X != rows[0].Min.X || short[0].Max.X != rows[0].Max.X {
				t.Errorf("a row is %v alone and %v in a list that scrolls", short[0], rows[0])
			}
		})
	}
}
