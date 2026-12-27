// Package catalog generates the synthetic Xtream catalog: live rows, films,
// shows and a guide, with the mess a real provider has. The same seed always
// gives the same names; only the event dates move with the anchor time.
package catalog

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
)

// Scale selects how big the catalog is.
type Scale string

const (
	// Demo is a few hundred rows that look good.
	Demo Scale = "demo"
	// Full reproduces the size of a real provider.
	Full Scale = "full"
	// Empty is a provider that has nothing at all.
	Empty Scale = "empty"
)

// Options configure Build. The zero Seed is replaced by 1 and the zero Now by
// the current time.
type Options struct {
	Scale Scale
	Seed  uint64
	Now   time.Time
	Zone  *time.Location // of the house, for programs that are on at an hour of the night; local when nil
	Late  bool           // groups for adults too, after everything else, so that no other row is another one
	// Awkward puts everything into the lists and the guide that no page expects (awkward.go).
	Awkward bool
}

// Category is a provider group.
type Category struct {
	ID   int
	Name string
}

// GuideKind says what the XMLTV guide holds for a channel.
type GuideKind uint8

const (
	// GuideNone lists no programs.
	GuideNone GuideKind = iota
	// GuideDummy lists four-hour blocks titled with the channel name, as
	// Dispatcharr does for channels without a source.
	GuideDummy
	// GuideReal lists programs.
	GuideReal
)

// Theme is what a channel is about.
type Theme uint8

// Themes.
const (
	ThemeGeneral Theme = iota
	ThemeNews
	ThemeSport
	ThemeFilm
	ThemeKids
	ThemeDocs
	ThemeMusic
	ThemeShow // a single-show loop
	ThemeEvent
)

// Video is what a stream really is, whatever its name claims.
type Video struct {
	W, H       int
	FPS        int
	GOP        float64 // seconds between keyframes
	Codec      string  // "h264", "hevc", "mpeg2"
	Audio      string  // "aac", "ac3", "mp2"
	Interlaced bool
	BFrames    int
	Kbps       int
	HLG        bool          // HDR as broadcasters send it
	Breaks     time.Duration // the sound is 5.1 and stereo in turns of this length
	Langs      []string      // of its sound tracks; the ones after the first are stereo AAC
	Said       string        // words to read along: "captions", "unnamed" or "beside" (media.SaidCaptions and so on)
}

// Brand is one real channel behind one or more rows: shared logo and guide.
type Brand struct {
	LogoID int
	Name   string
	Theme  Theme
	Show   *Show // for ThemeShow loops
}

// Channel is one live row.
type Channel struct {
	ID          int
	Num         int
	Name        string
	Cat         *Category
	Brand       *Brand
	ArchiveDays int
	Adult       bool
	NoIcon      bool
	Video       Video
	Guide       GuideKind
	Slot        *Slot // set for event slots
}

// Film is one film, however many rows list it.
type Film struct {
	Title    string
	Year     int
	Genre    Genre
	Second   Genre
	Rating   float32
	Plot     string
	Cast     []string
	Director string
	Art      string // poster hash shared by every copy
	// concept indexes for translation; -1 when the title stays English.
	adj, noun int
}

// Movie is one film row.
type Movie struct {
	ID       int
	Name     string
	Film     *Film
	Cat      *Category
	Lang     string
	Ext      string
	UHD      bool
	Subs     bool
	Adult    bool
	Added    int64
	Rating   string
	Year     int // 0 when the row has none
	NoPoster bool
	Reel     string // a film file made for this row (media.Reel.For); empty: one of the usual
}

// Show is one series, however many rows list it.
type Show struct {
	Name     string
	Year     int
	Genre    Genre
	Second   Genre
	Rating   float32
	Plot     string
	Cast     []string
	Director string
	Art      string
	Seasons  []int // episodes per season
	Runtime  int   // minutes, 0 when unknown
	adj      int
	noun     int
}

// Series is one show row.
type Series struct {
	ID       int
	Name     string
	Show     *Show
	Cat      *Category
	Lang     string
	Added    int64
	Modified int64
	Rating   string
	NoCover  bool
	// Unnumbered: its seasons and episodes come without numbers.
	Unnumbered bool
}

// Catalog is the whole generated world. It is immutable after Build.
type Catalog struct {
	Scale Scale
	Seed  uint64
	Now   time.Time
	Zone  *time.Location
	late  bool

	Awkward bool

	LiveCategories   []*Category
	FilmCategories   []*Category
	SeriesCategories []*Category

	Channels []*Channel
	Movies   []*Movie
	Series   []*Series
	Films    []*Film
	Shows    []*Show
	Brands   []*Brand

	channelByID map[int]*Channel
	movieByID   map[int]*Movie
	seriesByID  map[int]*Series
	artFilm     map[string]*Film
	artShow     map[string]*Show
}

// Stream ids start here; they are arbitrary, like a provider's.
const (
	firstChannelID = 1000
	firstMovieID   = 100001
	firstSeriesID  = 30001
	// EpisodesPerSeries bounds episode ids: series_id*EpisodesPerSeries+n.
	EpisodesPerSeries = 1000
)

// Build generates a catalog.
func Build(o Options) (*Catalog, error) {
	if o.Scale == "" {
		o.Scale = Demo
	}
	if o.Scale != Demo && o.Scale != Full && o.Scale != Empty {
		return nil, fmt.Errorf("unknown scale %q (demo, full or empty)", o.Scale)
	}
	if o.Seed == 0 {
		o.Seed = 1
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if o.Zone == nil {
		o.Zone = time.Local
	}
	c := &Catalog{
		Scale: o.Scale, Seed: o.Seed, Now: o.Now.UTC().Truncate(time.Minute), Zone: o.Zone, late: o.Late,
		channelByID: map[int]*Channel{}, movieByID: map[int]*Movie{}, seriesByID: map[int]*Series{},
		artFilm: map[string]*Film{}, artShow: map[string]*Show{}, Awkward: o.Awkward,
	}
	if o.Scale == Empty {
		return c, nil
	}
	used := map[string]bool{}
	c.buildFilms(used)
	c.buildShows(used)
	if err := c.buildLive(); err != nil {
		return nil, err
	}
	for _, ch := range c.Channels {
		c.channelByID[ch.ID] = ch
		if ch.Brand != nil && ch.Brand.Name == NightlyBrand {
			ch.Guide, ch.ArchiveDays = GuideReal, 0
			if ch.Video.H <= 720 { // only one of the rows can be played back, as is usual
				ch.ArchiveDays = 2
			}
		}
	}
	if o.Awkward {
		c.makeAwkward()
	}
	for _, m := range c.Movies {
		c.movieByID[m.ID] = m
	}
	for _, s := range c.Series {
		c.seriesByID[s.ID] = s
	}
	return c, nil
}

// Channel returns the live row with a stream id.
func (c *Catalog) Channel(id int) *Channel { return c.channelByID[id] }

// Movie returns the film row with a stream id.
func (c *Catalog) Movie(id int) *Movie { return c.movieByID[id] }

// SeriesRow returns the show row with a series id.
func (c *Catalog) SeriesRow(id int) *Series { return c.seriesByID[id] }

// FilmByArt returns the film whose posters carry a hash.
func (c *Catalog) FilmByArt(hash string) *Film { return c.artFilm[hash] }

// ShowByArt returns the show whose covers carry a hash.
func (c *Catalog) ShowByArt(hash string) *Show { return c.artShow[hash] }

// rng is a stream for one part of the catalog, so a change in one part does not
// reshuffle the others.
func (c *Catalog) rng(part string) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(part))
	return rand.New(rand.NewPCG(c.Seed, h.Sum64()))
}

// Seeded returns a stream keyed by a name, for details generated on demand.
func (c *Catalog) Seeded(part string, ids ...int) *rand.Rand {
	for _, id := range ids {
		part += "/" + strconv.Itoa(id)
	}
	return c.rng(part)
}

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

// chance is true with probability p.
func chance(r *rand.Rand, p float64) bool { return r.Float64() < p }

// ArtHash is the v= parameter of an image URL: the same picture, the same hash.
func ArtHash(parts ...string) string {
	sum := sha1.Sum([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:4])
}

func fullName(r *rand.Rand) string { return pick(r, firstNames) + " " + pick(r, lastNames) }

func cast(r *rand.Rand, n int) []string {
	out := make([]string, 0, n)
	seen := map[string]bool{}
	for len(out) < n {
		if name := fullName(r); !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// stars are in many titles, as the famous are: the pages of those titles have more with the same person.
var stars = []string{"Ottoline Brannock", "Percival Calloway"}

// starring gives one title in three a star. It goes by the picture and draws nothing, so everything else stays as it was.
func starring(art string, names []string) []string {
	if n, err := strconv.ParseUint(art[:4], 16, 32); err == nil && n%3 == 0 {
		names[0] = stars[n/3%uint64(len(stars))]
	}
	return names
}

func plot(r *rand.Rand) string {
	who := pick(r, jobs)
	article := "a"
	if strings.ContainsRune("aeio", rune(who[0])) {
		article = "an"
	}
	switch r.IntN(3) {
	case 0:
		return fmt.Sprintf("When %s %s in %s finds %s, there is no going back, %s.",
			article, who, pick(r, places), pick(r, finds), pick(r, stakes))
	case 1:
		name := pick(r, firstNames)
		return fmt.Sprintf("%s, %s %s, returns to %s and finds %s. %s has until the end of the week to decide what it means.",
			name, article, who, pick(r, places), pick(r, finds), name)
	default:
		a, b := pick(r, firstNames), pick(r, firstNames)
		return fmt.Sprintf("%s and %s have not spoken in years. Then %s turns up in %s, %s.",
			a, b, pick(r, finds), pick(r, places), pick(r, stakes))
	}
}
