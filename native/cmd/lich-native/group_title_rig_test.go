package main

// Group titles read as they are written, so a title may say the same as an
// entry of Settings' nav or a stat tile: these look for it where the title is.

// inSettingsPage is whether label is drawn right of Settings' nav.
func (r *frameRig) inSettingsPage(label string) bool {
	for _, n := range r.nodes() {
		if n.Desc.Label == label && n.Desc.Bounds.Min.X >= int(settingsNavWidth) {
			return true
		}
	}
	return false
}

// usageHeads is whether the usage table's heads, the lowest line saying
// Tokens, name label.
func (r *frameRig) usageHeads(label string) bool {
	line := -1
	for _, n := range r.nodes() {
		if n.Desc.Label == "Tokens" {
			line = max(line, n.Desc.Bounds.Min.Y)
		}
	}
	for _, n := range r.nodes() {
		if n.Desc.Label == label && n.Desc.Bounds.Min.Y == line {
			return true
		}
	}
	return false
}
