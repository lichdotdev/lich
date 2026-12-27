package main

// The dock's Code tab: a tree of the active session's checkout, tracked and
// untracked in a repository, whatever is on disk in a plain folder, with a
// search the header's magnifier opens: one field whose answer is the files whose
// names match and the lines of the files' text that do. A file picked opens in
// the stage editor; the checkout's review batch sits under the tree
// while no file is open.

import (
	"context"
	"fmt"
	"hash/maphash"
	"path"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/filetree"
)

// plainFolderTick is how often a plain folder's tree re-reads. A plain folder
// has no git status to notice a file the agent just wrote, so it re-reads on
// the cadence an idle repository's poll settles at.
const plainFolderTick = 3 * time.Second

type fileListing = backend.FileListing

// treeData is one read of the checkout: its files and each changed file's
// counts.
type treeData struct {
	listing fileListing
	stats   map[string]filetree.Delta
}

type codeTab struct {
	client   *backend.Client
	comments *commentStore
	notify   func(ui.Toast)
	// openFile opens rel of checkout in the stage editor, on line (1-based,
	// 0 for the top).
	openFile func(checkout, rel string, line int)

	// checkout is the one the browse below belongs to; another one starts it
	// over.
	checkout   string
	query      widget.Editor
	clearQuery ui.Clickable
	toggled    map[string]bool
	selected   string // the file last opened, which reads as current
	// searching is the search bar open over the tab; searchFold plays its
	// unfolding. focusQuery asks the next bar to take the keyboard.
	searching  bool
	searchFold ui.Collapse
	focusQuery bool

	// root draws the tab's tooltips.
	root *ui.Root

	tree    remote[*treeData]
	treeKey string
	settle  settler
	// hits is the search of checkout, saved the ones other checkouts left open.
	hits  *searchState
	saved map[string]*searchState

	rows     filetree.Rows
	rowsFrom *treeData
	// changes is the checkout's dirty files by state, from the git status
	// store; rowsWith is what the rows' colors were last built from.
	changes  map[string]string
	rowsWith map[string]string
	batch    commentBatch

	// version counts the reads that landed (the tree, the search), which
	// arrive through redraw, the invalidate newCodeTab wraps, and memo replays
	// the tab while it and what the window hands it hold.
	redraw  func()
	version atomic.Uint64
	memo    ui.Memo
}

func newCodeTab(client *backend.Client, invalidate func(), comments *commentStore, notify func(ui.Toast), openFile func(checkout, rel string, line int)) *codeTab {
	c := &codeTab{client: client, comments: comments, notify: notify, openFile: openFile, toggled: map[string]bool{}}
	counted := func() {
		c.version.Add(1)
		invalidate()
	}
	c.tree.invalidate, c.redraw = counted, counted
	c.root, c.hits = new(ui.Root), newSearchState(counted)
	c.rows.List.Axis = layout.Vertical
	c.rows.BarMargin = botMargin
	return c
}

// hidden stops the reads while the tab is off screen; what they answered
// stays, so coming back draws it at once.
func (c *codeTab) hidden() {
	c.tree.stop()
	if c.hits != nil {
		c.hits.text.stop()
	}
	c.memo.Drop()
}

func (c *codeTab) layout(gtx C, th *ui.Theme, in dockInput) {
	c.follow(in.checkout)
	c.changes = in.git.Changes
	c.fetchTree(gtx, in)
	key := ui.MemoKey{Constraints: gtx.Constraints, Theme: th.Generation(), Version: c.memoVersion(in)}
	c.memo.Layout(gtx, key, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min = gtx.Constraints.Max
				return c.browse(gtx, th)
			}),
			layout.Rigid(func(gtx C) D {
				if in.fileOpen {
					return D{}
				}
				return c.batch.layout(gtx, th, c.comments, in.checkout, in.submit, c.notify)
			}),
		)
	})
}

// codeLook is what the tab draws from besides its own reads: the tree it
// asks for, the dirty files that color its rows (a new map from the git
// store on every change), the search bar, which a shortcut opens and fills from
// outside the tab, and the comments, written and sent outside it.
type codeLook struct {
	version           uint64
	checkout, treeKey string
	changes           uintptr
	changed           int
	searching         bool
	query             string
	fileOpen          bool
	comments          int
}

var codeLookSeed = maphash.MakeSeed()

func (c *codeTab) memoVersion(in dockInput) uint64 {
	return maphash.Comparable(codeLookSeed, codeLook{
		version: c.version.Load(), checkout: in.checkout, treeKey: c.treeKey,
		changes: uintptr(reflect.ValueOf(in.git.Changes).UnsafePointer()), changed: len(in.git.Changes),
		searching: c.searching, query: c.query.Text(), fileOpen: in.fileOpen, comments: c.comments.rev,
	})
}

func (c *codeTab) focused(gtx C) bool {
	if gtx.Focused(&c.query) || gtx.Focused(&c.batch.note) {
		return true
	}
	if c.hits != nil {
		for _, click := range c.hits.clicks.drawn {
			if click.Focused(gtx) {
				return true
			}
		}
	}
	return false
}

// follow starts the browse over for another checkout: a worktree's folds and
// current file mean nothing in the next one. An open search stays with the
// checkout it was made in, and comes back with it.
func (c *codeTab) follow(checkout string) {
	if checkout == c.checkout {
		return
	}
	c.leaveSearch()
	c.checkout, c.selected = checkout, ""
	clear(c.toggled)
	c.takeSearch()
}

// leaveSearch stops reading for the checkout being left and keeps its search.
func (c *codeTab) leaveSearch() {
	if c.hits == nil {
		return
	}
	c.hits.text.stop()
	if c.hits.query = c.query.Text(); c.hits.query != "" {
		if c.saved == nil {
			c.saved = map[string]*searchState{}
		}
		c.saved[c.checkout] = c.hits
	}
}

// takeSearch brings back the search checkout left open, or starts one.
func (c *codeTab) takeSearch() {
	hits := c.saved[c.checkout]
	delete(c.saved, c.checkout)
	if hits == nil {
		hits = newSearchState(c.redraw)
	} else {
		c.searching = true
	}
	c.hits = hits
	c.query.SetText(hits.query)
	// The text is the one already held: it needs no pause before showing.
	c.settle = settler{typed: hits.query, settled: hits.query}
}

// fetchTree keys the tree's read like FilesPanel: on the git status's counts
// in a repository, so a new or removed file shows without a watcher, and on a
// plainFolderTick outside one.
func (c *codeTab) fetchTree(gtx C, in dockInput) {
	path := in.checkout
	key := ""
	switch {
	case path == "":
	case in.isGit:
		key = fmt.Sprintf("%s %d %d %d", path, in.git.Files, in.git.Added, in.git.Deleted)
	default:
		tick := gtx.Now.Truncate(plainFolderTick)
		key = path + " " + strconv.FormatInt(tick.Unix(), 10)
		gtx.Execute(op.InvalidateCmd{At: tick.Add(plainFolderTick)})
	}
	c.treeKey = key
	c.tree.want(key, path, func(ctx context.Context) (*treeData, error) { return readTree(ctx, c.client, path) })
}

func readTree(ctx context.Context, client *backend.Client, path string) (*treeData, error) {
	l, err := client.For(path).Tree(ctx, path)
	if err != nil {
		return nil, err
	}
	// The diff only feeds the rows' +/- badges: a checkout with nothing to
	// diff answers an error here, and that means no badges, never no tree.
	stats := map[string]filetree.Delta{}
	if text, err := client.For(path).DiffText(ctx, path); err == nil {
		if files, err := godemirror.ParsePatch(text); err == nil {
			stats = diffStatsByPath(files)
		}
	}
	return &treeData{listing: l, stats: stats}, nil
}

func (c *codeTab) browse(gtx C, th *ui.Theme) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return c.searchFold.Layout(gtx, c.searching, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return c.browseBox(gtx, th) }),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			if strings.TrimSpace(c.query.Text()) == "" {
				return c.treeBody(gtx, th)
			}
			return c.searchBody(gtx, th)
		}),
	)
}

// browseBox is the one field over the tab.
func (c *codeTab) browseBox(gtx C, th *ui.Theme) D {
	c.fieldKeys(gtx)
	if c.focusQuery {
		// The field draws nothing while the bar is folded, and a focus asked of
		// a tag that did not draw is lost: ask until the frame that has it.
		if gtx.Focused(&c.query) {
			c.focusQuery = false
			c.query.SetCaret(0, c.query.Len())
		} else {
			gtx.Execute(key.FocusCmd{Tag: &c.query})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	field := th.Input(&c.query, i18n.T("dock.filesPanel.placeholder"))
	field.Leading, field.Height, field.TextSize, field.Clear = icSearch, ui.Space(7), ui.TextXS, &c.clearQuery
	field.LeadingSize, field.Borderless = filetree.Glyph, true
	return layout.Inset{Left: botMargin, Right: botMargin, Top: ui.Space(1), Bottom: ui.Space(2)}.Layout(gtx, field.Layout)
}

// fieldKeys are the field's keys: Escape empties it and, once it is empty,
// folds the bar; Up, Down and Enter move through the results and open one
// while the field keeps the keyboard.
func (c *codeTab) fieldKeys(gtx C) {
	at := func(name key.Name) key.Filter { return key.Filter{Focus: &c.query, Name: name} }
	for {
		ev, ok := gtx.Event(at(key.NameEscape), at(key.NameDownArrow), at(key.NameUpArrow), at(key.NameReturn), at(key.NameEnter))
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		// With nothing typed there is no list on screen to move in or open from.
		if e.Name != key.NameEscape && strings.TrimSpace(c.query.Text()) == "" {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			if c.query.Text() == "" {
				c.closeSearch(gtx)
			} else {
				c.query.SetText("")
			}
		case key.NameDownArrow:
			c.hits.step(1)
		case key.NameUpArrow:
			c.hits.step(-1)
		default:
			c.openLit()
		}
		// The keys change what the tab shows without changing what it replays on.
		c.version.Add(1)
		gtx.Execute(op.InvalidateCmd{})
	}
}

// openSearch unfolds the bar and puts the keyboard in its field.
func (c *codeTab) openSearch() {
	c.searching, c.focusQuery = true, true
}

// closeSearch folds the bar and drops what it held: a filter nobody can see
// would still narrow the tab.
func (c *codeTab) closeSearch(gtx C) {
	c.searching, c.focusQuery = false, false
	c.query.SetText("")
	if c.hits != nil {
		c.hits.text.stop()
		c.hits = newSearchState(c.redraw)
	}
	gtx.Execute(key.FocusCmd{Tag: nil})
}

func (c *codeTab) toggleSearch(gtx C) {
	if c.searching {
		c.closeSearch(gtx)
		return
	}
	c.openSearch()
}

// open shows rel in the stage editor, on line (1-based, 0 for the top).
func (c *codeTab) open(rel string, line int) {
	c.selected = rel
	c.openFile(c.checkout, rel, line)
}

// showing marks rel of checkout as the file the stage editor opened from
// elsewhere, a path in a terminal or an agent's show_code. It follows the
// checkout first: the session asked for may be the one the dock is about to
// come to.
func (c *codeTab) showing(checkout, rel string) {
	c.follow(checkout)
	c.selected = rel
}

// unfold opens folder rel of checkout and every folder over it, for a folder
// a path in an answer names.
func (c *codeTab) unfold(checkout, rel string) {
	c.follow(checkout)
	for d := rel; d != "." && d != "/"; d = path.Dir(d) {
		c.toggled[d] = true
	}
}
