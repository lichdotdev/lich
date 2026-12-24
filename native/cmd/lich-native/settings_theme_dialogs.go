package main

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// importPlaceholder is the repository field's example, a URL and no prose.
const importPlaceholder = "https://github.com/you/lich-themes.git"

var (
	icFileJSON = icons.Lucide("file-braces") // lucide-react FileJson
	icDownload = icons.Lucide("download")
)

// themeDialogs is the widget state of the three confirmations.
type themeDialogs struct {
	remove, overwrite, pack ui.DialogState
	cancel, confirm         [3]ui.Clickable
}

// layoutThemesDialogs draws the themes' confirmations.
func (s *settingsScreen) layoutThemesDialogs(gtx C, th *ui.Theme) {
	s.theme.layoutDialogs(gtx, th)
}

// layoutDialogs draws the picker's dialogs. The window lays it out with
// its own constraints, before the content, as every dialog is.
func (p *themePicker) layoutDialogs(gtx C, th *ui.Theme) {
	t := p.snapshot()
	d := &p.dialogs
	dismiss := func(change func(t *themeTasks)) func() { return func() { p.with(change) } }
	removal := confirmSpec{state: &d.remove, slot: 0, open: t.removal != nil, action: i18n.T("settings.extensionsSettings.remove"),
		closed: dismiss(func(t *themeTasks) { t.removal = nil })}
	if t.removal != nil {
		removal.title = i18n.T("settings.extensionsSettings.removeTitle", i18n.Args{"name": t.removal.name})
		removal.desc = t.removal.description
	}
	if p.confirmDialog(gtx, th, removal) {
		p.removeThemes(*t.removal)
	}
	overwrite := confirmSpec{state: &d.overwrite, slot: 1, open: t.overwrite != nil, title: i18n.T("settings.appearanceSettings.replaceThemeTitle"), action: i18n.T("settings.appearanceSettings.replaceTheme"),
		closed: dismiss(func(t *themeTasks) { t.overwrite = nil })}
	if t.overwrite != nil {
		overwrite.desc = i18n.T("settings.appearanceSettings.replaceThemeDescription", i18n.Args{"id": t.overwrite.id})
	}
	if p.confirmDialog(gtx, th, overwrite) {
		p.overwriteFile(*t.overwrite)
	}
	pack := confirmSpec{state: &d.pack, slot: 2, open: t.pack != nil, busy: t.importing, title: i18n.T("settings.appearanceSettings.replaceThemesTitle"),
		desc: i18n.T("settings.appearanceSettings.replaceThemesDescription", i18n.Args{"themes": joinConflicts(t.pack)}), action: i18n.T("settings.appearanceSettings.replaceThemes"),
		closed: dismiss(func(t *themeTasks) { t.pack = nil })}
	if p.confirmDialog(gtx, th, pack) {
		p.replacePack(*t.pack)
	}
}

// confirmSpec is one ConfirmDialog: slot picks its buttons' state, busy
// disables its action, closed runs on Cancel and on any dismissal.
type confirmSpec struct {
	state               *ui.DialogState
	slot                int
	open, busy          bool
	title, desc, action string
	closed              func()
}

// confirmDialog is ConfirmDialog: Cancel and one destructive action at
// sm:max-w-xl. It reports whether the action was pressed.
func (p *themePicker) confirmDialog(gtx C, th *ui.Theme, c confirmSpec) bool {
	if !c.open && !c.state.Animating(gtx) {
		return false
	}
	d := &p.dialogs
	pressed := d.confirm[c.slot].Clicked(gtx) && c.open && !c.busy
	if d.cancel[c.slot].Clicked(gtx) {
		c.closed()
	}
	on := th.On(th.Popover)
	cancel := on.Button(&d.cancel[c.slot], i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	confirm := on.Button(&d.confirm[c.slot], c.action)
	confirm.Variant, confirm.Disabled = ui.VariantDestructive, c.busy
	dlg := th.Dialog(c.state, c.open, c.title, c.desc)
	dlg.MaxWidth = ui.DialogWidthXL
	dlg.Actions = []layout.Widget{cancel.Layout, confirm.Layout}
	if dlg.Layout(gtx) {
		c.closed()
	}
	return pressed
}

// themeInstallFrom is Install from… and its panel: a repository to clone, or
// a single file through the backend's picker, and the template to start one
// from.
func (s *settingsScreen) themeInstallFrom(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		p := s.theme
		g := &p.page
		t := p.snapshot()
		if t.closePanel {
			p.with(func(t *themeTasks) { t.closePanel = false })
			g.url.SetText("")
		}
		if t.closePanel || t.overwrite != nil || t.pack != nil {
			g.installPanel.Close()
		}
		pop := th.DropdownPanel(s.root, &g.installPanel, extensionInstallPanelW, func(gtx C, th *ui.Theme) D {
			return layout.UniformInset(extensionInstallPanelPad).Layout(gtx, func(gtx C) D { return p.installSources(gtx, th) })
		})
		pop.AlignEnd = true
		open := th.Button(&g.installFrom, i18n.T("settings.themesPage.installFrom"))
		open.Size, open.Lit = ui.SizeSM, g.installPanel.Opened()
		return pop.Layout(gtx, open.Layout)
	}
}

// installSources is the panel: from a repository over from a file.
func (p *themePicker) installSources(gtx C, th *ui.Theme) D {
	g := &p.page
	busy := p.snapshot().importing
	url := strings.TrimSpace(g.url.Text())
	g.url.Submit = true
	submitted := false
	for {
		ev, more := g.url.Update(gtx)
		if !more {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	if (g.install.Clicked(gtx) || submitted) && url != "" && !busy {
		p.installRepository(url, false)
	}
	if g.choose.Clicked(gtx) && !busy {
		p.chooseFile()
	}
	if g.tpl.Clicked(gtx) && !busy {
		p.saveTemplate()
	}
	repository := installSource{title: i18n.T("settings.themesPage.fromRepo"), description: i18n.T("settings.themesPage.repoHint"),
		control: func(gtx C) D {
			install := th.Button(&g.install, i18n.T("settings.importThemeDialog.install"))
			if busy {
				install.Text = i18n.T("settings.importThemeDialog.installing")
			}
			install.Size, install.Disabled = ui.SizeSM, url == "" || busy
			field := th.Input(&g.url, importPlaceholder)
			field.Mono, field.TextSize, field.Disabled, field.Height = true, ui.TextXS, busy, extensionFieldH
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, field.Layout), ui.Gap(2), layout.Rigid(install.Layout))
		}}
	file := installSource{title: i18n.T("settings.themesPage.fromFile"), description: i18n.T("settings.importThemeDialog.fileHint"),
		control: func(gtx C) D {
			choose := th.Button(&g.choose, i18n.T("settings.importThemeDialog.chooseFile"))
			choose.Size, choose.Icon, choose.Disabled = ui.SizeSM, icFileJSON, busy
			template := th.Button(&g.tpl, i18n.T("settings.importThemeDialog.downloadTemplate"))
			template.Variant, template.Size, template.Disabled = ui.VariantGhost, ui.SizeSM, busy
			return layout.Flex{}.Layout(gtx, layout.Rigid(choose.Layout), ui.Gap(2), layout.Rigid(template.Layout))
		}}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return repository.layout(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: 2 * extensionSourceGap}.Layout),
		layout.Rigid(func(gtx C) D { return file.layout(gtx, th) }),
	)
}
