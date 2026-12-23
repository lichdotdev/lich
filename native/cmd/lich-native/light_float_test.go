package main

import (
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A theme may name its popover or sidebar translucent: both are drawn over.
func TestTranslucentFloatsAreComposed(t *testing.T) {
	app := map[string]string{}
	for _, token := range []string{"background", "foreground", "card", "card-foreground", "popover", "popover-foreground",
		"primary", "primary-foreground", "secondary", "secondary-foreground", "muted", "muted-foreground", "accent",
		"accent-foreground", "destructive", "tone-pass", "tone-wait", "border", "input", "ring", "sidebar",
		"sidebar-foreground", "sidebar-accent", "sidebar-accent-foreground", "sidebar-border"} {
		app[token] = "#ffffff"
	}
	app["popover"], app["sidebar"] = "#ffffff80", "#ffffff80"
	p, err := paletteOf(backend.Theme{Scheme: themeSchemeLight, App: app})
	if err != nil {
		t.Fatal(err)
	}
	if p.Popover.A != 255 || p.Sidebar.A != 255 {
		t.Fatalf("popover %v, sidebar %v, want opaque", p.Popover, p.Sidebar)
	}
	(&ui.Theme{Palette: p}).On(p.Popover).FloatEdge()
}
