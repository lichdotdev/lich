//go:build !linux

package main

import (
	"bytes"
	"image"
	"image/jpeg"
)

// Only Linux's lich-browser sends JPEG frames: on macOS and Windows the page
// draws its own surface, so libjpeg-turbo is left out there.
func decodeJPEG(raw []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(raw)) }
