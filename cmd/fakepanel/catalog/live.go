package catalog

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// liveBuilder carries the state of one live build.
type liveBuilder struct {
	c       *Catalog
	r       *rand.Rand
	games   map[string][]*SlotEvent
	logos   int
	archive int // catch-up rows left to hand out
}

// section is one live category and how many rows it has at each scale.
type section struct {
	name       string
	full, demo int
	fill       func(b *liveBuilder, cat *Category, n int)
}

func (b *liveBuilder) brand(name string, theme Theme) *Brand {
	b.logos++
	br := &Brand{LogoID: b.logos, Name: name, Theme: theme}
	b.c.Brands = append(b.c.Brands, br)
	return br
}

func (b *liveBuilder) add(cat *Category, br *Brand, name string, v Video, guide GuideKind) *Channel {
	ch := &Channel{
		ID: firstChannelID + len(b.c.Channels), Num: len(b.c.Channels) + 1,
		Name: name, Cat: cat, Brand: br, Video: v, Guide: guide,
	}
	// A provider pads some names with a stray space.
	if chance(b.r, 0.02) {
		ch.Name += " "
	}
	ch.NoIcon = chance(b.r, 0.0015)
	b.c.Channels = append(b.c.Channels, ch)
	return ch
}

func (b *liveBuilder) divider(cat *Category, label string) {
	br := b.brand(label, ThemeGeneral)
	b.add(cat, br, "##### "+label+" #####", b.video("SD"), GuideDummy)
}

// catchup marks a row as having an archive and returns the name with the mark
// providers use for it.
func (b *liveBuilder) catchup(ch *Channel, p float64) {
	if b.archive <= 0 || !chance(b.r, p) {
		return
	}
	b.archive--
	ch.ArchiveDays = 2 + b.r.IntN(2)
	ch.Name = strings.TrimRight(ch.Name, " ") + " ◉"
}

// video picks what a row really is. Labels claim more than they deliver.
func (b *liveBuilder) video(label string) Video {
	v := Video{Codec: "h264", Audio: "aac", GOP: pick(b.r, []float64{0.6, 1, 1, 2, 2}), BFrames: pick(b.r, []int{0, 0, 2})}
	switch label {
	case "UHD+", "UHD", "4K":
		if chance(b.r, 0.7) {
			v.W, v.H, v.FPS, v.Kbps = 1920, 1080, 30, 4500
		} else {
			v.W, v.H, v.FPS, v.Kbps = 1280, 720, 50, 3500
		}
	case "FHD":
		switch b.r.IntN(3) {
		case 0:
			v.W, v.H, v.FPS, v.Kbps = 1920, 1080, 25, 4200
		case 1:
			v.W, v.H, v.FPS, v.Kbps = 1280, 720, 60, 3800
		default:
			v.W, v.H, v.FPS, v.Kbps = 1280, 720, 30, 3000
		}
	case "SD":
		if chance(b.r, 0.5) {
			v.W, v.H, v.FPS, v.Kbps = 640, 360, 30, 900
		} else {
			v.W, v.H, v.FPS, v.Kbps = 854, 480, 30, 1400
		}
	default: // HD, HEVC and unlabeled
		v.W, v.H, v.FPS, v.Kbps = 1280, 720, pick(b.r, []int{25, 30, 30, 50, 60}), 2800
	}
	return v
}

// qualitySets are the label ladders one channel is listed with.
var qualitySets = [][]string{
	{"HD"}, {"HD"}, {"HD"}, {"FHD"}, {"FHD", "HD"}, {"HD", "SD"}, {"UHD", "HD"},
	{"UHD+", "UHD", "HD"}, {"FHD", "HEVC"}, {"HD", "WEST HD"}, {"EAST HD", "WEST HD"},
}

// linear fills a category with ordinary channels, several rows per channel.
func linear(prefix string, names []string, theme Theme, divider string, catchupP float64) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		if divider != "" && n > 3 {
			b.divider(cat, divider)
			n--
		}
		// Demo shows the most famous ladder first so tests can rely on it.
		ladder := []string{"UHD+", "UHD", "HD"}
		for i := 0; n > 0; i++ {
			name := names[i%len(names)]
			if i >= len(names) {
				name = fmt.Sprintf("%s %d", name, i/len(names)+1)
			}
			br := b.brand(name, theme)
			labels := pick(b.r, qualitySets)
			if i == 0 {
				labels = ladder
			}
			archived := chance(b.r, catchupP)
			for _, label := range labels {
				if n <= 0 {
					break
				}
				upper := strings.ToUpper(name)
				full := fmt.Sprintf("%s - %s %s", prefix, upper, label)
				if strings.HasSuffix(label, "HD") && chance(b.r, 0.01) {
					full += " ᴿᴬᵂ"
				}
				if chance(b.r, 0.006) {
					full += " [BK]"
				}
				ch := b.add(cat, br, full, b.video(label), GuideReal)
				if archived {
					b.catchup(ch, 0.8)
				}
				n--
			}
		}
	}
}

func callSign(r *rand.Rand, state string) string {
	first := "K"
	if strings.Contains("ME MA CT NY NJ PA DE MD VA WV NC SC GA FL AL TN KY OH MI IN VT DC", state) {
		first = "W"
	}
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	out := first
	for range 3 {
		out += string(letters[r.IntN(len(letters))])
	}
	if chance(r, 0.04) {
		out += "-LD"
	}
	return out
}

// locals fills a category with the affiliates of one network, a divider per state.
func locals(network string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(network, ThemeGeneral)
		state := ""
		// Demo keeps the household's market (Portland OR) in every network.
		start := 0
		if b.c.Scale == Full {
			start = b.r.IntN(len(markets))
		}
		for i := 0; n > 0; i++ {
			m := markets[(start+i)%len(markets)]
			city, st := m[:len(m)-3], m[len(m)-2:]
			if st != state && n > 1 {
				state = st
				b.divider(cat, network+" "+stateName(st))
				n--
			}
			num := 2 + b.r.IntN(58)
			label := pick(b.r, []string{"FHD", "HD", "HD"})
			name := fmt.Sprintf("US - %s %d %s %s (%s) %s", network, num, city, st, callSign(b.r, st), label)
			if b.c.Scale == Full && chance(b.r, 0.08) { // some rows omit the state
				name = fmt.Sprintf("US - %s %02d %s (%s) %s", network, num, city, callSign(b.r, st), label)
			}
			guide := GuideDummy
			if b.c.Scale == Demo || chance(b.r, 0.3) {
				guide = GuideReal
			}
			ch := b.add(cat, br, name, b.video(label), guide)
			b.catchup(ch, 0.05)
			n--
		}
	}
}

func stateName(code string) string {
	names := map[string]string{
		"OR": "OREGON", "WA": "WASHINGTON", "ID": "IDAHO", "MT": "MONTANA", "ND": "NORTH DAKOTA",
		"SD": "SOUTH DAKOTA", "NE": "NEBRASKA", "IA": "IOWA", "WI": "WISCONSIN", "MN": "MINNESOTA",
		"IL": "ILLINOIS", "IN": "INDIANA", "OH": "OHIO", "KY": "KENTUCKY", "TN": "TENNESSEE",
		"AR": "ARKANSAS", "LA": "LOUISIANA", "AL": "ALABAMA", "GA": "GEORGIA", "FL": "FLORIDA",
		"SC": "SOUTH CAROLINA", "NC": "NORTH CAROLINA", "VA": "VIRGINIA", "PA": "PENNSYLVANIA",
		"NY": "NEW YORK", "VT": "VERMONT", "ME": "MAINE", "MA": "MASSACHUSETTS", "CT": "CONNECTICUT",
		"NJ": "NEW JERSEY", "DE": "DELAWARE", "MD": "MARYLAND", "WV": "WEST VIRGINIA", "TX": "TEXAS",
		"OK": "OKLAHOMA", "KS": "KANSAS", "MO": "MISSOURI", "CO": "COLORADO", "NM": "NEW MEXICO",
		"AZ": "ARIZONA", "NV": "NEVADA", "UT": "UTAH", "WY": "WYOMING", "AK": "ALASKA",
		"HI": "HAWAII", "CA": "CALIFORNIA",
	}
	return names[code]
}

// showLoops fills a category with 24/7 single-show channels.
func showLoops(format string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		if n > 4 {
			b.divider(cat, "24/7")
			n--
		}
		for i := 0; n > 0; i++ {
			s := b.c.Shows[(i*7+len(b.c.Channels))%len(b.c.Shows)]
			br := b.brand(s.Name, ThemeShow)
			br.Show = s
			name := fmt.Sprintf(format, strings.ToUpper(s.Name))
			if chance(b.r, 0.5) {
				name = strings.TrimSuffix(name, " HD")
				name = strings.TrimSuffix(name, " FHD")
			}
			v := b.video("SD")
			v.W, v.H = 720, 480
			if strings.HasSuffix(name, "FHD") {
				v = b.video("HD")
			}
			b.add(cat, br, name, v, GuideDummy)
			n--
		}
	}
}

// numbered fills a category with "US - SS HOLLYWOOD 33 FHD" style rows.
func numbered(format string, theme Theme) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(cat.Name[strings.LastIndex(cat.Name, "| ")+2:], theme)
		kinds := []string{"", "PREMIER ", "THRILLER ", "FAMILY "}
		for i := 1; n > 0; i++ {
			name := fmt.Sprintf(format, kinds[i%len(kinds)], i)
			b.add(cat, br, name, b.video("FHD"), GuideDummy)
			n--
		}
	}
}

// fixed fills a category from a list of whole names.
func fixed(format string, names []string, theme Theme, label string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		for i := 0; n > 0; i++ {
			name := names[i%len(names)]
			br := b.brand(name, theme)
			full := fmt.Sprintf(format, name)
			if i >= len(names) {
				full = fmt.Sprintf(format, fmt.Sprintf("%s %d", name, i/len(names)+1))
			}
			b.add(cat, br, full, b.video(label), GuideReal)
			n--
		}
	}
}

// uhd is the 4K group. In it live the three odd streams tests look for.
func uhd(b *liveBuilder, cat *Category, n int) {
	names := []string{OddHEVC, OddAC3, OddInterlaced, "SUMMIT SPORTS 1", "SILVERLINE", "MAPLE SPORT WEST", "STARLIGHT PRIMA 2", "NATURE ESCAPE"}
	for i := 0; n > 0; i++ {
		name := names[i%len(names)]
		if i >= len(names) {
			name = fmt.Sprintf("%s %d", name, i/len(names)+1)
		}
		br := b.brand(name, ThemeSport)
		v := b.video("4K")
		switch {
		case i == 0:
			v.W, v.H, v.FPS, v.Kbps, v.Codec, v.BFrames = 854, 480, 30, 1200, "hevc", 0
		case i == 1:
			v.W, v.H, v.FPS, v.Kbps, v.Audio = 1280, 720, 30, 3000, "ac3"
		case i == 2:
			v.W, v.H, v.FPS, v.Kbps, v.Interlaced, v.BFrames = 720, 576, 25, 2500, true, 2
		}
		b.add(cat, br, "VIP - "+name+" 4K", v, GuideReal)
		n--
	}
}

// studio is the best sound and picture there is, for the screens that show it and those that do not.
func studio(b *liveBuilder, cat *Category, n int) {
	rows := []struct {
		name string
		v    Video
	}{
		{StudioDolby, Video{W: 1280, H: 720, FPS: 30, GOP: 1, Kbps: 3000, Codec: "h264", Audio: "ac3", BFrames: 2, Breaks: 12 * time.Second}},
		{StudioAAC, Video{W: 1280, H: 720, FPS: 30, GOP: 1, Kbps: 3000, Codec: "h264", Audio: "aac", BFrames: 2, Breaks: 12 * time.Second}},
		{StudioHDR, Video{W: 1280, H: 720, FPS: 25, GOP: 1, Kbps: 3000, Codec: "hevc", Audio: "ac3", HLG: true}},
		{StudioFields, Video{W: 1920, H: 1080, FPS: 30, GOP: 1, Kbps: 8000, Codec: "h264", Audio: "ac3", BFrames: 2, Interlaced: true, Langs: []string{"eng", "spa", "fra"}, Said: "unnamed"}},
		{StudioOld, Video{W: 720, H: 576, FPS: 25, GOP: 0.5, Kbps: 4000, Codec: "mpeg2", Audio: "mp2", BFrames: 2, Interlaced: true}},
		{StudioCaptions, Video{W: 1280, H: 720, FPS: 30, GOP: 1, Kbps: 3000, Codec: "h264", Audio: "aac", BFrames: 2, Said: "captions"}},
		{StudioBeside, Video{W: 1280, H: 720, FPS: 25, GOP: 1, Kbps: 3000, Codec: "h264", Audio: "aac", BFrames: 2, Langs: []string{"ger"}, Said: "beside"}},
	}
	for _, r := range rows[:min(n, len(rows))] {
		b.add(cat, b.brand(r.name, ThemeGeneral), "VIP - "+r.name, r.v, GuideReal)
	}
}

// Rows of the studio: Dolby sound and AAC that go from 5.1 to stereo and back, and HDR.
const (
	StudioDolby = "HARVEST STAGE"
	StudioAAC   = "TIDEWATER HALL"
	StudioHDR   = "AURORA ULTRA"
	// What a TV takes as it comes and a browser does not: 1080i in several languages, and MPEG-2 with MP2.
	StudioFields = "LANTERN SQUARE"
	StudioOld    = "COPPER GATE"
	// What is said in them can be read along: as captions inside the picture, and as pictures and teletext beside it.
	StudioCaptions = "BEACON ONE"
	StudioBeside   = "NORTH PIER"
)

// Names of the rows whose real format differs from the usual H.264 with AAC.
const (
	OddHEVC       = "ORBIT ARTS"
	OddAC3        = "SILVERLINE MAX"
	OddInterlaced = "HARBOR RACING"
)

// liveSections lists every live category in provider order.
func liveSections() []section {
	return []section{
		{"USA | NEWS", 89, 28, linear("US", newsBrands, ThemeNews, "US - NEWS", 0.35)},
		{"USA | HARBOR NETWORK", 61, 2, harborNews},
		{"USA | ENTERTAINMENT", 249, 30, linear("US", entertainmentBrands, ThemeGeneral, "US - ENTERTAINMENT", 0.06)},
		{"USA | RELIGIOUS", 12, 3, linear("US", religiousBrands, ThemeGeneral, "RELIGIOUS", 0)},
		{"USA | DOCUMENTARY", 51, 12, linear("US", docBrands, ThemeDocs, "US - DOCUMENTARY", 0.1)},
		{"USA | KIDS ", 29, 12, linear("US", kidsBrands, ThemeKids, "US - KIDS", 0)},
		{"USA | PREMIUM", 183, 14, linear("US", premiumBrands, ThemeFilm, "US - PREMIUM", 0.2)},
		{"USA | SILVERSCREEN MOVIES", 203, 3, numbered("US - SS HOLLYWOOD %s%d FHD", ThemeFilm)},
		{"USA | SILVERSCREEN SHOWS", 321, 5, showLoops("US - %s FHD")},
		{"USA | 24/7", 508, 14, showLoops("US - %s HD")},
		{"USA | NVC", 245, 5, locals("NVC")},
		{"USA | CRX", 239, 5, locals("CRX")},
		{"USA | SVN", 257, 5, locals("SVN")},
		{"USA | PLX", 232, 5, locals("PLX")},
		{"USA | SPORTS", 134, 12, linear("US", sportsBrands, ThemeSport, "US - SPORTS", 0.08)},
		{"USA | ARENA PLUS", 602, 22, arenaPlus("US", "ARENA+", "%03d")},
		{"USA | MEGA PPV", 101, 3, emptySlots("US", "MEGA PPV", "NO EVENT STREAMING")},
		{"USA | NOVAPASS PPV", 21, 2, emptySlots("US", "NOVAPASS ", "")},
		{"USA | APEX GP PPV", 51, 2, emptySlots("US", "APEX GP", "")},
		{"USA | KITE & MINE", 78, 3, kite},
		{"USA | OPENAIR", 98, 3, openAir},
		{"USA | DASH PPV", 51, 3, ppvGames("US", "DASH", "%03d")},
		{"USA | VISTA PPV", 101, 3, ppvGames("US", "VISTA", "%02d")},
		{"USA | BOLT TV", 51, 2, emptySlots("US", "BOLT", "NO EVENT")},
		{"USA | DEPORTES", 82, 6, fixed("LAT - %s HD", upperAll(latBrands), ThemeSport, "HD")},
		{"USA | SUMMIT+", 101, 4, undatedMatches("US", "SUMMIT")},
		{"USA | LIVE EVENT", 33, 2, emptySlots("US", "LIVE EVENT", "")},
		{"USA | CONTINENTAL PPV", 37, 2, emptySlots("US", "CONTINENTAL", "")},
		{"USA | PPV", 34, 3, plainPPV},
		{"USA | IRONCAGE & MMA", 31, 5, ironcage},
		{"USA | COLLEGE FB", 86, 3, emptySlots("US", "COLLEGE FB", "")},
		{"USA | COLLEGE HOOPS", 173, 8, leagueGames("US", "COLLEGE HOOPS", "college")},
		{"USA | HBA", 84, 8, leagueGames("US", "HBA GAME", "hba")},
		{"USA | HBA IN ARENA", 52, 4, inArena("US", "HBA GAME", "hba")},
		{"USA | WHBA", 11, 1, emptySlots("US", "WHBA GAME", "")},
		{"USA | CAMPUS+", 101, 4, tournament("US", "CAMPUS+ %d HD")},
		{"USA | NHX", 75, 8, gamesAndTeams("US", "NHX", "nhx")},
		{"USA | SLX", 35, 2, emptySlots("US", "SLX SOCCER", "")},
		{"USA | GFX", 72, 8, gamesAndTeams("US", "GFX", "gfa")},
		{"USA | MBX", 55, 6, gamesAndTeams("US", "MBX", "mbx")},
		{"USA | FHL", 33, 2, teamFeeds("US", "FHL", "fhl", "FHD")},
		{"USA | TENNIS", 56, 3, emptySlots("US", "TENNIS", "")},
		{"USA | MBX MINOR", 71, 0, emptySlots("US", "MBX MINOR", "")},
		{"USA | PLUME", 101, 3, performanceView},
		{"USA | RIVAL SPORTS TV", 806, 8, tournament("US", "RIVAL %03d")},
		{"USA | TRIUMPH +", 101, 3, emptySlots("US", "TRIUMPH+", "NO EVENT")},
		{"USA | TELEVISTA", 56, 2, fixed("LAT - TELEVISTA %s HD", []string{"YUMA", "SPRINGFIELD", "TUCSON", "FRESNO", "RENO", "INTERNACIONAL"}, ThemeGeneral, "HD")},
		{"USA | SOLARIS", 13, 1, fixed("US - SOLARIS %s HD", []string{"MIAMI", "CHICAGO", "ATLANTA"}, ThemeGeneral, "HD")},
		{"USA | UNO MAS", 7, 1, fixed("US - UNO MAS %s HD", []string{"(WQXA) MELBOURNE", "(KZQR) IRVING"}, ThemeGeneral, "HD")},
		{"VIP | MARQUEE EVENTS", 36, 4, vipNoEvent},
		{"VIP | CONTINENTAL CUP", 69, 2, noMatch("CONTINENTAL CUP")},
		{"VIP | SHIELD LEAGUE", 76, 2, noMatch("SHIELD LEAGUE")},
		{"VIP | LIGUE AZUR", 23, 1, noMatch("LIGUE AZUR")},
		{"VIP | ALBION PREMIER", 44, 2, noMatch("ALBION PREMIER")},
		{"VIP | LIGA DEL SOL", 56, 1, noMatch("LIGA DEL SOL")},
		{"VIP | SERIE AURORA", 33, 1, noMatch("SERIE AURORA")},
		{"VIP | BUNDESPOKAL", 40, 1, noMatch("BUNDESPOKAL")},
		{"VIP | LIGA NORTE", 10, 0, noMatch("LIGA NORTE")},
		{"VIP | APEX FORMULA", 44, 3, fixed("GP - %s", []string{"APEX TV - RACE FEED FHD", "APEX TV - UHD FEED FHD", "SUMMIT APEX HEVC", "APEX PIT LANE FHD"}, ThemeSport, "FHD")},
		{"VIP | EUROHOOPS", 28, 1, fixed("VIP - EUROHOOPS TV %s FHD", []string{"03", "15", "04", "06", "22", "09"}, ThemeSport, "FHD")},
		{"VIP | WORLD CRICKET", 23, 2, fixed("VIP - %s FHD", upperAll(worldBrands), ThemeSport, "FHD")},
		{"VIP | CHRISTMAS", 21, 4, fixed("%s HD", christmasBrands, ThemeGeneral, "HD")},
		{"VIP | 2 STAR RELAX", 70, 3, fixed("2 STAR - %s 4K", relaxBrands, ThemeDocs, "4K")},
		{"VIP | MUSIC CONCERTS", 62, 4, fixed("VIP - %s", musicConcertBrands, ThemeMusic, "HD")},
		{"VIP | 4K ULTRA HD", 87, 8, uhd},
		{"CA | QUÉBEC", 155, 4, fixed("CAFR - %s HD", upperAll(cafrBrands), ThemeGeneral, "HD")},
		{"CA | GENERAL", 90, 4, linear("CA", caBrands, ThemeGeneral, "", 0.1)},
		{"CA | NEWS", 51, 3, linear("CA", newsBrands[2:], ThemeNews, "CA - NEWS", 0.2)},
		{"CA | DOCUMENTARY", 19, 2, linear("CA", docBrands[3:], ThemeDocs, "CA - DOCUMENTARY", 0)},
		{"CA | ENTERTAINMENT", 29, 2, linear("CA", entertainmentBrands[9:], ThemeGeneral, "CA - ENTERTAINEMENT", 0)},
		{"CA | KIDS", 18, 2, linear("CA", kidsBrands[2:], ThemeKids, "", 0)},
		{"CA | MOVIES", 35, 2, linear("CA", premiumBrands[3:], ThemeFilm, "", 0.1)},
		{"CA | MUSIC", 19, 2, linear("CA", musicBrands, ThemeMusic, "", 0)},
		{"CA | SPORTS", 48, 3, linear("CA", sportsBrands[2:], ThemeSport, "CA - SPORTSNET", 0.2)},
		{"CA | MAPLE+", 101, 4, arenaPlus("CA", "MAPLE+", "%02d")},
		{"CA | MAPLE SPORTS PPV", 51, 3, winterSports("CA", "MAPLE PPV")},
		{"CA | NHX PPV", 17, 4, leagueGames("CA", "NHX GAME", "nhx")},
		{"CA | DASH PPV", 101, 3, ppvGames("CA", "DASH", "%02d")},
		{"CA | VISTA PPV", 101, 2, emptySlots("CA", "VISTA", "")},
		{"CA | NORTHERN+", 101, 2, emptySlots("CA", "NORTHERN+", "NO EVENT")},
		{"CA | REGIONAL CHANNELS", 76, 4, regionals},
		{"EU | UK | GENERAL", 110, 8, linear("UK", ukBrands, ThemeGeneral, "UK - GENERAL", 0.12)},
		{"EU | UK | DOCUMENTARY", 41, 3, linear("UK", docBrands[5:], ThemeDocs, "UK - DOCUMENTARY", 0.1)},
		{"EU | UK | ENTERTAINMENT", 57, 3, linear("UK", ukBrands[6:], ThemeGeneral, "UK - ENTERTAINMENT", 0.1)},
		{"EU | UK | MOVIES", 134, 3, linear("UK", premiumBrands[1:], ThemeFilm, "UK - SUMMIT ARTS", 0)},
		{"EU | UK | 24/7", 67, 3, showLoops("UK - AMBER TV 24/7 | %s HD")},
		{"EU | UK | KIDS", 26, 2, linear("UK", kidsBrands[4:], ThemeKids, "", 0)},
		{"EU | UK | MUSIC", 17, 2, linear("UK", musicBrands[3:], ThemeMusic, "UK - MUSIC", 0)},
		{"EU | UK | ALBION STREAM PPV", 20, 1, emptySlots("UK", "ALBION STREAM", "")},
		{"EU | UK | VISTA UK", 21, 2, undatedMatches("UK", "VISTA UK EVENT")},
		{"EU | UK | DIRTTRACK", 10, 1, emptySlots("UK", "DIRTTRACK NOW", "")},
		{"EU | UK | LIVE FOOTBALL ", 33, 2, emptySlots("UK", "LIVE FOOTBALL", "")},
		{"EU | UK | ADL ONE", 25, 2, teamFeeds("ADL1", "", "adl", "FHD")},
		{"EU | UK | ADL TWO", 25, 1, teamFeeds("ADL2", "", "adl2", "FHD")},
		{"EU | UK | SPORTS", 133, 5, linear("UK", sportsBrands[1:], ThemeSport, "UK - SPORTS", 0.1)},
		{"EU | UK | SUMMIT SPORTS+", 43, 2, emptySlots("UK", "SUMMIT SPORTS+", "")},
		{"EU | UK | THUNDER SPORTS", 36, 3, emptySlots("UK", "THUNDER SPORTS | EVENT", "")},
		{"EU | UK | NOVAPASS PPV", 21, 1, emptySlots("UK", "NOVAPASS ", "")},
		{"EU | UK | APEX GP PPV", 51, 1, emptySlots("UK", "APEX GP", "")},
		{"EU | UK | ALBION PREMIER", 23, 3, teamFeeds("APL", "", "apl", "FHD")},
		{"EU | UK | ADL CHAMPIONSHIP", 25, 1, teamFeeds("ADL-CHAMP", "", "adlc", "FHD")},
		{"EU | UK | ADL NATIONAL", 32, 1, emptySlots("UK", "ADL NATIONAL", "")},
		{"EU | UK | WORLD DARTS", 51, 3, darts},
		{"EU | UK | RUGBY", 17, 1, emptySlots("UK", "RUGBY", "")},
		{"EU | UK | CLOVER", 31, 1, emptySlots("UK", "CLOVER EVENT", "")},
		{"EU | UK | LIVE EVENTS", 35, 1, emptySlots("UK", "LIVE EVENT", "")},
		{"EU | UK | CONTINENTAL PPV", 37, 1, emptySlots("UK", "CONTINENTAL", "")},
		{"EU | UK | DASH", 15, 1, emptySlots("UK", "DASH EVENT", "")},
		{"EU | UK | PPV", 35, 2, plainPPV},
		{"EU | UK | HARBOR PPV", 16, 0, emptySlots("UK", "HARBOR PPV", "")},
		{"EU | UK | VIAWAVE", 3, 1, fixed("UK - VIAWAVE %s HD", []string{"1", "2"}, ThemeSport, "HD")},
		{"EU | UK | SCOTTISH LEAGUE", 12, 1, emptySlots("UK", "SCOTTISH LEAGUE", "")},
		{"EU | UK | SCOTTISH FOOTBALL", 34, 0, emptySlots("UK", "HIGHLAND GAMES", "")},
		{"EU | IRELAND", 63, 4, ireland},
		{"VIP | STUDIO", 0, 7, studio}, // last, so that no other row gets another number
	}
}

func (c *Catalog) buildLive() error {
	b := &liveBuilder{c: c, r: c.rng("live"), games: map[string][]*SlotEvent{}}
	b.archive = 24
	if c.Scale == Full {
		b.archive = 349
	}
	sections := liveSections()
	if c.late {
		sections = append(sections, section{"XXX | AFTER DARK", 40, 4, late}, section{"FOR ADULTS | LATE LOUNGE", 12, 3, late})
	}
	for i, s := range sections {
		n := s.demo
		if c.Scale == Full {
			n = s.full
		}
		if n == 0 {
			continue
		}
		cat := &Category{ID: 295 + i, Name: s.name}
		c.LiveCategories = append(c.LiveCategories, cat)
		before := len(c.Channels)
		s.fill(b, cat, n)
		if got := len(c.Channels) - before; got != n {
			return fmt.Errorf("live section %q made %d rows, want %d", s.name, got, n)
		}
	}
	c.capGuides()
	return nil
}

// capGuides keeps the full guide near 140,000 programs: a real provider
// matches guide data to a fraction of its rows and leaves thousands with none.
func (c *Catalog) capGuides() {
	if c.Scale != Full {
		return
	}
	left := map[GuideKind]int{GuideReal: 1200, GuideDummy: 1800}
	for _, ch := range c.Channels {
		if ch.Guide == GuideNone {
			continue
		}
		if left[ch.Guide] > 0 {
			left[ch.Guide]--
		} else {
			ch.Guide = GuideNone
		}
	}
}

func upperAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToUpper(s)
	}
	return out
}

func harborNews(b *liveBuilder, cat *Category, n int) {
	br := b.brand("Harbor News", ThemeNews)
	cities := []string{"AUSTIN", "KANSAS CITY", "EL PASO TEXAS", "HUDSON VALLEY", "PORTLAND", "TRI-CITIES"}
	for i := 0; n > 0; i++ {
		name := fmt.Sprintf("US - HARBOR NEWS 1 %s HD", cities[i%len(cities)])
		if i >= len(cities) {
			name = fmt.Sprintf("US - HARBOR NEWS %d %s HD", i/len(cities)+1, cities[i%len(cities)])
		}
		b.add(cat, br, name, b.video("HD"), GuideReal)
		n--
	}
}

func kite(b *liveBuilder, cat *Category, n int) {
	br := b.brand("KITE", ThemeGeneral)
	for i := 0; n > 0; i++ {
		m := markets[(i*5)%len(markets)]
		b.add(cat, br, fmt.Sprintf("US - %s %d %s (%s) HD", pick(b.r, []string{"KITE", "MINE"}), 2+b.r.IntN(58), m[:len(m)-3], callSign(b.r, m[len(m)-2:])), b.video("HD"), GuideDummy)
		n--
	}
}

func openAir(b *liveBuilder, cat *Category, n int) {
	br := b.brand("Openair", ThemeDocs)
	for i := 0; n > 0; i++ {
		m := markets[(i*3)%len(markets)]
		city, st := m[:len(m)-3], m[len(m)-2:]
		name := fmt.Sprintf("US - OPENAIR (%s) %s HD", callSign(b.r, st), city)
		if i%2 == 1 {
			name = fmt.Sprintf("US - OPENAIR %s (%s) HD", city, callSign(b.r, st))
		}
		b.add(cat, br, name, b.video("HD"), GuideDummy)
		n--
	}
}

func regionals(b *liveBuilder, cat *Category, n int) {
	cities := []string{"EDMONTON", "VANCOUVER", "WINDSOR", "OTTAWA", "HALIFAX", "REGINA", "KELOWNA", "SUDBURY"}
	br := b.brand("Lumberline", ThemeGeneral)
	for i := 0; n > 0; i++ {
		name := fmt.Sprintf("CA - %s %s HD", pick(b.r, []string{"LUMBERLINE", "MAPLE 2", "PRAIRIE VISION"}), cities[i%len(cities)])
		if i%7 == 3 {
			name = fmt.Sprintf("CA -  MAPLE ONE %s | HD", cities[i%len(cities)])
		}
		ch := b.add(cat, br, name, b.video("HD"), GuideDummy)
		b.catchup(ch, 0.2)
		n--
	}
}

// late has channels for adults, marked as such as most providers do.
func late(b *liveBuilder, cat *Category, n int) {
	for i := range n {
		name := lateBrands[i%len(lateBrands)]
		if i >= len(lateBrands) {
			name = fmt.Sprintf("%s %d", name, i/len(lateBrands)+1)
		}
		ch := b.add(cat, b.brand(name, ThemeFilm), "XXX - "+strings.ToUpper(name)+" HD", b.video("HD"), GuideReal)
		ch.Adult = true
	}
}

func ireland(b *liveBuilder, cat *Category, n int) {
	i := 0
	for _, name := range []string{"IE - RIVERSIDE ONE", "IE - RIVERSIDE TWO", "IE - CLOVER TV"} {
		if n == 0 {
			return
		}
		b.add(cat, b.brand(name[5:], ThemeGeneral), name, b.video("HD"), GuideReal)
		n--
	}
	br := b.brand("Pitchside", ThemeSport)
	for ; n > 0; i++ {
		b.add(cat, br, fmt.Sprintf("IE - PITCHSIDE %d : ", i+1), b.video("HD"), GuideDummy)
		n--
	}
}
