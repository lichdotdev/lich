//go:build !linux && !windows && !darwin

package main

import "context"

// watchSystemMotion reports nothing: lich reads no animation setting on the
// BSDs.
func watchSystemMotion(context.Context, func(reduce bool)) (reduce, reported bool) {
	return false, false
}
