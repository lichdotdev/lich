package main

import (
	"flag"
	"strings"
)

var flagSettingsCatalog = flag.String("settings-catalog", "", "with -settings extensions, at start, for -shot: detail:<id> opens an extension's page, install:<repository URL> stages it to its confirmation, search:<query> types the query")

// catalogShot is -settings-catalog.
func (u *window) catalogShot() {
	mode, arg, _ := strings.Cut(*flagSettingsCatalog, ":")
	switch mode {
	case "detail":
		u.settings.showExtension(arg)
	case "install":
		u.settings.prepareInstall(installFromCatalog, arg)
	case "search":
		u.settings.extensions.page.query.SetText(arg)
	}
}
