package browser

// findLichBrowser is the lich-browser.exe beside this lich, with the
// WebView2Loader.dll it loads beside it (docs/lich-browser.md). It needs the
// WebView2 runtime, which a lich-browser without it says in its log.
func findLichBrowser(logDir string) (*lichBrowser, error) {
	return lichBrowserBeside(logDir, "build it with native/build-windows.sh")
}

// keepsStores says whether this system's lich-browser takes
// browserwire.OpenParams.Store.
const keepsStores = false
