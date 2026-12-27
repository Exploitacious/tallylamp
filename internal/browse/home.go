package browse

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// ---- habits ----

// habit is how much somebody watches a channel, and how much of that around this
// hour of the day.
type habit struct {
	at    int32 // place in Live.Channels
	often float64
	now   float64
	days  int // different days around this hour
}

// A habit counts as one when it happened on a few days around this hour.
const (
	habitDays  = 3
	habitScore = 1.2
)

// habits reads somebody's history for what they usually have on. Last week says
// more than last month, an hour more than five minutes, and an evening an hour off
// still counts a little.
func (v *view) habits() []habit {
	byChannel := map[int32]*habit{}
	days := map[int32]map[int]bool{}
	at := v.at.In(v.zone())
	clock := float64(at.Hour()) + float64(at.Minute())/60
	weekend := at.Weekday() == time.Saturday || at.Weekday() == time.Sunday
	for _, w := range v.p.watched {
		if !strings.HasPrefix(w.Key, "c:") {
			continue
		}
		i, ok := v.s.ChannelAt(v.s.Resolve(w.Key))
		if !ok || v.s.Live.ChannelReach(i) > min(v.p.reach, catalog.Family) || v.p.hides(&v.s.Live.Channels[i]) {
			continue
		}
		if open, _ := v.s.OpenAt(v.p.reach, i, v.now); !open {
			continue // it leads somewhere they may not go at this hour
		}
		h := byChannel[int32(i)]
		if h == nil {
			h = &habit{at: int32(i)}
			byChannel[int32(i)], days[int32(i)] = h, map[int]bool{}
		}
		end := time.Unix(w.At, 0).In(v.zone())
		age := v.at.Sub(end).Hours() / 24
		weight := math.Exp(-max(age, 0)/21) * min(w.Secs/1200, 1.5)
		h.often += weight
		// How far this hour is from the time they sat there, round the clock.
		from, to := float64(end.Hour())+float64(end.Minute())/60-min(w.Secs/3600, 6), float64(end.Hour())+float64(end.Minute())/60
		off := 12.0
		for _, turn := range []float64{-24, 0, 24} {
			c := clock + turn
			off = min(off, max(from-c, c-to, 0))
		}
		near := math.Exp(-off * off / 0.8)
		if (end.Weekday() == time.Saturday || end.Weekday() == time.Sunday) != weekend {
			near *= 0.6
		}
		h.now += weight * near
		if near > 0.4 && age < 45 {
			days[int32(i)][end.Year()*1000+end.YearDay()] = true
		}
	}
	out := make([]habit, 0, len(byChannel))
	for i, h := range byChannel {
		h.days = len(days[i])
		out = append(out, *h)
	}
	slices.SortFunc(out, func(a, b habit) int { return cmp.Or(cmp.Compare(b.often, a.often), cmp.Compare(a.at, b.at)) })
	return out
}

func (h habit) strong() bool { return h.days >= habitDays && h.now >= habitScore }

// usual is the strongest habit for this hour.
func usual(all []habit) (habit, bool) {
	var best habit
	for _, h := range all {
		if h.strong() && h.now > best.now {
			best = h
		}
	}
	return best, best.now > 0
}

// ---- the page ----

// littleKnown is how many titles somebody has watched, saved or judged before Home stops asking.
const littleKnown = 5

const (
	homeChannels = 14
	homeGames    = 14
	homeTitles   = 20
	homeGenres   = 4
)

// Home is the first screen.
func (b *Browse) Home(ctx context.Context, who model.Viewer) (*api.Home, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	list, err := v.goings(ctx)
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(g going) bool { return v.forAdults(g.card.Key) })
	hs := v.habits()
	games := v.tonight()
	lead := v.lead(ctx, list, hs, games)
	on := shown{}
	if lead != nil {
		on[lead.Card.Key] = true
		root, _ := catalog.Root(lead.Card.Key)
		on[root] = true
	}
	rows := v.homeRows(ctx, on, list, hs, games, lead)
	lists := make([][]api.Card, len(rows))
	for i := range rows {
		lists[i] = rows[i].Cards
	}
	if err := v.places(ctx, lists...); err != nil {
		return nil, err
	}
	return &api.Home{Lead: lead, Rows: arrange(rows, v.p.prefs.HomeRows), Ask: v.p.reach == catalog.Everyone && v.taste(ctx).From() < littleKnown}, nil
}

// arrange puts rows in the order a person chose. Rows they did not name follow in
// ours; a name with a minus in front takes the row away.
func arrange(rows []api.Row, want []string) []api.Row {
	if len(want) == 0 {
		return rows
	}
	place := func(id string) int {
		if i := slices.Index(want, id); i >= 0 {
			return i
		}
		return len(want)
	}
	rows = slices.DeleteFunc(rows, func(r api.Row) bool { return slices.Contains(want, "-"+r.ID) })
	slices.SortStableFunc(rows, func(a, b api.Row) int { return place(a.ID) - place(b.ID) })
	return rows
}

func (v *view) homeRows(ctx context.Context, on shown, list []going, hs []habit, games []int32, lead *api.Lead) []api.Row {
	rows := []api.Row{}
	add := func(id, title, shape string, cards []api.Card, more string, least int) {
		if len(cards) >= least {
			rows = append(rows, api.Row{ID: id, Title: title, Shape: shape, Cards: cards, More: more})
		}
	}

	// What they go on with, and apart from it the episodes that are new.
	var goOn, newEpisodes []api.Card
	for _, g := range list {
		show, _ := catalog.Root(g.card.Key)
		if on[g.card.Key] || on[show] {
			continue
		}
		on[show], on[g.card.Key] = true, true
		if g.fresh && v.isNew(ctx, g.card.Key, g.last) {
			newEpisodes = append(newEpisodes, g.card)
		} else {
			goOn = append(goOn, g.card)
		}
	}
	channels, known := v.channelRow(hs)
	name, more := "Channels you watch", "/guide/fav"
	if !known {
		name, more = "Channels to start with", "/guide/mine"
	}
	if lead != nil && lead.Card.Kind == "channel" {
		add("continue", "Continue watching", "wide", goOn, "/library/continue", 1)
		add("favorites", name, "channel", channels, more, 1)
	} else {
		add("favorites", name, "channel", channels, more, 1)
		add("continue", "Continue watching", "wide", goOn, "/library/continue", 1)
	}

	name = "On for you tonight"
	hour := v.at.In(v.zone()).Hour()
	day := hour >= 5 && hour < 16
	if day {
		name = "On for you today"
	}
	add(onForYou, name, "event", v.onAir(ctx, on, hs), "", 1)

	var tiles []api.Card
	for _, i := range games {
		if c := v.event(int(i)); !on[c.Key] && len(tiles) < homeGames {
			tiles = append(tiles, c)
		}
	}
	name = "Games tonight"
	if day {
		name = "Games today"
	}
	add("tonight", name, "event", tiles, "/events/today", 1)

	var here []api.Card
	for _, c := range v.houseCards(ctx, homeTitles) {
		if root, _ := catalog.Root(c.Key); !on[c.Key] && !on[root] {
			on[c.Key] = true
			here = append(here, c)
		}
	}
	add("in-house", "Saved on server", "wide", here, "/library/house", 1)

	p := v.picked()
	films, _ := v.wall(model.Film)
	shows, _ := v.wall(model.Show)
	// Their own list is reserved before the general shelves are dealt.
	var wanted []api.Card
	for _, it := range v.p.watchlist {
		if on[it.Key] || v.p.marks[it.Key].Seen || len(wanted) == homeTitles {
			continue
		}
		if c, ok := v.saved(ctx, it); ok {
			on[it.Key] = true
			wanted = append(wanted, c)
		}
	}
	name = "Picked for you"
	if v.who.Name != "" {
		name = "Picked for " + v.who.Name
	}
	add("picked", name, "poster", v.picks(ctx, on, homeTitles), "", 6)
	add("new-films", "New movies", "poster", v.deal(ctx, on, films, v.suit(ctx, films, p.fresh[model.Film]), homeTitles, true), "/movies/all?sort=new", 4)
	add("new-episodes", "New episodes of your shows", "wide", newEpisodes, "/library/continue", 1)
	add("watchlist", "From your watchlist", "poster", wanted, "/library/watchlist", 1)
	add("new-shows", "New shows", "poster", v.deal(ctx, on, shows, v.suit(ctx, shows, p.fresh[model.Show]), homeTitles, true), "/shows/all?sort=new", 4)
	for k, b := range v.because() {
		w, _ := v.wall(b.of.Kind)
		id := "because"
		if k > 0 {
			id = "because-2"
		}
		add(id, b.say+b.of.Name, "poster", v.deal(ctx, on, w, v.alike(v.told(ctx, b.of)), homeTitles, true), "", 5)
	}
	genres := v.genres(ctx, model.Film, p.genre[model.Film])
	for k, slug := range genres[:min(len(genres), homeGenres)] {
		w, kind, tail, path := films, model.Film, "", "/movies/all?genre="
		if k%2 == 1 && len(p.genre[model.Show][slug]) >= 12 && !v.p.hidden[categoryKey(model.Show, slug)] { // half of what people watch is shows
			w, kind, tail, path = shows, model.Show, " shows", "/shows/all?genre="
		}
		name := first(genreNames[slug], p.names[slug])
		add("genre-"+slug, name+tail, "poster", v.deal(ctx, on, w, v.suit(ctx, w, v.today(slug, p.genre[kind][slug])), homeTitles, true), path+slug, 5)
	}
	return rows
}

// isNew reports whether an episode came out, or came in, since they last watched
// the show and not long ago.
func (v *view) isNew(ctx context.Context, key string, last int64) bool {
	show, _ := catalog.Root(key)
	d, ok := v.b.cat.Detail(ctx, show)
	if !ok {
		return false
	}
	for i := range d.Episodes {
		e := &d.Episodes[i]
		if e.Key != key {
			continue
		}
		if aired, err := time.Parse(time.DateOnly, e.Aired); err == nil {
			return v.at.Sub(aired) < 30*24*time.Hour && aired.Unix() > last-3*24*3600
		}
		return !e.Added.IsZero() && e.Added.Unix() > last && v.at.Sub(e.Added) < 14*24*time.Hour
	}
	return false
}

// channelRow is what they would flip to: what they usually watch at this hour, then
// their favorites in their own order, then what else they watch. Somebody new gets
// their city's stations and the best known of each kind.
func (v *view) channelRow(hs []habit) (cards []api.Card, known bool) {
	var pick []int32
	add := func(i int32) {
		if len(pick) < homeChannels && !slices.Contains(pick, i) {
			pick = append(pick, i)
		}
	}
	atThisHour := slices.Clone(hs)
	slices.SortStableFunc(atThisHour, func(a, b habit) int { return cmp.Compare(b.now, a.now) })
	for k, h := range atThisHour {
		if k < 3 && h.strong() {
			add(h.at)
		}
	}
	favorites, _ := v.scope("fav")
	for _, i := range favorites {
		add(i)
	}
	for _, h := range hs {
		if h.often >= 0.3 {
			add(h.at)
		}
	}
	known = len(pick) > 0
	if len(pick) < 4 { // a handful more, so that the row is worth looking at
		most := homeChannels
		if known {
			most = 8
		}
		for _, i := range v.starters() {
			if len(pick) < most {
				add(i)
			}
		}
	}
	for _, i := range pick {
		cards = append(cards, v.channel(int(i)))
	}
	return cards, known
}

// starters deals the lineup so that every kind of channel is there early: a few of
// the city's stations, then the best known of news, sport, films and so on by turns.
func (v *view) starters() []int32 {
	mine, _ := v.scope("mine")
	var out []int32
	piles := map[model.Hue][]int32{}
	market := text.Fold(v.s.Settings.Market)
	for _, i := range mine {
		c := &v.s.Live.Channels[i]
		if c.Type == model.Local && text.Fold(c.Market) == market && c.Network != "" {
			if len(out) < 5 {
				out = append(out, i)
			}
			continue
		}
		piles[c.Hue] = append(piles[c.Hue], i)
	}
	silent := make(map[int32]int, len(mine)) // a tile without a program is a poor invitation
	for _, i := range mine {
		now, _ := v.s.OnNow(int(i), v.now)
		silent[i] = btoi(now == nil)
	}
	for h := range piles {
		slices.SortStableFunc(piles[h], func(a, b int32) int {
			return cmp.Or(silent[a]-silent[b], cmp.Compare(v.s.Live.Channels[b].Popular, v.s.Live.Channels[a].Popular))
		})
	}
	for turn := range homeChannels {
		for _, h := range []model.Hue{model.HueNews, model.HueSport, model.HueFilm, model.HueGeneral, model.HueDocs, model.HueKids} {
			if turn < len(piles[h]) {
				out = append(out, piles[h][turn])
			}
		}
	}
	return out
}

// tonight picks the games worth a place on the first screen: teams they follow, and
// the leagues most people ask for.
func (v *view) tonight() []int32 {
	end, traits := v.dayEnd(), v.traits()
	pick := func(least int) []int32 {
		var out []int32
		for _, i := range v.games() {
			e := &v.s.Live.Events[i]
			if v.within(e, "today", end) && (v.follows(e) || traits[i].draw >= least) {
				out = append(out, i)
			}
		}
		return out
	}
	out := pick(38)
	if len(out) < 4 {
		out = pick(18)
	}
	v.order(out)
	return out
}

// cause is a title that a shelf is made for.
type cause struct {
	of  *model.Title
	say string
}

// because finds what to make shelves like: the last thing they gave some time, and something they
// saved or said they like, another one every day.
func (v *view) because() []cause {
	var out []cause
	for _, h := range v.p.watched[:min(len(v.p.watched), 60)] {
		root, _ := catalog.Root(v.s.Resolve(h.Key))
		i, ok := v.s.TitleAt(root)
		if !ok || h.Secs < 1200 || !v.may(root) || v.p.verdicts[root] || v.at.Unix()-h.At > 30*24*3600 {
			continue
		}
		out = append(out, cause{&v.s.Titles.All[i], "Because you watched "})
		break
	}
	var said []cause
	for _, it := range v.p.judged {
		if t, ok := v.s.Title(v.s.Resolve(it.Key)); ok && !it.Less && v.may(t.Key) {
			said = append(said, cause{t, "Because you like "})
		}
	}
	for _, it := range v.p.watchlist {
		if t, ok := v.s.Title(v.s.Resolve(it.Key)); ok && !v.p.verdicts[t.Key] && v.may(t.Key) {
			said = append(said, cause{t, "Because you saved "})
		}
	}
	if len(said) < 4 { // with fewer it would be the same one again and again
		return out
	}
	slices.SortStableFunc(said, func(a, b cause) int { return cmp.Compare(v.luck("because", a.of.Key), v.luck("because", b.of.Key)) })
	for _, c := range said {
		if len(out) == 0 || c.of.Key != out[0].of.Key {
			return append(out, c)
		}
	}
	return out
}

// ---- the lead ----

const (
	goOnSoon = 3 * 24 * 3600  // something left this recently comes before a habit
	goOnLate = 30 * 24 * 3600 // and before everything general this long
)

// lead picks the one thing to offer first: what the house is watching, a team of
// theirs that is playing, what they were in the middle of, what they always have on
// at this hour, and only then something new.
func (v *view) lead(ctx context.Context, list []going, hs []habit, games []int32) *api.Lead {
	if l := v.b.house.Line(v.who); l != nil && l.Card != nil && l.Join != nil && !l.Mine {
		c := *l.Card
		c.Play = l.Join
		// A recording is on nobody's screen: without this the reason is a bare "On".
		reason := "On now"
		switch {
		case l.Use == model.UseRecording:
			reason = "Recording now"
		case l.Where != "":
			reason = text.OnWhere(l.Where, l.Use != model.UseExternal)
		}
		return &api.Lead{Card: c, Reason: reason, Action: "Join", Plot: v.plotOf(ctx, c)}
	}
	for _, i := range games {
		if e := &v.s.Live.Events[i]; v.follows(e) && stateOf(e, v.now) == live {
			return &api.Lead{Card: v.event(int(i)), Reason: "Your team is on", Action: "Watch"}
		}
	}
	goOn := func(within int64) *api.Lead {
		if len(list) == 0 || v.now-list[0].last > within {
			return nil
		}
		g := list[0]
		l := &api.Lead{Card: g.card, Reason: "Continue", Action: "Resume", Plot: v.plotOf(ctx, g.card)}
		switch p := g.card.Progress; {
		case g.fresh:
			l.Reason, l.Action = "Next episode", "Play "+code(g.card.Key)
		case p != nil && p.Dur > p.Pos:
			l.Left = minutes(p.Dur - p.Pos)
		}
		return l
	}
	if l := goOn(goOnSoon); l != nil {
		return l
	}
	watch := func(i int32, reason string) *api.Lead {
		c := v.channel(int(i))
		if c.Lock == api.LockShut {
			return nil // what is on there is not told, so it is no invitation
		}
		return &api.Lead{Card: c, Reason: reason, Action: "Watch " + c.Title, Plot: v.plotOf(ctx, c)}
	}
	if h, ok := usual(hs); ok {
		if l := watch(h.at, "Usually on at this hour"); l != nil {
			return l
		}
	}
	if l := goOn(goOnLate); l != nil {
		return l
	}
	favorites, _ := v.scope("fav")
	for _, i := range favorites {
		if now, _ := v.s.OnNow(int(i), v.now); now != nil && now.Stop-v.now > 300 {
			if l := watch(i, "On now"); l != nil {
				return l
			}
		}
	}
	return v.newest(ctx)
}

// newest is a new film for somebody with nothing under way. One with wide art and a
// plot is worth more here than the very newest; both come from the engine on
// request, so the next few are asked for in passing.
func (v *view) newest(ctx context.Context) *api.Lead {
	p := v.picked()
	name := v.newIn()
	var spare *api.Lead
	const looked = 6
	films, _ := v.wall(model.Film)
	looks := 0
	for _, i := range v.suit(ctx, films, p.fresh[model.Film]) {
		t := films.Titles[i]
		if v.p.marks[t.Key].Seen || v.unwanted(&t) || v.abroad(&t) {
			continue
		}
		if looks++; looks > looked {
			break
		}
		if d, ok := v.b.cat.Detail(ctx, t.Key); ok {
			t = d.Over(t)
		} else {
			v.b.cat.Ask(ctx, t.Key)
		}
		l := &api.Lead{Card: v.titleCard(&t), Reason: name, Action: "Play", Plot: t.Plot}
		if t.BackdropID != "" && t.Plot != "" {
			return l
		}
		if spare == nil {
			spare = l
		}
	}
	shows, _ := v.wall(model.Show)
	for _, i := range p.fresh[model.Show] {
		if t := &shows.Titles[i]; t.BackdropID != "" && t.Plot != "" && !v.p.marks[t.Key].Seen && !v.unwanted(t) && !v.abroad(t) {
			c := v.titleCard(t)
			c.Play = &api.Target{Key: t.Key}
			return &api.Lead{Card: c, Reason: name, Action: "Play", Plot: t.Plot}
		}
	}
	if spare != nil {
		return spare
	}
	for _, i := range v.starters() {
		c := v.channel(int(i))
		if c.Lock == api.LockShut {
			continue
		}
		return &api.Lead{Card: c, Reason: "On now", Action: "Watch " + c.Title, Plot: v.plotOf(ctx, c)}
	}
	return nil
}

// plotOf is what a card is about: the program on a channel, the episode, the film.
func (v *view) plotOf(ctx context.Context, c api.Card) string {
	if c.Kind == "channel" {
		if i, ok := v.s.ChannelAt(c.Key); ok && c.On != nil {
			p, _ := v.s.Guide.Program(v.s.EPG(i), v.now)
			return p.Desc
		}
		return ""
	}
	root, rest := catalog.Root(c.Key)
	t, ok := v.s.Title(root)
	if !ok {
		return ""
	}
	full := *t
	if d, ok := v.b.cat.Detail(ctx, root); ok {
		full = d.Over(full)
		for i := range d.Episodes {
			if rest != "" && d.Episodes[i].Key == c.Key && d.Episodes[i].Plot != "" {
				return d.Episodes[i].Plot
			}
		}
	}
	return full.Plot
}
