package storage

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // регистрация декодера PNG

	"golang.org/x/image/draw"
)

// MaxImagePixels — защита от «бомб» распаковки: слишком большие изображения не обрабатываются.
const MaxImagePixels = 40_000_000

// ThumbnailMaker создаёт JPEG-превью с ограничением по большей стороне.
type ThumbnailMaker struct {
	MaxSide int
	Quality int
}

func NewThumbnailMaker() *ThumbnailMaker { return &ThumbnailMaker{MaxSide: 320, Quality: 80} }

func (t *ThumbnailMaker) Thumbnail(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width*cfg.Height > MaxImagePixels {
		return nil, fmt.Errorf("изображение слишком большое: %dx%d", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := fit(src.Bounds().Dx(), src.Bounds().Dy(), t.MaxSide)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Белый фон, чтобы прозрачные PNG не стали чёрными после перевода в JPEG.
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: t.Quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fit уменьшает размеры с сохранением пропорций так, чтобы большая сторона была не больше limit.
func fit(w, h, limit int) (int, int) {
	if w <= limit && h <= limit {
		return w, h
	}
	if w >= h {
		return limit, max(1, h*limit/w)
	}
	return max(1, w*limit/h), limit
}
