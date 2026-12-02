package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
)

var flagSettingsInstalls = flag.String("settings-installs", "", "for -shot with -settings providers: id=installing:0.4 or id=failed pairs, pinned as the installs on the machine of the Settings scope")

// installsShot pins the installs -settings-installs names on the machine
// Settings shows, with Add provider open again when -settings-add-provider
// asks: a server's scope, shown after the flag opened it, folded it.
func (u *window) installsShot() error {
	if *flagSettingsAdd {
		u.settings.providers.adding, u.settings.providers.addingSet = true, true
	}
	for entry := range strings.SplitSeq(*flagSettingsInstalls, ",") {
		if entry == "" {
			continue
		}
		id, value, _ := strings.Cut(entry, "=")
		name, arg, _ := strings.Cut(value, ":")
		var step installStep
		switch name {
		case "installing":
			progress, err := strconv.ParseFloat(arg, 64)
			if err != nil {
				return fmt.Errorf("settings installs %q: %w", entry, err)
			}
			step = installStep{running: true, progress: progress}
		case "failed":
			step.failure = shotFailure
		default:
			return fmt.Errorf("settings installs %q: want id=installing:N or id=failed", entry)
		}
		u.model.installs.set(u.settings.shownServer, id, step)
	}
	return nil
}
