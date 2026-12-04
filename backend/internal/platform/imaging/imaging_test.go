package imaging

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"golang.org/x/image/webp"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.NRGBA{R: 200, A: 128})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestShrinksWideImagesKeepingTheRatio(t *testing.T) {
	out, err := ToWebP(pngOf(t, 3200, 1001), 1600, 82)
	if err != nil {
		t.Fatal(err)
	}
	if out.Width != 1600 || out.Height != 501 { // 1001 * 1600 / 3200 = 500.5, rounded half away from zero
		t.Fatalf("got %dx%d", out.Width, out.Height)
	}
	cfg, err := webp.DecodeConfig(bytes.NewReader(out.Bytes))
	if err != nil || cfg.Width != 1600 || cfg.Height != 501 {
		t.Fatalf("output is not that WebP: %v %+v", err, cfg)
	}
}

func TestKeepsSmallImagesAtTheirSize(t *testing.T) {
	out, err := ToWebP(pngOf(t, 64, 40), 1600, 82)
	if err != nil || out.Width != 64 || out.Height != 40 {
		t.Fatalf("%v %+v", err, out)
	}
}

func TestRefusesHugeImagesBeforeDecoding(t *testing.T) {
	if _, err := ToWebP(pngOf(t, 6001, 2), 1600, 82); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestRefusesWhatIsNotAnImage(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if _, err := ToWebP(svg, 1600, 82); !errors.Is(err, ErrNotAnImage) {
		t.Fatalf("got %v", err)
	}
}
