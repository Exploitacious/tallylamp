package panel

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/art"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// artVersion changes when pictures would come out differently.
const artVersion = "4"

// picture serves a drawn image, from the disk cache when it can.
func (p *Panel) picture(w http.ResponseWriter, r *http.Request, key, mime string, draw func() image.Image) {
	if p.cat.Awkward && p.oddPicture(w, pathID(r)) {
		return
	}
	sum := sha1.Sum([]byte(artVersion + "/" + key))
	name := hex.EncodeToString(sum[:10])
	etag := `"` + name + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	path := filepath.Join(p.cfg.Dir, "art", name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		img := draw()
		if mime == "image/png" {
			data, err = art.PNG(img)
		} else {
			data, err = art.JPEG(img)
		}
		if err == nil {
			// The cache only saves work: a failed write still answers.
			tmp := path + ".tmp" + strconv.Itoa(os.Getpid())
			if werr := os.WriteFile(tmp, data, 0o644); werr == nil {
				werr = os.Rename(tmp, path)
				if werr != nil {
					p.log.Warn("cache picture", "err", werr)
				}
			} else {
				p.log.Warn("cache picture", "err", werr)
			}
		}
	}
	if err != nil {
		p.log.Error("draw picture", "err", err)
		http.Error(w, "picture failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data) // a client gone mid-picture is its own report
}

func pathID(r *http.Request) int {
	n, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return -1
	}
	return n
}

func (p *Panel) logoImage(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id < 1 || id > len(p.cat.Brands) {
		http.NotFound(w, r)
		return
	}
	brand := p.cat.Brands[id-1]
	p.picture(w, r, fmt.Sprintf("logo/%s", brand.Name), "image/png", func() image.Image { return art.Logo(brand.Name, 400) })
}

func filmSpec(f *catalog.Film) art.Spec {
	return art.Spec{Seed: f.Art, Title: f.Title, Year: f.Year, Genre: f.Genre.Name(), Credit: f.Cast}
}

func showSpec(s *catalog.Show) art.Spec {
	return art.Spec{Seed: s.Art, Title: s.Name, Year: s.Year, Genre: s.Genre.Name(), Credit: s.Cast}
}

func (p *Panel) titlePicture(w http.ResponseWriter, r *http.Request, s art.Spec) {
	if r.URL.Query().Get("kind") == "backdrop" {
		p.picture(w, r, "backdrop/"+s.Seed, "image/jpeg", func() image.Image { return art.Backdrop(s, 1280) })
		return
	}
	p.picture(w, r, "poster/"+s.Seed, "image/jpeg", func() image.Image { return art.Poster(s, 600) })
}

func (p *Panel) movieImage(w http.ResponseWriter, r *http.Request) {
	m := p.cat.Movie(pathID(r))
	if m == nil {
		http.NotFound(w, r)
		return
	}
	p.titlePicture(w, r, filmSpec(m.Film))
}

func (p *Panel) seriesImage(w http.ResponseWriter, r *http.Request) {
	s := p.cat.SeriesRow(pathID(r))
	if s == nil {
		http.NotFound(w, r)
		return
	}
	p.titlePicture(w, r, showSpec(s.Show))
}

func (p *Panel) episodeImage(w http.ResponseWriter, r *http.Request) {
	s, e := p.cat.SeriesOfEpisode(pathID(r))
	if e == nil {
		http.NotFound(w, r)
		return
	}
	spec := showSpec(s.Show)
	key := fmt.Sprintf("%d/%d", e.Season, e.Number)
	p.picture(w, r, "still/"+spec.Seed+"/"+key, "image/jpeg", func() image.Image { return art.Still(spec, key, 640) })
}

func (p *Panel) vodLogoImage(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id < 0 {
		http.NotFound(w, r)
		return
	}
	f := p.cat.Films[id%len(p.cat.Films)]
	p.picture(w, r, "poster/"+f.Art, "image/jpeg", func() image.Image { return art.Poster(filmSpec(f), 600) })
}

// oddPicture answers for some pictures of an awkward provider with none, with something that is none, or with one
// of 8000 pixels.
func (p *Panel) oddPicture(w http.ResponseWriter, id int) bool {
	switch id % 7 {
	case 0:
		http.Error(w, "no such picture", http.StatusNotFound)
	case 1:
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("this is no picture"))
	case 2:
		p.huge.Do(func() {
			big := image.NewPaletted(image.Rect(0, 0, 8000, 5000), color.Palette{color.RGBA{60, 90, 110, 255}, color.RGBA{230, 200, 120, 255}})
			for y := range 5000 {
				for x := (y / 250 % 2) * 250; x < 8000; x += 500 {
					for i := range 250 {
						big.Pix[y*big.Stride+min(x+i, 7999)] = 1
					}
				}
			}
			var b bytes.Buffer
			if err := png.Encode(&b, big); err == nil {
				p.hugePNG = b.Bytes()
			}
		})
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(p.hugePNG)
	default:
		return false
	}
	return true
}
