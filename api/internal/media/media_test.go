package media

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func pngOf(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// bombHeader is a PNG whose header claims 50,000 x 50,000 pixels; Sniff must refuse it without decoding.
func bombHeader() []byte {
	var b bytes.Buffer
	b.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 50000)
	binary.BigEndian.PutUint32(ihdr[4:], 50000)
	ihdr[8], ihdr[9] = 8, 2
	chunk := append([]byte("IHDR"), ihdr...)
	_ = binary.Write(&b, binary.BigEndian, uint32(13))
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

func TestSniffRejectsDecompressionBomb(t *testing.T) {
	if _, _, _, err := Sniff(bombHeader()); err == nil {
		t.Fatal("expected a 50k x 50k image to be rejected")
	}
	if _, _, _, err := Sniff([]byte("not an image")); err != ErrUnsupported {
		t.Fatalf("want ErrUnsupported, got %v", err)
	}
}

func TestProcessVariantsNeverUpscale(t *testing.T) {
	res, err := Process(pngOf(500, 400))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"sm": 320, "md": 500, "lg": 500}
	for name, w := range want {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(res.Variants[name]))
		if err != nil {
			t.Fatal(name, err)
		}
		if cfg.Width != w {
			t.Errorf("%s: width %d, want %d", name, cfg.Width, w)
		}
	}
	if res.Blurhash == "" {
		t.Error("missing blurhash")
	}
}

func TestProcessCropsExtremePanoramas(t *testing.T) {
	res, err := Process(pngOf(3000, 300)) // 10:1
	if err != nil {
		t.Fatal(err)
	}
	if r := float64(res.Width) / float64(res.Height); r > maxAspect+0.01 {
		t.Fatalf("aspect %.2f exceeds %.1f", r, maxAspect)
	}
}

func TestTransparentPixelsBecomeWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40)) // fully transparent
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	res, err := Process(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	out, _ := jpeg.Decode(bytes.NewReader(res.Variants["sm"]))
	r, g, bl, _ := out.At(20, 20).RGBA()
	c := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255}
	if c.R < 245 || c.G < 245 || c.B < 245 {
		t.Fatalf("transparent area should be white, got %v", c)
	}
}
