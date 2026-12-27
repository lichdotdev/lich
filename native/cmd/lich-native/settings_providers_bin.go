package main

import (
	"log"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBinBrowse = icons.Lucide("folder-open")
	icBinOK     = icons.Lucide("check")
	icBinFailed = icons.Lucide("x")
	icBinWarn   = icons.Lucide("triangle-alert")
)

// binGlyphSize is the verdict's size-3.5.
var binGlyphSize = ui.Space(3.5)

// binInput is the Binary block's path field. The field and the stored path
// are one value: what is typed is written on every keystroke, and a stored
// value that moved under it (Use Global, another provider) is put in the
// field.
type binInput struct {
	editor  widget.Editor
	browse  ui.Clickable
	started bool
	// provider, scope and text are what the field was last made equal to.
	provider, scope, text string
}

// sync reconciles the field with stored, the path of provider's layer in
// scope. It reports the text the user just typed, when they did.
func (b *binInput) sync(provider, scope, stored string) (typed string, edited bool) {
	if !b.started {
		b.editor.SingleLine, b.started = true, true
	}
	if b.provider != provider || b.scope != scope {
		b.provider, b.scope, b.text = provider, scope, stored
		b.editor.SetText(stored)
		return "", false
	}
	if cur := b.editor.Text(); cur != b.text {
		b.text = cur
		return cur, true
	}
	if stored != b.text {
		b.text = stored
		b.editor.SetText(stored)
	}
	return "", false
}

// projectOffOf is the project's stored switch parking its binary, read once
// per visit: it is not a setting the pane lists, so loadScopedValues does not
// read it.
func (p *providerSettings) projectOffOf(s *settingsScreen, scope, kind string) bool {
	if globalScope(scope) {
		return false
	}
	v, ok := p.projectOff.get(&p.mu, scope+"\x00"+kind, s.invalidate, func() (string, bool) {
		v, err := s.client.For(scope).GetSetting(s.ctx, providerBinOffKey(kind), scope)
		if err != nil {
			log.Printf("settings: read %s: %v", providerBinOffKey(kind), err)
			return "", false
		}
		return v, true
	})
	return ok && v == "true"
}

// check is what bin resolves to as a spawn would, ok false until the backend
// answered. One question per distinct string, so a path typed one letter at a
// time is asked once per letter and never twice.
func (p *providerSettings) check(s *settingsScreen, bin string) (backend.BinaryCheck, bool) {
	client := s.machine()
	return p.checks.get(&p.mu, bin, s.invalidate, func() (backend.BinaryCheck, bool) {
		c, err := client.Verify(s.ctx, bin)
		if err != nil {
			log.Printf("settings: verify %s: %v", bin, err)
			return c, false
		}
		return c, true
	})
}

// writeBin stores the path of provider's layer in scope. A path typed or
// picked is meant to be used, so a parked layer is put back with it: this
// window has no switch to do that with.
func (s *settingsScreen) writeBin(m providersMachine, kind, scope, value string) {
	s.writeBinLayer(kind, scope, value, s.binParked(m, kind, scope))
}

func (s *settingsScreen) binParked(m providersMachine, kind, scope string) bool {
	if globalScope(scope) {
		return m.globals[providerBinOffKey(kind)] == "true"
	}
	return s.providers.projectOffOf(s, scope, kind)
}

func (s *settingsScreen) writeBinLayer(kind, scope, value string, parked bool) {
	changed := s.changedOn(scope)
	if !s.writeProviderKey(providerBinKey(kind), scope, value, changed) || value == "" || !parked {
		return
	}
	s.writeProviderKey(providerBinOffKey(kind), scope, "", changed)
	if !globalScope(scope) {
		p := &s.providers
		p.mu.Lock()
		p.projectOff.put(scope+"\x00"+kind, "")
		p.mu.Unlock()
	}
}

// pickBin asks for the binary of p's layer in scope, parked as it was when the
// picker opened.
func (s *settingsScreen) pickBin(p providerInfo, scope string, parked bool) {
	file, err := s.client.PickFile(s.ctx, i18n.T("settings.providerBinary.pickTitle", i18n.Args{"provider": p.name}))
	if err != nil {
		log.Printf("settings: pick %s binary: %v", p.id, err)
		title := i18n.T("settings.settingsProvidersBin.pickFailed", i18n.Args{"error": backend.ErrorText(err)})
		s.theme.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: title})
		return
	}
	if file != "" {
		s.writeBinLayer(p.id, scope, file, parked)
		s.invalidate()
	}
}

// binBlock is ProviderBinary, simplified to one row: the path of the open
// scope's layer, a picker, and what a session would spawn. The project's
// layer and Global's are the scope selector's, not two fields.
func (s *settingsScreen) binBlock(gtx C, th *ui.Theme, values scopedValues, m providersMachine, p providerInfo, first bool) D {
	pr := &s.providers
	e := settingEntry{titleKey: "settings.providerBinary.title", key: providerBinKey(p.id), scope: scopeOverridable}
	r := s.providerRow(gtx, e, values)
	name := s.scopeName()
	r.description = i18n.T("settings.providerBinary.description")
	if s.inProject() {
		r.description = i18n.T("settings.providerBinary.descriptionProject", i18n.Args{"name": name})
	}
	r.globalValue = m.globals[providerBinKey(p.id)]
	if r.globalValue == "" {
		r.globalValue = binGlobalPath
	}

	project, global := s.binLayers(values, m, p.id)
	stored := global.bin
	if s.inProject() {
		stored = project.bin
	}
	if typed, edited := pr.bin.sync(p.id, s.scope, stored); edited {
		s.writeBin(m, p.id, s.scope, typed)
		if !s.inProject() {
			global.bin = typed
		} else {
			project.bin = typed
		}
	}
	if pr.bin.browse.Clicked(gtx) {
		go s.pickBin(p, s.scope, s.binParked(m, p.id, s.scope))
	}

	scope, configured, asked := spawnedBin(project, global, p.binary)
	check, known := pr.check(s, asked)
	versions, _ := pr.versionsOf(s, p.id, asked)
	source := parkedLabel(scope, project, global, name)
	return r.layoutBlock(gtx, th, first, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return s.binField(gtx, th, p) }),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D {
				return binVerdict(gtx, th, check, known, asked, configured, versions.version, binSource(scope, name)+source)
			}),
			layout.Rigid(func(gtx C) D { return binProblem(gtx, th, check, known, asked) }),
			layout.Rigid(func(gtx C) D { return binAlsoOnPathLine(gtx, th, versions.others(check.Path)) }),
		)
	})
}

// binLayers are provider kind's configurable layers as the open scope sees
// them: the project's (zero on Global) and Global's.
func (s *settingsScreen) binLayers(values scopedValues, m providersMachine, kind string) (project, global binLayer) {
	global = binLayer{bin: m.globals[providerBinKey(kind)], off: m.globals[providerBinOffKey(kind)] == "true"}
	if s.inProject() {
		stored, _ := values.set(providerBinKey(kind), s.scope)
		project = binLayer{bin: stored, off: s.providers.projectOffOf(s, s.scope, kind)}
	}
	return project, global
}

// spawnedBin is the layer that wins, the path it holds ("" when $PATH wins)
// and what a spawn resolves: that path, else the provider's own binary name.
func spawnedBin(project, global binLayer, binary string) (scope, configured, asked string) {
	scope = winningBinScope(project, global)
	configured = configuredBin(scope, project, global)
	asked = configured
	if asked == "" {
		asked = binary
	}
	return scope, configured, asked
}

// binAlsoOnPathLine is the muted sentence naming the other versions $PATH
// holds, nothing when it holds none.
func binAlsoOnPathLine(gtx C, th *ui.Theme, others []backend.ProviderBinary) D {
	line := alsoOnPathLine(others)
	if line == "" {
		return D{}
	}
	return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return th.Text(ui.TextXS, line).Muted().Wrapped().Layout(gtx)
	})
}

func (s *settingsScreen) binField(gtx C, th *ui.Theme, p providerInfo) D {
	b := &s.providers.bin
	field := th.Input(&b.editor, p.binary)
	field.Mono, field.Height, field.TextSize = true, settingsControlH, ui.TextXS
	if s.shownServer != "" {
		// The file dialog browses this computer, not the server.
		return field.Layout(gtx)
	}
	browse := th.Button(&b.browse, i18n.T("settings.providerBinary.browse"))
	browse.Variant, browse.Size, browse.Icon = ui.VariantGhost, ui.SizeSM, icBinBrowse
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, field.Layout),
		ui.Gap(2),
		layout.Rigid(browse.Layout),
	)
}

// binSource names where the winning path came from, in the line under the
// field where the layers themselves are not on screen.
func binSource(scope, projectName string) string {
	switch scope {
	case binScopeProject:
		if projectName == "" {
			return i18n.T("settings.providerBinary.sourceProject")
		}
		return i18n.T("settings.providerBinary.sourceProjectNamed", i18n.Args{"name": projectName})
	case binScopeGlobal:
		return i18n.T("settings.providerBinary.sourceGlobal")
	}
	return i18n.T("settings.providerBinary.sourcePath")
}

// binVerdict is the glyph of what the path resolves to, the executable it
// resolved to, the version it reports and where it came from. Nothing is drawn for the glyph while a
// check is in flight, so a field being typed into does not blink.
func binVerdict(gtx C, th *ui.Theme, check backend.BinaryCheck, known bool, asked, configured, version, source string) D {
	path := check.Path
	if path == "" {
		path = configured
	}
	if path == "" {
		path = asked
	}
	children := []layout.FlexChild{}
	switch {
	case known && check.Failed():
		children = append(children, layout.Rigid(func(gtx C) D { return icBinFailed.Layout(gtx, binGlyphSize, th.Destructive) }), ui.Gap(1.5))
	case known && check.Status == backend.CheckOK:
		children = append(children, layout.Rigid(func(gtx C) D { return icBinOK.Layout(gtx, binGlyphSize, th.TonePass) }), ui.Gap(1.5))
	}
	children = append(children,
		layout.Rigid(th.Text(ui.TextXS, path).Mono().Layout),
	)
	if version != "" && known && check.Status == backend.CheckOK {
		children = append(children, ui.Gap(1.5), layout.Rigid(th.Text(ui.TextXS, version).Mono().Muted().Layout))
	}
	children = append(children,
		ui.Gap(1.5),
		layout.Flexed(1, th.Text(ui.TextXS, "· "+source).Muted().Layout),
	)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// binProblem is the sentence under a binary a session cannot start from: what
// is wrong and what will happen.
func binProblem(gtx C, th *ui.Theme, check backend.BinaryCheck, known bool, asked string) D {
	if !known || !check.Failed() {
		return D{}
	}
	text := binCheckLabel(check, asked) + " — " + binCheckDetail(check)
	return layout.Inset{Top: ui.Space(3)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: unit.Dp(2)}.Layout(gtx, func(gtx C) D { return icBinWarn.Layout(gtx, binGlyphSize, th.Destructive) })
			}),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D { return th.Text(ui.TextXS, text).In(th.Destructive).Wrapped().Layout(gtx) }),
		)
	})
}
