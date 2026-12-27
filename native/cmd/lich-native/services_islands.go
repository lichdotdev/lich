package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// servicesSplitMin is the narrowest stage that holds the list at its width
// without squeezing it.
const servicesSplitMin = unit.Dp(float32(servicesListWidth) / servicesListShare)

// servicesSplit is whether the Services screen on a stage of gtx's width
// stands as two islands.
func (u *window) servicesSplit(gtx C) bool {
	p, ok := u.model.project()
	return ok && len(u.model.services.of(p.ID)) > 0 && gtx.Constraints.Max.X >= gtx.Dp(servicesSplitMin)
}

// servicesIslands is the list and the picked service's console, a gutter
// apart.
func (u *window) servicesIslands(gtx C, projectID string, list []backend.Service, picked backend.Service, act *sidebarAction) error {
	island := func(gtx C, w func(gtx C, th *ui.Theme) D) D {
		r := gtx.Dp(ui.RadiusIsland)
		defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
		return pullsIsland(gtx, u.theme, u.theme.Sidebar, w)
	}
	var err error
	layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(servicesListWidth), gtx.Constraints.Max.Y))
			return island(gtx, func(gtx C, th *ui.Theme) D {
				return u.services.side(gtx, th, &u.root, projectID, list, picked.ID, act)
			})
		}),
		layout.Rigid(layout.Spacer{Width: gutter}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return island(gtx, func(gtx C, _ *ui.Theme) D {
				layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
					err = u.consolePanel(gtx, picked)
					return D{Size: gtx.Constraints.Max}
				})
				return D{Size: gtx.Constraints.Max}
			})
		}),
	)
	return err
}

// side is the list's island: the title and New service, the services, and at
// the foot what can be done to all of them.
func (s *servicesScreen) side(gtx C, th *ui.Theme, root *ui.Root, projectID string, list []backend.Service, shown string, act *sidebarAction) D {
	s.headerClicks(gtx, projectID, act)
	title := func(gtx C) D {
		d := th.Text(ui.TextSM, i18n.T("sidebar.services.title")).Weight(font.SemiBold).Truncated().Layout(gtx)
		d.Size.X = gtx.Constraints.Max.X
		return d
	}
	foot := func(gtx C) D {
		var children []layout.FlexChild
		for i, b := range s.allButtons(th, tallyServices(list)) {
			if i > 0 {
				children = append(children, ui.Gap(1))
			}
			children = append(children, b)
		}
		return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
			return layout.Flex{}.Layout(gtx, children...)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			// The title is the one cut in a long language: the button keeps
			// its room and its icon.
			return th.ScreenHeader(gtx, "", ui.Gap(2), layout.Flexed(1, title), ui.Gap(2), s.newButton(th))
		}),
		layout.Flexed(1, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return s.rowList(gtx, th, root, list, shown, act)
			})
		}),
		layout.Rigid(foot),
	)
}
