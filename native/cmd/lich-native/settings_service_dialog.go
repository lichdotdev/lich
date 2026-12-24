package main

import (
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// begin opens the dialog on v, a saved service or a new one of its project
// for an empty ID, filled with what it holds. dir is the folder it runs in.
func (p *servicesSettings) begin(v backend.Service, dir string) {
	p.open, p.focus = true, true
	p.svc, p.dir = v, dir
	p.setErr("")
	p.name.SetText(v.Name)
	p.command.SetText(v.Command)
	p.withLich.Value = v.StartWithLich
}

// layoutServiceDialog is the service's dialog: the folder it runs in, the
// name over the command, Start with lich, and Delete (for a saved service
// that is down) apart from Cancel and Save. Lay it out
// before the content, so it claims Escape ahead of anything under it.
func (s *settingsScreen) layoutServiceDialog(gtx C, th *ui.Theme) {
	p := &s.services
	if !p.open && !p.dialog.Animating(gtx) {
		return
	}
	if s.open && !s.reachable(s.shownServer) {
		s.services.open = false
		return
	}
	v := p.svc
	if p.cancel.Clicked(gtx) {
		p.open = false
	}
	if p.save.Clicked(gtx) && p.open {
		opts := api.SaveServiceOptions{ID: v.ID, ProjectID: v.ProjectID, Name: p.name.Text(), Command: p.command.Text(), StartWithLich: p.withLich.Value}
		go s.saveService(opts)
	}
	if p.del.Clicked(gtx) && p.open {
		go s.deleteService(v.ID)
	}
	p.mu.Lock()
	saving, errText := p.saving, p.err
	p.mu.Unlock()
	on := th.On(th.Popover)
	title := i18n.T("settings.servicesSettings.add")
	if v.ID != "" {
		title = i18n.T("settings.servicesSettings.editTitle", i18n.Args{"name": v.Name})
	}
	cancel := on.Button(&p.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	save := on.Button(&p.save, i18n.T("settings.servicesSettings.save"))
	save.Disabled = saving
	d := th.Dialog(&p.dialog, p.open, title, i18n.T("settings.servicesSettings.runsIn", i18n.Args{"path": p.dir}))
	if v.ID != "" && !serviceUp(v) {
		del := on.Button(&p.del, i18n.T("sidebar.services.delete"))
		del.Variant = ui.VariantDestructive
		d.Lead = del.Layout
	}
	d.Body = func(gtx C) D { return s.serviceFields(gtx, on, errText) }
	d.Actions = []layout.Widget{cancel.Layout, save.Layout}
	if d.Layout(gtx) {
		p.open = false
	}
	if p.focus && p.open {
		gtx.Execute(key.FocusCmd{Tag: &p.name})
		p.focus = false
	}
}

// serviceFields is the dialog's body.
func (s *settingsScreen) serviceFields(gtx C, th *ui.Theme, errText string) D {
	p := &s.services
	name := th.Input(&p.name, i18n.T("settings.servicesSettings.namePlaceholder"))
	command := th.Textarea(&p.command, i18n.T("settings.servicesSettings.commandPlaceholder"))
	command.Mono = true
	command.MaxHeight = ui.Space(32)
	children := []layout.FlexChild{
		layout.Rigid(serviceField(th, i18n.T("settings.servicesSettings.name"), name.Layout)),
		ui.VGap(3),
		layout.Rigid(serviceField(th, i18n.T("settings.servicesSettings.command"), func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(command.Layout), ui.VGap(1.5),
				layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.servicesSettings.commandNote")).Muted().Wrapped().Layout))
		})),
		ui.VGap(3),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextSM, i18n.T("settings.servicesSettings.startWithLich")).Layout), ui.VGap(0.5),
						layout.Rigid(th.Text(ui.TextXS, i18n.T("settings.servicesSettings.startWithLichNote")).Muted().Wrapped().Layout))
				}),
				ui.Gap(3),
				layout.Rigid(th.Switch(&p.withLich).Layout),
			)
		}),
	}
	if errText != "" {
		children = append(children, ui.VGap(3), layout.Rigid(func(gtx C) D {
			l := th.Text(ui.TextXS, errText)
			l.Color = th.Destructive
			return l.Wrapped().Layout(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// serviceField is a field under its label, the whole row wide.
func serviceField(th *ui.Theme, label string, w layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Label(label).Layout), ui.VGap(1.5), layout.Rigid(w))
	}
}

// serviceDialogOf is what the dialog opens on for id in project: the saved
// service, or a new one of the project for an empty id.
func serviceDialogOf(store *servicesStore, projectID, id string) backend.Service {
	if v, ok := store.byID(id); ok && id != "" {
		return v
	}
	return backend.Service{ProjectID: projectID}
}
