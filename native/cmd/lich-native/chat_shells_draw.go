package main

import (
	"image"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// shellGlyph is the size of a shell line's glyph.
const shellGlyph = 14

// composerShells is the shells' lines over the composer's text, nothing
// while none is listed.
func (u *window) composerShells(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	if !slices.Contains(chatShellKinds, sv.Kind) {
		return D{}
	}
	all := u.model.chat.shellsOf(sv.ID)
	shown := p.shells.shown(all)
	if len(shown) <= shellsFolded {
		p.shells.unfolded = false
	}
	listed, folded := p.shells.listed(shown)
	u.pollShells(gtx, p, sv.ID, all, listed)
	if len(listed) == 0 {
		return D{}
	}
	rows := make([]layout.FlexChild, 0, len(listed)+1)
	for _, s := range listed {
		rows = append(rows, layout.Rigid(func(gtx C) D { return u.composerShell(gtx, th, p, s) }))
	}
	if len(shown) > shellsFolded {
		rows = append(rows, layout.Rigid(func(gtx C) D { return shellsFold(gtx, th, &p.shells, folded) }))
	}
	return layout.Inset{Left: chatComposerPadX - ui.Space(1.5), Right: chatComposerPadX - ui.Space(1.5), Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// composerShell is one shell's line, and its output under it while open.
func (u *window) composerShell(gtx C, th *ui.Theme, p *chatPane, s backend.ChatShell) D {
	b := &p.shells
	r := b.row(s.ID)
	open := b.open == s.ID
	b.mu.Lock()
	out := b.outOf(s.ID).text
	b.mu.Unlock()
	line := func(gtx C) D {
		return hoverRow(gtx, th, &r.click, func(gtx C, th *ui.Theme) D { return u.shellLineOf(gtx, th, r, s, out, open) })
	}
	if !open {
		return line(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line),
		layout.Rigid(func(gtx C) D { return shellOutput(gtx, th, r, s, out) }),
	)
}

// hoverRow is a line of the composer's head, lit under the pointer.
func hoverRow(gtx C, th *ui.Theme, click *ui.Clickable, content func(gtx C, th *ui.Theme) D) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx C) D {
		on := th
		return layout.Background{}.Layout(gtx,
			func(gtx C) D {
				if !click.Hovered() {
					return D{Size: gtx.Constraints.Min}
				}
				on = th.On(th.Accent)
				return ui.Fill(gtx, th.Accent, ui.RadiusMD)
			},
			func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(ui.Space(7))
				return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
					return layout.W.Layout(gtx, func(gtx C) D { return content(gtx, on) })
				})
			},
		)
	})
}

// shellLineOf is a shell's glyph, what it is for, the last line of its
// output while shut, and its state: shimmering while it runs, Destructive with
// the × once it failed.
func (u *window) shellLineOf(gtx C, th *ui.Theme, r *chatShellRow, s backend.ChatShell, out string, open bool) D {
	name := th.Text(ui.TextSM, s.Description).Weight(font.Medium).Truncated()
	if s.Description == "" {
		name = th.Text(ui.TextSM, cleanLine(s.Command)).Mono().Weight(font.Medium).Truncated()
	}
	tail := ""
	if !open {
		tail = cleanLine(lastLine(out))
	}
	state := th.Text(ui.TextXS, shellStateWords(gtx, s)).Muted()
	switch s.State {
	case api.ShellRunning:
		state = state.Shimmer()
	case api.ShellFailed:
		state = state.In(th.Destructive)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return shellGlyphOf(gtx, th, s) }),
		ui.Gap(2),
		layout.Rigid(name.Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, tail).Mono().Muted().Truncated().Layout),
		ui.Gap(toolsMetaGap),
		layout.Rigid(state.Layout),
		layout.Rigid(func(gtx C) D {
			if s.State != api.ShellFailed {
				return D{}
			}
			x := th.Button(&r.dismiss, "")
			x.Icon, x.Variant, x.Size = icQueueDrop, ui.VariantGhost, ui.SizeIconXS
			return layout.Inset{Left: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				return th.Tooltip(&u.root, &r.dismissTip, i18n.T("chat.shells.dismiss")).Layout(gtx, x.Layout)
			})
		}),
	)
}

// shellsFold is the line under the first shells while more are listed: how
// many it folds, or Show less once they are all listed.
func shellsFold(gtx C, th *ui.Theme, b *chatShells, folded int) D {
	glyph, words := icNotesFold, i18n.T("chat.shells.more", i18n.Args{"count": folded})
	if b.unfolded {
		glyph, words = icNotesUnfold, i18n.T("chat.view.shellLess")
	}
	return hoverRow(gtx, th, &b.more, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return glyph.Layout(gtx, shellGlyph, th.MutedForeground) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, words).Muted().Layout),
		)
	})
}

// shellGlyphOf is the icon of the program the shell runs where lich knows
// one, the terminal glyph otherwise, Destructive once it failed.
func shellGlyphOf(gtx C, th *ui.Theme, s backend.ChatShell) D {
	if file := shellIconFile(s); file != "" {
		return th.FileIcon(file, shellGlyph).Layout(gtx)
	}
	ink := th.MutedForeground
	if s.State == api.ShellFailed {
		ink = th.Destructive
	}
	return icToolRun.Layout(gtx, shellGlyph, ink)
}

// shellStateWords is a shell's state in words with how long it ran: "running
// · 4m", "monitor · 2m", "failed · exit 1", "stopped · 12s", or the time
// alone once it completed.
func shellStateWords(gtx C, s backend.ChatShell) string {
	took := took(gtx, s.Started, s.Ended)
	switch s.State {
	case api.ShellRunning:
		if s.Monitor {
			return i18n.T("chat.shells.monitor") + " · " + took
		}
		return i18n.T("chat.shells.state.running") + " · " + took
	case api.ShellFailed:
		if s.ExitCode != nil {
			return i18n.T("chat.shells.state.failed") + " · " + i18n.T("chat.shells.exit", i18n.Args{"code": *s.ExitCode})
		}
		return i18n.T("chat.shells.state.failed")
	case api.ShellCompleted:
		return took
	}
	return i18n.T("chat.shells.state.stopped") + " · " + took
}

// shellOutput is the end of an open shell's output under its line, and Stop
// while it runs: no key presses it, since a letter typed in the box would stop
// a shell.
func shellOutput(gtx C, th *ui.Theme, r *chatShellRow, s backend.ChatShell, out string) D {
	text := strings.TrimRight(out, "\n")
	var rows []layout.FlexChild
	if text == "" {
		rows = append(rows, layout.Rigid(th.Text(ui.TextXS, i18n.T("chat.shells.noOutput")).Muted().Layout))
	}
	if text != "" {
		all := strings.Split(text, "\n")
		for _, l := range all[max(len(all)-shellOpenLines, 0):] {
			rows = append(rows, layout.Rigid(th.Text(ui.TextXS, expandTabs(l)).Mono().Muted().Truncated().Layout))
		}
	}
	if s.State == api.ShellRunning {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.E.Layout(gtx, func(gtx C) D {
				b := th.Button(&r.stop, i18n.T("chat.shells.stop"))
				b.Variant, b.Size = ui.VariantGhost, ui.SizeXS
				return b.Layout(gtx)
			})
		}))
	}
	inset := layout.Inset{Left: ui.Space(1.5) + shellGlyph + ui.Space(2), Right: ui.Space(1.5), Top: ui.Space(0.5), Bottom: ui.Space(2)}
	return inset.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{X: gtx.Constraints.Max.X}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}
