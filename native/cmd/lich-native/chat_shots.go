package main

// The images an agent names in code in its answers, drawn under the block
// that names them: a file of the checkout, an absolute path, or one in the
// session's artifact folder, where lich has an agent put the shots it takes.

import (
	"context"
	"image"
	"path"
	"path/filepath"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// chatShotMaxW and chatShotMaxH are the box one image alone fits in, at
	// its own aspect.
	chatShotMaxW, chatShotMaxH = ui.Space(120), ui.Space(80)
	// chatShotTileW and chatShotTileH are each image's tile when a block
	// names several, the image whole on the tile.
	chatShotTileW, chatShotTileH = ui.Space(52), ui.Space(36)
	chatShotGapX, chatShotGapY   = ui.Space(2.5), ui.Space(3)
	chatShotNameGap              = float32(1.5)
)

// chatShot is an image as /blob reads it, rel under dir, and key, the
// thumbs' key and the path the preview dialog names.
type chatShot struct{ key, dir, rel string }

// resolveShot is where written, an image path in an answer, is read from: the
// checkout when its listing holds it, the path itself when absolute, the
// artifact folder otherwise, asked of artifacts only then. False for a path
// that is no image, or relative with no folder to read it from.
func resolveShot(files *chatFiles, checkout string, artifacts func() string, written string) (chatShot, bool) {
	if previewKindOf(written) != blobImage {
		return chatShot{}, false
	}
	if rel, ok := codeRefRel(checkout, written); ok && files != nil && files.listed[rel] {
		return newChatShot(checkout, rel), true
	}
	if server := backend.ServerOf(checkout); server != "" {
		// A server runs Linux: its paths are slashed whatever runs the window.
		if path.IsAbs(written) {
			return newChatShot(backend.Key(server, path.Dir(written)), path.Base(written)), true
		}
	} else if filepath.IsAbs(written) {
		return newChatShot(filepath.Dir(written), filepath.Base(written)), true
	}
	dir := artifacts()
	if dir == "" {
		return chatShot{}, false
	}
	return newChatShot(dir, path.Clean(filepath.ToSlash(written))), true
}

func newChatShot(dir, rel string) chatShot {
	return chatShot{key: filepath.Join(dir, filepath.FromSlash(rel)), dir: dir, rel: rel}
}

// shotImage is s decoded, read through the backend of session once; nil
// while it reads and for a file it cannot read.
func (u *window) shotImage(session string, s chatShot) *previewImage {
	r, ok := u.chats.thumbs[s.key]
	if !ok {
		if u.chats.thumbs == nil {
			u.chats.thumbs = map[string]*remote[*previewImage]{}
		}
		r = &remote[*previewImage]{invalidate: u.model.invalidate}
		u.chats.thumbs[s.key] = r
		client := u.client.For(session)
		r.want(s.key, "", func(ctx context.Context) (*previewImage, error) {
			data, err := client.Blob(ctx, s.dir, s.rel, "")
			if err != nil {
				return nil, err
			}
			return decodePreview(data)
		})
	}
	img, _, _ := r.get()
	return img
}

// artifactFolder is session's artifact folder, "" until the backend says.
func (u *window) artifactFolder(p *chatPane, session string) string {
	if p.artifacts.invalidate == nil {
		p.artifacts.invalidate = u.model.invalidate
	}
	p.artifacts.want(session, "", func(ctx context.Context) (string, error) {
		return u.client.For(session).ArtifactFolder(ctx, session)
	})
	dir, _, _ := p.artifacts.get()
	return dir
}

type shownShot struct {
	key string
	img *previewImage
}

// chatShots draws the images of written that have loaded: one alone at its
// aspect, several as a grid of tiles with each file's name under it. A click
// on one opens the attachment preview.
func (u *window) chatShots(gtx C, th *ui.Theme, p *chatPane, session string, resolve func(string) (chatShot, bool), written []string) D {
	var shown []shownShot
	for _, w := range written {
		s, ok := resolve(w)
		if !ok {
			continue
		}
		if img := u.shotImage(session, s); img != nil {
			shown = append(shown, shownShot{s.key, img})
		}
	}
	switch len(shown) {
	case 0:
		return D{}
	case 1:
		return u.shotButton(gtx, th, p, shown[0].key, func(gtx C) D { return shotAlone(gtx, th, shown[0].img) })
	}
	items := make([]ui.WrapChild, len(shown))
	for i, s := range shown {
		items[i] = ui.WrapItem(func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return u.shotButton(gtx, th, p, s.key, func(gtx C) D { return shotTile(gtx, th, s.img) })
				}),
				ui.VGap(chatShotNameGap),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Max.X = gtx.Dp(chatShotTileW)
					return th.Text(ui.TextXS, filepath.Base(s.key)).Mono().Muted().Layout(gtx)
				}),
			)
		})
	}
	return ui.Wrap{GapX: chatShotGapX, GapY: chatShotGapY, ContentStart: true}.Layout(gtx, items...)
}

func (u *window) shotButton(gtx C, th *ui.Theme, p *chatPane, key string, w layout.Widget) D {
	c, ok := p.shots[key]
	if !ok {
		if p.shots == nil {
			p.shots = map[string]*ui.Clickable{}
		}
		c = new(ui.Clickable)
		p.shots[key] = c
	}
	if c.Clicked(gtx) {
		u.attachPreview.show(u, key)
		gtx.Execute(op.InvalidateCmd{})
	}
	return c.Layout(gtx, w)
}

// shotAlone is img at its own size in dp, shrunk into chatShotMaxW by chatShotMaxH and the
// column.
func shotAlone(gtx C, th *ui.Theme, img *previewImage) D {
	maxW := min(gtx.Constraints.Max.X, gtx.Dp(chatShotMaxW))
	w, h := float32(gtx.Dp(unit.Dp(img.width))), float32(gtx.Dp(unit.Dp(img.height)))
	scale := min(1, float32(maxW)/w, float32(gtx.Dp(chatShotMaxH))/h)
	return shotFrame(gtx, th, img, image.Pt(max(1, int(w*scale)), max(1, int(h*scale))))
}

// shotTile is img whole on its tile.
func shotTile(gtx C, th *ui.Theme, img *previewImage) D {
	return shotFrame(gtx, th, img, image.Pt(gtx.Dp(chatShotTileW), gtx.Dp(chatShotTileH)))
}

// shotFrame is img contained in size on the Muted fill, at RadiusLG with a
// Border hairline, as the composer's cards are.
func shotFrame(gtx C, th *ui.Theme, img *previewImage, size image.Point) D {
	gtx.Constraints = layout.Exact(size)
	radius := gtx.Dp(ui.RadiusLG)
	func() {
		defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
		paint.FillShape(gtx.Ops, th.Over(th.Muted), clip.Rect{Max: size}.Op())
		pic := th.Image(img.src)
		pic.Fit = widget.Contain
		pic.Layout(gtx)
	}()
	ui.InsetBorder(gtx, size, radius, th.Over(th.Border))
	return D{Size: size}
}
