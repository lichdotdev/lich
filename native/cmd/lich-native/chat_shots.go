package main

// The images an agent names in code in its answers, drawn under the block
// that names them: a file of the checkout, an absolute path, or one in the
// session's artifact folder, where lich has an agent put the shots it takes.

import (
	"context"
	"image"
	"path"
	"path/filepath"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// chatShotMaxW and chatShotMaxH are the box one image alone fits in, at
	// its own aspect.
	chatShotMaxW, chatShotMaxH = ui.Space(120), ui.Space(80)
	// chatShotRow is the height of several in rows, and chatShotGap the room
	// between them either way. chatShotMinW keeps a sliver clickable.
	chatShotRow, chatShotGap = ui.Space(39), ui.Space(2)
	chatShotMinW             = ui.Space(6)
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
	img, _, _ := u.pictureImage(picture{chatShot: s, session: session})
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
	shot chatShot
	img  *previewImage
}

// chatShots draws the images of written that have loaded: one alone at its
// aspect, several in rows of one height. A click on one opens the picture
// screen on the message's pictures.
func (u *window) chatShots(gtx C, th *ui.Theme, p *chatPane, session string, resolve func(string) (chatShot, bool), written []string) D {
	var shown []shownShot
	var block messagePictures
	for _, w := range written {
		s, ok := resolve(w)
		if !ok {
			continue
		}
		if img := u.shotImage(session, s); img != nil {
			shown = append(shown, shownShot{s, img})
			block = block.add(picture{chatShot: s, session: session})
		}
	}
	items := make([]ui.WrapChild, len(shown))
	for i, s := range shown {
		items[i] = ui.WrapItem(func(gtx C) D {
			return u.shotButton(gtx, th, p, block, s, len(shown) == 1)
		})
	}
	if len(items) == 0 {
		return D{}
	}
	return ui.Wrap{GapX: chatShotGap, GapY: chatShotGap, ContentStart: true}.Layout(gtx, items...)
}

// shotControl is one picture's click and name, per message: the same file in
// two of them opens each on its own pictures.
type shotControl struct {
	click ui.Clickable
	tip   ui.Tooltip
}

func (u *window) shotButton(gtx C, th *ui.Theme, p *chatPane, block messagePictures, s shownShot, alone bool) D {
	key := p.source.md + "\x00" + s.shot.key
	c, ok := p.shots[key]
	if !ok {
		if p.shots == nil {
			p.shots = map[string]*shotControl{}
		}
		c = new(shotControl)
		p.shots[key] = c
	}
	if c.click.Clicked(gtx) {
		// A body no row named as a message walks its own block.
		list := p.pictures()
		if list.index(s.shot.key) < 0 {
			list = block
		}
		u.viewer.show(list, s.shot.key)
		gtx.Execute(op.InvalidateCmd{})
	}
	return u.pictureThumb(gtx, th, &c.click, &c.tip, filepath.Base(s.shot.key), s.img, func(gtx C) D {
		if alone {
			return shotAlone(gtx, th, s.img)
		}
		return shotAt(gtx, th, s.img, chatShotRow)
	})
}

// pictureThumb is a picture in the conversation, named by its tooltip.
func (u *window) pictureThumb(gtx C, th *ui.Theme, click *ui.Clickable, tip *ui.Tooltip, name string, img *previewImage, draw layout.Widget) D {
	return th.Tooltip(&u.root, tip, name).Layout(gtx, func(gtx C) D {
		return click.Layout(gtx, func(gtx C) D {
			semantic.LabelOp(name).Add(gtx.Ops)
			return draw(gtx)
		})
	})
}

// shotAlone is img at its own size in dp, shrunk into chatShotMaxW by chatShotMaxH and the
// column.
func shotAlone(gtx C, th *ui.Theme, img *previewImage) D {
	maxW := min(gtx.Constraints.Max.X, gtx.Dp(chatShotMaxW))
	w, h := float32(gtx.Dp(unit.Dp(img.width))), float32(gtx.Dp(unit.Dp(img.height)))
	scale := min(1, float32(maxW)/w, float32(gtx.Dp(chatShotMaxH))/h)
	return shotFrame(gtx, th, img, image.Pt(max(1, int(w*scale)), max(1, int(h*scale))))
}

// shotAt is img height high at its own aspect, lower only where the column is
// narrower than that makes it.
func shotAt(gtx C, th *ui.Theme, img *previewImage, height unit.Dp) D {
	h := float32(gtx.Dp(height))
	w := h * float32(img.width) / float32(img.height)
	if maxW := float32(gtx.Constraints.Max.X); w > maxW {
		w, h = maxW, maxW*float32(img.height)/float32(img.width)
	}
	return shotFrame(gtx, th, img, image.Pt(max(gtx.Dp(chatShotMinW), int(w+0.5)), max(1, int(h+0.5))))
}

// shotFrame is img contained in size, at RadiusLG with a Border hairline.
func shotFrame(gtx C, th *ui.Theme, img *previewImage, size image.Point) D {
	gtx.Constraints = layout.Exact(size)
	radius := gtx.Dp(ui.RadiusLG)
	func() {
		defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
		pic := th.Image(img.src)
		pic.Fit = widget.Contain
		pic.Layout(gtx)
	}()
	ui.InsetBorder(gtx, size, radius, th.Over(th.Border))
	return D{Size: size}
}
