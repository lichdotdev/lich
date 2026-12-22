package main

import (
	"image/color"
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The pane's views, in the order of their tabs.
const (
	extensionsViewInstalled = iota
	extensionsViewCatalog
)

// openingView is the tab the section opens on: what is installed, or the
// catalog while nothing is.
func (p *extensionsSettings) openingView() int {
	if p.store != nil && len(p.store.all()) > 0 {
		return extensionsViewInstalled
	}
	return extensionsViewCatalog
}

// extensionsTabs is Installed and Catalog, on the title's line. The view was
// built from the tab before this lays out, so a change here asks for the
// frame that shows it.
func (s *settingsScreen) extensionsTabs(th *ui.Theme, list []backend.Extension) layout.Widget {
	return func(gtx C) D {
		p := &s.extensions
		d := th.Tabs(&p.view,
			ui.TabsTrigger{Text: i18n.T("settings.extensionsSettings.installedTab"), Trailing: installedMark(th, list)},
			ui.TabsTrigger{Text: i18n.T("settings.extensionsSettings.catalog.title")},
		).Layout(gtx)
		if p.view.Changed() {
			p.awaiting = false
			gtx.Execute(op.InvalidateCmd{})
		}
		return d
	}
}

// installedActions are the Installed view's buttons at the end of the title's
// line.
func (s *settingsScreen) installedActions(gtx C, th *ui.Theme, list []backend.Extension) []layout.FlexChild {
	p := &s.extensions
	var actions []layout.FlexChild
	if slices.ContainsFunc(list, func(e backend.Extension) bool { return e.Release != "" }) {
		if p.check.Clicked(gtx) {
			s.checkExtensionUpdates()
		}
		check := th.Button(&p.check, i18n.T("settings.extensionsSettings.checkUpdates"))
		check.Variant, check.Size, check.Icon = ui.VariantGhost, ui.SizeSM, icExtensionCheck
		if p.snapshot().checking {
			check.Text, check.Disabled = i18n.T("settings.extensionsSettings.checkingUpdates"), true
		}
		actions = append(actions, layout.Rigid(check.Layout), ui.Gap(2))
	}
	if p.folder.Clicked(gtx) {
		go s.openExtensionsFolder()
	}
	open := th.Button(&p.folder, i18n.T("settings.extensionsSettings.openFolder"))
	open.Variant, open.Size, open.Icon = ui.VariantGhost, ui.SizeSM, icExtensionsFolder
	return append(actions, layout.Rigid(open.Layout), ui.Gap(2))
}

// installedMark is what follows the Installed tab's name: how many there are
// and the dot of installedAttention; nothing with none installed.
func installedMark(th *ui.Theme, list []backend.Extension) layout.Widget {
	if len(list) == 0 {
		return nil
	}
	return func(gtx C) D {
		mark := []layout.FlexChild{layout.Rigid(th.Text(ui.Text2XS, strconv.Itoa(len(list))).Mono().In(th.Faint()).Layout)}
		if tone, ok := installedAttention(th, list); ok {
			mark = append(mark, ui.Gap(1.5), layout.Rigid(func(gtx C) D { return ui.StatusDot(gtx, tone) }))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, mark...)
	}
}

// installedAttention is the tone of the dot that calls to the Installed tab
// from the catalog: destructive when an extension failed, is invalid or was
// taken out of the catalog, else the wait tone when one has an update.
func installedAttention(th *ui.Theme, list []backend.Extension) (color.NRGBA, bool) {
	update := false
	for _, e := range list {
		if e.Revoked != "" || e.Status == api.ExtensionFailed || e.Status == api.ExtensionInvalid {
			return th.Destructive, true
		}
		update = update || e.Latest != ""
	}
	return th.ToneWait, update
}
