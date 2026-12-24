//go:build !darwin && !windows

package main

import (
	"context"
	"os"
)

// writeClipImage copies data, a PNG, with wl-copy or xclip.
func writeClipImage(_ context.Context, data []byte) error {
	return copyWith(data, unixCopyArgvs(os.Getenv("WAYLAND_DISPLAY") != ""), clipCopyWait)
}

// clipboardImage reads the image with wl-paste (wl-clipboard) or xclip.
func clipboardImage(ctx context.Context) (clipImage, error) {
	return readClipImage(ctx, execClip, unixClipTools(os.Getenv("WAYLAND_DISPLAY") != ""))
}
