// Package imaging re-encodes images the way every upload is stored (avatars, lesson media): decode
// PNG, JPEG, GIF or WebP, shrink to a maximum width keeping the aspect ratio, encode as WebP. Pure
// Go (gen2brain/webp runs libwebp compiled to WebAssembly), so the distroless image needs no cgo.
package imaging

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif" // registered decoders
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// ErrNotAnImage reports bytes no registered decoder reads (SVG included: it is refused, D-security).
var ErrNotAnImage = errors.New("imaging: not a PNG, JPEG, GIF or WebP image")

// MaxSide is the largest width or height accepted, the upload limit (64 to 6000 px).
const MaxSide = 6000

// ErrTooLarge reports an image wider or taller than MaxSide.
var ErrTooLarge = errors.New("imaging: wider or taller than 6000 px")

// WebP is a re-encoded image.
type WebP struct {
	Bytes         []byte
	Width, Height int
}

// ToWebP decodes data, shrinks it to maxWidth when wider (height rounded half away from zero, as
// PHP's round), and encodes it as lossy WebP at quality with transparency kept.
func ToWebP(data []byte, maxWidth, quality int) (WebP, error) {
	// Read the size before decoding, so a small file claiming a huge image is refused cheaply.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return WebP{}, ErrNotAnImage
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxSide || cfg.Height > MaxSide {
		return WebP{}, ErrTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return WebP{}, ErrNotAnImage
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxWidth {
		h = int(math.Round(float64(h) * float64(maxWidth) / float64(w)))
		w = maxWidth
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	}
	var out bytes.Buffer
	if err := webp.Encode(&out, dst, webp.Options{Quality: quality}); err != nil {
		return WebP{}, err
	}
	return WebP{Bytes: out.Bytes(), Width: w, Height: h}, nil
}
