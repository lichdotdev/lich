//go:build !linux && !windows && !darwin

package browser

import "errors"

// findLichBrowser is none: lich-browser has no web engine on this system
// (docs/lich-browser.md).
func findLichBrowser(string) (*lichBrowser, error) {
	return nil, errors.New("no browser: lich-browser has no web engine on this system")
}

// keepsStores says whether this system's lich-browser takes
// browserwire.OpenParams.Store.
const keepsStores = false
