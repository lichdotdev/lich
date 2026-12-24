package main

// The files the picture screen goes through: what a message names or carries,
// where each is read from, and its whole decode for 100%.

import (
	"bytes"
	"cmp"
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// picture is a file the picture screen shows: session reads a path an answer
// names through /blob, "" is an attached file, read by its own path.
type picture struct {
	chatShot
	session string
}

// attachedPicture is the attached file at full, keyed to its server if it has
// one.
func attachedPicture(full string) picture {
	if server := backend.ServerOf(full); server != "" {
		id := backend.IDOf(full)
		return picture{key: full, dir: backend.Key(server, path.Dir(id)), rel: path.Base(id)}
	}
	return picture{key: full, dir: filepath.Dir(full), rel: filepath.Base(full)}
}

// server is the server p's file is on, "" for this computer's.
func (p picture) server() string {
	return cmp.Or(backend.ServerOf(p.dir), backend.ServerOf(p.session))
}

// name is p's file name, and shownPath its path as its own machine reads it.
func (p picture) name() string      { return path.Base(filepath.ToSlash(p.rel)) }
func (p picture) shownPath() string { return backend.IDOf(p.key) }

// pictureRead reads p's bytes; it runs off the UI goroutine.
func (u *window) pictureRead(p picture) func(context.Context) ([]byte, error) {
	if p.session == "" && p.server() == "" {
		return func(context.Context) ([]byte, error) { return os.ReadFile(p.key) }
	}
	client := u.client.For(cmp.Or(p.session, p.dir))
	return func(ctx context.Context) ([]byte, error) { return client.Blob(ctx, p.dir, p.rel, "") }
}

// pictureImage is p decoded for the screen, read once off the frame.
func (u *window) pictureImage(p picture) (*previewImage, bool, error) {
	read := u.pictureRead(p)
	return u.thumbRead(p.key, func(ctx context.Context) (*previewImage, error) {
		data, err := read(ctx)
		if err != nil {
			return nil, err
		}
		return decodePreview(data)
	})
}

// thumbRead is the decoded picture kept under key, asked of fetch once.
func (u *window) thumbRead(key string, fetch func(context.Context) (*previewImage, error)) (*previewImage, bool, error) {
	r, ok := u.chats.thumbs[key]
	if !ok {
		if u.chats.thumbs == nil {
			u.chats.thumbs = map[string]*remote[*previewImage]{}
		}
		r = &remote[*previewImage]{invalidate: u.model.invalidate}
		u.chats.thumbs[key] = r
		r.want(key, "", fetch)
	}
	return r.get()
}

// pictureTileEdge is the longest side of a texture a whole picture is cut
// into: every GPU Gio runs on takes it, and Gio panics on one it refuses.
const pictureTileEdge = maxPreviewEdge

// pictureTile is a part of a whole picture, at its place in the file's pixels.
type pictureTile struct {
	at  image.Rectangle
	src *ui.ImageData
}

// fullPicture is every pixel of a file, for 100% of one the preview shrank.
type fullPicture struct{ tiles []pictureTile }

func decodeFull(data []byte) (*fullPicture, error) {
	img, _, err := decodeBounded(data)
	if err != nil {
		return nil, err
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	b := rgba.Bounds()
	f := &fullPicture{}
	for y := b.Min.Y; y < b.Max.Y; y += pictureTileEdge {
		for x := b.Min.X; x < b.Max.X; x += pictureTileEdge {
			r := image.Rect(x, y, x+pictureTileEdge, y+pictureTileEdge).Intersect(b)
			f.tiles = append(f.tiles, pictureTile{at: r.Sub(b.Min), src: ui.NewImageData(rgba.SubImage(r))})
		}
	}
	return f, nil
}

// asPNG is the file's picture as the clipboard takes it from every OS.
func asPNG(data []byte) ([]byte, error) {
	img, format, err := decodeBounded(data)
	if err != nil || format == "png" {
		return data, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// messagePictures is the pictures of a message in reading order, one per file.
type messagePictures []picture

func (m messagePictures) add(p picture) messagePictures {
	if slices.ContainsFunc(m, func(q picture) bool { return q.key == p.key }) {
		return m
	}
	return append(m, p)
}

func (m messagePictures) index(key string) int {
	return slices.IndexFunc(m, func(p picture) bool { return p.key == key })
}

// pictureSource is the message the frame is drawing, which a click on one of
// its pictures walks: the markdown under md in cache, whose paths links
// resolves, and the files it attached.
type pictureSource struct {
	links      *chatPane
	cache      markdown.Cache
	md         string
	files      []string
	filesFirst bool
}

// pictures reads the pictures of the message p is drawing.
func (p *chatPane) pictures() messagePictures {
	src := p.source
	var named, attached messagePictures
	if l := src.links; l != nil && l.resolve != nil {
		for _, w := range src.cache.Written(src.md) {
			if s, ok := l.resolve(w); ok {
				named = named.add(picture{chatShot: s, session: l.resolveAs})
			}
		}
	}
	for _, f := range src.files {
		if previewKindOf(f) == blobImage {
			attached = attached.add(attachedPicture(f))
		}
	}
	first, then := named, attached
	if src.filesFirst {
		first, then = attached, named
	}
	for _, q := range then {
		first = first.add(q)
	}
	return first
}
