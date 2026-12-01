package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/webp"
)

func (c *client) upload(path, field, filename string, data []byte) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if field != "" {
		part, _ := mw.CreateFormFile(field, filename)
		_, _ = part.Write(data)
	}
	_ = mw.Close()
	req := httptest.NewRequest("POST", "http://localhost:8000"+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.RemoteAddr = c.ip + ":4000"
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func picture(w, h int, encode func(*bytes.Buffer, image.Image)) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: 120, A: 255})
		}
	}
	var b bytes.Buffer
	encode(&b, img)
	return b.Bytes()
}

func pngOf(w, h int) []byte {
	return picture(w, h, func(b *bytes.Buffer, i image.Image) { _ = png.Encode(b, i) })
}

func avatarWorld(t *testing.T) (*world, string) {
	root := t.TempDir()
	return newWorld(t, map[string]string{"UPLOADS_ROOT": root}), root
}

func avatarOf(t *testing.T, rec *httptest.ResponseRecorder) *string {
	t.Helper()
	var body struct {
		Data struct {
			Profile struct {
				URL *string `json:"avatar_url"`
			} `json:"profile"`
		} `json:"data"`
	}
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return decodeInto(t, rec, &body).Data.Profile.URL
}

func decodeInto[T any](t *testing.T, rec *httptest.ResponseRecorder, v *T) *T {
	t.Helper()
	*v = decode[T](t, rec)
	return v
}

func TestAvatarIsStoredAsASquareWebPAndReplacesThePrevious(t *testing.T) {
	w, root := avatarWorld(t)
	c := newClient(t, w.h)
	w.register(c, "Avatar")

	// A wide JPEG is centre-cropped to 256 by 256.
	wide := picture(800, 400, func(b *bytes.Buffer, i image.Image) { _ = jpeg.Encode(b, i, nil) })
	url1 := avatarOf(t, c.upload("/api/v1/me/avatar", "avatar", "me.jpg", wide))
	if url1 == nil || !strings.HasPrefix(*url1, "http://localhost:8000/storage/avatars/") || !strings.HasSuffix(*url1, ".webp") {
		t.Fatalf("url %v", url1)
	}
	file1 := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(*url1, "http://localhost:8000/storage/")))
	f, err := os.Open(file1)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := webp.DecodeConfig(f)
	_ = f.Close()
	if err != nil || cfg.Width != 256 || cfg.Height != 256 {
		t.Fatalf("stored %v %+v", err, cfg)
	}

	// A new upload gets a new random name and the old file is deleted.
	url2 := avatarOf(t, c.upload("/api/v1/me/avatar", "avatar", "again.png", pngOf(300, 300)))
	if url2 == nil || *url2 == *url1 {
		t.Fatalf("a new name each time: %v %v", url1, url2)
	}
	if _, err := os.Stat(file1); !os.IsNotExist(err) {
		t.Fatal("the previous avatar file is deleted")
	}
	if me := decode[userBody](t, c.do("GET", "/api/v1/me", nil)); me.Data.Prof.Locale == "" {
		t.Fatal("me still works")
	}

	// Removing deletes the file and clears the URL.
	rec := c.do("DELETE", "/api/v1/me/avatar", nil)
	if avatarOf(t, rec) != nil {
		t.Fatal("the avatar url is cleared")
	}
	entries, _ := os.ReadDir(filepath.Join(root, "avatars"))
	for _, e := range entries {
		files, _ := os.ReadDir(filepath.Join(root, "avatars", e.Name()))
		if len(files) != 0 {
			t.Fatalf("files left: %v", files)
		}
	}
	if avatarOf(t, c.do("DELETE", "/api/v1/me/avatar", nil)) != nil {
		t.Fatal("removing twice is fine")
	}
}

func TestAvatarKeepsOnlyPixels(t *testing.T) {
	w, root := avatarWorld(t)
	c := newClient(t, w.h)
	w.register(c, "Polyglot")
	payload := append(pngOf(200, 200), []byte("<?php system($_GET['c']); ?>SECRET-PAYLOAD")...)
	url := avatarOf(t, c.upload("/api/v1/me/avatar", "avatar", "x.png", payload))
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(*url, "http://localhost:8000/storage/"))))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("SECRET-PAYLOAD")) || bytes.Contains(b, []byte("<?php")) {
		t.Fatal("bytes that are not pixels survived the re-encoding")
	}
	// The exact limits are accepted: 64 by 64 and a 6000 wide strip.
	if avatarOf(t, c.upload("/api/v1/me/avatar", "avatar", "f", pngOf(64, 64))) == nil {
		t.Error("64 px is allowed")
	}
	if avatarOf(t, c.upload("/api/v1/me/avatar", "avatar", "f", picture(6000, 64, func(b *bytes.Buffer, i image.Image) { _ = png.Encode(b, i) }))) == nil {
		t.Error("6000 px is allowed")
	}
}

func TestAvatarRefusals(t *testing.T) {
	w, root := avatarWorld(t)
	c := newClient(t, w.h)
	w.register(c, "Refusals")

	var gifBytes bytes.Buffer
	_ = gif.Encode(&gifBytes, image.NewPaletted(image.Rect(0, 0, 100, 100), color.Palette{color.Black, color.White}), nil)
	// 6001 by 1 is a tiny file claiming too many pixels.
	wide := picture(6001, 1, func(b *bytes.Buffer, i image.Image) { _ = png.Encode(b, i) })

	for name, tc := range map[string]struct {
		field string
		data  []byte
		want  string
	}{
		"no file":             {"", nil, "required"},
		"larger than 2 MB":    {"avatar", bytes.Repeat([]byte{1}, 2<<20+1), "max_size"},
		"not an image":        {"avatar", []byte("hello"), "image"},
		"an svg":              {"avatar", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), "image"},
		"a gif":               {"avatar", gifBytes.Bytes(), "image"},
		"too small":           {"avatar", pngOf(63, 200), "image_dimensions"},
		"too wide":            {"avatar", wide, "image_dimensions"},
		"a truncated picture": {"avatar", pngOf(200, 200)[:60], "image"},
	} {
		rec := c.upload("/api/v1/me/avatar", tc.field, "f", tc.data)
		if rec.Code != 422 || issueCodes(t, rec)["avatar"] != tc.want {
			t.Errorf("%s: %d %s (want %s)", name, rec.Code, rec.Body.String(), tc.want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "avatars")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(root, "avatars"))
		for _, e := range entries {
			if files, _ := os.ReadDir(filepath.Join(root, "avatars", e.Name())); len(files) != 0 {
				t.Fatalf("a refused upload left files: %v", files)
			}
		}
	}
	// A form field with another name is not an avatar: the contract refuses it as unreadable.
	if rec := c.upload("/api/v1/me/avatar", "photo", "f", pngOf(100, 100)); rec.Code != 400 && rec.Code != 422 {
		t.Errorf("the wrong field: %d", rec.Code)
	}
	// Signed out is 401, before anything is read.
	if rec := newClient(t, w.h).upload("/api/v1/me/avatar", "avatar", "f", pngOf(100, 100)); rec.Code != 401 {
		t.Errorf("signed out: %d", rec.Code)
	}
}

func TestAvatarUploadsHaveTheirOwnLimit(t *testing.T) {
	w, _ := avatarWorld(t)
	c := newClient(t, w.h)
	w.register(c, "Uploads")
	img := pngOf(80, 80)
	for i := range 10 {
		if rec := c.upload("/api/v1/me/avatar", "avatar", "f", img); rec.Code != 200 {
			t.Fatalf("upload %d: %d", i+1, rec.Code)
		}
	}
	if rec := c.upload("/api/v1/me/avatar", "avatar", "f", img); rec.Code != 429 {
		t.Fatalf("the 11th a minute: %d", rec.Code)
	}
}

func TestLocalUploadsAreServedUnderStorageInDevelopment(t *testing.T) {
	w, _ := avatarWorld(t)
	c := newClient(t, w.h)
	w.register(c, "Served")
	url := avatarOf(t, c.upload("/api/v1/me/avatar", "avatar", "f", pngOf(100, 100)))
	path := strings.TrimPrefix(*url, "http://localhost:8000")
	rec := newClient(t, w.h).do("GET", path, nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/") || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("%d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
	}
	for _, p := range []string{"/storage/avatars", "/storage/", "/storage/../../etc/passwd", "/storage/avatars/../../../go.mod", "/storage/missing.webp"} {
		if rec := newClient(t, w.h).do("GET", p, nil); rec.Code == 200 {
			t.Errorf("%s answered 200: no listings, no traversal", p)
		}
	}
}
