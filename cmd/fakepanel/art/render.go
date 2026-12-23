package art

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"unicode"
)

// Spec says what a poster, backdrop or still is for.
type Spec struct {
	Seed   string // identity: the same seed draws the same picture
	Title  string
	Year   int
	Genre  string // English genre name
	Credit []string
}

func seeded(s string) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(s))
	v := h.Sum64()
	return rand.New(rand.NewPCG(v, v^0x9e3779b97f4a7c15))
}

type style struct {
	scene scene
	face  face
	title func(c *canvas, p palette, s Spec, f face)
}

var styles = map[string]style{
	"sunfall":   {sunfall, faceStencil, titleBottom},
	"bauhaus":   {bauhaus, faceArchivo, titleSlabBottom},
	"spotlight": {spotlight, faceSerif, titleSerif},
	"tide":      {tide, faceSerifItalic, titleTop},
	"city":      {city, faceNeon, titleNeon},
	"papercut":  {papercut, faceRound, titleRound},
	"rays":      {rays, faceSlab, titleBanner},
	"orbit":     {orbit, faceDeco, titleWide},
	"window":    {window, faceAbril, titleSerif},
	"waves":     {waves, faceRound, titleTopBlock},
	"split":     {split, faceBebas, titleTall},
	"type":      {grounds, faceStencil, titleStack},
}

var genreStyles = map[string][]string{
	"Drama":           {"window", "tide", "sunfall", "spotlight", "split", "type"},
	"Comedy":          {"bauhaus", "waves", "papercut", "type"},
	"Action":          {"split", "rays", "sunfall", "city"},
	"Thriller":        {"spotlight", "city", "window", "split"},
	"Horror":          {"spotlight", "window", "orbit"},
	"Romance":         {"tide", "sunfall", "papercut", "waves"},
	"Science Fiction": {"orbit", "city"},
	"Animation":       {"papercut", "bauhaus", "waves"},
	"Family":          {"papercut", "waves", "bauhaus"},
	"Documentary":     {"sunfall", "tide", "papercut", "bauhaus", "type"},
	"Crime":           {"city", "spotlight", "split"},
	"Adventure":       {"sunfall", "papercut", "tide", "rays"},
	"War":             {"rays", "sunfall", "split", "type"},
	"History":         {"rays", "window", "bauhaus", "type"},
	"Fantasy":         {"orbit", "papercut", "tide"},
	"Mystery":         {"window", "spotlight", "city"},
}

func (s Spec) choose(r *rand.Rand) (style, palette) {
	names := genreStyles[s.Genre]
	if names == nil {
		names = []string{"sunfall", "tide", "city", "papercut", "window"}
	}
	name := pick(r, names)
	pi := r.IntN(len(palettes))
	switch {
	case (s.Genre == "Horror" || s.Genre == "Crime") && r.IntN(2) == 0:
		pi = []int{2, 5, 13}[r.IntN(3)]
	case (s.Genre == "Family" || s.Genre == "Animation") && r.IntN(2) == 0:
		pi = []int{4, 7, 9, 11}[r.IntN(4)]
	}
	return styles[name], palettes[pi]
}

// Poster draws a 2:3 poster.
func Poster(s Spec, w int) *image.RGBA {
	h := w * 3 / 2
	c := newCanvas(w, h)
	r := seeded("poster/" + s.Seed)
	st, p := s.choose(r)
	st.scene(c, p, r)
	c.vignette(0.35)
	st.title(c, p, s, st.face)
	c.grain(9, r.Uint64())
	return c.img
}

// Backdrop draws wide art for the same title, with no lettering.
func Backdrop(s Spec, w int) *image.RGBA {
	c := newCanvas(w, w*9/16)
	r := seeded("poster/" + s.Seed) // the same stream picks the same palette
	st, p := s.choose(r)
	st.scene(c, p, r)
	c.vignette(0.45)
	c.grain(8, r.Uint64())
	return c.img
}

// Still draws an episode frame: the show's palette, a scene of its own.
func Still(show Spec, episode string, w int) *image.RGBA {
	c := newCanvas(w, w*9/16)
	base := seeded("poster/" + show.Seed)
	_, p := show.choose(base)
	r := seeded("still/" + show.Seed + "/" + episode)
	scenes := []scene{sunfall, tide, city, papercut, window, spotlight, orbit}
	scenes[r.IntN(len(scenes))](c, p, r)
	c.vignette(0.5)
	c.grain(8, r.Uint64())
	return c.img
}

// ---- lettering ----

// shade darkens a band so type stays legible over any scene.
func shade(c *canvas, from, to float64, strength float64) {
	lo, hi := math.Min(from, to), math.Max(from, to)
	c.cover(image.Rect(0, int(lo), int(c.w), int(hi)+1), func(_, y float64) color.RGBA {
		t := clamp((y-from)/(to-from), 0, 1)
		return rgb{6, 6, 10}.a(t * t * strength)
	})
}

func billing(c *canvas, s Spec, y float64, col rgb) {
	if len(s.Credit) == 0 {
		return
	}
	names := strings.ToUpper(strings.Join(s.Credit[:min(len(s.Credit), 3)], "     "))
	t := typefaceFor(faceBodyBold, c.w*0.024, 0.08)
	for t.width(names) > c.w*0.88 {
		t = typefaceFor(faceBodyBold, t.size*0.92, 0.08)
	}
	c.text(t, names, c.w/2, y, center, flat(col.a(0.72)))
}

func yearText(s Spec) string {
	if s.Year == 0 {
		return ""
	}
	return fmt.Sprint(s.Year)
}

func lightInk(p palette) rgb {
	if p.ink.luma() > 170 {
		return p.ink
	}
	return p.ink.light(0.93)
}

func titleBottom(c *canvas, p palette, s Spec, f face) {
	shade(c, c.h*0.62, c.h, 0.82)
	ink := lightInk(p)
	t, lines := fit(f, strings.ToUpper(s.Title), c.w*0.86, c.w*0.19, 0.01, 3)
	y := c.h*0.885 - float64(len(lines)-1)*t.size*0.92
	year := typefaceFor(faceBodyBold, c.w*0.03, 0.5)
	c.glowText(year, yearText(s), c.w/2, y-t.size*0.98, center, max(int(c.w*0.01), 1), flat(rgb{}.a(0.9)))
	c.text(year, yearText(s), c.w/2, y-t.size*0.98, center, flat(lightInk(p).solid()))
	c.block(t, lines, c.w/2, y, 0.92, center, flat(ink.solid()))
	billing(c, s, c.h*0.955, ink)
}

func titleSlabBottom(c *canvas, p palette, s Spec, f face) {
	paper := p.ink
	if paper.luma() < 128 {
		paper = p.a.light(0.6)
	}
	ink := rgb{22, 20, 24}
	t, lines := fit(f, s.Title, c.w*0.86, c.w*0.115, -0.02, 3)
	// The band grows with the title so three lines never touch the footer.
	top := math.Min(c.h*0.74, c.h*0.9-float64(len(lines))*t.size*1.02-c.w*0.03)
	c.cover(image.Rect(0, int(top), int(c.w), int(c.h)), flat(paper.solid()))
	c.block(t, lines, c.w*0.07, top+t.size*1.02, 1.02, left, flat(ink.solid()))
	small := typefaceFor(faceBodyBold, c.w*0.028, 0.12)
	c.text(small, strings.ToUpper(s.Genre), c.w*0.07, c.h*0.955, left, flat(ink.a(0.7)))
	c.text(small, yearText(s), c.w*0.93, c.h*0.955, right, flat(ink.a(0.7)))
}

func titleSerif(c *canvas, p palette, s Spec, f face) {
	shade(c, c.h*0.66, c.h, 0.75)
	ink := lightInk(p)
	t, lines := fit(f, s.Title, c.w*0.84, c.w*0.145, 0, 3)
	y := c.h*0.885 - float64(len(lines)-1)*t.size*1.04
	c.block(t, lines, c.w/2, y, 1.04, center, flat(ink.solid()))
	c.rect(c.w*0.44, c.h*0.915, c.w*0.12, math.Max(1, c.w*0.004), flat(p.hi.solid()))
	c.text(typefaceFor(faceBodyBold, c.w*0.026, 0.3), yearText(s), c.w/2, c.h*0.955, center, flat(ink.a(0.75)))
	if len(s.Credit) > 0 {
		c.text(typefaceFor(faceBodyBold, c.w*0.027, 0.3), strings.ToUpper(s.Credit[0]), c.w/2, c.h*0.075, center, flat(ink.a(0.8)))
	}
}

func titleTop(c *canvas, p palette, s Spec, f face) {
	shade(c, c.h*0.36, 0, 0.55)
	ink := lightInk(p)
	t, lines := fit(f, s.Title, c.w*0.84, c.w*0.16, 0, 3)
	last := c.block(t, lines, c.w/2, c.h*0.06+t.size, 1.0, center, flat(ink.solid()))
	c.text(typefaceFor(faceBodyBold, c.w*0.027, 0.35), yearText(s), c.w/2, last+c.w*0.075, center, flat(p.hi.light(0.4).solid()))
	shade(c, c.h*0.88, c.h, 0.6)
	billing(c, s, c.h*0.955, ink)
}

func titleNeon(c *canvas, p palette, s Spec, f face) {
	shade(c, c.h*0.56, c.h, 0.9)
	if p.hi.luma() < 150 {
		p.hi = p.hi.light(0.45)
	}
	t, lines := fit(f, strings.ToUpper(s.Title), c.w*0.84, c.w*0.14, 0.02, 3)
	y := c.h*0.875 - float64(len(lines)-1)*t.size*1.08
	for i, l := range lines {
		ly := y + float64(i)*t.size*1.08
		c.glowText(t, l, c.w/2, ly, center, max(int(c.w*0.02), 1), flat(p.hi.a(0.95)))
		c.glowText(t, l, c.w/2, ly, center, max(int(c.w*0.008), 1), flat(p.hi.solid()))
		c.text(t, l, c.w/2, ly, center, flat(p.hi.light(0.85).solid()))
	}
	c.text(typefaceFor(faceBodyBold, c.w*0.027, 0.4), yearText(s), c.w/2, c.h*0.945, center, flat(lightInk(p).a(0.8)))
}

func titleRound(c *canvas, p palette, s Spec, f face) {
	t, lines := fit(f, s.Title, c.w*0.84, c.w*0.155, 0, 3)
	ink := lightInk(p)
	shade(c, c.h*0.42, 0, 0.45)
	y := c.h*0.05 + t.size
	for i, l := range lines {
		ly := y + float64(i)*t.size*0.98
		c.text(t, l, c.w/2+c.w*0.008, ly+c.w*0.01, center, flat(p.deep.dark(0.3).a(0.55)))
		c.text(t, l, c.w/2, ly, center, flat(ink.solid()))
	}
	shade(c, c.h*0.86, c.h, 0.55)
	c.text(typefaceFor(faceBodyBold, c.w*0.03, 0.25), strings.TrimSpace(strings.ToUpper(s.Genre)+"  "+yearText(s)), c.w/2, c.h*0.95, center, flat(ink.a(0.85)))
}

func titleBanner(c *canvas, p palette, s Spec, f face) {
	t, lines := fit(f, strings.ToUpper(s.Title), c.w*0.82, c.w*0.13, 0, 3)
	bandH := float64(len(lines))*t.size*1.12 + c.w*0.1
	top := c.h*0.95 - bandH
	c.rect(0, top, c.w, bandH, flat(p.deep.dark(0.25).solid()))
	c.rect(0, top, c.w, c.w*0.012, flat(p.hi.solid()))
	c.block(t, lines, c.w/2, top+c.w*0.05+t.size*0.95, 1.12, center, flat(lightInk(p).solid()))
	c.text(typefaceFor(faceBodyBold, c.w*0.03, 0.3), yearText(s), c.w/2, c.h*0.982, center, flat(p.hi.light(0.5).solid()))
	billing(c, s, c.h*0.07, lightInk(p))
}

func titleWide(c *canvas, p palette, s Spec, f face) {
	ink := lightInk(p)
	shade(c, c.h*0.66, c.h, 0.7)
	t, lines := fit(f, strings.ToUpper(s.Title), c.w*0.86, c.w*0.11, 0.14, 4)
	y := c.h*0.89 - float64(len(lines)-1)*t.size*1.2
	for i, l := range lines {
		ly := y + float64(i)*t.size*1.2
		// The deco face is hairline thin; a second pass gives it weight.
		c.text(t, l, c.w/2, ly, center, flat(ink.solid()))
		c.text(t, l, c.w/2+math.Max(1, c.w*0.002), ly, center, flat(ink.solid()))
	}
	c.text(typefaceFor(faceBodyBold, c.w*0.024, 0.5), yearText(s), c.w/2, c.h*0.945, center, flat(p.hi.light(0.4).solid()))
}

func titleTopBlock(c *canvas, p palette, s Spec, f face) {
	ink := rgb{20, 18, 24}
	paper := p.ink
	if paper.luma() < 170 {
		paper = rgb{248, 242, 228}
	}
	t, lines := fit(f, s.Title, c.w*0.78, c.w*0.13, 0, 3)
	h := float64(len(lines))*t.size*1.02 + c.w*0.11
	c.round(c.w*0.06, c.h-h-c.w*0.07, c.w*0.88, h, c.w*0.04, flat(paper.solid()))
	c.block(t, lines, c.w/2, c.h-h-c.w*0.07+c.w*0.045+t.size*0.86, 1.02, center, flat(ink.solid()))
	c.text(typefaceFor(faceBodyBold, c.w*0.027, 0.25), strings.ToUpper(strings.TrimSpace(s.Genre+"  "+yearText(s))), c.w/2, c.h-c.w*0.07-c.w*0.025, center, flat(ink.a(0.6)))
}

func titleTall(c *canvas, p palette, s Spec, f face) {
	shade(c, c.h*0.55, c.h, 0.85)
	ink := lightInk(p)
	t, lines := fit(f, strings.ToUpper(s.Title), c.w*0.86, c.w*0.25, 0.015, 3)
	y := c.h*0.91 - float64(len(lines)-1)*t.size*0.86
	c.block(t, lines, c.w*0.07, y, 0.86, left, flat(ink.solid()))
	c.text(typefaceFor(faceBodyBold, c.w*0.028, 0.3), yearText(s), c.w*0.07, c.h*0.955, left, flat(p.hi.light(0.3).solid()))
	if len(s.Credit) > 0 {
		c.text(typefaceFor(faceBodyBold, c.w*0.028, 0.3), strings.ToUpper(s.Credit[0]), c.w*0.93, c.h*0.955, right, flat(ink.a(0.75)))
	}
}

// grounds is the quiet field a typographic poster sets its words on.
func grounds(c *canvas, p palette, r *rand.Rand) {
	c.all(flat(p.deep.dark(0.2).solid()))
	c.all(glow(c.w*between(r, 0.1, 0.9), c.h*between(r, 0.1, 0.5), c.h*0.8, p.b, 0.55))
	inset := c.w * 0.055
	line := math.Max(1.2, c.w*0.006)
	for _, y := range []float64{inset, c.h - inset - line} {
		c.rect(inset, y, c.w-2*inset, line, flat(p.hi.a(0.9)))
	}
	for _, x := range []float64{inset, c.w - inset - line} {
		c.rect(x, inset, line, c.h-2*inset, flat(p.hi.a(0.9)))
	}
}

// titleStack fills the sheet with the title, one word or two to a line.
func titleStack(c *canvas, p palette, s Spec, f face) {
	words := strings.Fields(strings.ToUpper(s.Title))
	var lines []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		if len([]rune(w)) <= 3 && i+1 < len(words) {
			w += " " + words[i+1]
			i++
		}
		lines = append(lines, w)
	}
	if len(lines) > 5 {
		lines = append(lines[:4], strings.Join(lines[4:], " "))
	}
	sizes := make([]*typeface, len(lines))
	total := 0.0
	for i, l := range lines {
		t := typefaceFor(f, c.w*0.3, 0.01)
		if w := t.width(l); w > c.w*0.76 {
			t = typefaceFor(f, t.size*c.w*0.76/w, 0.01)
		}
		sizes[i] = t
		total += t.size * 0.9
	}
	scale := math.Min(1, c.h*0.62/total)
	y := c.h*0.45 - total*scale/2
	ink := lightInk(p)
	for i, l := range lines {
		t := typefaceFor(f, sizes[i].size*scale, 0.01)
		y += t.size * 0.9
		col := ink
		if i == len(lines)-1 && len(lines) > 1 {
			col = p.hi.light(0.15)
		}
		c.text(t, l, c.w/2, y, center, flat(col.solid()))
	}
	c.text(typefaceFor(faceBodyBold, c.w*0.03, 0.45), yearText(s), c.w/2, c.h*0.84, center, flat(ink.a(0.8)))
	billing(c, s, c.h*0.9, ink)
}

// ---- logos ----

var logoColors = []uint32{0xe4572e, 0x17bebb, 0xffc914, 0x2e6fdb, 0x76b041, 0xb5179e, 0xf08a00, 0x00a6a6, 0xd7263d, 0x6c5ce7}

// Logo draws a channel logo on a transparent ground, 5:3. Some are light ink
// and some dark, as real logo sets are.
func Logo(name string, w int) *image.RGBA {
	// A group prefix is not part of a channel's mark.
	for _, prefix := range []string{"US - ", "UK - ", "CA - "} {
		name = strings.TrimPrefix(name, prefix)
	}
	h := w * 3 / 5
	c := newCanvas(w, h)
	r := seeded("logo/" + name)
	brand := hex(logoColors[r.IntN(len(logoColors))])
	ink := rgb{250, 250, 250}
	if r.IntN(3) == 0 {
		ink = rgb{22, 24, 30}
	}
	words := strings.Fields(strings.ToUpper(name))
	if len(words) == 0 {
		words = []string{"TV"}
	}
	upper := strings.Join(words, " ")
	fw, fh := float64(w), float64(h)
	f := []face{faceArchivo, faceStencil, faceBebas, faceSlab, faceNeon, faceRound, faceAbril}[r.IntN(7)]

	switch r.IntN(4) {
	case 0: // wordmark over an accent bar
		t, lines := fit(f, upper, fw*0.9, fh*0.42, 0, 2)
		y := fh*0.5 - float64(len(lines))*t.size*0.5 + t.size*0.78
		last := c.block(t, lines, fw/2, y, 1.0, center, flat(ink.solid()))
		c.round(fw*0.3, math.Min(last+t.size*0.18, fh-10), fw*0.4, fh*0.055, fh*0.025, flat(brand.solid()))
	case 1: // emblem with initials, name beneath
		initials := ""
		for _, wd := range words {
			for _, ru := range wd {
				if unicode.IsLetter(ru) || unicode.IsDigit(ru) {
					initials += string(ru)
					break
				}
			}
			if len([]rune(initials)) == 3 {
				break
			}
		}
		cx, cy, rad := fw/2, fh*0.36, fh*0.3
		switch r.IntN(3) {
		case 0:
			c.circle(cx, cy, rad, flat(brand.solid()))
		case 1:
			c.round(cx-rad*1.25, cy-rad, rad*2.5, rad*2, rad*0.45, flat(brand.solid()))
		default:
			c.path(flat(brand.solid()), []pt{{cx - rad*1.3, cy}, {cx - rad*0.65, cy - rad}, {cx + rad*0.65, cy - rad}, {cx + rad*1.3, cy}, {cx + rad*0.65, cy + rad}, {cx - rad*0.65, cy + rad}})
		}
		mark := typefaceFor(f, rad*1.1, 0)
		for mark.width(initials) > rad*2 {
			mark = typefaceFor(f, mark.size*0.92, 0)
		}
		on := rgb{255, 255, 255}
		if brand.luma() > 165 {
			on = rgb{22, 24, 30}
		}
		c.text(mark, initials, cx, cy+mark.size*0.36, center, flat(on.solid()))
		t := typefaceFor(faceBodyBold, fh*0.13, 0.14)
		for t.width(upper) > fw*0.94 {
			t = typefaceFor(faceBodyBold, t.size*0.92, 0.1)
		}
		c.text(t, upper, cx, fh*0.89, center, flat(ink.solid()))
	case 2: // filled tag
		t, lines := fit(f, upper, fw*0.78, fh*0.36, 0, 2)
		bh := float64(len(lines))*t.size*1.02 + fh*0.2
		c.round(fw*0.04, fh/2-bh/2, fw*0.92, bh, fh*0.09, flat(brand.solid()))
		on := rgb{255, 255, 255}
		if brand.luma() > 165 {
			on = rgb{22, 24, 30}
		}
		c.block(t, lines, fw/2, fh/2-bh/2+fh*0.09+t.size*0.82, 1.02, center, flat(on.solid()))
	default: // stacked: small first word, large rest, a dot
		head, rest := words[0], strings.Join(words[1:], " ")
		if rest == "" {
			head, rest = "", words[0]
		}
		t, lines := fit(f, rest, fw*0.8, fh*0.46, 0, 1)
		if head != "" {
			c.text(typefaceFor(faceBodyBold, fh*0.14, 0.3), head, fw/2, fh*0.3, center, flat(ink.solid()))
		}
		c.text(t, lines[0], fw/2, fh*0.72, center, flat(ink.solid()))
		c.circle(fw/2+t.width(lines[0])/2+fh*0.07, fh*0.68, fh*0.05, flat(brand.solid()))
	}
	return c.img
}

// ---- encoding ----

// JPEG encodes a picture for posters, backdrops and stills.
func JPEG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 86})
	return b.Bytes(), err
}

// PNG encodes a picture that needs transparency or hard edges.
func PNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	err := enc.Encode(&b, img)
	return b.Bytes(), err
}

// ---- picture backgrounds for the generated streams ----

// The media generator burns a clock top right, a frame counter top left and a
// machine-readable strip along the bottom edge, so those stay quiet here.

var backdrops = []scene{sunfall, tide, city, papercut, orbit, rays, window}

// LiveBackground is one channel's look: a scene of its own and its name set
// large, so a screenshot says which channel is on.
func LiveBackground(name, detail string, w, h int) *image.RGBA {
	c := newCanvas(w, h)
	r := seeded("live/" + name)
	p := palettes[r.IntN(len(palettes))]
	backdrops[r.IntN(len(backdrops))](c, p, r)
	c.vignette(0.4)
	shade(c, c.h*0.45, c.h, 0.88)
	shade(c, c.h*0.2, 0, 0.6)

	logo := Logo(name, max(w/6, 40))
	draw.Draw(c.img, logo.Rect.Add(image.Pt(w/20, int(c.h*0.6)-logo.Rect.Dy())), logo, image.Point{}, draw.Over)

	ink := rgb{250, 248, 242}
	t, lines := fit(faceArchivo, strings.ToUpper(name), c.w*0.9, c.h*0.11, 0, 1)
	c.text(t, lines[0], c.w*0.05, c.h*0.79, left, flat(ink.solid()))
	small := typefaceFor(faceBodyBold, c.h*0.036, 0.12)
	c.text(small, detail, c.w*0.05, c.h*0.855, left, flat(ink.a(0.75)))
	c.rect(c.w*0.05, c.h*0.885, c.w*0.9, math.Max(1, c.h*0.004), flat(p.hi.a(0.7)))
	c.grain(6, r.Uint64())
	return c.img
}

// ReelScene is one shot of a generated film: letterboxed, with the reel and
// scene named in the lower bar.
func ReelScene(reel string, n, w, h int) *image.RGBA {
	c := newCanvas(w, h)
	r := seeded(fmt.Sprintf("reel/%s/%d", reel, n))
	p := palettes[r.IntN(len(palettes))]
	backdrops[(n+int(r.Uint32()%3))%len(backdrops)](c, p, r)
	c.vignette(0.5)
	bar := c.h * 0.11
	c.rect(0, 0, c.w, bar, flat(rgb{}.solid()))
	c.rect(0, c.h-bar, c.w, bar, flat(rgb{}.solid()))
	ink := rgb{240, 236, 226}
	t := typefaceFor(faceSerifItalic, c.h*0.055, 0)
	c.text(t, fmt.Sprintf("%s, scene %d", reel, n+1), c.w*0.05, c.h-bar*1.35, left, flat(ink.solid()))
	c.grain(5, r.Uint64())
	return c.img
}

// Sprite is the soft light that drifts over generated pictures, so a frozen
// stream is visible as such.
func Sprite(size int) *image.RGBA {
	c := newCanvas(size, size)
	mid := float64(size) / 2
	c.all(glow(mid, mid, mid, rgb{255, 246, 214}, 0.9))
	c.circle(mid, mid, mid*0.14, flat(rgb{255, 255, 255}.solid()))
	return c.img
}
