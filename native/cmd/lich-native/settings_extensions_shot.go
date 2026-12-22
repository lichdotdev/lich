package main

import (
	"flag"
	"strconv"
	"strings"
)

var flagSettingsCatalog = flag.String("settings-catalog", "", "with -settings extensions, at start, for -shot: detail:<id> opens a listing's detail, install:<repository URL> stages it to its confirmation, filter:<tab>:<query> picks the nth category and types the query, installed opens the Installed tab")

// catalogShot is -settings-catalog.
func (u *window) catalogShot() {
	mode, arg, _ := strings.Cut(*flagSettingsCatalog, ":")
	g := &u.settings.extensions.grid
	switch mode {
	case "detail":
		u.settings.extensions.view.Selected = extensionsViewCatalog
		g.detail.show(arg)
	case "install":
		u.settings.prepareInstall(installFromCatalog, arg)
	case "installed":
		u.settings.extensions.view.Selected = extensionsViewInstalled
	case "filter":
		u.settings.extensions.view.Selected = extensionsViewCatalog
		tab, query, _ := strings.Cut(arg, ":")
		g.tabs.Selected, _ = strconv.Atoi(tab)
		g.query.SetText(query)
	}
}
