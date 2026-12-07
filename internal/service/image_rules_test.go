package service

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

// FR-IMG-3, FR-IMG-4: тип и размеры — по содержимому; SVG и прочее не принимается.
func TestSniffImage(t *testing.T) {
	img := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.Black, color.White})
	encode := func(f func(*bytes.Buffer) error) []byte {
		var b bytes.Buffer
		if err := f(&b); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	pngData := encode(func(b *bytes.Buffer) error { return png.Encode(b, img) })
	for _, c := range []struct {
		name          string
		data          []byte
		mime          string
		width, height int
	}{
		{"png", pngData, "image/png", 3, 2},
		{"jpeg", encode(func(b *bytes.Buffer) error { return jpeg.Encode(b, img, nil) }), "image/jpeg", 3, 2},
		{"gif", encode(func(b *bytes.Buffer) error { return gif.Encode(b, img, nil) }), "image/gif", 3, 2},
		{"webp", webp, "image/webp", 1, 1},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="3" height="2"/>`), "", 0, 0},
		{"текст", []byte("не картинка"), "", 0, 0},
		{"пусто", nil, "", 0, 0},
		{"обрезанный заголовок", pngData[:12], "", 0, 0},
	} {
		mime, w, h, ok := sniffImage(c.data)
		if ok != (c.mime != "") || mime != c.mime || w != c.width || h != c.height {
			t.Errorf("%s: %q %dx%d %v", c.name, mime, w, h, ok)
		}
	}
}

// FR-IMG-1: не больше maxImages картинок, без повторов.
func TestCheckImageIDs(t *testing.T) {
	for _, c := range []struct {
		ids  []int64
		want string
	}{
		{nil, ""},
		{[]int64{2, 1}, ""},
		{[]int64{1, 1}, "invalid"},
		{[]int64{0}, "invalid"},
		{make([]int64, maxImages+1), "too_many_images"},
	} {
		if got := checkImageIDs(c.ids); got != c.want {
			t.Errorf("%v: %q, ожидалось %q", c.ids, got, c.want)
		}
	}
}
