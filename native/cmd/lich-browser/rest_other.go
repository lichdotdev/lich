//go:build (linux || windows) && cgo

package main

import "github.com/lichdotdev/lich/browserwire"

// A page here runs as one in sight for as long as it is open.

func rests() bool { return false }

func (b *browser) wake(browserwire.Request) {}
