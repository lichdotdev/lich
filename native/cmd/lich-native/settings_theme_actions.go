package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// themeRemoval is a pack the remove confirmation names, and its themes.
type themeRemoval struct {
	name, description string
	ids               []string
}

// themeFile is a picked file whose id is already taken.
type themeFile struct{ path, id string }

// packConflict is a repository, or a listed pack (catalogID), whose install
// found ids already taken.
type packConflict struct {
	url, catalogID string
	conflicts      []string
}

// themeTasks is the picker's state that the backend's answers change from
// their goroutines; it is read and written under themePicker.mu.
type themeTasks struct {
	importing  bool   // a clone, a catalog install or a file import is running
	updating   string // the theme an update is running for
	checking   bool   // a check for newer pack versions is running
	closePanel bool   // an install from the panel went through
	removal    *themeRemoval
	overwrite  *themeFile
	pack       *packConflict
}

func (p *themePicker) snapshot() themeTasks {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tasks
}

func (p *themePicker) with(change func(t *themeTasks)) {
	p.mu.Lock()
	change(&p.tasks)
	p.mu.Unlock()
	p.look.invalidate()
}

func (p *themePicker) success(title string) {
	p.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: title})
}

func (p *themePicker) fail(title string) {
	p.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: title})
}

// failedWith is the {error} argument of a failure message, in the backend's
// own words.
func failedWith(err error) i18n.Args { return i18n.Args{"error": backend.ErrorText(err)} }

// reloadThemes rereads the list after a change, so the page and the window
// follow it at once.
func (p *themePicker) reloadThemes() {
	if err := p.look.reload(); err != nil {
		p.fail(i18n.T("settings.settingsThemeActions.reloadFailed", failedWith(err)))
	}
}

func (p *themePicker) askRemove(r themeRemoval) {
	p.with(func(t *themeTasks) { t.removal = &r })
}

// installRepository installs the themes of the repository at url: a conflict
// asks before replacing, anything else closes the panel with a toast.
func (p *themePicker) installRepository(url string, overwrite bool) {
	p.with(func(t *themeTasks) { t.importing = true })
	go func() {
		res, err := p.client.InstallThemes(p.ctx, url, overwrite)
		p.with(func(t *themeTasks) {
			t.importing = false
			if err != nil {
				return
			}
			t.closePanel, t.pack = true, nil
			if len(res.Conflicts) > 0 {
				t.pack = &packConflict{url: url, conflicts: res.Conflicts}
			}
		})
		switch {
		case err != nil:
			p.fail(i18n.T("settings.appearanceSettings.installFailed", failedWith(err)))
		case len(res.Conflicts) == 0:
			p.success(i18n.T("settings.appearanceSettings.installed", i18n.Args{"count": len(res.Themes), "pack": res.Pack, "version": res.Version}))
			p.reloadThemes()
		}
	}()
}

// chooseFile picks a theme file through the backend's picker and imports
// it; an id already taken asks before replacing.
func (p *themePicker) chooseFile() {
	p.with(func(t *themeTasks) { t.importing = true })
	go func() {
		defer p.with(func(t *themeTasks) { t.importing = false })
		path, err := p.client.PickFile(p.ctx, i18n.T("settings.appearanceSettings.importPickTitle"))
		if err != nil {
			p.fail(i18n.T("settings.appearanceSettings.importFailed", failedWith(err)))
		}
		if err != nil || path == "" {
			return
		}
		res, err := p.client.ImportTheme(p.ctx, path, false)
		if err != nil {
			p.fail(i18n.T("settings.appearanceSettings.importFailed", failedWith(err)))
			return
		}
		p.with(func(t *themeTasks) {
			t.closePanel = true
			if res.NeedsOverwrite {
				t.overwrite = &themeFile{path: path, id: res.Theme.ID}
			}
		})
		if !res.NeedsOverwrite {
			p.success(i18n.T("settings.appearanceSettings.imported", i18n.Args{"name": res.Theme.Name}))
			p.reloadThemes()
		}
	}()
}

func (p *themePicker) overwriteFile(f themeFile) {
	go func() {
		res, err := p.client.ImportTheme(p.ctx, f.path, true)
		if err != nil {
			p.fail(i18n.T("settings.appearanceSettings.importFailed", failedWith(err)))
			return
		}
		p.with(func(t *themeTasks) { t.overwrite = nil })
		p.success(i18n.T("settings.appearanceSettings.imported", i18n.Args{"name": res.Theme.Name}))
		p.reloadThemes()
	}()
}

func (p *themePicker) updateTheme(id string) {
	p.with(func(t *themeTasks) { t.updating = id })
	go func() {
		defer p.with(func(t *themeTasks) { t.updating = "" })
		res, err := p.client.UpdateTheme(p.ctx, id)
		switch {
		case err != nil:
			p.fail(i18n.T("settings.appearanceSettings.updateFailed", failedWith(err)))
		case res.UpToDate:
			p.success(i18n.T("settings.appearanceSettings.upToDate", i18n.Args{"pack": res.Pack, "version": res.Version}))
		default:
			p.success(i18n.T("settings.appearanceSettings.updated", i18n.Args{"pack": res.Pack, "version": res.Version}))
			p.reloadThemes()
		}
	}()
}

// checkUpdates asks the backend to look for newer pack versions now. What
// it finds reaches the Installed rows through the themes; finding nothing
// says so.
func (p *themePicker) checkUpdates() {
	p.with(func(t *themeTasks) { t.checking = true })
	go func() {
		defer p.with(func(t *themeTasks) { t.checking = false })
		if err := p.client.CheckThemeUpdates(p.ctx); err != nil {
			p.fail(i18n.T("settings.themePicker.checkFailed", failedWith(err)))
			return
		}
		p.reloadThemes()
		if len(pendingThemeUpdates(p.look.view().themes)) == 0 {
			p.success(i18n.T("settings.themePicker.allUpToDate"))
		}
	}()
}

// removeThemes removes a pack's themes; removing the one in use hands the
// window back to lich's own.
func (p *themePicker) removeThemes(r themeRemoval) {
	go func() {
		v := p.look.view()
		for _, id := range r.ids {
			if err := p.client.RemoveTheme(p.ctx, id); err != nil {
				p.fail(i18n.T("settings.appearanceSettings.removeFailed", failedWith(err)))
				p.reloadThemes()
				return
			}
		}
		p.with(func(t *themeTasks) { t.removal = nil })
		if slices.Contains(r.ids, v.selected) || slices.Contains(r.ids, v.resolved.def.ID) {
			p.look.choose(themeSystem)
		}
		p.success(i18n.T("settings.appearanceSettings.removed", i18n.Args{"name": r.name}))
		p.reloadThemes()
	}()
}

func (p *themePicker) saveTemplate() {
	go func() {
		path, err := p.client.PickSaveFile(p.ctx, i18n.T("settings.appearanceSettings.templatePickTitle"), themeTemplateName)
		if err != nil {
			p.fail(i18n.T("settings.appearanceSettings.templateFailed", failedWith(err)))
		}
		if err != nil || path == "" {
			return
		}
		if err := p.client.SaveThemeTemplate(p.ctx, path); err != nil {
			p.fail(i18n.T("settings.appearanceSettings.templateFailed", failedWith(err)))
			return
		}
		p.success(i18n.T("settings.appearanceSettings.templateSaved", i18n.Args{"path": path}))
	}()
}

func joinConflicts(c *packConflict) string {
	if c == nil {
		return ""
	}
	return strings.Join(c.conflicts, ", ")
}

var flagThemePicker = flag.String("theme-picker", "", "open the Marketplace's Themes at start, for -shot: open, remove (the first imported pack) or replace")

// showThemePicker is -theme-picker.
func (u *window) showThemePicker(mode string) error {
	u.settings.openSection(sectionThemes)
	u.settings.show("", nil)
	p := u.settings.theme
	var custom []backend.Theme
	for _, e := range u.appearance.view().themes {
		if e.def.Origin == themeOriginCustom {
			custom = append(custom, e.def)
		}
	}
	switch {
	case mode == "open":
	case mode == "remove" && len(custom) > 0:
		// A row names its pack as the catalog does, so it is read first.
		cat, err := u.client.ThemeCatalog(u.ctx)
		if err != nil {
			return err
		}
		u.model.themeCatalog.set(cat)
		packs, _, _, _ := u.settings.themePacks(u.appearance.view())
		imported := slices.IndexFunc(packs, func(m marketPack) bool { return !m.bundled })
		p.askRemove(removalOf(packs[imported]))
	case mode == "replace" && len(custom) > 0 && custom[0].Source != nil:
		p.with(func(t *themeTasks) {
			t.pack = &packConflict{url: custom[0].Source.URL, conflicts: []string{custom[0].ID}}
		})
	default:
		return fmt.Errorf("-theme-picker %q: want open, or remove/replace with an imported theme", mode)
	}
	return nil
}
