package browser

import (
	"errors"
	"os"
)

// errNoDisplay is a Linux with no display for lich-browser's pages, a server
// reached over SSH among them.
var errNoDisplay = errors.New("no browser: lich-browser draws its pages on a display, and neither DISPLAY nor WAYLAND_DISPLAY is set; run lich in a graphical session")

// findLichBrowser is the lich-browser beside this lich, when there is a
// display for its pages: X, where the window embeds them, or Wayland, where
// lich-browser draws them off screen and sends their frames
// (docs/lich-browser.md).
func findLichBrowser(logDir string) (*lichBrowser, error) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil, errNoDisplay
	}
	return lichBrowserBeside(logDir, "build it from native/")
}

// keepsStores says whether this system's lich-browser takes
// browserwire.OpenParams.Store.
const keepsStores = true
