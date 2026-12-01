package imaging

import (
	"bytes"
	"image"

	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

// decodeSlots bounds the pictures decoded at the same time in this process.
var decodeSlots = make(chan struct{}, 3)

// Inspect reads the format and size of an image without decoding its pixels. The format is one of
// "png", "jpeg", "gif" or "webp".
func Inspect(data []byte) (format string, width, height int, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", 0, 0, ErrNotAnImage
	}
	return format, cfg.Width, cfg.Height, nil
}

// SquareWebP centre-crops an image to a square, scales it to side by side pixels and encodes it as
// lossy WebP at quality. Decoding and re-encoding drops everything in the upload that is not
// pixels (metadata, embedded payloads).
func SquareWebP(data []byte, side, quality int) ([]byte, error) {
	// A 6000 by 6000 picture is 144 MB decoded: at most a few at once, whoever asks.
	decodeSlots <- struct{}{}
	defer func() { <-decodeSlots }()
	if _, w, h, err := Inspect(data); err != nil {
		return nil, err
	} else if w < 1 || h < 1 || w > MaxSide || h > MaxSide {
		return nil, ErrTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrNotAnImage
	}
	b := src.Bounds()
	edge := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-edge)/2, b.Min.Y+(b.Dy()-edge)/2
	crop := image.Rect(x0, y0, x0+edge, y0+edge)
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	var out bytes.Buffer
	if err := webp.Encode(&out, dst, webp.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
