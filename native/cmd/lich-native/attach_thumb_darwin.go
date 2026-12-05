package main

import (
	"context"
	"os/exec"
	"strconv"
)

// writeThumb has Quick Look write path's thumbnail in dir. It exits 0 with
// nothing written for a file it cannot picture.
func writeThumb(ctx context.Context, path, dir string) error {
	return exec.CommandContext(ctx, "qlmanage", "-t", "-s", strconv.Itoa(thumbEdge), "-o", dir, path).Run()
}
