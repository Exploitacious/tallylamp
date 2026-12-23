package curatetest

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The real numbers this app was measured against.
const (
	FullLive   = 9300
	FullFilms  = 157000
	FullSeries = 51000
)

var (
	adjectives = strings.Fields("Quiet Crimson Hollow Silver Broken Golden Distant Hidden Frozen Burning Gentle Savage Lonely Electric Paper Velvet Midnight Northern Southern Second Last First Lost Bitter Sweet Iron Glass Wild Empty Sacred Restless Little Great Final Perfect Secret Sudden Endless Faded Bright")
	nouns      = strings.Fields("Harbor Lantern River Garden Mirror Orchard Station Winter Summer Machine Letter Island Bridge Shadow Voyage Kingdom Promise Thunder Meadow Compass Anchor Signal Theater Harvest Horizon Sparrow Wolf Tiger Castle Village Engine Echo Canyon Ember Marathon Carnival Painter Doctor Captain Stranger Daughter Brother Neighbor Teacher Detective Baker Sailor Pilot Widow Prince")
	places     = strings.Fields("Paris Lisbon Oslo Havana Tokyo Dublin Prague Vienna Cairo Quito Naples Bergen Krakow Tampa Fargo Boise Reno")
	firstNames = strings.Fields("Ada Milo Nora Hugo Iris Otto Vera Leon Cora Felix Mina Oscar Tessa Rufus Lena Ivor Greta Silas Petra Amos")
	lastNames  = strings.Fields("Marlow Quill Fenwick Ashdown Birch Calloway Drummond Ellery Fairfax Grantham Holloway Ingram Jessop Kendrick Lathrop Merriweather Northcote Ormsby Pemberton Radcliffe")
	towns      = strings.Fields("Birchton Fallsburg Harlow Kingsport Millbrook Northfield Oakhurst Pinedale Redwater Stonebridge Westhaven Yarrow Ashford Bramley Colton Dunmore")
	mascots    = strings.Fields("Otters Herons Badgers Comets Pilots Miners Foxes Ravens Lancers Mariners Drovers Harriers Rockets Owls Bisons Vipers")
)

var tongues = []struct{ code, category string }{
	{"EN", "VOD | EN - LATEST MOVIES"}, {"EN", "VOD | EN - THRILLER & HORROR"}, {"EN", "VOD | EN - DRAMA & ROMANCE"}, {"EN", "VOD | EN - NETFLIX"},
	{"FR", "VOD | FR - COMÉDIE"}, {"DE", "VOD | DE - HORROR & THRILLER"}, {"ALB", "VOD | ALB - ALBANIA"}, {"IT", "VOD | IT - COMMEDIA"},
	{"PT", "VOD | PORTUGAL"}, {"ES", "VOD | SPANISH"}, {"BR", "VOD | BRAZIL"}, {"TR", "VOD | TURKISH"}, {"AR", "VOD | AR - أفلام عربية"}, {"IN", "VOD | IN | TELUGU"},
}

func one(r *rand.Rand, from []string) string { return from[r.IntN(len(from))] }

func titleOf(r *rand.Rand) string {
	switch r.IntN(7) {
	case 0:
		return "The " + one(r, adjectives) + " " + one(r, nouns)
	case 1:
		return one(r, nouns) + " of " + one(r, places)
	case 2:
		return "The " + one(r, nouns) + "'s " + one(r, nouns)
	case 3:
		return one(r, adjectives) + " " + one(r, nouns) + ": " + one(r, nouns) + " " + one(r, []string{"II", "Rising", "Returns", "Part 2", "Forever"})
	case 4:
		return one(r, firstNames) + " and the " + one(r, adjectives) + " " + one(r, nouns)
	case 5:
		return "A " + one(r, nouns) + " in " + one(r, places)
	}
	return one(r, adjectives) + " " + one(r, nouns)
}

// Synthetic invents a catalog in the shape of a real one: the same prefixes, marks,
// duplicates and mistakes, with names nobody owns.
func Synthetic(seed uint64, live, films, series int, now time.Time) curate.Input {
	r := rand.New(rand.NewPCG(seed, 7))
	in := curate.Input{Now: now, Zone: time.UTC, Settings: curate.Settings{Languages: []string{"en"}, Countries: []string{"US", "UK", "CA"}, Market: "Portland OR"}}
	synthLive(r, &in, live)
	for i, t := range tongues {
		id := fmt.Sprint(100 + i)
		in.FilmCategories = append(in.FilmCategories, model.RawCategory{ID: id, Name: t.category})
		in.SeriesCategories = append(in.SeriesCategories, model.RawCategory{ID: id, Name: strings.Replace(t.category, "VOD", "SERIES", 1)})
	}
	for len(in.Films) < films {
		name, year := titleOf(r), 1950+r.IntN(77)
		poster := fmt.Sprintf("http://engine.test/image/?kind=poster&v=%08x", r.Uint32())
		copies := 1
		for r.IntN(100) < 44 && copies < 14 {
			copies++
		}
		at := r.IntN(len(tongues))
		for c := range copies {
			t := tongues[(at+c)%len(tongues)]
			full := t.code + " - " + name
			switch r.IntN(8) {
			case 0:
				full += " [MULTI-SUB]"
			case 1:
				full += " [4K]"
			}
			if r.IntN(12) > 0 {
				full += fmt.Sprintf(" - %d", year)
			}
			if r.IntN(300) == 0 {
				full += " [HDCAM]"
			}
			y := year
			if r.IntN(20) == 0 {
				y = 0
			}
			in.Films = append(in.Films, model.RawFilm{ID: len(in.Films) + 1, Name: full, Icon: poster, Rating: float32(r.IntN(100)) / 10, Year: y,
				Added: now.Add(-time.Duration(r.IntN(9000)) * time.Hour), CategoryIDs: []string{fmt.Sprint(100 + (at+c)%len(tongues))}, Ext: "mkv"})
		}
	}
	for len(in.Series) < series {
		name, year := titleOf(r), 1980+r.IntN(47)
		poster := fmt.Sprintf("http://engine.test/image/?kind=cover&v=%08x", r.Uint32())
		var cast []string
		for range 5 {
			cast = append(cast, one(r, firstNames)+" "+one(r, lastNames)+string(rune('a'+r.IntN(26))))
		}
		copies := 1 + r.IntN(3)
		at := r.IntN(len(tongues))
		for c := range copies {
			t := tongues[(at+c)%len(tongues)]
			in.Series = append(in.Series, model.RawSeries{ID: len(in.Series) + 1, Name: t.code + " - " + name, Cover: poster, Genre: "Drama, Comédie, Krimi",
				Cast: strings.Join(cast, ", "), Plot: "Two strangers find a letter that was never meant for them.", ReleaseDate: fmt.Sprint(year), Rating: float32(r.IntN(10)),
				Modified: now, CategoryIDs: []string{fmt.Sprint(100 + (at+c)%len(tongues))}})
		}
	}
	return in
}

func synthLive(r *rand.Rand, in *curate.Input, rows int) {
	groups := []string{"USA | NEWS", "USA | ENTERTAINMENT", "USA | NBC", "USA | 24/7", "USA | ESPN PLUS", "USA | NHL", "EU | UK | GENERAL", "EU | UK | SPORTS", "CA | GENERAL"}
	for i, g := range groups {
		in.LiveCategories = append(in.LiveCategories, model.RawCategory{ID: fmt.Sprint(i + 1), Name: g})
	}
	add := func(group int, name string, days int) {
		n := len(in.Live) + 1
		in.Live = append(in.Live, model.RawLive{ID: n, Num: n, Name: name, EPGID: fmt.Sprint(n), Icon: fmt.Sprintf("http://engine.test/logo/%d", n),
			CategoryIDs: []string{fmt.Sprint(group)}, Archive: days > 0, ArchiveDays: days})
	}
	day := func(t time.Time) string { return strings.ToUpper(t.Format("Jan 2")) }
	for g, name := range groups {
		add(g+1, "##### "+strings.ToUpper(name[strings.LastIndex(name, "|")+2:])+" #####", 0)
	}
	for i := 0; len(in.Live) < rows; i++ {
		switch k := r.IntN(100); {
		case k < 42:
			slot := fmt.Sprintf("US - ESPN+ %03d : ", i)
			if r.IntN(2) == 0 {
				add(5, slot+"NO EVENT", 0)
				continue
			}
			at := in.Now.Add(time.Duration(r.IntN(200)-50) * time.Hour).Truncate(time.Hour)
			add(5, slot+fmt.Sprintf("%s %s @ %s %s %s – %s ET / %s – %s UK", one(r, towns), one(r, mascots), one(r, towns), one(r, mascots),
				day(at.Add(-5*time.Hour)), at.Add(-5*time.Hour).Format("3:04 PM"), day(at), at.Format("3:04 PM")), 0)
		case k < 55:
			add(4, "US - "+strings.ToUpper(titleOf(r))+" FHD", 0)
		case k < 68:
			add(3, fmt.Sprintf("US - NBC %d %s OR (K%c%c%c) FHD", 2+r.IntN(60), strings.ToUpper(one(r, towns)), 'A'+rune(r.IntN(26)), 'A'+rune(r.IntN(26)), 'A'+rune(r.IntN(26))), 0)
		default:
			g := []int{1, 2, 7, 8, 9}[r.IntN(5)]
			code := []string{"", "US", "US", "", "", "", "", "UK", "UK", "CA"}[g]
			name := strings.ToUpper(one(r, adjectives) + " " + one(r, nouns) + " " + one(r, []string{"TV", "NEWS", "SPORTS", "MOVIES", "KIDS"}))
			for _, q := range []string{"FHD", "HD ◉", "SD"}[:1+r.IntN(3)] {
				days := 0
				if strings.HasSuffix(q, "◉") {
					days = 2
				}
				add(g, code+" - "+name+" "+q, days)
			}
		}
	}
	in.Live = in.Live[:rows]
}

// Listings are invented programs for some channels.
type Listings []Program

// Program is one entry of Listings.
type Program struct {
	Channel     string
	Start, Stop int64
	Title       string
}

// Each hands over every program, as the search index asks for them.
func (l Listings) Each(fn func(channel string, start, stop int64, title string)) {
	for _, p := range l {
		fn(p.Channel, p.Start, p.Stop, p.Title)
	}
}

// Guide invents n programs of half an hour each on the ordinary channels.
func Guide(seed uint64, channels []model.Channel, n int, now time.Time) Listings {
	r := rand.New(rand.NewPCG(seed, 11))
	var on []string
	for i := range channels {
		if t := channels[i].Type; t == model.Linear || t == model.Local {
			on = append(on, channels[i].Key)
		}
	}
	titles := make([]string, 8000)
	for i := range titles {
		titles[i] = titleOf(r)
	}
	out := make(Listings, 0, n)
	begin := now.Add(-2 * time.Hour).Truncate(time.Hour).Unix()
	for i := 0; len(out) < n; i++ {
		at := begin + int64(i/len(on))*1800
		out = append(out, Program{on[i%len(on)], at, at + 1800, titles[r.IntN(len(titles))]})
	}
	return out
}
