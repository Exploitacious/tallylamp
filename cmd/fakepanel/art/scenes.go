package art

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

// palette is a small, deliberate set of colors: two for the sky or ground,
// two accents and an ink for type.
type palette struct{ a, b, hi, deep, ink rgb }

func pal(a, b, hi, deep, ink uint32) palette {
	return palette{hex(a), hex(b), hex(hi), hex(deep), hex(ink)}
}

var palettes = []palette{
	pal(0x1b1f3b, 0xf2855c, 0xffd27f, 0x3b2450, 0xfff1dc), // dusk
	pal(0x08233f, 0x2c7a8c, 0xbfe3d9, 0x062033, 0xeef8f5), // harbor
	pal(0x170b0b, 0x9c3620, 0xf4a261, 0x2c0f0b, 0xffe8d6), // ember
	pal(0x10241a, 0x4a8a5a, 0xe3eaa9, 0x0b1b12, 0xf4f7e4), // forest
	pal(0xf6b8c1, 0xfde6b0, 0xd9486e, 0x3e6d8e, 0x2b2230), // sorbet
	pal(0x0d0e11, 0x373c47, 0xd9d4c7, 0x8a1c1c, 0xf2eee3), // noir
	pal(0x2b2150, 0x9a7fd4, 0xf6c7ee, 0x1c1538, 0xfbf3ff), // iris
	pal(0xf1dcab, 0xda7c49, 0x2f6f73, 0x6b3223, 0x2a1c14), // sand
	pal(0x0e1a2b, 0x5b86a5, 0xe9f4fb, 0x0a1220, 0xf7fcff), // arctic
	pal(0xe9b63b, 0xc5491d, 0xf6efe0, 0x1f2a44, 0x1a1410), // mustard
	pal(0x0b0221, 0x3a0ca3, 0xf72585, 0x4cc9f0, 0xffffff), // neon
	pal(0xdfe7dc, 0x9db69b, 0xc8694a, 0x2f4d42, 0x17251f), // sage
	pal(0x243b55, 0xe0a458, 0xf7e1b5, 0x141e30, 0xfff6e5), // lantern
	pal(0x5c1a33, 0xd1495b, 0xedae49, 0x2b0c19, 0xfff3e0), // cherry
}

type scene func(c *canvas, p palette, r *rand.Rand)

func between(r *rand.Rand, lo, hi float64) float64 { return lo + r.Float64()*(hi-lo) }

// ridge is a mountain or hill outline across the canvas, closed below it.
func ridge(r *rand.Rand, w, h, base, amp float64, peaks int, smooth bool) []pt {
	out := []pt{{-10, h + 10}}
	step := w / float64(peaks)
	phase := r.Float64() * 10
	for i := -1; i <= peaks*8; i++ {
		x := float64(i) * step / 8
		var y float64
		if smooth {
			y = base + amp*(math.Sin(x/w*math.Pi*2*1.3+phase)*0.6+math.Sin(x/w*math.Pi*2*2.7+phase*2)*0.3)
		} else {
			if i%8 == 0 {
				y = base - amp*between(r, 0.1, 1)
			} else if i%4 == 0 {
				y = base + amp*between(r, 0, 0.4)
			} else {
				continue
			}
		}
		out = append(out, pt{x, y})
	}
	return append(out, pt{w + 10, out[len(out)-1].y}, pt{w + 10, h + 10})
}

func stars(c *canvas, r *rand.Rand, n int, top, bottom float64, col rgb) {
	for range n {
		x, y := r.Float64()*c.w, between(r, top, bottom)
		c.circle(x, y, between(r, 0.4, 1.5)*c.w/600, flat(col.a(between(r, 0.3, 0.9))))
	}
}

func sunfall(c *canvas, p palette, r *rand.Rand) {
	c.all(vertical(0, c.h*0.75, p.a, p.a.mix(p.b, 0.55), p.b, p.hi))
	cx, cy := c.w*between(r, 0.3, 0.7), c.h*between(r, 0.28, 0.38)
	rad := math.Min(c.w, c.h) * between(r, 0.2, 0.3)
	c.all(glow(cx, cy, rad*2.6, p.hi, 0.55))
	// The sun is sliced by bands that thicken toward the horizon.
	y := cy - rad
	for i := 0; y < cy+rad; i++ {
		band := rad * 0.19
		gap := rad * 0.012 * float64(i)
		if i < 3 {
			band, gap = rad*0.32, 0
		}
		clipY0, clipY1 := y, math.Min(y+band, cy+rad)
		var o []pt
		for yy := clipY0; yy <= clipY1; yy += 1 {
			dx := math.Sqrt(math.Max(0, rad*rad-(yy-cy)*(yy-cy)))
			o = append(o, pt{cx + dx, yy})
		}
		for yy := clipY1; yy >= clipY0; yy -= 1 {
			dx := math.Sqrt(math.Max(0, rad*rad-(yy-cy)*(yy-cy)))
			o = append(o, pt{cx - dx, yy})
		}
		sun := p.hi.light(0.15)
		c.path(vertical(cy-rad, cy+rad, sun.light(0.6), sun, sun.mix(p.b, 0.6)), o)
		y += band + gap
	}
	for i, depth := range []float64{0.15, 0.45, 0.8} {
		col := p.b.mix(p.deep, depth)
		c.path(vertical(c.h*0.55, c.h, col, col.dark(0.25)), ridge(r, c.w, c.h, c.h*(0.66+0.1*float64(i)), c.h*0.12, 3+i, false))
	}
}

func bauhaus(c *canvas, p palette, r *rand.Rand) {
	paper := p.ink
	if paper.luma() < 128 {
		paper = p.a.light(0.6)
	}
	c.all(flat(paper.solid()))
	colors := []rgb{p.b, p.hi, p.deep, p.a}
	cols := 3
	rows := 3 + r.IntN(2)
	if c.w > c.h {
		cols, rows = 6, 3
	}
	band := c.h * 0.74
	if c.w > c.h {
		band = c.h
	}
	cw, ch := c.w/float64(cols), band/float64(rows)
	cell := math.Min(cw, ch)
	for gy := range rows {
		for gx := range cols {
			x, y := float64(gx)*cw+(cw-cell)/2, float64(gy)*ch+(ch-cell)/2
			col := colors[r.IntN(len(colors))]
			if col.luma() > paper.luma()-30 && col.luma() < paper.luma()+30 {
				col = col.dark(0.35)
			}
			fill := flat(col.a(0.96))
			switch r.IntN(7) {
			case 0:
				c.circle(x+cell/2, y+cell/2, cell/2, fill)
			case 1: // half disc
				turn := float64(r.IntN(4)) * math.Pi / 2
				c.path(fill, ellipse(x+cell/2, y+cell/2, cell/2, cell/2, turn, turn+math.Pi))
			case 2: // quarter disc from a corner
				corner := r.IntN(4)
				ox, oy := x+cell*float64(corner&1), y+cell*float64(corner>>1)
				from := []float64{0, math.Pi / 2, -math.Pi / 2, math.Pi}[corner]
				c.path(fill, append(ellipse(ox, oy, cell, cell, from, from+math.Pi/2), pt{ox, oy}))
			case 3:
				c.rect(float64(gx)*cw, float64(gy)*ch, cw+1, ch+1, fill)
				c.circle(x+cell/2, y+cell/2, cell*0.28, flat(paper.solid()))
			case 4:
				c.path(fill, []pt{{x, y + cell}, {x + cell/2, y}, {x + cell, y + cell}})
			case 5:
				for k := range 4 {
					c.rect(x, y+float64(k)*cell/4, cell, cell/8, fill)
				}
			default:
				c.ring(x+cell/2, y+cell/2, cell*0.34, cell*0.16, fill)
			}
		}
	}
}

func spotlight(c *canvas, p palette, r *rand.Rand) {
	night := p.deep.dark(0.75)
	c.all(vertical(0, c.h, night.dark(0.5), night, night.mix(p.a, 0.4)))
	sx := c.w * between(r, 0.2, 0.8)
	tx := c.w * between(r, 0.4, 0.6)
	floor := c.h * 0.62
	if c.w > c.h {
		floor = c.h * 0.78
	}
	half := c.w * between(r, 0.2, 0.3)
	c.path(func(x, y float64) color.RGBA {
		return p.hi.a(0.34 * clamp(1-y/c.h, 0.15, 1))
	}, []pt{{sx - 8, -10}, {sx + 8, -10}, {tx + half, floor}, {tx - half, floor}})
	c.path(flat(p.hi.a(0.32)), ellipse(tx, floor, half, half*0.16, 0, 2*math.Pi))
	// a lone figure with a long shadow
	s := math.Min(c.w, c.h) * 0.16
	dark := night.dark(0.8)
	c.path(flat(dark.a(0.55)), []pt{{tx - s*0.14, floor}, {tx + s*0.14, floor}, {tx + s*1.3, floor + s*0.34}, {tx + s*0.8, floor + s*0.38}})
	c.circle(tx, floor-s*0.93, s*0.12, flat(dark.solid()))
	c.path(flat(dark.solid()), []pt{{tx - s*0.19, floor - s*0.78}, {tx + s*0.19, floor - s*0.78}, {tx + s*0.11, floor - s*0.34}, {tx + s*0.13, floor}, {tx + s*0.03, floor}, {tx, floor - s*0.3}, {tx - s*0.03, floor}, {tx - s*0.13, floor}, {tx - s*0.11, floor - s*0.34}})
}

func tide(c *canvas, p palette, r *rand.Rand) {
	horizon := c.h * between(r, 0.6, 0.68)
	c.all(vertical(0, horizon, p.a, p.a.mix(p.b, 0.6), p.hi.mix(p.b, 0.5)))
	stars(c, r, 60, 0, horizon*0.6, p.hi)
	mx, rad := c.w*between(r, 0.25, 0.75), math.Min(c.w, c.h)*between(r, 0.07, 0.13)
	my := horizon - rad*between(r, 1.2, 2.2)
	c.all(glow(mx, my, rad*5, p.hi, 0.5))
	c.circle(mx, my, rad, flat(p.hi.light(0.55).solid()))
	c.cover(image.Rect(0, int(horizon), int(c.w), int(c.h)), vertical(horizon, c.h, p.b.mix(p.a, 0.75), p.a.dark(0.3), p.a.dark(0.6)))
	for i := 0; i < 70; i++ {
		t := math.Pow(r.Float64(), 1.3)
		y := horizon + t*(c.h-horizon)
		w := rad * between(r, 0.3, 2.2) * (0.35 + t)
		x := mx + between(r, -1, 1)*rad*(0.6+2.4*t)
		c.round(x-w/2, y, w, 1.5+2.5*t*c.h/900, 1, flat(p.hi.a(0.65*(1-t*0.7))))
	}
	// an island with a lighthouse on the far side from the moon
	ix := c.w * 0.82
	if mx > c.w/2 {
		ix = c.w * 0.18
	}
	s := math.Min(c.w, c.h) * 0.2
	dark := p.deep.dark(0.45)
	c.path(flat(dark.solid()), []pt{{ix - s, horizon + 1}, {ix - s*0.55, horizon - s*0.14}, {ix - s*0.1, horizon - s*0.22}, {ix + s*0.6, horizon - s*0.1}, {ix + s, horizon + 1}})
	c.path(flat(dark.solid()), []pt{{ix - s*0.07, horizon - s*0.2}, {ix - s*0.045, horizon - s*0.62}, {ix + s*0.045, horizon - s*0.62}, {ix + s*0.07, horizon - s*0.2}})
	c.all(glow(ix, horizon-s*0.66, s*0.6, p.hi.light(0.4), 0.8))
	c.circle(ix, horizon-s*0.66, s*0.045, flat(p.hi.light(0.7).solid()))
}

func city(c *canvas, p palette, r *rand.Rand) {
	c.all(vertical(0, c.h, p.a.dark(0.45), p.a, p.a.mix(p.b, 0.7), p.b))
	stars(c, r, 90, 0, c.h*0.45, rgb{255, 255, 255})
	mx := c.w * between(r, 0.6, 0.85)
	c.all(glow(mx, c.h*0.2, c.w*0.3, p.hi, 0.35))
	c.circle(mx, c.h*0.2, math.Min(c.w, c.h)*0.06, flat(p.hi.light(0.5).solid()))
	for layer := range 3 {
		col := p.b.mix(p.deep.dark(0.6), 0.35+0.3*float64(layer))
		base := c.h * (0.58 + 0.11*float64(layer))
		x := -10.0
		for x < c.w {
			bw := c.w * between(r, 0.07, 0.17)
			top := base - c.h*between(r, 0.0, 0.2)
			c.rect(x, top, bw, c.h-top, flat(col.solid()))
			if r.IntN(4) == 0 {
				c.rect(x+bw*0.46, top-c.h*0.05, 2, c.h*0.05, flat(col.solid()))
			}
			cell := c.w / 70
			for wy := top + cell; wy < base+c.h*0.08; wy += cell * 1.7 {
				for wx := x + cell*0.7; wx < x+bw-cell; wx += cell * 1.4 {
					if r.Float64() < 0.16+0.08*float64(layer) {
						lit := p.hi
						if r.IntN(5) == 0 {
							lit = rgb{255, 236, 180}
						}
						c.rect(wx, wy, cell*0.62, cell*0.8, flat(lit.a(0.55+0.15*float64(layer))))
					}
				}
			}
			x += bw + between(r, -2, 6)
		}
	}
}

func papercut(c *canvas, p palette, r *rand.Rand) {
	c.all(vertical(0, c.h, p.hi.light(0.3), p.hi, p.b))
	cx := c.w * between(r, 0.25, 0.75)
	c.circle(cx, c.h*0.3, math.Min(c.w, c.h)*between(r, 0.12, 0.2), flat(p.ink.light(0.3).a(0.9)))
	const layers = 5
	for i := range layers {
		t := float64(i) / (layers - 1)
		col := p.b.mix(p.deep, t*0.95)
		base := c.h * (0.48 + 0.12*float64(i))
		outline := ridge(r, c.w, c.h, base, c.h*0.055, 4, true)
		shadow := make([]pt, len(outline))
		for k, q := range outline {
			shadow[k] = pt{q.x, q.y - c.h*0.012}
		}
		c.path(flat(rgb{}.a(0.18)), shadow)
		c.path(flat(col.solid()), outline)
		if i == 1 || i == 3 {
			tree := col.dark(0.22)
			for range 7 {
				k := 2 + r.IntN(len(outline)-5)
				q := outline[k]
				s := c.h * between(r, 0.025, 0.055)
				for tier := range 3 {
					y := q.y + s*0.2 - float64(tier)*s*0.45
					half := s * (0.55 - 0.12*float64(tier))
					c.path(flat(tree.solid()), []pt{{q.x - half, y}, {q.x, y - s*0.8}, {q.x + half, y}})
				}
			}
		}
	}
}

func rays(c *canvas, p palette, r *rand.Rand) {
	c.all(flat(p.b.solid()))
	cx, cy := c.w*between(r, 0.42, 0.58), c.h*between(r, 0.56, 0.68)
	far := math.Hypot(c.w, c.h) * 1.2
	n := 18 + r.IntN(8)
	for i := range n {
		a := float64(i) / float64(n) * 2 * math.Pi
		w := math.Pi / float64(n)
		c.path(flat(p.a.mix(p.b, 0.25).solid()), []pt{{cx, cy}, {cx + far*math.Cos(a), cy + far*math.Sin(a)}, {cx + far*math.Cos(a+w), cy + far*math.Sin(a+w)}})
	}
	rad := math.Min(c.w, c.h) * 0.3
	for i, col := range []rgb{p.hi, p.deep, p.ink, p.deep} {
		c.circle(cx, cy, rad*(1-0.2*float64(i)), flat(col.solid()))
	}
	c.all(glow(cx, cy, math.Max(c.w, c.h)*0.7, p.hi, 0.25))
}

func orbit(c *canvas, p palette, r *rand.Rand) {
	space := p.a.dark(0.72)
	c.all(vertical(0, c.h, space.dark(0.4), space))
	for range 3 {
		c.all(glow(r.Float64()*c.w, r.Float64()*c.h*0.7, c.w*between(r, 0.4, 0.8), pick(r, []rgb{p.b, p.hi, p.deep}), 0.3))
	}
	stars(c, r, 320, 0, c.h, rgb{255, 255, 255})
	cx, cy := c.w*between(r, 0.35, 0.65), c.h*between(r, 0.38, 0.52)
	rad := math.Min(c.w, c.h) * between(r, 0.22, 0.32)
	tilt := between(r, -0.35, 0.35)
	ringPath := func(rx, from, to float64) []pt {
		o := ellipse(0, 0, rx, rx*0.26, from, to)
		for i, q := range o {
			o[i] = pt{cx + q.x*math.Cos(tilt) - q.y*math.Sin(tilt), cy + q.x*math.Sin(tilt) + q.y*math.Cos(tilt)}
		}
		return o
	}
	band := func(from, to float64) {
		for i, rx := range []float64{1.85, 1.6, 1.45} {
			out := ringPath(rad*rx, from, to)
			in := ringPath(rad*(rx-0.1), from, to)
			reverse(in)
			c.path(flat([]rgb{p.hi, p.ink, p.b}[i].a(0.85)), append(out, in...))
		}
	}
	band(math.Pi, 2*math.Pi)
	light := pt{cx - rad*0.55, cy - rad*0.6}
	c.circle(cx, cy, rad, radial(light.x, light.y, rad*1.9, p.hi.light(0.35), p.b, p.deep.dark(0.3), space))
	band(0, math.Pi)
	c.circle(c.w*between(r, 0.08, 0.3), c.h*between(r, 0.08, 0.22), rad*0.16, flat(p.ink.a(0.9)))
}

func window(c *canvas, p palette, r *rand.Rand) {
	wall := p.a.dark(0.72)
	c.all(diagonal(c.w, c.h, wall, wall.dark(0.35)))
	w := math.Min(c.w*0.52, c.h*0.46)
	h := w * 1.4
	x, y := c.w/2-w/2, c.h*0.38-h/2
	arch := append(ellipse(c.w/2, y+w/2, w/2, w/2, math.Pi, 2*math.Pi), pt{x + w, y + h}, pt{x, y + h})
	c.path(vertical(y, y+h, p.a, p.b, p.hi), arch)
	moon := pt{x + w*between(r, 0.3, 0.7), y + h*between(r, 0.22, 0.4)}
	c.all(glow(moon.x, moon.y, w*0.6, p.ink, 0.35))
	c.circle(moon.x, moon.y, w*0.1, flat(p.ink.light(0.4).solid()))
	c.path(flat(wall.dark(0.2).solid()), []pt{{x, y + h}, {x, y + h*0.82}, {x + w*0.22, y + h*0.7}, {x + w*0.45, y + h*0.83}, {x + w*0.7, y + h*0.74}, {x + w, y + h*0.86}, {x + w, y + h}})
	// mullions, a sill, and the light it throws on the floor
	c.rect(c.w/2-w*0.012, y, w*0.024, h, flat(wall.solid()))
	c.rect(x, y+h*0.46, w, w*0.024, flat(wall.solid()))
	c.rect(x-w*0.06, y+h, w*1.12, w*0.05, flat(wall.mix(p.b, 0.4).solid()))
	c.path(flat(p.hi.a(0.16)), []pt{{x, y + h + w*0.05}, {x + w, y + h + w*0.05}, {x + w*1.7, c.h}, {x + w*0.1, c.h}})
	s := w * 0.34
	fx, fy := x+w*between(r, 0.2, 0.8), y+h
	dark := wall.dark(0.6)
	c.circle(fx, fy-s*0.82, s*0.14, flat(dark.solid()))
	c.path(flat(dark.solid()), append(ellipse(fx, fy-s*0.36, s*0.26, s*0.32, math.Pi, 2*math.Pi), pt{fx + s*0.3, fy}, pt{fx - s*0.3, fy}))
}

func waves(c *canvas, p palette, r *rand.Rand) {
	c.all(flat(p.a.solid()))
	colors := []rgb{p.hi, p.b, p.ink, p.deep}
	c.circle(c.w*between(r, 0.2, 0.8), c.h*between(r, 0.1, 0.22), math.Min(c.w, c.h)*between(r, 0.08, 0.14), flat(p.hi.solid()))
	switch r.IntN(3) {
	case 0: // rolling bands
		phase, freq := r.Float64()*7, between(r, 0.8, 1.8)
		amp := c.h * between(r, 0.035, 0.08)
		band := c.h * between(r, 0.07, 0.1)
		for i := range 10 {
			base := c.h*0.3 + float64(i)*band
			var o []pt
			for x := -10.0; x <= c.w+10; x += c.w / 60 {
				o = append(o, pt{x, base + amp*math.Sin(x/c.w*math.Pi*2*freq+phase+float64(i)*0.3)})
			}
			o = append(o, pt{c.w + 10, c.h + 10}, pt{-10, c.h + 10})
			c.path(flat(colors[i%len(colors)].solid()), o)
		}
	case 1: // a halftone field, dots swelling toward one corner
		step := c.w / 11
		fromRight := r.IntN(2) == 0
		dot := pick(r, []rgb{p.hi, p.ink, p.b})
		for row := 0; float64(row)*step < c.h+step; row++ {
			for col := 0; col <= 11; col++ {
				x, y := float64(col)*step+float64(row%2)*step/2, float64(row)*step
				t := y / c.h * 0.75
				if fromRight {
					t += x / c.w * 0.35
				} else {
					t += (1 - x/c.w) * 0.35
				}
				if rad := step * 0.62 * clamp(t-0.12, 0, 1); rad > 0.6 {
					c.circle(x, y, rad, flat(dot.solid()))
				}
			}
		}
	default: // nested arches from the bottom
		cx := c.w * between(r, 0.4, 0.6)
		for i := 8; i >= 1; i-- {
			rad := c.w * 0.09 * float64(i)
			arch := append(ellipse(cx, c.h*0.62, rad, rad, math.Pi, 2*math.Pi), pt{cx + rad, c.h + 10}, pt{cx - rad, c.h + 10})
			c.path(flat(colors[i%len(colors)].solid()), arch)
		}
	}
}

func split(c *canvas, p palette, r *rand.Rand) {
	c.all(vertical(0, c.h, p.b, p.b.dark(0.2)))
	lean := between(r, 0.2, 0.55)
	c.path(vertical(0, c.h, p.a, p.deep), []pt{{-10, -10}, {c.w * (0.5 + lean/2), -10}, {c.w * (0.5 - lean/2), c.h + 10}, {-10, c.h + 10}})
	for i := range 3 {
		off := c.w * (0.04 + 0.035*float64(i))
		c.path(flat(p.hi.a(0.9-0.25*float64(i))), []pt{
			{c.w*(0.5+lean/2) + off, -10},
			{c.w*(0.5+lean/2) + off + c.w*0.012, -10},
			{c.w*(0.5-lean/2) + off + c.w*0.012, c.h + 10},
			{c.w*(0.5-lean/2) + off, c.h + 10},
		})
	}
	rad := math.Min(c.w, c.h) * 0.17
	cy := c.h * between(r, 0.28, 0.45)
	c.circle(c.w*0.5, cy, rad, flat(p.hi.solid()))
	c.circle(c.w*0.5, cy, rad*0.72, vertical(cy-rad, cy+rad, p.deep, p.a))
}

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }
