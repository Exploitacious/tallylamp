package art

import (
	"embed"
	"fmt"
	"image"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The display faces are SIL Open Font License; their licenses sit beside them.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

type face int

const (
	faceAbril face = iota
	faceBebas
	faceSerif
	faceSerifItalic
	faceArchivo
	faceSlab
	faceRound
	faceNeon
	faceStencil
	faceDeco
	faceBody
	faceBodyBold
)

var faceFiles = map[face]string{
	faceAbril: "AbrilFatface-Regular", faceBebas: "BebasNeue-Regular", faceSerif: "DMSerifDisplay-Regular",
	faceSerifItalic: "DMSerifDisplay-Italic", faceArchivo: "ArchivoBlack-Regular", faceSlab: "AlfaSlabOne-Regular",
	faceRound: "LilitaOne-Regular", faceNeon: "Righteous-Regular", faceStencil: "Staatliches-Regular",
	faceDeco: "PoiretOne-Regular",
}

var fonts = sync.OnceValue(func() map[face]*opentype.Font {
	out := map[face]*opentype.Font{}
	parse := func(f face, data []byte) {
		ft, err := opentype.Parse(data)
		if err != nil {
			panic(fmt.Sprintf("art: embedded font %d does not parse: %v", f, err))
		}
		out[f] = ft
	}
	for f, name := range faceFiles {
		data, err := fontFiles.ReadFile("fonts/" + name + ".ttf")
		if err != nil {
			panic("art: " + err.Error())
		}
		parse(f, data)
	}
	parse(faceBody, goregular.TTF)
	parse(faceBodyBold, gobold.TTF)
	return out
})

// typeface is a face at a size. Runes the display face lacks come from the
// body face, so no title ever shows boxes.
type typeface struct {
	main, fallback font.Face
	mainFont       *opentype.Font
	size           float64
	track          float64 // letter spacing as a fraction of the size
}

func typefaceFor(f face, size, track float64) *typeface {
	mk := func(ft *opentype.Font) font.Face {
		fc, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: math.Max(size, 4), DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			panic("art: " + err.Error()) // only an invalid size or DPI can fail
		}
		return fc
	}
	all := fonts()
	return &typeface{main: mk(all[f]), fallback: mk(all[faceBodyBold]), mainFont: all[f], size: size, track: track}
}

func (t *typeface) faceFor(r rune) font.Face {
	var buf sfnt.Buffer
	if i, err := t.mainFont.GlyphIndex(&buf, r); err == nil && i != 0 {
		return t.main
	}
	return t.fallback
}

func (t *typeface) width(s string) float64 {
	var w fixed.Int26_6
	prev := rune(-1)
	for _, r := range s {
		fc := t.faceFor(r)
		if prev >= 0 {
			w += fc.Kern(prev, r)
		}
		adv, _ := fc.GlyphAdvance(r)
		w += adv + fixed.Int26_6(t.track*t.size*64)
		prev = r
	}
	if s != "" {
		w -= fixed.Int26_6(t.track * t.size * 64)
	}
	return float64(w) / 64
}

// mask renders a line with its baseline at (0, baseline) of the returned mask.
func (t *typeface) mask(s string, pad int) (m *image.Alpha, baseline int) {
	asc := t.main.Metrics().Ascent.Ceil()
	desc := t.main.Metrics().Descent.Ceil()
	w := int(math.Ceil(t.width(s))) + int(t.size*0.3) + 2*pad
	m = image.NewAlpha(image.Rect(0, 0, max(w, 1), asc+desc+int(t.size*0.25)+2*pad))
	baseline = asc + pad + int(t.size*0.1)
	dot := fixed.P(pad+int(t.size*0.05), baseline)
	prev := rune(-1)
	for _, r := range s {
		fc := t.faceFor(r)
		if prev >= 0 {
			dot.X += fc.Kern(prev, r)
		}
		dr, mask, mp, adv, ok := fc.Glyph(dot, r)
		if ok {
			for y := dr.Min.Y; y < dr.Max.Y; y++ {
				for x := dr.Min.X; x < dr.Max.X; x++ {
					if !(image.Point{X: x, Y: y}).In(m.Rect) {
						continue
					}
					_, _, _, a := mask.At(mp.X+x-dr.Min.X, mp.Y+y-dr.Min.Y).RGBA()
					if v := uint8(a >> 8); v > m.AlphaAt(x, y).A {
						m.Pix[m.PixOffset(x, y)] = v
					}
				}
			}
		}
		dot.X += adv + fixed.Int26_6(t.track*t.size*64)
		prev = r
	}
	return m, baseline
}

type align int

const (
	left align = iota
	center
	right
)

// text draws one line with its baseline at y. x is the left, middle or right
// end by alignment.
func (c *canvas) text(t *typeface, s string, x, y float64, a align, p paint) {
	m, base := t.mask(s, 0)
	c.stencil(m, image.Pt(int(anchor(t, s, x, a)-t.size*0.05), int(y)-base), p)
}

// glowText draws a soft halo of a line, for neon and for legibility shadows.
func (c *canvas) glowText(t *typeface, s string, x, y float64, a align, radius int, p paint) {
	pad := radius * 3
	m, base := t.mask(s, pad)
	c.stencil(blur(m, radius), image.Pt(int(anchor(t, s, x, a)-t.size*0.05)-pad, int(y)-base), p)
}

func anchor(t *typeface, s string, x float64, a align) float64 {
	switch a {
	case center:
		return x - t.width(s)/2
	case right:
		return x - t.width(s)
	}
	return x
}

// fit wraps a title into at most maxLines lines no wider than width, at the
// largest size up to size.
func fit(f face, title string, width, size, track float64, maxLines int) (*typeface, []string) {
	for s := size; ; s *= 0.93 {
		t := typefaceFor(f, s, track)
		lines := wrap(t, title, width)
		ok := len(lines) <= maxLines
		for _, l := range lines {
			if t.width(l) > width {
				ok = false
			}
		}
		if ok || s < size*0.25 {
			return t, lines
		}
	}
}

func wrap(t *typeface, s string, width float64) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		next := strings.TrimSpace(line + " " + word)
		if line != "" && t.width(next) > width {
			lines = append(lines, line)
			line = word
			continue
		}
		line = next
	}
	if line != "" {
		lines = append(lines, line)
	}
	// A short joining word reads badly alone at the end of a line.
	for i := 0; i+1 < len(lines); i++ {
		words := strings.Fields(lines[i])
		if len(words) > 1 {
			switch strings.ToLower(words[len(words)-1]) {
			case "a", "an", "the", "of", "in", "and", "to", "for", "with":
				moved := words[len(words)-1] + " " + lines[i+1]
				if t.width(moved) <= width {
					lines[i], lines[i+1] = strings.Join(words[:len(words)-1], " "), moved
				}
			}
		}
	}
	return lines
}

// block draws lines downward from the first baseline and returns the last one.
func (c *canvas) block(t *typeface, lines []string, x, y, leading float64, a align, p paint) float64 {
	for i, l := range lines {
		c.text(t, l, x, y+float64(i)*t.size*leading, a, p)
	}
	return y + float64(len(lines)-1)*t.size*leading
}

// Lines are a few lines of words, each in the middle of the picture they make, with a margin around them: for subtitles that are pictures.
func Lines(lines []string, size float64) *image.Alpha {
	t := typefaceFor(faceBodyBold, size, 0)
	pad, w := int(size*0.4), 0
	for _, l := range lines {
		w = max(w, int(t.width(l)))
	}
	step := int(size * 1.3)
	out := image.NewAlpha(image.Rect(0, 0, w+int(size*0.3)+2*pad, step*len(lines)+2*pad))
	for i, l := range lines {
		m, _ := t.mask(l, 0)
		x, y := (out.Rect.Dx()-m.Rect.Dx())/2, pad+i*step
		for my := range m.Rect.Dy() {
			for mx := range m.Rect.Dx() {
				if p := image.Pt(x+mx, y+my); p.In(out.Rect) {
					out.Pix[out.PixOffset(p.X, p.Y)] = max(out.AlphaAt(p.X, p.Y).A, m.AlphaAt(mx, my).A)
				}
			}
		}
	}
	return out
}
