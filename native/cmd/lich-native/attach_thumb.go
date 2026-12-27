package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A card pictures a document or a video with the OS's own thumbnailer, the
// one its file manager uses (attach_thumb_<os>.go), so lich carries no PDF,
// Office or video decoder.

// thumbTypes are the files a card asks the OS to picture, by extension, with
// the MIME type a freedesktop thumbnailer registers for. Text is left out: its
// name says more than a few characters of it at a card's size.
var thumbTypes = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".odt":  "application/vnd.oasis.opendocument.text",
	".ods":  "application/vnd.oasis.opendocument.spreadsheet",
	".odp":  "application/vnd.oasis.opendocument.presentation",
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".avi":  "video/vnd.avi",
	".svg":  "image/svg+xml",
	".heic": "image/heif",
	".heif": "image/heif",
	".avif": "image/avif",
}

const (
	// thumbEdge is the longest side asked for: the dialog's height at 2x.
	thumbEdge = 1024
	// thumbTimeout bounds one file's thumbnailer, PowerShell's cold start
	// included.
	thumbTimeout = 30 * time.Second
)

// errNoThumb is a file the OS has no picture of.
var errNoThumb = errors.New("no thumbnail")

func thumbType(path string) string { return thumbTypes[strings.ToLower(filepath.Ext(path))] }

func readPreview(path string, decode pictureDecode) (*previewImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decode(data)
}

// readThumb is path as the OS pictures it.
func readThumb(ctx context.Context, path string) (*previewImage, error) {
	return readThumbWith(ctx, path, decodePreview)
}

func readThumbWith(ctx context.Context, path string, decode pictureDecode) (*previewImage, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "lich-thumb-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	ctx, cancel := context.WithTimeout(ctx, thumbTimeout)
	defer cancel()
	if err := writeThumb(ctx, path, dir); err != nil {
		return nil, err
	}
	made, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(made) == 0 {
		return nil, errNoThumb
	}
	img, err := readPreview(filepath.Join(dir, made[0].Name()), decode)
	if err != nil {
		return nil, err
	}
	for _, p := range []*previewImage{img, img.standIn} {
		p.thumb, p.bytes = true, int(info.Size())
	}
	return img, nil
}
