package utils

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"

	"github.com/Pepijn98/kyra/models"
	"golang.org/x/image/draw"
)

var errImage = errors.New("invalid or oversized image")

// Port the legacy fit-within rule. Only thumbnails may enlarge the source.
func fit(src image.Image, limit, quality int) ([]byte, error) {
	b := src.Bounds()
	longest := max(b.Dx(), b.Dy())
	w, h := max(1, b.Dx()*limit/longest), max(1, b.Dy()*limit/longest)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality})
	return buf.Bytes(), err
}

func Process(data []byte) (models.Image, map[string][]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 24_000_000 {
		return models.Image{}, nil, errImage
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return models.Image{}, nil, errImage
	}
	thumb, err := fit(src, 360, 50)
	if err != nil {
		return models.Image{}, nil, err
	}
	files := map[string][]byte{"original": data, "thumbnail": thumb}
	if max(cfg.Width, cfg.Height) > 2000 {
		files["preview"], err = fit(src, 2000, 90)
		if err != nil {
			return models.Image{}, nil, err
		}
	}
	return models.Image{Width: cfg.Width, Height: cfg.Height, MIME: "image/" + format, Size: len(data), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}, files, nil
}
