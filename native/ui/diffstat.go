package ui

import (
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
)

// The added and deleted colors are fixed shades, not theme tokens.
var (
	colAddedLight   = OKLCH(0.596, 0.145, 163.225, 1)
	colDeletedLight = OKLCH(0.577, 0.245, 27.325, 1)
	colAddedDark    = OKLCH(0.765, 0.177, 163.223, 1)
	colDeletedDark  = OKLCH(0.704, 0.191, 22.216, 1)
)

// diffStatColors picks the shades by how light the ground the counts stand on
// is, a terminal's included. On a ground of the other palette than the
// interface's they are also deepened until they read there; on the interface's
// own they stay the fixed shades.
func diffStatColors(th *Theme) (added, deleted color.NRGBA) {
	ground := th.Surface
	if ground.A != 255 {
		ground = th.Background
	}
	added, deleted = colAddedDark, colDeletedDark
	if toOKLab(ground)[0] > lightGroundL {
		added, deleted = colAddedLight, colDeletedLight
	}
	if th.ungrounded == nil {
		return added, deleted
	}
	return th.readable(added, ground), th.readable(deleted, ground)
}

// DiffStatStyle is the +added -deleted pair every diff surface shows.
type DiffStatStyle struct {
	Added, Deleted int
	// Size is the counts' text size, TextXS when zero.
	Size  unit.Sp
	theme *Theme
}

func (th *Theme) DiffStat(added, deleted int) DiffStatStyle {
	return DiffStatStyle{Added: added, Deleted: deleted, theme: th}
}

func (s DiffStatStyle) Layout(gtx C) D {
	th := s.theme
	addedColor, deletedColor := diffStatColors(th)
	size := s.Size
	if size == 0 {
		size = TextXS
	}
	// A row hands its height down as the minimum, which the pair would take and
	// stand its counts at the top of.
	gtx.Constraints.Min.Y = 0
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(th.Text(size, "+"+strconv.Itoa(s.Added)).In(addedColor).Weight(font.Medium).Layout),
		Gap(1.5),
		layout.Rigid(th.Text(size, "-"+strconv.Itoa(s.Deleted)).In(deletedColor).Weight(font.Medium).Layout),
	)
}
