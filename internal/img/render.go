package img

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	maxSide   = 12_000
	maxPixels = 25_000_000
	jpegQ     = 82
)

type format struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
}

// sniff goes by the bytes, never by the Content-Type. Anything else, SVG above
// all, is refused.
func sniff(b []byte) (format, bool) {
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return format{jpeg.DecodeConfig, jpeg.Decode}, true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return format{png.DecodeConfig, png.Decode}, true
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return format{gif.DecodeConfig, gif.Decode}, true // the first frame
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return format{webp.DecodeConfig, webp.Decode}, true
	}
	return format{}, false
}

// check refuses what is not a picture we decode, before any of it is kept.
func check(data []byte) (format, error) {
	f, ok := sniff(data)
	if !ok {
		return f, &refusal{"not a JPEG, PNG, WebP or GIF"}
	}
	c, err := f.config(bytes.NewReader(data))
	if err != nil {
		return f, &refusal{"unreadable picture"}
	}
	if c.Width <= 0 || c.Height <= 0 || c.Width > maxSide || c.Height > maxSide || c.Width*c.Height > maxPixels {
		return f, &refusal{"picture dimensions out of range"}
	}
	return f, nil
}

// render makes one width of a picture and reports what it found in it.
func render(data []byte, kind Kind, width int) (out []byte, ext string, meta Meta, err error) {
	f, err := check(data)
	if err != nil {
		return nil, "", meta, err
	}
	src, err := f.decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", meta, &refusal{"broken picture"}
	}
	var background *color.NRGBA
	if kind == Logo {
		src, background = trim(toNRGBA(src))
	}
	meta = describe(src)
	// A logo drawn on its own flat color wants a plate of that color.
	if background != nil && !meta.Clear {
		meta.Tone = hexColor(uint64(background.R), uint64(background.G), uint64(background.B))
	}

	b := src.Bounds()
	if b.Dx() > width {
		dst := image.NewRGBA(image.Rect(0, 0, width, max(1, (b.Dy()*width+b.Dx()/2)/b.Dx())))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
		src = dst
	}
	var buf bytes.Buffer
	if kind == Logo || !opaque(src) {
		ext = "png"
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		err = enc.Encode(&buf, src)
	} else {
		ext = "jpg"
		err = jpeg.Encode(&buf, src, &jpeg.Options{Quality: jpegQ})
	}
	if err != nil {
		return nil, "", meta, fmt.Errorf("img: encoding: %w", err)
	}
	return buf.Bytes(), ext, meta, nil
}

func opaque(m image.Image) bool {
	o, ok := m.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

func toNRGBA(m image.Image) *image.NRGBA {
	b := m.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), m, b.Min, draw.Src)
	return out
}

// near is how close two channel values are to count as the same background.
const near = 24

func differs(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) > near || int(y)-int(x) > near }
	return d(a.R, b.R) || d(a.G, b.G) || d(a.B, b.B) || d(a.A, b.A)
}

// trim cuts the empty margin off a logo: transparency, or one flat color that
// all four corners share, which it then returns. A picture that is all margin
// is left alone.
func trim(m *image.NRGBA) (*image.NRGBA, *color.NRGBA) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	corner := m.NRGBAAt(0, 0)
	flat := corner.A > 16 && !differs(corner, m.NRGBAAt(w-1, 0)) && !differs(corner, m.NRGBAAt(0, h-1)) && !differs(corner, m.NRGBAAt(w-1, h-1))
	empty := func(c color.NRGBA) bool {
		return c.A <= 16 || (flat && !differs(c, corner))
	}
	box := image.Rectangle{Min: image.Pt(w, h)}
	for y := range h {
		for x := range w {
			if !empty(m.NRGBAAt(x, y)) {
				box.Min.X, box.Min.Y = min(box.Min.X, x), min(box.Min.Y, y)
				box.Max.X, box.Max.Y = max(box.Max.X, x+1), max(box.Max.Y, y+1)
			}
		}
	}
	var background *color.NRGBA
	if flat {
		background = &corner
	}
	if box.Empty() {
		return m, background
	}
	return m.SubImage(box).(*image.NRGBA), background
}

// describe measures lightness, transparency and a color to stand in for the
// picture. It samples at most about 128 by 128 points.
func describe(m image.Image) Meta {
	b := m.Bounds()
	meta := Meta{Width: b.Dx(), Height: b.Dy(), Rev: 1}
	stepX, stepY := max(1, b.Dx()/128), max(1, b.Dy()/128)
	var r, g, bl, weight, clear, samples, dark, pale uint64
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			c := color.NRGBAModel.Convert(m.At(x, y)).(color.NRGBA)
			samples++
			if c.A < 250 {
				clear++
			}
			a := uint64(c.A)
			r, g, bl, weight = r+uint64(c.R)*a, g+uint64(c.G)*a, bl+uint64(c.B)*a, weight+a
			switch light := (2126*uint32(c.R) + 7152*uint32(c.G) + 722*uint32(c.B)) / 10000; {
			case light < 46: // of 255: lost on dark glass
				dark += a
			case light > 217:
				pale += a
			}
		}
	}
	if weight == 0 {
		meta.Clear, meta.Tone = true, "#000000"
		return meta
	}
	r, g, bl = r/weight, g/weight, bl/weight
	meta.Light = float32(2126*r+7152*g+722*bl) / (10000 * 255)
	meta.Dark, meta.Pale = float32(dark)/float32(weight), float32(pale)/float32(weight)
	meta.Clear = clear*50 > samples // more than 2 percent
	meta.Tone = hexColor(r, g, bl)
	return meta
}

func hexColor(r, g, b uint64) string { return fmt.Sprintf("#%02x%02x%02x", r, g, b) }
