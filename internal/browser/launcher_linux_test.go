package browser

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindLichBrowserNeedsTheBinaryAndADisplay(t *testing.T) {
	bin := fakeBinary(t)
	for _, tc := range []struct {
		name, display, wayland, pinned string
		// says is what the error must name, "" when lich-browser is found.
		says string
	}{
		{name: "found on X", display: ":0", pinned: bin},
		{name: "found on Wayland without X", wayland: "wayland-1", pinned: bin},
		{name: "no display", pinned: bin, says: "neither DISPLAY nor WAYLAND_DISPLAY is set"},
		{name: "no binary", display: ":0", pinned: filepath.Join(t.TempDir(), "missing"), says: BrowserEnv},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DISPLAY", tc.display)
			t.Setenv("WAYLAND_DISPLAY", tc.wayland)
			t.Setenv(BrowserEnv, tc.pinned)
			b, err := findLichBrowser(t.TempDir())
			if tc.says == "" {
				if b == nil || err != nil {
					t.Fatalf("found %v, %v; want lich-browser", b, err)
				}
				return
			}
			if b != nil || err == nil || !strings.HasPrefix(err.Error(), "no browser: ") || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("found %v, %v; want no browser naming %q", b, err, tc.says)
			}
			if tc.display == "" && !errors.Is(err, errNoDisplay) {
				t.Fatalf("err = %v, want errNoDisplay", err)
			}
		})
	}
}
