package lich

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/gockup"
	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/codeview"
	"github.com/lichdotdev/lich/native/ui/diffview"
	"github.com/lichdotdev/lich/native/ui/filetree"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// codeSize is the window's default code size.
const codeSize unit.Sp = 13

func (k kit) viewers() {
	alerts := map[markdown.Alert]string{markdown.AlertNote: "Note", markdown.AlertTip: "Tip", markdown.AlertImportant: "Important", markdown.AlertWarning: "Warning", markdown.AlertCaution: "Caution"}
	markdown.Words = markdown.Labels{
		Alert: func(a markdown.Alert) string { return alerts[a] },
		More:  func(count int) string { return fmt.Sprintf("Show %d more lines", count) },
		Less:  func() string { return "Show less" },
	}

	k.add("Markdown", "an agent's message or a document: GFM, alerts, highlighted code", func(c *gockup.Ctx, th *ui.Theme) D {
		cache := gockup.State(c, func(m *markdown.Cache) { *m = markdown.Cache{} })
		return cache.Layout(c.Gtx, th, "mockup", c.String("text"), nil)
	}, str("text", ""))
	k.add("Code", "the code view, filling the space given", func(c *gockup.Ctx, th *ui.Theme) D {
		s := gockup.State(c, func(s *codeState) {
			if s.view, s.err = codeview.New(fonts.SystemMono, codeSize); s.err == nil {
				s.view.Scaled = true
				s.view.SetSource(codeview.Source{Filename: c.String("file"), Text: c.String("text")})
			}
		})
		if s.err != nil {
			return failed(c.Gtx, th, s.err)
		}
		gtx := c.Gtx
		gtx.Constraints = layout.Exact(gtx.Constraints.Max)
		d, err := s.view.Layout(gtx, th, codeview.OnSurface(th, th.Code))
		s.err = err
		return d
	}, str("text", ""), str("file", "its name picks the language"))
	k.add("Diff", "one file's diff, as high as its rows", func(c *gockup.Ctx, th *ui.Theme) D {
		s := gockup.State(c, func(s *diffState) { s.err = s.open(c.String("patch")) })
		if s.err != nil {
			return failed(c.Gtx, th, s.err)
		}
		d, err := s.layout(c.Gtx, th, c.Bool("split"))
		s.err = err
		return d
	}, str("patch", `a unified diff with its "diff --git", "---" and "+++" lines`), flag("split", "side by side"))
	k.add("FileTree", "a tree of paths, every folder open, filling the space given", func(c *gockup.Ctx, th *ui.Theme) D {
		t := gockup.State(c, func(t *filetree.Rows) {
			t.List.Axis = layout.Vertical
			t.Tree = filetree.Build(list(c.String("paths")))
			files := map[string]filetree.State{}
			for prop, state := range treeStates {
				for _, p := range list(c.String(prop)) {
					files[p] = state
				}
			}
			t.States = filetree.WithDirStates(t.Tree, files)
		})
		t.Clicked(c.Gtx)
		gtx := c.Gtx
		gtx.Constraints = layout.Exact(gtx.Constraints.Max)
		rows := filetree.VisibleRows(t.Tree, func(string) bool { return true })
		return t.Layout(gtx, th, rows, c.String("selected"))
	}, str("paths", `"cmd/main.go, README.md"`), str("selected", "a path"),
		str("added", "paths of these"), str("modified", "paths of these"), str("untracked", "paths of these"), str("conflict", "paths of these"))
}

var treeStates = map[string]filetree.State{
	"added": filetree.Added, "modified": filetree.Modified, "untracked": filetree.Untracked, "conflict": filetree.Conflict,
}

func failed(gtx C, th *ui.Theme, err error) D {
	return th.Text(ui.TextXS, err.Error()).In(th.Destructive).Wrapped().Layout(gtx)
}

type codeState struct {
	view *codeview.View
	err  error
}

type diffState struct {
	view   *diffview.View
	patch  godemirror.FilePatch
	blocks diffview.Blocks
	err    error
}

func (s *diffState) open(patch string) error {
	files, err := godemirror.ParsePatch(strings.TrimSuffix(patch, "\n") + "\n")
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("the patch names no file")
	}
	s.patch = files[0]
	s.view, err = diffview.New(fonts.SystemMono, codeSize, diffview.Options{Buttons: diffview.NewButtons(diffview.Labels{
		Expand: func(count int) string { return fmt.Sprintf("Expand %d lines", count) },
		Revert: func() string { return "Revert" },
	})})
	if err != nil {
		return err
	}
	s.view.Scaled = true
	return nil
}

func (s *diffState) layout(gtx C, th *ui.Theme, split bool) (D, error) {
	f := diffview.Frame{Theme: th, Code: codeview.OnSurface(th, th.Code), Patch: s.patch, Split: split, Wrap: true, Blocks: &s.blocks}
	height, err := s.view.Height(gtx, f, gtx.Constraints.Max.X)
	if err != nil {
		return D{}, err
	}
	f.Height = height
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
	d, _, err := s.view.Layout(gtx, f)
	return d, err
}
