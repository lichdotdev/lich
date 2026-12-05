package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework QuickLookThumbnailing
#include <stdlib.h>

int lichThumbWrite(const char *path, const char *out, int edge, long long timeoutMs);
*/
import "C"

import (
	"context"
	"path/filepath"
	"time"
	"unsafe"
)

// Results of lichThumbWrite (attach_thumb_darwin.m).
const (
	macThumbWritten  = 0
	macThumbNone     = 1
	macThumbTimedOut = 2
)

// writeThumb has Quick Look write path's thumbnail in dir through
// QLThumbnailGenerator, which answers a file it cannot picture with an error:
// qlmanage never exits for one, measured on macOS 26.
func writeThumb(ctx context.Context, path, dir string) error {
	deadline, _ := ctx.Deadline()
	in, out := C.CString(path), C.CString(filepath.Join(dir, "thumb.png"))
	defer C.free(unsafe.Pointer(in))
	defer C.free(unsafe.Pointer(out))
	switch C.lichThumbWrite(in, out, thumbEdge, C.longlong(time.Until(deadline).Milliseconds())) {
	case macThumbWritten:
		return nil
	case macThumbTimedOut:
		return context.DeadlineExceeded
	default:
		return errNoThumb
	}
}
