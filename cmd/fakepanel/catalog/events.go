package catalog

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
	_ "time/tzdata" // slot names give New York and London times on any host
)

// Slot is an event slot: its row name is rewritten with whatever it carries.
type Slot struct {
	Prefix string // "US - ARENA+ 034 :"
	Empty  string // what the name says with no event: "NO EVENT", ""
	Event  *SlotEvent
}

// Name is the row name the slot has with its current event.
func (s *Slot) Name() string {
	if s.Event == nil {
		return s.Prefix + " " + s.Empty
	}
	return s.Prefix + " " + s.Event.Text()
}

// eventStyle is one of the ways providers write an event into a name.
type eventStyle uint8

const (
	styleSport  eventStyle = iota // "BASKETBALL – A @ B DEC 22 – 1:02 PM ET / 6:02 PM UK"
	styleMatch                    // "A @ B DEC 22 – ..."
	styleArena                    // "A @ B (B IN-ARENA) DEC 21 – ..."
	styleLeague                   // "LEAGUE – A VS. B DEC 26 – ..."
	styleVS                       // "A VS B – 3:00 PM ET / 8:00 PM UK"
	stylePerf                     // "PERFORMANCE VIEW A VS B DEC 28 – ..."
	styleMat                      // "Wrestling - Title (Mat 2) - 12/12 10:01 ET - 12/12 15:01 UK"
	styleTitle                    // "Title – DEC 22 – ..."
)

// SlotEvent is a game or show in a slot.
type SlotEvent struct {
	Style  eventStyle
	Sport  string // "BASKETBALL"
	League string
	Away   string
	Home   string
	Label  string // title for styleMat and styleTitle
	Mat    int
	Start  time.Time
}

var (
	newYork = mustZone("America/New_York")
	london  = mustZone("Europe/London")
)

func mustZone(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic("catalog: time/tzdata is embedded, so this cannot fail: " + err.Error())
	}
	return l
}

func monthDay(t time.Time) string { return strings.ToUpper(t.Format("Jan 2")) }

// etUK writes a start the way slot names do: the UK date only when it differs.
func etUK(start time.Time) string {
	et, uk := start.In(newYork), start.In(london)
	out := monthDay(et) + " – " + et.Format("3:04 PM") + " ET / "
	if monthDay(uk) != monthDay(et) {
		out += monthDay(uk) + " – "
	}
	return out + uk.Format("3:04 PM") + " UK"
}

// Text is the event as a slot name writes it.
func (e *SlotEvent) Text() string {
	switch e.Style {
	case styleSport:
		return fmt.Sprintf("%s – %s @ %s %s", e.Sport, e.Away, e.Home, etUK(e.Start))
	case styleMatch:
		return fmt.Sprintf("%s @ %s %s", e.Away, e.Home, etUK(e.Start))
	case styleArena:
		return fmt.Sprintf("%s @ %s (%s IN-ARENA) %s", e.Away, e.Home, e.Home, etUK(e.Start))
	case styleLeague:
		return fmt.Sprintf("%s – %s VS. %s %s", e.League, e.Away, e.Home, etUK(e.Start))
	case styleVS:
		et, uk := e.Start.In(newYork), e.Start.In(london)
		return fmt.Sprintf("%s VS %s – %s ET / %s UK", e.Away, e.Home, et.Format("3:04 PM"), uk.Format("3:04 PM"))
	case stylePerf:
		return fmt.Sprintf("PERFORMANCE VIEW %s VS %s %s", abbrev(e.Away), abbrev(e.Home), etUK(e.Start))
	case styleMat:
		et, uk := e.Start.In(newYork), e.Start.In(london)
		return fmt.Sprintf("Wrestling - %s (Mat %d) - %s ET - %s UK", e.Label, e.Mat, et.Format("1/2 15:04"), uk.Format("1/2 15:04"))
	default:
		return fmt.Sprintf("%s – %s", e.Label, etUK(e.Start))
	}
}

func abbrev(team string) string {
	r := []rune(strings.ReplaceAll(team, " ", ""))
	if len(r) > 3 {
		r = r[:3]
	}
	return string(r)
}

var leagueSport = map[string]string{
	"hba": "BASKETBALL", "college": "BASKETBALL", "nhx": "HOCKEY", "gfa": "FOOTBALL",
	"mbx": "BASEBALL", "fhl": "HOCKEY", "slx": "SOCCER", "adl": "SOCCER", "adl2": "SOCCER",
	"apl": "SOCCER", "adlc": "SOCCER",
}

// leagueSeed keeps every league's teams distinct.
var leagueSeed = map[string]int{"hba": 0, "nhx": 7, "gfa": 13, "mbx": 19, "fhl": 25, "college": 31, "adl": 5, "adl2": 11, "apl": 17, "adlc": 23, "slx": 29}

// Teams lists a league's teams. They are stable for every seed.
func Teams(league string) []string {
	n := leagueSeed[league]
	out := make([]string, 0, 24)
	for i := range 24 {
		city := places[(i*5+n)%len(places)]
		if league == "college" {
			out = append(out, strings.ToUpper(city))
			continue
		}
		out = append(out, strings.ToUpper(city+" "+mascots[(i+n)%len(mascots)]))
	}
	return out
}

// startFor spreads events: some on now, some today, some this week, a few
// stale leftovers.
func startFor(r *rand.Rand, now time.Time, k int) time.Time {
	round := now.Truncate(5 * time.Minute)
	minutes := func(lo, hi int) time.Duration { return time.Duration(lo+r.IntN(hi-lo)) * time.Minute }
	switch k % 8 {
	case 0, 1:
		return round.Add(-minutes(5, 90)).Truncate(5 * time.Minute)
	case 2, 3, 4:
		return round.Add(minutes(20, 9*60)).Truncate(15 * time.Minute)
	case 5, 6:
		return round.Add(minutes(24*60, 6*24*60)).Truncate(15 * time.Minute)
	}
	return round.Add(-minutes(20*60, 30*60)).Truncate(15 * time.Minute)
}

// games is a league's shared fixture list: the same game appears on the
// league's slots, the in-arena feeds and the all-sport services.
func (b *liveBuilder) schedule(league string) []*SlotEvent {
	if g := b.games[league]; g != nil {
		return g
	}
	teams := Teams(league)
	r := b.c.rng("games/" + league)
	perm := r.Perm(len(teams))
	var out []*SlotEvent
	for round := range 3 {
		for i := 0; i+1 < len(teams); i += 2 {
			a, h := perm[i], perm[(i+1+round*2)%len(teams)]
			if a == h {
				h = perm[(i+1)%len(teams)]
			}
			out = append(out, &SlotEvent{
				Style: styleMatch, Sport: leagueSport[league], League: strings.ToUpper(league),
				Away: teams[a], Home: teams[h], Start: startFor(r, b.c.Now, len(out)),
			})
		}
	}
	b.games[league] = out
	return out
}

func (b *liveBuilder) slot(cat *Category, br *Brand, s *Slot) *Channel {
	ch := b.add(cat, br, "", b.video("HD"), GuideDummy)
	ch.Slot = s
	ch.Name = s.Name()
	return ch
}

// eventShare is the part of a service's slots carrying something.
func (b *liveBuilder) eventShare(full float64) float64 {
	if b.c.Scale == Demo {
		return max(full, 0.7)
	}
	return full
}

func arenaPlus(country, service, numFmt string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(service, ThemeEvent)
		pool := append(append(append([]*SlotEvent{}, b.schedule("college")...), b.schedule("nhx")[:10]...), b.schedule("hba")[:6]...)
		r := b.c.rng("arena/" + country)
		others := []string{"SOCCER", "VOLLEYBALL", "TENNIS", "LACROSSE"}
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - %s "+numFmt+" :", country, service, i), Empty: "NO EVENT SCHEDULED"}
			if country == "CA" {
				s.Empty = "NO EVENT"
			}
			if chance(b.r, b.eventShare(0.55)) {
				k := (i*7 + r.IntN(3)) % len(pool)
				if i <= 4 {
					k = i - 1
				}
				e := *pool[k]
				e.Style = styleSport
				if country == "CA" {
					e.Style = styleMatch
				}
				if chance(r, 0.2) {
					e.Sport = pick(r, others)
					if e.Sport == "SOCCER" {
						e.Away, e.Home = pick(r, Teams("slx")), pick(r, Teams("apl"))
					}
					e.Start = startFor(r, b.c.Now, i)
				}
				s.Event = &e
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

func emptySlots(country, label, empty string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(strings.TrimSpace(label), ThemeEvent)
		if n > 6 && chance(b.r, 0.5) {
			b.divider(cat, strings.TrimSpace(label))
			n--
		}
		for i := 1; n > 0; i++ {
			prefix := fmt.Sprintf("%s - %s %02d :", country, label, i)
			if strings.HasSuffix(label, " ") { // the doubled space some services have
				prefix = fmt.Sprintf("%s - %s %02d :", country, label, i)
			}
			b.slot(cat, br, &Slot{Prefix: prefix, Empty: empty})
			n--
		}
	}
}

func ppvGames(country, service, numFmt string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(service, ThemeEvent)
		r := b.c.rng("ppv/" + country + service)
		leagues := []string{"nhx", "slx", "hba", "apl"}
		names := map[string]string{"nhx": "NORTHERN HOCKEY", "slx": "NATIONAL SERIES", "hba": "BASKETBALL MASTERS", "apl": "COASTAL SUPER SERIES"}
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - %s "+numFmt+" :", country, service, i)}
			if chance(b.r, b.eventShare(0.4)) {
				lg := leagues[(i+r.IntN(2))%len(leagues)]
				games := b.schedule(lg)
				e := *games[(i*3)%len(games)]
				e.Style, e.League = styleLeague, names[lg]
				if service == "VISTA" {
					e.Style = styleMatch
				}
				s.Event = &e
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

func undatedMatches(country, service string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(service, ThemeEvent)
		r := b.c.rng("undated/" + country + service)
		if n > 3 {
			b.divider(cat, service)
			n--
		}
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - %s %02d :", country, service, i), Empty: "NO EVENT"}
			if chance(b.r, b.eventShare(0.5)) {
				teams := Teams("apl")
				a := r.IntN(len(teams))
				s.Event = &SlotEvent{Style: styleVS, Sport: "SOCCER", Away: teams[a], Home: teams[(a+1+r.IntN(len(teams)-1))%len(teams)], Start: startFor(r, b.c.Now, i%5)}
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

func leagueGames(country, label, league string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(label, ThemeEvent)
		games := b.schedule(league)
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - %s %02d :", country, label, i)}
			if i <= len(games) && chance(b.r, b.eventShare(0.6)) {
				e := *games[i-1]
				s.Event = &e
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

func inArena(country, label, league string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(label+" ARENA", ThemeEvent)
		games := b.schedule(league)
		if n > 3 {
			b.divider(cat, "HBA ARENA")
			n--
		}
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - %s %02d :", country, label, 40+i)}
			if i <= len(games) {
				e := *games[i-1]
				e.Style = styleArena
				s.Event = &e
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

func tournament(country, format string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(strings.TrimSpace(strings.Split(format, " %")[0]), ThemeEvent)
		r := b.c.rng("tournament/" + format)
		events := []string{"Harbor City Winter Duals", "Queen of the Coast", "Marlow Invitational", "Tom Calder Duals", "Lantern Salute"}
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - "+format+" :", country, i), Empty: "NO EVENT"}
			if chance(b.r, b.eventShare(0.12)) {
				k := r.IntN(len(events))
				s.Event = &SlotEvent{
					Style: styleMat, Sport: "WRESTLING", Label: events[k], Mat: 1 + i%6,
					Start: startFor(r, b.c.Now, (k*3)%8),
				}
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

// teamFeeds are per-team rows, live only on game days.
func teamFeeds(country, label, league, quality string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		teams := Teams(league)
		br := b.brand(strings.ToUpper(league), ThemeSport)
		for i := 0; n > 0; i++ {
			name := fmt.Sprintf("%s - %s %s", country, teams[i%len(teams)], quality)
			if label != "" {
				name = fmt.Sprintf("%s - %s TEAMS - %s %s", country, label, teams[i%len(teams)], quality)
			}
			b.add(cat, br, name, b.video(quality), GuideDummy)
			n--
		}
	}
}

// gamesAndTeams mixes a league's numbered game slots with team feeds.
func gamesAndTeams(country, label, league string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		slots := n * 6 / 10
		leagueGames(country, label+" GAME", league)(b, cat, slots)
		br := b.brand(label+" TEAMS", ThemeSport)
		teams := Teams(league)
		for i := range n - slots {
			team := teams[i%len(teams)]
			name := fmt.Sprintf("%s - %s TEAMS - %s", country, label, team)
			if league == "mbx" {
				name = fmt.Sprintf("%s - %s TEAMS : %s", country, label, team)
			}
			b.add(cat, br, name, b.video("HD"), GuideDummy)
		}
	}
}

func performanceView(b *liveBuilder, cat *Category, n int) {
	br := b.brand("PLUME", ThemeEvent)
	games := b.schedule("hba")
	for i := 1; n > 0; i++ {
		s := &Slot{Prefix: fmt.Sprintf("US - PLUME %02d :", i)}
		if chance(b.r, b.eventShare(0.4)) {
			e := *games[(i*5)%len(games)]
			e.Style = stylePerf
			s.Event = &e
		}
		b.slot(cat, br, s)
		n--
	}
}

func ironcage(b *liveBuilder, cat *Category, n int) {
	br := b.brand("IRONCAGE", ThemeEvent)
	r := b.c.rng("ironcage")
	parts := []string{"EARLY PRELIMS", "MAIN CARD", "WEIGH-IN", "POST_FIGHT PRESS CONFERENCE"}
	for i := 1; n > 0; i++ {
		s := &Slot{Prefix: fmt.Sprintf("US - IRONCAGE %02d :", i), Empty: "NO EVENT"}
		if chance(b.r, b.eventShare(0.4)) {
			num := 336 + i%2
			s.Event = &SlotEvent{
				Style: styleTitle, Sport: "MMA", Label: fmt.Sprintf("IRONCAGE %d: %s", num, parts[i%len(parts)]),
				Start: startFor(r, b.c.Now, i),
			}
		}
		b.slot(cat, br, s)
		n--
	}
}

func darts(b *liveBuilder, cat *Category, n int) {
	br := b.brand("WORLD DARTS", ThemeEvent)
	r := b.c.rng("darts")
	for i := 1; n > 0; i++ {
		s := &Slot{Prefix: fmt.Sprintf("UK - WORLD DARTS %02d :", i), Empty: "NO EVENT"}
		if chance(b.r, b.eventShare(0.3)) {
			day := 12 + r.IntN(6)
			s.Event = &SlotEvent{
				Style: styleTitle, Sport: "DARTS",
				Label: fmt.Sprintf("%d/%02d WORLD CHAMPIONSHIPS | DAY %d – EVENING SESSION", b.c.Now.Year(), (b.c.Now.Year()+1)%100, day),
				Start: startFor(r, b.c.Now, i),
			}
		}
		b.slot(cat, br, s)
		n--
	}
}

func winterSports(country, service string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(service, ThemeEvent)
		r := b.c.rng("winter")
		if n > 2 {
			b.divider(cat, service)
			n--
		}
		for i := 1; n > 0; i++ {
			s := &Slot{Prefix: fmt.Sprintf("%s - %s %02d :", country, service, i), Empty: "NO EVENT"}
			if chance(b.r, b.eventShare(0.2)) {
				s.Event = &SlotEvent{
					Style: styleTitle, Sport: "ALPINE SKIING",
					Label: fmt.Sprintf("ALPINE SKIING WORLD SERIES: WOMENS SLALOM RUN %d – %s", 1+i%2, strings.ToUpper(pick(r, places))),
					Start: startFor(r, b.c.Now, i),
				}
			}
			b.slot(cat, br, s)
			n--
		}
	}
}

func vipNoEvent(b *liveBuilder, cat *Category, n int) {
	br := b.brand("Marquee Events", ThemeEvent)
	for i := range n {
		b.slot(cat, br, &Slot{Prefix: []string{"VIP -", "VIP -", "EN -", "AR -"}[i%4], Empty: "NO EVENT"})
	}
}

func noMatch(label string) func(*liveBuilder, *Category, int) {
	return func(b *liveBuilder, cat *Category, n int) {
		br := b.brand(label, ThemeSport)
		langs := []string{"EN", "FR", "AR", "ES", "SP", "DE", "IT", "ALB"}
		if n > 3 {
			b.divider(cat, "ARABIC")
			n--
		}
		for i := range n {
			b.slot(cat, br, &Slot{Prefix: langs[i%len(langs)] + " -", Empty: "NO MATCH"})
		}
	}
}

func plainPPV(b *liveBuilder, cat *Category, n int) {
	br := b.brand("PPV", ThemeEvent)
	if n > 1 {
		b.divider(cat, "PPV")
		n--
	}
	for i := 1; n > 0; i++ {
		b.add(cat, br, fmt.Sprintf("US - PPV %d ", i), b.video("HD"), GuideDummy)
		n--
	}
}

// NextEvent invents a game that starts now for a slot channel, as a provider
// does when it rewrites the slot. It returns "" for a row that is not a slot.
func (c *Catalog) NextEvent(ch *Channel, at time.Time, n int) string {
	if ch.Slot == nil {
		return ""
	}
	r := c.Seeded("rename", ch.ID, n)
	teams := Teams("nhx")
	a := r.IntN(len(teams))
	e := &SlotEvent{
		Style: styleMatch, Sport: "HOCKEY", Away: teams[a], Home: teams[(a+1+r.IntN(len(teams)-1))%len(teams)],
		Start: at.Truncate(5 * time.Minute),
	}
	if ch.Slot.Event != nil {
		e.Style = ch.Slot.Event.Style
		e.Sport, e.League, e.Label, e.Mat = ch.Slot.Event.Sport, ch.Slot.Event.League, ch.Slot.Event.Label, ch.Slot.Event.Mat
	}
	return ch.Slot.Prefix + " " + e.Text()
}
