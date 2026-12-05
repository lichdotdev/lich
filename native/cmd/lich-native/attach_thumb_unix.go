//go:build !darwin && !windows

package main

import (
	"cmp"
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// popplerThumb draws a PDF where no thumbnailer is registered for one: KDE's
// are plugins of its own, not the .thumbnailer files GNOME's apps install.
const popplerThumb = "pdftocairo -png -singlefile -scale-to %s %i %o"

// writeThumb has the first registered thumbnailer that can picture path write
// it in dir.
func writeThumb(ctx context.Context, path, dir string) error {
	mime := thumbType(path)
	execs := thumbnailersFor(mime)
	if mime == "application/pdf" {
		execs = append(execs, popplerThumb)
	}
	out := filepath.Join(dir, "thumb.png")
	for _, line := range execs {
		argv := thumbArgv(line, path, out)
		if len(argv) == 0 || exec.CommandContext(ctx, argv[0], argv[1:]...).Run() != nil {
			continue
		}
		if made, err := os.ReadDir(dir); err == nil && len(made) > 0 {
			return nil
		}
	}
	return errNoThumb
}

// thumbnailersFor are the Exec lines of the .thumbnailer files registered for
// mime, the person's own first, as GNOME's file manager reads them.
func thumbnailersFor(mime string) []string {
	home, _ := os.UserHomeDir()
	dirs := []string{cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share"))}
	dirs = append(dirs, filepath.SplitList(cmp.Or(os.Getenv("XDG_DATA_DIRS"), "/usr/local/share:/usr/share"))...)
	var execs []string
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "thumbnailers", "*.thumbnailer"))
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			var line string
			var takes bool
			for l := range strings.Lines(string(data)) {
				key, value, _ := strings.Cut(strings.TrimSpace(l), "=")
				switch strings.TrimSpace(key) {
				case "Exec":
					line = strings.TrimSpace(value)
				case "MimeType":
					takes = slices.Contains(strings.Split(strings.TrimSpace(value), ";"), mime)
				}
			}
			if takes && line != "" {
				execs = append(execs, line)
			}
		}
	}
	return execs
}

// thumbArgv is an Exec line run on path, its picture going to out.
// shortcut: a quoted argument is not unquoted, which no thumbnailer seen
// uses; parse the desktop entry's quoting if one does.
func thumbArgv(line, path, out string) []string {
	uri := url.URL{Scheme: "file", Path: path}
	fill := strings.NewReplacer("%i", path, "%u", uri.String(), "%o", out, "%s", strconv.Itoa(thumbEdge), "%%", "%")
	argv := strings.Fields(line)
	for i, arg := range argv {
		argv[i] = fill.Replace(arg)
	}
	return argv
}
