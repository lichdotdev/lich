package main

import "flag"

var flagServiceConsole = flag.String("service-console", "", "open this service's console (its id) at start, for -shot")

// servicesShot puts a console where the flag asks.
func (u *window) servicesShot() {
	if *flagServiceConsole != "" {
		u.model.openConsole(*flagServiceConsole)
	}
}
