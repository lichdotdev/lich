package main

// The #numbers a conversation writes, drawn as the issue or pull request they
// name: its state's glyph and tone, as the Pulls screen draws them, a card of
// it on hover, and its page on a click, as a path opens.

import (
	"time"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var (
	icIssueOpen       = icons.Lucide("circle-dot")
	icIssueDone       = icons.Lucide("circle-check")
	icIssueNotPlanned = icons.Lucide("circle-slash")
)

// refMark is the glyph and tone ref's state is drawn in.
func refMark(th *ui.Theme, ref api.Ref) markdown.RefMark {
	switch ref.State {
	case api.RefMerged:
		return markdown.RefMark{Icon: icPRMerged, Color: th.ToneMerged}
	case api.RefClosed:
		return markdown.RefMark{Icon: icPRClosed, Color: th.Destructive}
	case api.RefDraft:
		return markdown.RefMark{Icon: icPRDraft, Color: th.MutedForeground}
	case api.RefDone:
		return markdown.RefMark{Icon: icIssueDone, Color: th.ToneMerged}
	case api.RefNotPlanned:
		return markdown.RefMark{Icon: icIssueNotPlanned, Color: th.MutedForeground}
	}
	if ref.Pull {
		return markdown.RefMark{Icon: icPROpen, Color: th.TonePass}
	}
	return markdown.RefMark{Icon: icIssueOpen, Color: th.TonePass}
}

// refStateLabel names ref's state as the card on hover says it.
func refStateLabel(ref api.Ref) string {
	switch ref.State {
	case api.RefMerged:
		return i18n.T("pulls.pullsStats.merged")
	case api.RefClosed:
		return i18n.T("pulls.pullsStats.closed")
	case api.RefDraft:
		return i18n.T("pulls.pullsStats.draft")
	case api.RefDone:
		return i18n.T("chat.refs.done")
	case api.RefNotPlanned:
		return i18n.T("chat.refs.notPlanned")
	}
	if ref.Pull {
		return i18n.T("pulls.pullsStats.open")
	}
	return i18n.T("chat.refs.open")
}

// chatRefs is what marks the #numbers of the conversation in checkout.
func (u *window) chatRefs(th *ui.Theme, checkout string) *markdown.Refs {
	if checkout == "" {
		return nil
	}
	refs := u.model.refs
	notify := func(t ui.Toast) { u.toaster.Show(t) }
	return &markdown.Refs{
		Look: func(n int) (markdown.RefMark, bool) {
			ref, ok := refs.look(checkout, n)
			return refMark(th, ref), ok
		},
		Open: func(n int) {
			if ref, ok := refs.look(checkout, n); ok && ref.URL != "" {
				openLink(u.client, notify, ref.URL)
			}
		},
		Tip: func(gtx C, th *ui.Theme, n int) D {
			ref, _ := refs.look(checkout, n)
			return refCard(gtx, th, ref, time.Now())
		},
		Root:    &u.root,
		Home:    func() (string, bool) { return refs.home(checkout) },
		Version: refs.version(checkout),
	}
}

// refCard is the card the pointer resting on a #number shows: its state and
// age, its title and who opened it.
func refCard(gtx C, th *ui.Theme, ref api.Ref, now time.Time) D {
	on := th.On(th.Popover)
	mark := refMark(th, ref)
	head := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return mark.Icon.Layout(gtx, 12, mark.Color) }),
		ui.Gap(1.5),
		layout.Rigid(on.Text(ui.TextXS, refStateLabel(ref)).In(mark.Color).Layout),
	}
	if age := shortAge(ref.UpdatedAt, now); age != "" {
		head = append(head, ui.Gap(1.5), layout.Rigid(on.Text(ui.TextXS, "· "+age).Muted().Layout))
	}
	title := on.Text(ui.TextXS, ref.Title).Wrapped().Weight(font.Medium)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, head...) }),
		ui.Gap(1),
		layout.Rigid(title.Layout),
		ui.Gap(1),
		layout.Rigid(on.Text(ui.TextXS, shownLogin(ref.Author)).Muted().Layout),
	)
}
