package browse

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Item is a key as api.CatalogView hands it to the routes that save things: how it
// looks, and the rows behind it.
func (b *Browse) Item(key, sees string) (api.Item, bool) {
	// Nobody in particular: no marks, the household's languages.
	p := &person{reach: catalog.Everyone}
	if sees != "" {
		p.reach = Reach(store.Kid, sees)
	}
	at := b.now()
	v := &view{b: b, s: b.cat.Current(), p: p, im: b.images(), at: at, now: at.Unix(), here: map[string]bool{}}
	v.p.prefs.Languages = v.s.Settings.Languages
	v.who.Adult = sees == ""
	ctx, cancel := context.WithTimeout(context.Background(), readLimit)
	defer cancel()
	card, ok := v.card(ctx, key)
	if !ok {
		return api.Item{}, false
	}
	return api.Item{Card: card, Sources: v.sources(ctx, card.Key)}, true
}

// sources lists the rows behind a key. An episode also brings its show's, which
// outlive it, and a game or a recording those of the channel it is on, which say whether its name is a locked one's when
// it is no longer here itself.
func (v *view) sources(ctx context.Context, key string) []model.SourceID {
	var out []model.SourceID
	root, rest := catalog.Root(key)
	if i, ok := v.s.EventAt(key); ok {
		for _, f := range v.s.Live.Events[i].Feeds {
			out = append(out, f.Source)
		}
	}
	on := key
	if strings.HasPrefix(key, "r:") {
		for _, r := range v.b.house.Recordings(v.who) {
			if r.Card.Key == key {
				on = v.s.Resolve(v.b.st.Resolve(r.Channel))
			}
		}
	}
	if c, ok := v.s.Channel(on); ok {
		for _, x := range c.Variants {
			out = append(out, x.Source)
		}
	}
	if t, ok := v.s.Title(root); ok {
		for _, x := range t.Copies {
			out = append(out, x.Source)
		}
	}
	if rest != "" {
		if d, ok := v.b.cat.Detail(ctx, root); ok {
			for i := range d.Episodes {
				if d.Episodes[i].Key == key {
					for _, x := range d.Episodes[i].Copies {
						out = append(out, x.Source)
					}
				}
			}
		}
	}
	return out
}

// Card is how a key looks to a profile, for the player and the lamp.
func (b *Browse) Card(ctx context.Context, who model.Viewer, key string) (api.Card, bool) {
	v, err := b.view(ctx, who)
	if err != nil {
		return api.Card{}, false
	}
	one := make([]api.Card, 1)
	var ok bool
	if one[0], ok = v.card(ctx, key); !ok {
		return api.Card{}, false
	}
	if err := v.places(ctx, one); err != nil {
		b.log.Warn("browse: a card without its place", "err", err)
	}
	return one[0], true
}

// Allowed reports whether a profile may play a key or hear about it.
func (b *Browse) Allowed(ctx context.Context, profile, key string) bool {
	if profile == "" {
		return false
	}
	p, err := b.person(ctx, profile)
	if err != nil {
		return false // somebody we can't read gets nothing
	}
	if p.reach == catalog.Everyone {
		return true
	}
	if strings.HasPrefix(key, "r:") {
		return true // the recorder asks again for the channel it was made from
	}
	return b.cat.Current().Allows(p.reach, b.st.Resolve(key))
}

// Shut reports whether the house locked a channel, a game or a recording and it is closed on this
// viewer's screen: nobody typed a grown-up's PIN there. A row of the lists stands for the channel it is in.
func (b *Browse) Shut(who model.Viewer, key string) bool {
	if !who.Shut || key == who.Opened {
		return false
	}
	if strings.HasPrefix(key, "r:") {
		return slices.ContainsFunc(b.house.Recordings(who), func(r api.Recording) bool { return r.Card.Key == key && r.Card.Lock == api.LockShut })
	}
	s := b.cat.Current()
	if strings.HasPrefix(key, "live:") {
		if channel, ok := s.KeyOf(model.SourceID(key)); ok {
			key = channel
		}
	}
	return s.Shut(s.Resolve(b.st.Resolve(key)), who.Opened)
}

// OpenAt reports whether a profile may watch what a channel shows at a moment, and when
// that changes next.
func (b *Browse) OpenAt(ctx context.Context, profile, channel string, at time.Time) (bool, time.Time) {
	p, err := b.person(ctx, profile)
	if err != nil {
		return false, time.Time{}
	}
	s := b.cat.Current()
	i, ok := s.ChannelAt(channel)
	if p.reach == catalog.Everyone || !ok {
		return ok || p.reach == catalog.Everyone, time.Time{}
	}
	open, until := s.OpenAt(p.reach, i, at.Unix())
	if until == 0 {
		return open, time.Time{}
	}
	return open, time.Unix(until, 0)
}

// Suits reports whether a program is for a profile.
func (b *Browse) Suits(ctx context.Context, profile string, x model.Program) bool {
	p, err := b.person(ctx, profile)
	return err == nil && catalog.Suits(p.reach, &x)
}

// ---- in the middle of ----

const (
	goingRead  = 60
	goingShown = 24
)

// going is something to go on with.
type going struct {
	card  api.Card
	last  int64
	fresh bool // the next episode, not begun
}

// going lists what this person is in the middle of, newest first, one entry per
// show: the episode they stopped in, or the one that comes next.
func (v *view) goings(ctx context.Context) ([]going, error) {
	all, err := v.b.st.Recent(ctx, v.p.id, goingRead)
	if err != nil {
		return nil, fmt.Errorf("browse: reading places: %w", err)
	}
	var out []going
	done := map[string]bool{}
	byShow := map[string][]store.Progress{}
	for _, p := range all {
		if root, rest := catalog.Root(p.Key); rest != "" {
			byShow[root] = append(byShow[root], p)
		}
	}
	// Shows whose latest sign of life is a mark rather than a place.
	marked := map[string]int64{}
	for key, m := range v.p.marks {
		if root, rest := catalog.Root(key); m.Seen && strings.Count(rest, "/") == 2 {
			marked[root] = max(marked[root], m.At)
		}
	}
	for show, at := range marked {
		if len(byShow[show]) == 0 || byShow[show][0].Updated.Unix() < at {
			if g, ok := v.goingShow(ctx, show, byShow[show]); ok {
				out = append(out, g)
			}
			done[show] = true
		}
	}
	for _, p := range all { // newest first, so enough is enough
		root, rest := catalog.Root(p.Key)
		if done[root] || len(out) >= goingShown+len(marked) {
			continue
		}
		done[root] = true
		switch {
		case rest != "":
			if g, ok := v.goingShow(ctx, root, byShow[root]); ok {
				out = append(out, g)
			}
		case strings.HasPrefix(root, "c:"), strings.HasPrefix(root, "e:"):
			if g, ok := v.goingLive(ctx, p); ok {
				out = append(out, g)
			}
		case !p.Holds():
		default:
			at, here := v.placeHere(ctx, root, p)
			c, ok := v.card(ctx, root)
			if !ok || !here {
				continue
			}
			c.Progress = place(at)
			if t, ok := v.s.Title(root); ok && c.Wide == "" {
				if d, ok := v.b.cat.Detail(ctx, root); ok {
					full := d.Over(*t)
					c.Wide = full.BackdropID
				}
			}
			out = append(out, going{card: c, last: p.Updated.Unix()})
		}
	}
	slices.SortStableFunc(out, func(a, b going) int { return cmp.Compare(b.last, a.last) })
	return out[:min(len(out), goingShown)], nil
}

// goingShow is where they are in a show. at are its places, newest first.
func (v *view) goingShow(ctx context.Context, show string, at []store.Progress) (going, bool) {
	last := int64(0)
	if len(at) > 0 {
		last = at[0].Updated.Unix()
	}
	t, ok := v.s.Title(show)
	if !ok || !v.may(show) {
		return going{}, false
	}
	d, ok := v.b.cat.Detail(ctx, show)
	if !ok {
		v.b.cat.Ask(ctx, show)
		// Its episodes are not known here: the one they stopped in still is.
		if len(at) == 0 || !at[0].Holds() || v.p.aside[show] >= last {
			return going{}, false
		}
		c := v.bareEpisode(*t, at[0].Key)
		c.Sub, c.Progress = at[0].Snap.Sub, place(at[0])
		return going{card: c, last: last}, true
	}
	n := v.next(show, d.Episodes, at)
	if n.at < 0 || n.over || !n.started || v.p.aside[show] >= n.last {
		return going{}, false
	}
	c := v.episode(d.Over(*t), &d.Episodes[n.at])
	c.Progress = n.progress
	return going{card: c, last: n.last, fresh: n.progress == nil}, true
}

// goingLive is a channel or game somebody left while the disk still has the rest.
func (v *view) goingLive(ctx context.Context, p store.Progress) (going, bool) {
	c, ok := v.card(ctx, p.Key)
	if !ok || c.Lock == api.LockShut {
		return going{}, false
	}
	channels := []string{p.Key}
	if i, ok := v.s.EventAt(p.Key); ok {
		channels = channels[:0]
		for _, f := range v.s.Live.Events[i].Feeds {
			channels = append(channels, f.Channel)
		}
	}
	at := int64(p.Pos)
	for _, ch := range channels {
		for _, s := range v.b.house.Reel(ch) {
			if s.From.Unix() <= at && s.To.Unix() > at+120 {
				c.Play = &api.Target{Key: p.Key, Start: at}
				c.Sub = "You left " + minutesAgo(v.now-at)
				return going{card: c, last: p.Updated.Unix()}, true
			}
		}
	}
	return going{}, false
}

func minutesAgo(secs int64) string {
	m := max(secs/60, 1)
	if m >= 90 {
		return strconv.FormatInt((m+30)/60, 10) + " hours ago"
	}
	if m == 1 {
		return "a minute ago"
	}
	return strconv.FormatInt(m, 10) + " minutes ago"
}

// ---- the page ----

// Library is what a person keeps.
func (b *Browse) Library(ctx context.Context, who model.Viewer) (*api.Library, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	out := &api.Library{Continue: []api.Card{}, Watchlist: []api.Card{}, Programs: []api.SavedProgram{}, Favorites: []api.Card{}, Shows: []api.Card{}, Lists: []api.Scope{},
		Teams: []api.Team{}, Recordings: []api.Recording{}, InHouse: v.houseCards(ctx, 100)}
	list, err := v.goings(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range list {
		out.Continue = append(out.Continue, g.card)
		if g.card.Kind != "episode" {
			continue
		}
		show, _ := catalog.Root(g.card.Key)
		if c, ok := v.card(ctx, show); ok {
			c.Sub = strings.TrimSuffix(code(g.card.Key)+", "+g.card.Sub, ", ")
			c.Play, c.Progress = g.card.Play, g.card.Progress
			out.Shows = append(out.Shows, c)
		}
	}
	for _, it := range v.p.watchlist {
		if c, ok := v.saved(ctx, it); ok {
			out.Watchlist = append(out.Watchlist, c)
		}
	}
	if out.Programs, err = v.programs(ctx); err != nil {
		return nil, err
	}
	for _, it := range v.p.favorites {
		if c, ok := v.saved(ctx, it); ok {
			out.Favorites = append(out.Favorites, c)
		}
	}
	for _, l := range v.p.lists {
		sc := api.Scope{ID: "list:" + strconv.FormatInt(l.ID, 10), Name: l.Name, Kind: "personal", Count: len(l.Items), Keys: []string{}}
		for _, it := range l.Items {
			sc.Keys = append(sc.Keys, it.Key)
		}
		out.Lists = append(out.Lists, sc)
	}
	for _, it := range v.p.follows {
		out.Teams = append(out.Teams, v.team(it))
	}
	recorded := []api.Card{}
	for _, r := range b.house.Recordings(who) {
		recorded = append(recorded, v.recording(r))
		out.Recordings = append(out.Recordings, r)
	}
	if err := v.places(ctx, out.Watchlist, recorded); err != nil {
		return nil, err
	}
	for i := range recorded {
		out.Recordings[i].Card = recorded[i]
	}
	return out, nil
}

// saved is something they kept: as the catalog has it, else as it was when they
// kept it, so that nothing disappears because the provider dropped it for a day.
func (v *view) saved(ctx context.Context, it store.Item) (api.Card, bool) {
	if c, ok := v.card(ctx, it.Key); ok {
		return c, true
	}
	if v.p.reach != catalog.Everyone || it.Snap.Title == "" {
		return api.Card{}, false
	}
	s := it.Snap
	return api.Card{Key: it.Key, Kind: s.Kind, Title: s.Title, Sub: "Not in the lists right now", Year: s.Year, Poster: s.Poster, Wide: s.Wide, Logo: s.Logo,
		Tone: s.Tone, Hue: s.Hue, Fav: v.p.fav[it.Key], Listed: v.p.listed[it.Key]}, true
}

func (v *view) team(it store.Item) api.Team {
	t := api.Team{Key: it.Key, Name: it.Snap.Title}
	if x, ok := v.s.Team(it.Key); ok {
		t.Name = x.Name
	}
	for i := range v.s.Live.Events { // by start, so the first one ahead is the next
		e := &v.s.Live.Events[i]
		if s := stateOf(e, v.now); (s == live || s == soon || s == later) && v.may(e.Key) &&
			(e.Home != nil && e.Home.Key == it.Key || e.Away != nil && e.Away.Key == it.Key) {
			c := v.event(i)
			t.Next = &c
			break
		}
	}
	return t
}

// houseCards lists what plays without the line, last watched first.
func (v *view) houseCards(ctx context.Context, limit int) []api.Card {
	out := []api.Card{}
	have := map[string]bool{}
	for _, f := range v.b.house.Films() {
		if !f.Complete || len(out) == limit {
			continue
		}
		key, ok := v.keyOf(f.Source)
		if !ok || have[key] || v.forAdults(key) || v.notTheFilm(ctx, f.Source, key) {
			continue
		}
		have[key] = true
		if c, ok := v.card(ctx, key); ok {
			c.InHouse = true
			out = append(out, c)
		}
	}
	for _, r := range v.b.house.Recordings(v.who) {
		if (r.State == "done" || r.State == "partial") && r.Card.Lock != api.LockShut && len(out) < limit {
			out = append(out, v.recording(r))
		}
	}
	if err := v.places(ctx, out); err != nil {
		v.b.log.Warn("browse: cards without their places", "err", err)
	}
	return out
}

// InHouse is houseCards for a profile: what the sheet offers while the line is in
// use.
func (b *Browse) InHouse(ctx context.Context, who model.Viewer, limit int) []api.Card {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil
	}
	return v.houseCards(ctx, limit)
}

// Watching are the shows people are in the middle of or want to see.
func (b *Browse) Watching(ctx context.Context) ([]string, error) {
	all, err := b.Wanted(ctx)
	return slices.DeleteFunc(all, func(key string) bool { return !strings.HasPrefix(key, "s:") }), err
}

// Wanted are the films and shows people watched last or want to see.
func (b *Browse) Wanted(ctx context.Context) ([]string, error) {
	people, err := b.st.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range people {
		recent, err := b.st.Recent(ctx, p.ID, goingRead)
		if err != nil {
			return nil, err
		}
		listed, err := b.st.Watchlist(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		add := func(key string) {
			root, _ := catalog.Root(key)
			if (strings.HasPrefix(root, "s:") || strings.HasPrefix(root, "m:")) && !slices.Contains(out, root) {
				out = append(out, root)
			}
		}
		for _, r := range recent {
			add(r.Key)
		}
		for _, it := range listed {
			add(it.Key)
		}
	}
	return out, nil
}
