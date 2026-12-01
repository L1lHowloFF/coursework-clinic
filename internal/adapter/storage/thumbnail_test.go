package storage

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestThumbnail(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1200, 600))
	for x := 0; x < 1200; x++ {
		src.Set(x, 300, color.NRGBA{255, 0, 0, 255})
	}
	var buf bytes.Buffer
	png.Encode(&buf, src)

	out, err := NewThumbnailMaker().Thumbnail(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("превью должно быть JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 160 {
		t.Fatalf("размер превью %dx%d, ожидалось 320x160 с сохранением пропорций", b.Dx(), b.Dy())
	}
}

func TestThumbnailRejectsGarbage(t *testing.T) {
	if _, err := NewThumbnailMaker().Thumbnail([]byte("это не картинка")); err == nil {
		t.Fatal("ожидалась ошибка для не-изображения")
	}
}

func TestFit(t *testing.T) {
	cases := [][4]int{{100, 50, 100, 50}, {640, 480, 320, 240}, {480, 640, 240, 320}, {5000, 1, 320, 1}}
	for _, c := range cases {
		if w, h := fit(c[0], c[1], 320); w != c[2] || h != c[3] {
			t.Errorf("fit(%d,%d) = %d,%d, ожидалось %d,%d", c[0], c[1], w, h, c[2], c[3])
		}
	}
}
