package main

import (
	"context"
	"sync"

	"gioui.org/layout"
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
	browse  ui.Clickable
	menu    ui.MenuState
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

// use wears a pack's theme id at once, Auto light/dark left as it is.
func (p *themePicker) use(id, name string) { p.wear(p.look.choose, id, name) }

// useNamed wears the theme picked by name, turning Auto off if it has to.
func (p *themePicker) useNamed(id, name string) { p.wear(p.look.chooseNamed, id, name) }

// wear chooses id, and the toast that says so switches back.
func (p *themePicker) wear(choose func(string), id, name string) {
	before := p.look.view()
	choose(id)
	p.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("settings.themesPage.nowUsing", i18n.Args{"name": name}),
		Action: &ui.ToastButton{Label: i18n.T("settings.themesPage.switchBack"), OnClick: func() { p.look.restore(before.selected, before.followSystem) }}})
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

// noPairReason is why Auto light/dark is off, "" while it can be turned on.
func noPairReason(v appearanceView) string {
	e, ok := themeByID(v.themes, v.selected)
	if !ok || selectedPair(v) != "" {
		return ""
	}
	if e.light() {
		return i18n.T("settings.themesPage.noDark", i18n.Args{"name": e.def.Name})
	}
	return i18n.T("settings.themesPage.noLight", i18n.Args{"name": e.def.Name})
}

// themeChoice is one entry of the Theme row's select.
type themeChoice struct{ id, name string }

// themeChoices lists the installed themes and names the chosen one. The bundled
// two are one, lich, while the OS picks between them.
func themeChoices(v appearanceView) (choices []themeChoice, current string) {
	for _, e := range v.themes {
		id, name := e.def.ID, e.def.Name
		if id == themeDark || id == themeLight {
			name = lichPackKey + " " + name
			if v.followSystem {
				if id == themeLight {
					continue
				}
				name = lichPackKey
			}
		}
		choices = append(choices, themeChoice{id, name})
		if id == v.selected || v.followSystem && id == themeDark && v.selected == themeLight {
			current = name
		}
	}
	return choices, current
}

// themeControl is the Theme row's: Browse themes, then the installed themes.
func (s *settingsScreen) themeControl(gtx C, th *ui.Theme) D {
	p := s.theme
	if p.browse.Clicked(gtx) {
		s.openPage(sectionThemes, "")
		gtx.Execute(op.InvalidateCmd{})
	}
	browse := th.Button(&p.browse, i18n.T("settings.themesPage.browse"))
	browse.Variant, browse.Size = ui.VariantSecondary, ui.SizeSM
	v := p.look.view()
	choices, current := themeChoices(v)
	entries := make([]ui.MenuEntry, len(choices))
	for i, c := range choices {
		choose := p.look.chooseNamed
		// With Auto on the dark entry is lich itself, which names no scheme.
		if c.id == themeDark && v.followSystem {
			choose = p.look.choose
		}
		entries[i] = ui.MenuEntry{Kind: ui.MenuRadioItem, Label: c.name, Checked: c.name == current, OnClick: func() { choose(c.id) }}
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(browse.Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			return th.DropdownMenu(s.root, &p.menu, entries).Layout(gtx, func(gtx C) D { return fontTrigger(gtx, th, current) })
		}),
	)
}

// themeAutoControl is the Auto light/dark row's switch.
func (s *settingsScreen) themeAutoControl(gtx C, th *ui.Theme) D {
	return s.theme.followSwitch(gtx, th, s.theme.look.view())
}
