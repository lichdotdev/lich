package main

import (
	"image"

	"github.com/lichdotdev/lich/native/internal/turbojpeg"
)

func decodeJPEG(raw []byte) (image.Image, error) { return turbojpeg.Decode(raw) }
