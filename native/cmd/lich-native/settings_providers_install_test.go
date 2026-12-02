package main

import (
	"image"
	"testing"

	"gioui.org/f32"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// boxMissing is boxSettings with the server's detection answering codex and
// opencode as missing and installable.
func boxMissing(t *testing.T) (u *window, local *flakyBackend, box *serverBackend) {
	t.Helper()
	u, local, box = boxSettings(t)
	box.setAnswer(api.ProvidersDetect.Name, []backend.DetectedProvider{
		{ID: "codex", Name: "Codex", Installable: true},
		{ID: "opencode", Name: "OpenCode", Installable: true},
	})
	return u, local, box
}

// providersFrames draws Settings › Providers in the server's scope, its
// providers read again for what the test has the server answer.
func providersFrames(t *testing.T, u *window) *frameRig {
	t.Helper()
	s := u.settings
	s.openSection(sectionProviders)
	s.show(serverScope("box"), nil)
	if err := s.providers.book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) {
		s.root.Layout(gtx, func(gtx C) D {
			s.layout(gtx, th, nil)
			return D{Size: gtx.Constraints.Max}
		})
	})
	r.frames(3)
	return r
}

// labelled are the first glyphs of everything drawn as label, in order.
func labelled(r *frameRig, label string) (at []f32.Point) {
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			glyph := n.Desc.Bounds.Min.Add(image.Pt(2, 2))
			at = append(at, f32.Pt(float32(glyph.X), float32(glyph.Y)))
		}
	}
	return at
}

// A missing provider's Install runs on the scope's machine; while it runs it
// is Busy and every other Install waits, and a failure from that server shows
// its line with Retry, which runs it there again. This computer's store of
// the same provider is left alone.
func TestSettingsInstallsOnTheScopesMachine(t *testing.T) {
	u, local, box := boxMissing(t)
	r := providersFrames(t, u)
	install := i18n.T("settings.providerInstall.install")
	at := labelled(r, install)
	if len(at) != 2 {
		t.Fatalf("want two Install buttons, got %d:\n%s", len(at), r.drawn())
	}
	r.click(t, at[0])
	if got := box.await(t, api.ProvidersInstall.Name); got != `[{"id":"codex"}]` {
		t.Errorf("the server was asked to install %s, want codex", got)
	}
	noCall(t, local.gateBackend, api.ProvidersInstall.Name)
	if u.model.installs.of("", "codex").running || !u.model.installs.of("box", "codex").running {
		t.Error("the server's install is not kept as that server's alone")
	}

	r.frames(2)
	if !r.shows(i18n.T("settings.providerInstall.installing", i18n.Args{"percent": 0})) {
		t.Errorf("no progress drawn on the row:\n%s", r.drawn())
	}
	for _, p := range at {
		r.click(t, p)
	}
	r.frames(1)
	noCall(t, box.gateBackend, api.ProvidersInstall.Name)

	failure := "curl: (6) Could not resolve host"
	box.push <- backendEvent(api.ProviderInstallEvent.Name, api.ProviderInstall{ID: "codex", Done: true, Error: failure})
	waitFor(t, "the server's failure reached its store", func() bool { return u.model.installs.of("box", "codex").failure != "" })
	if u.model.installs.of("", "codex") != (installStep{}) {
		t.Error("the server's failure landed on this computer's install")
	}
	r.frames(2)
	if !r.shows(failure) {
		t.Errorf("the installer's line is not drawn:\n%s", r.drawn())
	}
	r.click(t, r.at(t, i18n.T("settings.providerInstall.retry")))
	if got := box.await(t, api.ProvidersInstall.Name); got != `[{"id":"codex"}]` {
		t.Errorf("Retry asked the server to install %s, want codex", got)
	}
}

// A provider lich has no install for on that machine keeps its docs link and
// gets no Install.
func TestNoInstallWithoutARecipe(t *testing.T) {
	u, _, box := boxSettings(t)
	box.setAnswer(api.ProvidersDetect.Name, []backend.DetectedProvider{
		{ID: "codex", Name: "Codex", Docs: "https://example.com/codex"},
		{ID: "opencode", Name: "OpenCode", Installable: true},
	})
	r := providersFrames(t, u)
	if at := labelled(r, i18n.T("settings.providerInstall.install")); len(at) != 1 {
		t.Errorf("%d Install buttons, want only the provider with an install", len(at))
	}
	if !r.shows(i18n.T("settings.providerDocsLink.howToInstall")) {
		t.Errorf("the provider with no install lost its docs link:\n%s", r.drawn())
	}
}

// The installs of one provider on two machines never mix.
func TestInstallsAreKeptPerMachine(t *testing.T) {
	var b installBook
	b.start("box", "codex")
	b.take("", api.ProviderInstall{ID: "codex", Done: true, Error: "no curl"})
	if !b.of("box", "codex").running || b.of("", "codex").running {
		t.Error("a step on this computer moved the server's install")
	}
	if b.running("") || !b.running("box") {
		t.Error("running reports the wrong machine")
	}
}

// A server with no provider installed turns its project's empty stage into
// the way to install one there; the install that lands brings the usual stage
// back, and a project on this computer never sees it.
func TestTheEmptyStageOfAnAgentlessServer(t *testing.T) {
	u, _, box := boxMissing(t)
	if err := u.model.providersOn("box").reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	u.showProject("p")
	if got := u.model.agentlessServer(); got != "" {
		t.Errorf("a local project's stage names server %q", got)
	}
	u.showServerProject("box")
	if got := u.model.agentlessServer(); got != "box" {
		t.Fatalf("the agentless server's project names %q", got)
	}

	r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) { noAgentOnView(gtx, th, &u.emptyInstall, "devbox") })
	r.frames(1)
	for _, label := range []string{"No agent on devbox", "Sessions here run an agent installed on devbox.", "Install an agent on devbox"} {
		if !r.shows(label) {
			t.Errorf("no %q drawn:\n%s", label, r.drawn())
		}
	}
	u.showServerProviders("box")
	if s := u.settings; !s.open || s.scope != serverScope("box") || s.section != sectionProviders {
		t.Errorf("the button opened %q on %q, want Providers in the server's scope", s.section, s.scope)
	}

	box.setAnswer(api.ProvidersDetect.Name, []backend.DetectedProvider{{ID: "codex", Name: "Codex", Installed: true, Installable: true}})
	box.push <- backendEvent(api.ProviderInstallEvent.Name, api.ProviderInstall{ID: "codex", Progress: 1, Done: true})
	waitFor(t, "the usual stage came back", func() bool { return u.model.agentlessServer() == "" })
	if got := box.await(t, api.StoreSetSetting.Name); got != `[{"key":"provider.codex.enabled","projectId":"","value":"1"}]` {
		t.Errorf("the server's install switched on %s, want codex there", got)
	}
}
