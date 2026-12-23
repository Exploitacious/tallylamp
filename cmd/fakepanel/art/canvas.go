// Package art draws the synthetic panel's posters, backdrops, stills, logos
// and picture backgrounds. Everything is procedural: no artwork is downloaded
// or copied, and the same seed draws the same picture.
package art

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

type canvas struct {
	img  *image.RGBA
	w, h float64
}

func newCanvas(w, h int) *canvas {
	return &canvas{img: image.NewRGBA(image.Rect(0, 0, w, h)), w: float64(w), h: float64(h)}
}

type rgb struct{ r, g, b float64 }

func hex(v uint32) rgb {
	return rgb{float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff)}
}

func (c rgb) mix(d rgb, t float64) rgb {
	t = clamp(t, 0, 1)
	return rgb{c.r + (d.r-c.r)*t, c.g + (d.g-c.g)*t, c.b + (d.b-c.b)*t}
}

func (c rgb) dark(t float64) rgb  { return c.mix(rgb{8, 8, 12}, t) }
func (c rgb) light(t float64) rgb { return c.mix(rgb{255, 252, 244}, t) }

func (c rgb) luma() float64 { return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b }

// a is the color at an opacity, premultiplied as image/draw wants it.
func (c rgb) a(alpha float64) color.RGBA {
	alpha = clamp(alpha, 0, 1)
	return color.RGBA{uint8(c.r * alpha), uint8(c.g * alpha), uint8(c.b * alpha), uint8(255 * alpha)}
}

func (c rgb) solid() color.RGBA { return c.a(1) }

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// paint gives a color for each pixel.
type paint func(x, y float64) color.RGBA

func flat(c color.RGBA) paint { return func(float64, float64) color.RGBA { return c } }

// vertical blends stops from top to bottom between y0 and y1.
func vertical(y0, y1 float64, stops ...rgb) paint {
	return func(_, y float64) color.RGBA {
		return ramp((y-y0)/(y1-y0), stops).solid()
	}
}

func diagonal(w, h float64, stops ...rgb) paint {
	return func(x, y float64) color.RGBA { return ramp((x/w+y/h)/2, stops).solid() }
}

// radial blends from the center out to radius r.
func radial(cx, cy, r float64, stops ...rgb) paint {
	return func(x, y float64) color.RGBA {
		return ramp(math.Hypot(x-cx, y-cy)/r, stops).solid()
	}
}

// glow is a soft light: opaque at the center, gone at radius r.
func glow(cx, cy, r float64, c rgb, strength float64) paint {
	return func(x, y float64) color.RGBA {
		t := clamp(1-math.Hypot(x-cx, y-cy)/r, 0, 1)
		return c.a(t * t * strength)
	}
}

func ramp(t float64, stops []rgb) rgb {
	if len(stops) == 1 {
		return stops[0]
	}
	t = clamp(t, 0, 1) * float64(len(stops)-1)
	i := min(int(t), len(stops)-2)
	return stops[i].mix(stops[i+1], t-float64(i))
}

// cover paints a rectangle of the canvas, blending over what is there.
func (c *canvas) cover(r image.Rectangle, p paint) {
	r = r.Intersect(c.img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c.over(x, y, p(float64(x)+0.5, float64(y)+0.5), 0xff)
		}
	}
}

func (c *canvas) all(p paint) { c.cover(c.img.Rect, p) }

func (c *canvas) over(x, y int, s color.RGBA, mask uint32) {
	sr, sg, sb, sa := uint32(s.R)*mask/255, uint32(s.G)*mask/255, uint32(s.B)*mask/255, uint32(s.A)*mask/255
	i := c.img.PixOffset(x, y)
	p := c.img.Pix[i : i+4 : i+4]
	inv := 255 - sa
	p[0] = uint8(min(sr+uint32(p[0])*inv/255, 255))
	p[1] = uint8(min(sg+uint32(p[1])*inv/255, 255))
	p[2] = uint8(min(sb+uint32(p[2])*inv/255, 255))
	p[3] = uint8(min(sa+uint32(p[3])*inv/255, 255))
}

type pt struct{ x, y float64 }

// path fills closed outlines, anti-aliased. Holes wind the other way.
func (c *canvas) path(p paint, outlines ...[]pt) {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, o := range outlines {
		for _, q := range o {
			minX, minY = math.Min(minX, q.x), math.Min(minY, q.y)
			maxX, maxY = math.Max(maxX, q.x), math.Max(maxY, q.y)
		}
	}
	if minX > maxX {
		return
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1)
	// Rasterize only what is on the canvas; points outside are clipped by it.
	clip := box.Intersect(c.img.Rect.Inset(-2))
	if clip.Empty() {
		return
	}
	z := vector.NewRasterizer(clip.Dx(), clip.Dy())
	ox, oy := float64(clip.Min.X), float64(clip.Min.Y)
	for _, o := range outlines {
		if len(o) < 3 {
			continue
		}
		z.MoveTo(float32(o[0].x-ox), float32(o[0].y-oy))
		for _, q := range o[1:] {
			z.LineTo(float32(q.x-ox), float32(q.y-oy))
		}
		z.ClosePath()
	}
	mask := image.NewAlpha(image.Rect(0, 0, clip.Dx(), clip.Dy()))
	z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	c.stencil(mask, clip.Min, p)
}

// stencil paints through an alpha mask placed at a point.
func (c *canvas) stencil(mask *image.Alpha, at image.Point, p paint) {
	r := mask.Rect.Add(at).Intersect(c.img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if m := mask.AlphaAt(x-at.X, y-at.Y).A; m != 0 {
				c.over(x, y, p(float64(x)+0.5, float64(y)+0.5), uint32(m))
			}
		}
	}
}

func ellipse(cx, cy, rx, ry, from, to float64) []pt {
	n := int(clamp((rx+ry)/3, 24, 180))
	out := make([]pt, 0, n+1)
	for i := 0; i <= n; i++ {
		a := from + (to-from)*float64(i)/float64(n)
		out = append(out, pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)})
	}
	return out
}

func (c *canvas) circle(cx, cy, r float64, p paint) {
	c.path(p, ellipse(cx, cy, r, r, 0, 2*math.Pi))
}

// ring is a circle outline of a width.
func (c *canvas) ring(cx, cy, r, width float64, p paint) {
	inner := ellipse(cx, cy, r-width/2, r-width/2, 0, 2*math.Pi)
	reverse(inner)
	c.path(p, ellipse(cx, cy, r+width/2, r+width/2, 0, 2*math.Pi), inner)
}

func reverse(p []pt) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

func (c *canvas) rect(x, y, w, h float64, p paint) {
	c.path(p, []pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}})
}

func (c *canvas) round(x, y, w, h, r float64, p paint) {
	var o []pt
	o = append(o, ellipse(x+w-r, y+r, r, r, -math.Pi/2, 0)...)
	o = append(o, ellipse(x+w-r, y+h-r, r, r, 0, math.Pi/2)...)
	o = append(o, ellipse(x+r, y+h-r, r, r, math.Pi/2, math.Pi)...)
	o = append(o, ellipse(x+r, y+r, r, r, math.Pi, 3*math.Pi/2)...)
	c.path(p, o)
}

// grain adds film noise, which hides gradient banding.
func (c *canvas) grain(amount float64, seed uint64) {
	s := seed | 1
	p := c.img.Pix
	for i := 0; i < len(p); i += 4 {
		s ^= s << 13
		s ^= s >> 7
		s ^= s << 17
		d := (float64(s&0xffff)/0xffff - 0.5) * amount
		a := float64(p[i+3])
		for k := range 3 {
			p[i+k] = uint8(clamp(float64(p[i+k])+d, 0, a))
		}
	}
}

// vignette darkens the corners.
func (c *canvas) vignette(strength float64) {
	cx, cy := c.w/2, c.h/2
	full := math.Hypot(cx, cy)
	c.all(func(x, y float64) color.RGBA {
		t := clamp((math.Hypot(x-cx, y-cy)/full-0.45)/0.55, 0, 1)
		return rgb{}.a(t * t * strength)
	})
}

// blur softens an alpha mask with three box passes, close to a Gaussian.
func blur(m *image.Alpha, radius int) *image.Alpha {
	if radius < 1 {
		return m
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	src := image.NewAlpha(m.Rect)
	draw.Draw(src, m.Rect, m, m.Rect.Min, draw.Src)
	dst := image.NewAlpha(m.Rect)
	line := func(in, out []uint8, n, stride int) {
		sum := 0
		window := 2*radius + 1
		for i := -radius; i <= radius; i++ {
			sum += int(in[clampInt(i, n)*stride])
		}
		for i := range n {
			out[i*stride] = uint8(sum / window)
			sum += int(in[clampInt(i+radius+1, n)*stride]) - int(in[clampInt(i-radius, n)*stride])
		}
	}
	for range 3 {
		for y := range h {
			line(src.Pix[y*src.Stride:], dst.Pix[y*dst.Stride:], w, 1)
		}
		for x := range w {
			line(dst.Pix[x:], src.Pix[x:], h, src.Stride)
		}
	}
	return src
}

func clampInt(i, n int) int { return max(0, min(i, n-1)) }
