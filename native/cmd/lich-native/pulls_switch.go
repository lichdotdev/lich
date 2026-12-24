package main

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// followPulls keeps the Pulls screen on the active project however it was
// switched, before anything of it is laid out, its dialogs included.
func (u *window) followPulls() {
	if !u.pulls.open || u.model.onHome() {
		return
	}
	p, ok := u.model.project()
	switch {
	case !ok:
	case p.ID != u.pulls.project.ID:
		branch, number := u.checkoutPR(p)
		u.pulls.show(p, branch, number)
	case u.pulls.branchPR == 0:
		u.pulls.branchArrived(u.checkoutPR(p))
	}
}

// prKey is a pull request of one of the window's projects.
type prKey struct {
	path   string
	number int
}

// prBoxes are what was typed into one pull request and not sent: its comment,
// its review's summary and the pending comment being reworded.
type prBoxes struct {
	comment, summary widget.Editor
	pending          pendingEdit
}

// swapBoxes stows the boxes of the pull request in view and brings back n's.
func (p *pullsScreen) swapBoxes(n int) {
	v, path := &p.view, p.project.Path
	if p.selected != 0 {
		p.lastRead[path] = p.selected
		p.unsent[prKey{path, p.selected}] = &prBoxes{v.talk.comment, v.submit.summary, v.talk.pendingEdit}
	}
	in := p.unsent[prKey{path, n}]
	if in == nil {
		in = &prBoxes{}
	}
	v.talk.comment, v.submit.summary, v.talk.pendingEdit = in.comment, in.summary, in.pending
	delete(p.unsent, prKey{path, n})
}

// boxesOf is where the boxes of path's pull request number are now, on screen
// or stowed: what a write that lands after the person moved on has to empty.
func (p *pullsScreen) boxesOf(path string, number int) (comment, summary *widget.Editor) {
	if path == p.project.Path && number == p.selected {
		return &p.view.talk.comment, &p.view.submit.summary
	}
	if b := p.unsent[prKey{path, number}]; b != nil {
		return &b.comment, &b.summary
	}
	return new(widget.Editor), new(widget.Editor)
}

// pullDrafts is what a project's pull requests hold unsent besides their
// boxes, or sent and not yet answered.
type pullDrafts struct {
	edit editState
	// The Files tab's: its batch, with the note and the send in flight, and
	// the cards, with the line comments open in them.
	batch    commentBatch
	cardsFor string
	cards    map[string]*fileCard
	order    []string
}

// swapDrafts stows what the project at from left and brings back to's.
func (p *pullsScreen) swapDrafts(from, to string) {
	v := &p.view
	out := &pullDrafts{edit: v.edit}
	in := p.drafts[to]
	if in == nil {
		in = &pullDrafts{}
	}
	v.edit = in.edit
	if f := v.files; f != nil {
		out.batch, out.cardsFor, out.cards, out.order = f.batch, f.cardsFor, f.cards, f.order
		f.batch, f.cardsFor, f.cards, f.order = in.batch, in.cardsFor, in.cards, in.order
		f.list.Position = layout.Position{}
		f.memo.Drop()
	}
	delete(p.drafts, to)
	p.drafts[from] = out
}

// setCodeFont redraws the Files tab's cards, the other projects' too, which
// keep the diffs they were built with.
func (p *pullsScreen) setCodeFont(family string, size unit.Sp) error {
	f := p.view.files
	changed := family != f.family || size != f.size
	if err := f.setFont(family, size); err != nil || !changed {
		return err
	}
	for _, d := range p.drafts {
		dropViews(d.cards)
	}
	return nil
}

// editOf is where path's title and description edit is now, on screen or
// stowed: what a save that lands after a project switch has to close.
func (p *pullsScreen) editOf(path string) *editState {
	if d := p.drafts[path]; d != nil {
		return &d.edit
	}
	return &p.view.edit
}

// startOn drops what the screen holds of the project it leaves, so none of it
// shows or acts on project.
func (p *pullsScreen) startOn(project backend.Project) {
	p.swapDrafts(p.project.Path, project.Path)
	p.selectPR(0)
	p.cursor, p.keyed, p.state = 0, false, pullsOpen
	p.query.SetText("")
	p.stateMenu = ui.MenuState{}
	p.rows.Position = layout.Position{}
	p.rowClicks = map[int]*ui.Clickable{}
	p.account.startOn(project.ID)
	p.confirm.drop()
	p.view.startOn(project.Path)
}

// startOn leaves the pull request view as a first visit finds it.
func (v *pullView) startOn(path string) {
	v.at = path
	v.tabs = ui.TabsState{}
	v.panel.Position, v.panelAt = layout.Position{}, panelAt{}
	v.conflictsRows.Position = layout.Position{}
	v.log.close()
	v.pick = commitPick{}
	v.moreMenu, v.mergeMenu, v.submit.menu = ui.MenuState{}, ui.MenuState{}, ui.MenuState{}
	v.conflictsPanel = ui.DropdownPanelState{}
	v.submit.verdict, v.submit.dialog = "", ui.DialogState{}
	v.mergeEdit.open, v.mergeEdit.dialog = false, ui.DialogState{}
	v.talk.deleting, v.talk.deleteDialog = nil, ui.DialogState{}
	v.talk.showResolved.Value = false
	v.talk.menus = map[string]*ui.MenuState{}
	v.tree.closed = map[string]bool{}
	v.tree.builtFor = ""
	v.tree.rows.List.Position = layout.Position{}
	v.tree.active, v.tree.clicked = "", ""
}

func (a *accountPicker) startOn(projectID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.on, a.pick, a.saving, a.saveErr = projectID, "", false, ""
	a.panel = ui.DropdownPanelState{}
}

func (c *removeConfirm) drop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open, c.dialog = false, ui.DialogState{}
}
