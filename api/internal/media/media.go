// Package media turns an uploaded image into the sized JPEG variants the app serves, plus a blurhash
// placeholder shown while the real image loads.
package media

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // register decoders
	"image/jpeg"
	_ "image/png"

	"github.com/buckket/go-blurhash"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Variant widths. Images are never upscaled.
var Sizes = []struct {
	Name  string
	Width int
}{{"sm", 320}, {"md", 640}, {"lg", 1080}}

const (
	maxPixels = 40_000_000 // guards against decompression bombs (e.g. a 50k x 50k PNG)
	maxSide   = 12_000
	jpegQ     = 82
	maxAspect = 3.0
)

var ErrUnsupported = errors.New("unsupported or corrupt image")

// Sniff checks the declared format from the header only, without decoding pixels.
func Sniff(b []byte) (format string, w, h int, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return "", 0, 0, ErrUnsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width*cfg.Height > maxPixels {
		return "", 0, 0, fmt.Errorf("image is too large (%dx%d)", cfg.Width, cfg.Height)
	}
	return format, cfg.Width, cfg.Height, nil
}

type Result struct {
	Width, Height int
	Blurhash      string
	Variants      map[string][]byte // name -> JPEG bytes
}

func Process(b []byte) (*Result, error) {
	if _, _, _, err := Sniff(b); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ErrUnsupported
	}
	src = applyOrientation(src, jpegOrientation(b))
	src = cropToAspect(src, maxAspect)

	bounds := src.Bounds()
	res := &Result{Width: bounds.Dx(), Height: bounds.Dy(), Variants: map[string][]byte{}}
	for _, s := range Sizes {
		w := s.Width
		if w > bounds.Dx() {
			w = bounds.Dx()
		}
		img := resize(src, w)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQ}); err != nil {
			return nil, err
		}
		res.Variants[s.Name] = buf.Bytes()
	}

	tiny := resize(src, 32)
	hash, err := blurhash.Encode(4, 3, tiny)
	if err == nil {
		res.Blurhash = hash
	}
	return res, nil
}

// resize scales to width w (keeping the aspect ratio) onto an opaque white background, since JPEG has
// no alpha channel and transparent PNG pixels would otherwise turn black.
func resize(src image.Image, w int) *image.RGBA {
	b := src.Bounds()
	h := int(float64(b.Dy()) * float64(w) / float64(b.Dx()))
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

// cropToAspect centre-crops extreme panoramas or strips so the feed layout stays sane.
func cropToAspect(src image.Image, max float64) image.Image {
	b := src.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	type sub interface {
		SubImage(r image.Rectangle) image.Image
	}
	s, ok := src.(sub)
	if !ok {
		return src
	}
	switch {
	case w/h > max:
		nw := int(h * max)
		x0 := b.Min.X + (b.Dx()-nw)/2
		return s.SubImage(image.Rect(x0, b.Min.Y, x0+nw, b.Max.Y))
	case h/w > max:
		nh := int(w * max)
		y0 := b.Min.Y + (b.Dy()-nh)/2
		return s.SubImage(image.Rect(b.Min.X, y0, b.Max.X, y0+nh))
	}
	return src
}
