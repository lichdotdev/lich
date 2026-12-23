package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var (
	// scrollThumbMin is the shortest the thumb gets, however long the content.
	scrollThumbMin = Space(6)
	// scrollThumbMaxShare is the most of a short track scrollThumbMin may
	// take, so the thumb still has somewhere to travel.
	scrollThumbMaxShare = float32(0.75)
	// scrollThumbAspect is how many times longer than wide a thumb is at least:
	// under it, it reads as a dot.
	scrollThumbAspect = float32(3)
)

// ScrollbarStyle is material's bar with a thumb never too short to read or
// grab.
type ScrollbarStyle struct {
	material.ScrollbarStyle
	distance float32
}

// Layout draws the bar over the view from start to end, each a share of the
// content.
//
// material's own MajorMinLen only draws the thumb longer: a press on the part
// it added still counts as one on the track, and the thumb is at the end
// before the content is. So the view it is given is stretched instead, and
// ScrollDistance undoes the stretch.
func (s *ScrollbarStyle) Layout(gtx C, axis layout.Axis, start, end float32) D {
	s.distance = 0
	track := float32(axis.Convert(gtx.Constraints.Max).X - 2*gtx.Dp(s.Track.MajorPadding))
	span := end - start
	if track <= 0 || !(span < 1) {
		return D{}
	}
	thumb := max(span, min(float32(gtx.Dp(scrollThumbMin))/track, scrollThumbMaxShare))
	stretch := (1 - thumb) / (1 - span)
	bar := s.ScrollbarStyle
	// The bar keeps its width around a thumb slimmed for a short track.
	slim := min(bar.Indicator.MinorWidth, unit.Dp(thumb*track/scrollThumbAspect/gtx.Metric.PxPerDp))
	bar.Track.MinorPadding += (bar.Indicator.MinorWidth - slim) / 2
	bar.Indicator.MinorWidth, bar.Indicator.CornerRadius = slim, min(bar.Indicator.CornerRadius, slim/2)
	// material reads the pointer over the padded track and draws the thumb
	// inside the padding, so the padding goes around the whole bar.
	ends := layout.Inset{Top: bar.Track.MajorPadding, Bottom: bar.Track.MajorPadding}
	if axis == layout.Horizontal {
		ends = layout.Inset{Left: bar.Track.MajorPadding, Right: bar.Track.MajorPadding}
	}
	bar.Track.MajorPadding = 0
	start = min(max(start, 0), 1-span) * stretch
	d := ends.Layout(gtx, func(gtx C) D { return bar.Layout(gtx, axis, start, start+thumb) })
	s.distance = bar.Scrollbar.ScrollDistance() / stretch
	return d
}

// ScrollDistance is how far the last Layout's drag or press moved the view, a
// share of the content.
func (s *ScrollbarStyle) ScrollDistance() float32 { return s.distance }

// ListStyle is material's list with the kit's bar.
type ListStyle struct {
	ScrollbarStyle
	AnchorStrategy material.AnchorStrategy
	state          *widget.List
}

func (l ListStyle) Layout(gtx C, length int, w layout.ListElement) D {
	axis := l.state.Axis
	lane := 0
	if l.AnchorStrategy == material.Occupy {
		lane = gtx.Dp(l.Width())
	}
	inner := gtx
	least, most := axis.Convert(gtx.Constraints.Min), axis.Convert(gtx.Constraints.Max)
	least.Y, most.Y = max(least.Y-lane, 0), max(most.Y-lane, 0)
	inner.Constraints = layout.Constraints{Min: axis.Convert(least), Max: axis.Convert(most)}
	d := l.state.List.Layout(inner, length, w)
	size := axis.Convert(d.Size)
	start, end := listSpan(l.state.Position, length, size.X)
	size.Y += lane
	d.Size = axis.Convert(size)

	edge := layout.E
	if axis == layout.Horizontal {
		edge = layout.S
	}
	gtx.Constraints.Min = d.Size
	edge.Layout(gtx, func(gtx C) D { return l.ScrollbarStyle.Layout(gtx, axis, start, end) })
	if moved := l.ScrollDistance(); moved != 0 {
		l.state.ScrollBy(moved * float32(length))
	}
	return d
}

// listSpan is the share of a list's content its view starts and ends at. The
// content's length is the list's estimate, so where the view stands is read
// off the items and how much it shows off the lengths, and the two are made
// to meet at both ends.
func listSpan(pos layout.Position, items, view int) (start, end float32) {
	length := float32(pos.Length)
	item := length / float32(items)
	first := (float32(pos.First)*item + float32(pos.Offset)) / length
	last := (float32(pos.First+pos.Count)*item + float32(pos.OffsetLast)) / length
	unseen := 1 - (min(last, 1) - max(first, 0))
	if !(unseen > 0) {
		return 0, 1
	}
	shown := float32(view) / length
	start = max(first, 0) * (1 - shown) / unseen
	return start, start + shown
}
