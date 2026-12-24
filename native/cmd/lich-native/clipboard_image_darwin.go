package main

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
)

// macClipScript answers the clipboard's PNG, the «class PNGf» Claude Code
// asks for, and "" when the clipboard holds text, which the editor pastes.
// Reading an image as text fails, hence the try.
const macClipScript = `try
	if (the clipboard as text) is not "" then return ""
end try
return the clipboard as «class PNGf»`

// macCopyScript reads the PNG at the path given as its argument: no name goes
// into the script's text.
const macCopyScript = `on run argv
	set the clipboard to (read (POSIX file (item 1 of argv)) as «class PNGf»)
end run`

// writeClipImage copies data, a PNG, with osascript.
func writeClipImage(ctx context.Context, data []byte) error {
	f, err := os.CreateTemp("", "lich-copy-*.png")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := cmp.Or(err, f.Close()); err != nil {
		return err
	}
	_, err = execClip(ctx, clipReadTimeout, []string{"osascript", "-e", macCopyScript, f.Name()})
	return err
}

// clipboardImage reads the image with osascript, which fails on a clipboard
// with no PNG.
func clipboardImage(ctx context.Context) (clipImage, error) {
	out, err := execClip(ctx, clipReadTimeout, []string{"osascript", "-e", macClipScript})
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		return clipImage{}, nil
	}
	if err != nil {
		return clipImage{}, err
	}
	return parseMacPNG(out)
}
