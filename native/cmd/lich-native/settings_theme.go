package main

import (
	"context"
	"sync"

	"gioui.org/op"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icTriangleAlert = icons.Lucide("triangle-alert")
	icThemesBrowse  = icons.Lucide("paintbrush")
	icTrash         = icons.Lucide("trash-2")
)

// themePicker is the window's themes as the screens show them: Settings ›
// Interface's two rows and the Marketplace's Themes page, with its dialogs.
type themePicker struct {
	ctx     context.Context
	client  *backend.Client
	look    *appearance
	toaster *ui.Toaster
	root    *ui.Root
	catalog *themeCatalogStore

	follow  ui.SwitchState
	dialogs themeDialogs
	page    themesPageState
	looks   map[string]themeLook
	bar     themeTrialBar

	mu    sync.Mutex
	tasks themeTasks
}

func newThemePicker(ctx context.Context, c *backend.Client, look *appearance, toaster *ui.Toaster, root *ui.Root) *themePicker {
	return &themePicker{ctx: ctx, client: c, look: look, toaster: toaster, root: root}
}

// lookOf is e as a picture of it is drawn, kept while the theme stays the same.
func (p *themePicker) lookOf(e themeEntry) themeLook {
	key := e.def.ID + "\x00" + e.def.Name
	if e.def.Source != nil {
		key += "\x00" + e.def.Source.Version
	}
	if e.def.Latest != nil {
		key += "\x00" + e.def.Latest.Version
	}
	if l, ok := p.looks[key]; ok {
		return l
	}
	l, err := readLook(e.def)
	if err != nil {
		l = themeLook{themeEntry: e}
	}
	if p.looks == nil {
		p.looks = map[string]themeLook{}
	}
	p.looks[key] = l
	return l
}

// use wears the theme id at once, and the toast that says so switches back.
func (p *themePicker) use(id, name string) {
	before := p.look.view().selected
	p.look.choose(id)
	p.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("settings.themesPage.nowUsing", i18n.Args{"name": name}),
		Action: &ui.ToastButton{Label: i18n.T("settings.themesPage.switchBack"), OnClick: func() { p.look.choose(before) }}})
}

// followSwitch turns following the OS to the chosen theme's pair on and off.
// A theme with no pair has nothing to follow to.
func (p *themePicker) followSwitch(gtx C, th *ui.Theme, v appearanceView) D {
	if p.follow.Update(gtx) {
		p.look.setFollowSystem(p.follow.Value)
		gtx.Execute(op.InvalidateCmd{})
	}
	p.follow.Value = v.followSystem && selectedPair(v) != ""
	sw := th.Switch(&p.follow)
	sw.Disabled = selectedPair(v) == ""
	return sw.Layout(gtx)
}

// selectedPair is the id of the chosen theme's pair, "" for none.
func selectedPair(v appearanceView) string {
	e, ok := themeByID(v.themes, v.selected)
	if !ok {
		return ""
	}
	pair, ok := pairOf(e, v.themes)
	if !ok {
		return ""
	}
	return pair.def.ID
}
