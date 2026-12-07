package service

import (
	"bytes"
	"image"
	_ "image/gif"  // форматы FR-IMG-3
	_ "image/jpeg" //
	_ "image/png"  //

	_ "golang.org/x/image/webp"
)

var imageMimes = map[string]string{
	"png":  "image/png",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"webp": "image/webp",
}

// sniffImage определяет тип и размеры картинки по содержимому — по сигнатуре и заголовку
// формата, а не по имени файла и не по заявленному типу (FR-IMG-4). SVG и всё прочее, кроме
// PNG, JPEG, GIF и WebP, не принимается. Пределы размеров проверяет вызывающий.
func sniffImage(data []byte) (mime string, width, height int, ok bool) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", 0, 0, false
	}
	mime, ok = imageMimes[format]
	if !ok || cfg.Width < 1 || cfg.Height < 1 {
		return "", 0, 0, false
	}
	return mime, cfg.Width, cfg.Height, true
}
