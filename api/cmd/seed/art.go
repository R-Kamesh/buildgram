package main

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

// Procedural artwork so the demo needs no stock photos (and no licensing questions).

type rgb struct{ r, g, b float64 }

func hex(h uint32) rgb {
	return rgb{float64(h >> 16 & 0xff), float64(h >> 8 & 0xff), float64(h & 0xff)}
}

func mix(a, b rgb, t float64) rgb {
	t = clamp(t, 0, 1)
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func (c rgb) rgba() color.RGBA {
	return color.RGBA{uint8(clamp(c.r, 0, 255)), uint8(clamp(c.g, 0, 255)), uint8(clamp(c.b, 0, 255)), 255}
}

// grain adds film-like noise so flat gradients don't band after JPEG compression.
func grain(c rgb, r *rand.Rand, amt float64) rgb {
	n := (r.Float64() - 0.5) * amt
	return rgb{c.r + n, c.g + n, c.b + n}
}

func smoothstep(e0, e1, x float64) float64 {
	t := clamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

// ridge is cheap 1-D fractal noise for mountain and wave silhouettes.
func ridge(x float64, seed float64, oct int) float64 {
	v, amp, f := 0.0, 1.0, 1.0
	for i := 0; i < oct; i++ {
		v += amp * math.Sin(x*f*2.1+seed*(1.7+float64(i))) * math.Cos(x*f*1.3+seed*0.7*float64(i+1))
		amp *= 0.5
		f *= 2.05
	}
	return v
}

var palettes = map[string][]rgb{
	"dusk":    {hex(0x1d1a3a), hex(0x5b2a6e), hex(0xd0576b), hex(0xf6a96c), hex(0xffe3a3)},
	"dawn":    {hex(0x24375a), hex(0x6a7fb5), hex(0xe9a3b4), hex(0xfbd3b0), hex(0xfff3dc)},
	"desert":  {hex(0x3b1f2b), hex(0x8c3b3b), hex(0xd9774b), hex(0xf2b263), hex(0xfbe7c0)},
	"alpine":  {hex(0x0f2027), hex(0x203a43), hex(0x4f7f8f), hex(0xa9d3d9), hex(0xeaf6f6)},
	"forest":  {hex(0x0b1d13), hex(0x1f3d2b), hex(0x4c7a4d), hex(0xa8c686), hex(0xeef3d2)},
	"ocean":   {hex(0x031927), hex(0x0a4b6e), hex(0x1d8ab3), hex(0x7fd1e3), hex(0xe6f8fb)},
	"candy":   {hex(0x2d1b4e), hex(0xff6b9d), hex(0xffc75f), hex(0x6be3c4), hex(0xf9f871)},
	"mono":    {hex(0x111111), hex(0x3a3a3a), hex(0x8a8a8a), hex(0xd4d4d4), hex(0xf5f5f0)},
	"bauhaus": {hex(0xf2ead8), hex(0xe63946), hex(0x1d3557), hex(0xf4a261), hex(0x2a9d8f)},
	"neon":    {hex(0x07071a), hex(0x2b1055), hex(0xd53369), hex(0x00d4ff), hex(0xfdfc47)},
}

type painter func(w, h int, pal []rgb, r *rand.Rand) *image.RGBA

var painters = map[string]painter{
	"landscape": landscape,
	"waves":     waves,
	"blobs":     blobs,
	"bauhaus":   bauhaus,
	"city":      city,
	"rings":     rings,
}

// landscape: graded sky, a low sun, and layered ridgelines fading into haze.
func landscape(w, h int, p []rgb, r *rand.Rand) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sunX, sunY := 0.25+r.Float64()*0.5, 0.35+r.Float64()*0.2
	seeds := []float64{r.Float64() * 100, r.Float64() * 100, r.Float64() * 100, r.Float64() * 100}
	layers := 4
	for y := 0; y < h; y++ {
		fy := float64(y) / float64(h)
		sky := mix(p[1], p[3], smoothstep(0.0, 0.62, fy))
		sky = mix(sky, p[4], smoothstep(0.45, 0.7, fy)*0.6)
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			c := sky
			d := math.Hypot((fx-sunX)*float64(w)/float64(h), fy-sunY)
			c = mix(c, p[4], (1-smoothstep(0.0, 0.32, d))*0.55)
			c = mix(c, hex(0xfff6e0), 1-smoothstep(0.075, 0.08, d))
			for l := 0; l < layers; l++ {
				base := 0.52 + float64(l)*0.11
				amp := 0.09 - float64(l)*0.012
				hy := base + amp*ridge(fx*(2.2+float64(l)), seeds[l], 5)
				if fy > hy {
					t := float64(l) / float64(layers-1)
					mount := mix(mix(p[2], p[1], 0.35), p[0], t)
					haze := (1 - t) * 0.45 * (1 - smoothstep(hy, hy+0.25, fy))
					c = mix(mount, p[3], haze)
				}
			}
			img.SetRGBA(x, y, grain(c, r, 7).rgba())
		}
	}
	return img
}

// waves: stacked sine bands, each a shade deeper, like a long-exposure sea.
func waves(w, h int, p []rgb, r *rand.Rand) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bands := 7 + r.IntN(4)
	seed := r.Float64() * 50
	for y := 0; y < h; y++ {
		fy := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			c := mix(p[4], p[3], smoothstep(0, 0.35, fy))
			for b := 0; b < bands; b++ {
				t := float64(b) / float64(bands)
				line := 0.3 + t*0.75 + 0.035*ridge(fx*3+float64(b)*0.9, seed+float64(b), 3)
				if fy > line {
					c = mix(p[3], p[0], t*1.1)
					c = mix(c, p[4], 0.25*(1-smoothstep(line, line+0.012, fy)))
				}
			}
			img.SetRGBA(x, y, grain(c, r, 6).rgba())
		}
	}
	return img
}

// blobs: soft, overlapping colour fields, like an out-of-focus light study.
func blobs(w, h int, p []rgb, r *rand.Rand) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	type blob struct {
		x, y, rad float64
		c         rgb
	}
	n := 5 + r.IntN(4)
	bs := make([]blob, n)
	for i := range bs {
		bs[i] = blob{r.Float64(), r.Float64(), 0.18 + r.Float64()*0.35, p[1+r.IntN(len(p)-1)]}
	}
	for y := 0; y < h; y++ {
		fy := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			c := mix(p[0], p[1], fy*0.6)
			for _, b := range bs {
				d := math.Hypot(fx-b.x, (fy-b.y)*float64(h)/float64(w))
				c = mix(c, b.c, 0.85*(1-smoothstep(0, b.rad, d)))
			}
			img.SetRGBA(x, y, grain(c, r, 10).rgba())
		}
	}
	return img
}

// bauhaus: a grid of quarter circles, half discs and bars in a flat poster palette.
func bauhaus(w, h int, p []rgb, r *rand.Rand) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cols := 3 + r.IntN(2)
	cell := float64(w) / float64(cols)
	rows := int(math.Ceil(float64(h) / cell))
	type tile struct {
		kind   int
		bg, fg rgb
		rot    int
	}
	tiles := make([]tile, cols*rows)
	for i := range tiles {
		bg := p[r.IntN(len(p))]
		fg := p[r.IntN(len(p))]
		for fg == bg {
			fg = p[r.IntN(len(p))]
		}
		tiles[i] = tile{r.IntN(4), bg, fg, r.IntN(4)}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cx, cy := int(float64(x)/cell), int(float64(y)/cell)
			t := tiles[cy*cols+cx]
			u := (float64(x) - float64(cx)*cell) / cell
			v := (float64(y) - float64(cy)*cell) / cell
			for k := 0; k < t.rot; k++ {
				u, v = v, 1-u
			}
			c := t.bg
			switch t.kind {
			case 0: // quarter circle
				if math.Hypot(u, v) < 1 {
					c = t.fg
				}
			case 1: // disc
				if math.Hypot(u-0.5, v-0.5) < 0.36 {
					c = t.fg
				}
			case 2: // half disc
				if v > 0.5 && math.Hypot(u-0.5, v-0.5) < 0.5 {
					c = t.fg
				}
			case 3: // stripes
				if int(u*6)%2 == 0 {
					c = t.fg
				}
			}
			img.SetRGBA(x, y, grain(c, r, 8).rgba())
		}
	}
	return img
}

// city: a night skyline with lit windows under a gradient sky and stars.
func city(w, h int, p []rgb, r *rand.Rand) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	type bld struct{ x0, x1, top float64 }
	var blds []bld
	for x := -0.05; x < 1.05; {
		bw := 0.05 + r.Float64()*0.11
		blds = append(blds, bld{x, x + bw, 0.35 + r.Float64()*0.4})
		x += bw * (0.75 + r.Float64()*0.3)
	}
	stars := map[int]bool{}
	for i := 0; i < 220; i++ {
		stars[r.IntN(w)+r.IntN(int(float64(h)*0.55))*w] = true
	}
	winSeed := r.Uint64()
	for y := 0; y < h; y++ {
		fy := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			c := mix(p[0], p[2], smoothstep(0.1, 1.0, fy)*0.85)
			if stars[x+y*w] {
				c = mix(c, hex(0xffffff), 0.8)
			}
			for i := len(blds) - 1; i >= 0; i-- {
				b := blds[i]
				if fx >= b.x0 && fx < b.x1 && fy > b.top {
					c = mix(p[0], p[1], 0.25+0.15*float64(i%3))
					wx := (fx - b.x0) * float64(w) / 24
					wy := (fy - b.top) * float64(h) / 30
					if wx-math.Floor(wx) < 0.55 && wy-math.Floor(wy) < 0.5 {
						hsh := (uint64(i)*73856093 ^ uint64(int(wx))*19349663 ^ uint64(int(wy))*83492791 ^ winSeed) % 100
						if hsh < 38 {
							c = mix(p[3], p[4], float64(hsh)/38)
						}
					}
					break
				}
			}
			img.SetRGBA(x, y, grain(c, r, 6).rgba())
		}
	}
	return img
}

// rings: concentric bands around an off-centre point, like a tree slice or a sound wave.
func rings(w, h int, p []rgb, r *rand.Rand) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy := 0.3+r.Float64()*0.4, 0.3+r.Float64()*0.4
	freq := 14 + r.Float64()*10
	seed := r.Float64() * 10
	for y := 0; y < h; y++ {
		fy := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			ang := math.Atan2(fy-cy, fx-cx)
			d := math.Hypot(fx-cx, (fy-cy)*float64(h)/float64(w)) * (1 + 0.06*math.Sin(ang*3+seed))
			band := int(d*freq) % (len(p) - 1)
			t := d*freq - math.Floor(d*freq)
			c := mix(p[band+1], p[(band+1)%(len(p)-1)+1], smoothstep(0.85, 1, t))
			img.SetRGBA(x, y, grain(c, r, 8).rgba())
		}
	}
	return img
}

// avatar: a soft two-tone gradient with a large initial-free shape (no faces, no likeness).
func avatar(pal []rgb, r *rand.Rand) *image.RGBA {
	const s = 320
	img := image.NewRGBA(image.Rect(0, 0, s, s))
	a, b := pal[1+r.IntN(len(pal)-1)], pal[1+r.IntN(len(pal)-1)]
	ang := r.Float64() * math.Pi
	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			fx, fy := float64(x)/s-0.5, float64(y)/s-0.5
			t := 0.5 + fx*math.Cos(ang) + fy*math.Sin(ang)
			c := mix(a, b, t)
			if math.Hypot(fx+0.12, fy+0.1) < 0.22 {
				c = mix(c, hex(0xffffff), 0.35)
			}
			img.SetRGBA(x, y, grain(c, r, 5).rgba())
		}
	}
	return img
}
