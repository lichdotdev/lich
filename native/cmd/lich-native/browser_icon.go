package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"log"

	"gioui.org/op/clip"
	"gioui.org/op/paint"
	xdraw "golang.org/x/image/draw"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// tabIcon is a page's icon, scaled once per size it is drawn at: Gio only
// scales linearly, which shimmers when a 32px icon shrinks to 12dp. sized is
// only touched on the UI goroutine.
type tabIcon struct {
	src image.Image
	// tone is the color its page's capsule is tinted with, zero for an icon
	// that has none.
	tone  color.NRGBA
	sized map[int]paint.ImageOp
}

func (ic *tabIcon) at(px int) paint.ImageOp {
	if img, ok := ic.sized[px]; ok {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, px, px))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), ic.src, ic.src.Bounds(), xdraw.Over, nil)
	img := paint.NewImageOp(dst)
	ic.sized[px] = img
	return img
}

// tabIcon is the icon key names, nil while it is read, when it failed, or for
// none; the first ask reads it from the backend and redraws once it is in.
func (m *model) tabIcon(key string) *tabIcon {
	if m == nil || key == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ic, asked := m.browsers.icons[key]; asked || m.client == nil {
		return ic
	}
	m.browsers.icons[key] = nil
	go m.readTabIcon(m.client, key)
	return nil
}

func (m *model) readTabIcon(client *backend.Client, key string) {
	data, err := client.BrowserIcon(context.Background(), key)
	if err != nil {
		log.Printf("browser: read a page's icon: %v", err)
		return
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Printf("browser: decode a page's icon: %v", err)
		return
	}
	m.mu.Lock()
	m.browsers.icons[key] = &tabIcon{src: img, tone: iconTone(img), sized: map[int]paint.ImageOp{}}
	m.mu.Unlock()
	m.invalidate()
}

// tabIconMark draws ic at siteIcon, its corners clipped.
func tabIconMark(gtx C, ic *tabIcon) D {
	side := gtx.Dp(siteIcon)
	size := image.Pt(side, side)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(siteIconRadius)).Push(gtx.Ops).Pop()
	ic.at(side).Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return D{Size: size}
}

// iconChroma is how far apart an icon's channels must average for its colors,
// and not its grays, to be the site's.
const iconChroma = 16

// iconTone is the one color of an icon: its opaque pixels averaged, each by how
// colorful it is, or all alike where the icon is gray.
func iconTone(img image.Image) color.NRGBA {
	var vivid, plain [3]float64
	var weight, opaque float64
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 0x80 {
				continue
			}
			chroma := float64(max(c.R, c.G, c.B) - min(c.R, c.G, c.B))
			for i, v := range [3]uint8{c.R, c.G, c.B} {
				vivid[i] += float64(v) * chroma
				plain[i] += float64(v)
			}
			weight += chroma
			opaque++
		}
	}
	if opaque == 0 {
		return color.NRGBA{}
	}
	sum, by := plain, opaque
	if weight/opaque > iconChroma {
		sum, by = vivid, weight
	}
	return color.NRGBA{R: uint8(sum[0] / by), G: uint8(sum[1] / by), B: uint8(sum[2] / by), A: 0xff}
}

// The contrast a site's tone keeps against the island: under the floor a dark
// icon tints nothing on dark (a light one on light), over the ceiling a white
// one on dark glares.
const (
	toneFloor   = 3
	toneCeiling = 8
	toneStep    = 0.1
)

// siteTone is the color a page's capsule is tinted with: its icon's, held
// between toneFloor and toneCeiling against the island, or gray with none.
func siteTone(th *ui.Theme, icon *tabIcon) color.NRGBA {
	if icon == nil || icon.tone.A == 0 {
		return th.Dim()
	}
	c := icon.tone
	for mix := 0; mix < 1/toneStep && ui.Contrast(c, th.Sidebar) < toneFloor; mix++ {
		c = ui.MixOKLab(c, th.Foreground, toneStep)
	}
	for mix := 0; mix < 1/toneStep && ui.Contrast(c, th.Sidebar) > toneCeiling; mix++ {
		c = ui.MixOKLab(c, th.Sidebar, toneStep)
	}
	return c
}
