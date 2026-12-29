package browse

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// This file is the one place cards are made. A poster, a channel tile or a game
// looks the same wherever it is shown because it comes from here.

// card is how a key looks to this person; false when nothing goes by it or they
// may not see it. Places are filled in by places, for a whole page at once.
func (v *view) card(ctx context.Context, key string) (api.Card, bool) {
	key = v.s.Resolve(v.b.st.Resolve(key))
	if strings.HasPrefix(key, "r:") {
		for _, r := range v.b.house.Recordings(v.who) {
			if r.Card.Key == key {
				return v.recording(r), true
			}
		}
		return api.Card{}, false
	}
	if !v.may(key) {
		return api.Card{}, false
	}
	switch root, rest := catalog.Root(key); {
	case strings.HasPrefix(key, "c:"):
		if i, ok := v.s.ChannelAt(key); ok {
			return v.channel(i), true
		}
		if c, ok := v.s.Channel(key); ok { // a divider
			return api.Card{Key: c.Key, Kind: "channel", Title: c.Name, Hue: c.Hue, Fav: v.p.fav[c.Key], Play: &api.Target{Key: c.Key}}, true
		}
	case strings.HasPrefix(key, "e:"):
		if i, ok := v.s.EventAt(key); ok {
			return v.event(i), true
		}
	case strings.HasPrefix(key, "t:"):
		if t, ok := v.s.Team(key); ok {
			return api.Card{Key: t.Key, Kind: "team", Title: t.Name, Sub: t.League, Hue: model.HueSport, Fav: v.p.followed[t.Key]}, true
		}
	case rest != "":
		t, ok := v.s.Title(root)
		if !ok {
			return api.Card{}, false
		}
		d, ok := v.b.cat.Detail(ctx, root)
		if ok {
			for i := range d.Episodes {
				if d.Episodes[i].Key == key {
					return v.episode(d.Over(*t), &d.Episodes[i]), true
				}
			}
		}
		// Its show's page was never opened here, or the provider dropped it.
		return v.bareEpisode(*t, key), true
	default:
		if i, ok := v.s.TitleAt(key); ok {
			return v.title(i), true
		}
	}
	return api.Card{}, false
}

// ---- channels ----

func (v *view) channel(i int) api.Card {
	c := &v.s.Live.Channels[i]
	card := api.Card{Key: c.Key, Kind: "channel", Title: c.Name, Number: c.Number, Hue: c.Hue, Fav: v.p.fav[c.Key], Play: &api.Target{Key: c.Key}, Lock: v.lock(i)}
	v.logo(&card, c)
	switch {
	case c.Type == model.Local && c.Market != "" && !strings.Contains(c.Name, strings.TrimSuffix(c.Market, " "+lastWord(c.Market))):
		card.Sub = c.Market
	case c.Country != "" && !slices.Contains(v.s.Settings.Countries, c.Country):
		card.Sub = catalog.CountryName(c.Country)
	case c.Country == "" && c.Type == model.Linear && len(c.Groups) > 0:
		// A second CNN from the provider's "VIP | 4K ULTRA HD" list: say which.
		card.Sub = curate.Proper(strings.TrimSpace(c.Groups[0][strings.LastIndexByte(c.Groups[0], '|')+1:]))
	case c.Type == model.Loop:
		card.Sub = "Around the clock"
	}
	if card.Lock == api.LockShut {
		return card
	}
	now, next := v.s.OnNow(i, v.now)
	now, next = v.veiled(now), v.veiled(next)
	if now != nil {
		card.On = &api.OnAir{Title: now.Title, Start: now.Start, Stop: now.Stop}
		if next != nil && next.Start-now.Stop < 3600 {
			card.On.Next = next.Title
		}
	} else if c.Type == model.SlotChan {
		// A slot has no listings; its name says what is on.
		for _, e := range v.s.Live.EventsOf(c.Key) {
			if ev := &v.s.Live.Events[e]; stateOf(ev, v.now) == live {
				card.On = &api.OnAir{Title: ev.Title, Start: ev.Start.Unix(), Stop: ev.Stop.Unix()}
			}
		}
	}
	return card
}

// shut reports whether a channel is locked and closed on this screen: it is in the lists, and
// nothing says what is on. lock is the same in the word the wire has for it.
func (v *view) shut(i int) bool { return v.lock(i) == api.LockShut }

func (v *view) lock(i int) string {
	switch {
	case !v.s.Live.Locked(i):
		return ""
	case v.who.Shut && v.s.Live.Channels[i].Key != v.who.Opened:
		return api.LockShut
	}
	return api.LockOpen
}

// shutKey is shut for the key of a channel or a game.
func (v *view) shutKey(key string) bool {
	return v.who.Shut && key != v.who.Opened && v.s.Shut(key, v.who.Opened)
}

func lastWord(s string) string { return s[strings.LastIndexByte(s, ' ')+1:] }

func (v *view) logo(card *api.Card, c *model.Channel) {
	card.Logo = c.LogoID
	card.Plate = v.plate(c.LogoID)
}

// plate is the glass behind a logo: light for a dark logo, dark for a light one,
// "" while nobody has looked at it yet; the screen that shows it first then does.
func (v *view) plate(id string) string {
	if v.im == nil || id == "" {
		return ""
	}
	m, ok := v.im.About(id)
	if !ok || m.Rev == 0 { // or it was looked at before letters counted
		return ""
	}
	// A bright picture with its name in black letters is read by the letters.
	if m.Light < 0.42 || m.Dark > 0.12 && m.Dark > m.Pale {
		return "light"
	}
	return "dark"
}

func (v *view) tone(ids ...string) string {
	if v.im == nil {
		return ""
	}
	for _, id := range ids {
		if m, ok := v.im.About(id); ok && m.Tone != "" {
			return m.Tone
		}
	}
	return ""
}

// program is a card for something in the guide.
func (v *view) program(i int, p model.Program) api.Card {
	c := &v.s.Live.Channels[i]
	card := api.Card{Key: c.Key, Kind: "program", Title: p.Title, Sub: c.Name, Starts: p.Start, Ends: p.Stop, Hue: hueOf(p, c), Number: c.Number, Fav: v.p.fav[c.Key],
		Listed: v.p.saved[savedKey(c.Key, p.Start)], Lock: v.lock(i)}
	v.logo(&card, c)
	if p.Start <= v.now && p.Stop > v.now {
		card.On = &api.OnAir{Title: card.Title, Start: p.Start, Stop: p.Stop}
		card.Play = &api.Target{Key: c.Key}
	}
	return card
}

func hueOf(p model.Program, c *model.Channel) model.Hue {
	if p.Hue != "" {
		return p.Hue
	}
	return c.Hue
}

// grownUps stands where a program is that a kid is too young for. The hour is no secret,
// what is on is.
const grownUps = "Adults only"

func (v *view) veil(p model.Program) model.Program {
	if catalog.Suits(v.p.reach, &p) {
		return p
	}
	return model.Program{Start: p.Start, Stop: p.Stop, Title: grownUps, Hue: model.HueGeneral}
}

func (v *view) veiled(p *model.Program) *model.Program {
	if p == nil || v.p.reach == catalog.Everyone {
		return p
	}
	x := v.veil(*p)
	return &x
}

func (v *view) veilAll(rows ...[]model.Program) {
	if v.p.reach == catalog.Everyone {
		return
	}
	for _, row := range rows {
		for i := range row {
			row[i] = v.veil(row[i])
		}
	}
}

// ---- games ----

func (v *view) event(i int) api.Card {
	e := &v.s.Live.Events[i]
	card := api.Card{Key: e.Key, Kind: "event", Title: e.Title, Sub: leagueOf(e), Hue: e.Hue, Fav: v.follows(e), Play: &api.Target{Key: e.Key}, Lock: v.openGame(e.Key)}
	if !e.Start.IsZero() {
		card.Starts, card.Ends = e.Start.Unix(), e.Stop.Unix()
		if stateOf(e, v.now) == live {
			card.On = &api.OnAir{Title: e.Title, Start: card.Starts, Stop: e.Stop.Unix()}
		}
	}
	return card
}

// openGame marks a game that is on locked channels alone and told here all the same.
func (v *view) openGame(key string) string {
	if v.s.Shut(key, "") && !v.shutKey(key) {
		return api.LockOpen
	}
	return ""
}

func (v *view) follows(e *model.Event) bool {
	return e.Home != nil && v.p.followed[e.Home.Key] || e.Away != nil && v.p.followed[e.Away.Key]
}

// leagueOf is the line over a game: its league, else its sport.
func leagueOf(e *model.Event) string {
	if e.League != "" {
		return e.League
	}
	return sportName(e.Sport)
}

// ---- films, shows, episodes ----

func (v *view) title(i int) api.Card { return v.titleCard(&v.s.Titles.All[i]) }

func (v *view) titleCard(t *model.Title) api.Card {
	card := api.Card{Key: t.Key, Kind: string(t.Kind), Title: t.Name, Year: t.Year, Rating: rating(t), Poster: t.PosterID, Wide: t.BackdropID,
		Tone: v.tone(t.PosterID, t.BackdropID), Hue: titleHue(t.Genres), Badges: v.badges(t), Listed: v.p.listed[t.Key], Seen: v.p.marks[t.Key].Seen, Taste: v.said(t.Key)}
	if s := v.speech(t, nil); s.Foreign() {
		card.Speech = catalog.LanguageName(s.Lang)
	}
	if t.Kind == model.Film {
		card.Play = &api.Target{Key: t.Key}
		card.InHouse = v.inHouse(t.Key)
	}
	return card
}

// rating is what is worth printing: a ten is somebody's friend, or a mistake.
func rating(t *model.Title) float32 {
	if t.Rating > 9.4 || t.Rating < 1 {
		return 0
	}
	return float32(math.Round(float64(t.Rating)*10) / 10)
}

func (v *view) badges(t *model.Title) []string {
	var out []string
	// What a label claims is no reason for a mark: only what is known.
	if i, ok := v.s.TitleAt(t.Key); ok {
		w, _ := v.wall(t.Kind)
		if f := v.formats(w); f.Known.Has(i - w.First) {
			if f.UHD.Has(i - w.First) {
				out = append(out, "4K")
			}
			if f.HDR.Has(i - w.First) {
				out = append(out, "HDR")
			}
		}
	}
	// A film whose only copies for this person were filmed off a cinema screen.
	mine, cam := 0, 0
	for i := range t.Copies {
		if c := &t.Copies[i]; c.Lang == "" || slices.Contains(v.p.prefs.Languages, c.Lang) {
			mine++
			if slices.Contains(c.Tags, "CAM") {
				cam++
			}
		}
	}
	if mine > 0 && mine == cam {
		out = append(out, "CAM")
	}
	return out
}

func (v *view) episode(show model.Title, e *model.Episode) api.Card {
	return api.Card{Key: e.Key, Kind: "episode", Title: show.Name, Sub: e.Name, Wide: first(e.StillID, show.BackdropID), Poster: show.PosterID,
		Tone: v.tone(e.StillID, show.BackdropID, show.PosterID), Hue: titleHue(show.Genres), Seen: v.p.marks.Seen(e.Key, e.Added),
		Listed: v.p.listed[show.Key], Taste: v.said(show.Key), InHouse: v.inHouse(e.Key), Play: &api.Target{Key: e.Key}}
}

func (v *view) bareEpisode(show model.Title, key string) api.Card {
	return api.Card{Key: key, Kind: "episode", Title: show.Name, Wide: show.BackdropID, Poster: show.PosterID, Tone: v.tone(show.BackdropID, show.PosterID),
		Hue: titleHue(show.Genres), Seen: v.p.marks.Seen(key, time.Time{}), Listed: v.p.listed[show.Key], Taste: v.said(show.Key), InHouse: v.inHouse(key), Play: &api.Target{Key: key}}
}

func first(of ...string) string {
	for _, s := range of {
		if s != "" {
			return s
		}
	}
	return ""
}

var genreHue = map[string]model.Hue{
	"Kids": model.HueKids, "Family": model.HueKids, "Animation": model.HueKids, "Documentary": model.HueDocs, "History": model.HueDocs,
	"Biography": model.HueDocs, "Music": model.HueMusic, "Sport": model.HueSport, "News": model.HueNews, "Politics": model.HueNews, "Talk": model.HueNews,
}

func titleHue(genres []string) model.Hue {
	if len(genres) > 0 {
		if h, ok := genreHue[genres[0]]; ok {
			return h
		}
	}
	return model.HueFilm
}

// recording puts a person's marks on a recording's card.
func (v *view) recording(r api.Recording) api.Card {
	c := r.Card
	c.Seen = v.p.marks[c.Key].Seen
	if c.Logo != "" && c.Plate == "" {
		c.Plate = v.plate(c.Logo)
	}
	if r.State == "recording" {
		c.On = &api.OnAir{Title: c.Title, Start: r.Start, Stop: cmp.Or(r.Until, r.Stop)} // its extra minutes are on too
	}
	return c
}

// ---- places ----

// places fills in how far this person is in each card, with one read.
func (v *view) places(ctx context.Context, cards ...[]api.Card) error {
	var all []*api.Card
	for _, list := range cards {
		for i := range list {
			all = append(all, &list[i])
		}
	}
	return v.placed(ctx, all)
}

// placed is places for cards that lie apart. One that has a place already keeps it.
func (v *view) placed(ctx context.Context, cards []*api.Card) error {
	var keys []string
	for _, c := range cards {
		if hasPlace(c) && c.Progress == nil {
			keys = append(keys, c.Key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	at, err := v.b.st.CardPlaces(ctx, v.p.id, keys)
	if err != nil {
		return fmt.Errorf("browse: reading places: %w", err)
	}
	for _, c := range cards {
		if p, ok := at[c.Key]; ok && hasPlace(c) && c.Progress == nil {
			if p, ok = v.placeHere(ctx, c.Key, p); ok {
				c.Progress = place(p)
			}
		}
	}
	return nil
}

func hasPlace(c *api.Card) bool {
	return c.Kind == "film" || c.Kind == "episode" || c.Kind == "recording"
}

// place is a stored place as cards show it. A finished one is no place: the thing
// counts as watched and starts over.
func place(p store.Progress) *api.Progress {
	if !p.Holds() {
		return nil
	}
	return &api.Progress{Pos: math.Round(p.Pos), Dur: math.Round(p.Dur), Updated: p.Updated.Unix(), Where: p.Place}
}

// ---- words ----

// code is "S2 E5" of an episode key.
func code(key string) string {
	parts := strings.Split(key, "/")
	if len(parts) != 3 {
		return ""
	}
	return "S" + parts[1] + " E" + parts[2]
}

// minutes words how much is left: "41 minutes left", "1 hour 12 minutes left".
func minutes(secs float64) string {
	m := int(math.Ceil(secs / 60))
	if m <= 0 {
		return ""
	}
	return text.Length(m) + " left"
}

// spec is a measured picture in short: "1080p60". Labels are never used for it.
func spec(q model.Quality, ok bool) string {
	if !ok || !q.Measured || q.Height == 0 {
		return ""
	}
	scan := "p"
	if q.Interlace {
		scan = "i"
	}
	s := strconv.Itoa(q.Height) + scan
	if fps := int(math.Round(q.FPS)); fps > 30 {
		s += strconv.Itoa(fps)
	}
	return s
}
