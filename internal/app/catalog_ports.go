package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/engine/dispatcharr"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// readsLimit is how long the store may take over a card or a profile.
const readsLimit = 3 * time.Second

// Playable is the catalog as the player and the recorder see it.
type Playable struct{ c *Catalog }

var (
	_ play.Catalog  = Playable{}
	_ keep.Guide    = Playable{}
	_ keep.Rater    = Playable{}
	_ play.Chooser  = Playable{}
	_ play.Guardian = Playable{}
	_ play.Warden   = Playable{}
)

// Playable returns play.Catalog and keep.Guide.
func (c *Catalog) Playable() Playable { return Playable{c} }

func (p Playable) resolve(key string) string {
	return p.c.Current().Resolve(p.c.cfg.Store.Resolve(key))
}

// Channel looks a channel up.
func (p Playable) Channel(key string) (model.Channel, bool) {
	c, ok := p.c.Current().Channel(p.resolve(key))
	if !ok {
		return model.Channel{}, false
	}
	return *c, true
}

// Event looks a game up.
func (p Playable) Event(key string) (model.Event, bool) {
	s := p.c.Current()
	i, ok := s.EventAt(p.resolve(key))
	if !ok {
		return model.Event{}, false
	}
	return s.Live.Events[i], true
}

// Title looks a film or show up.
func (p Playable) Title(key string) (model.Title, bool) {
	t, ok := p.c.Current().Title(p.resolve(key))
	if !ok {
		return model.Title{}, false
	}
	return *t, true
}

// Episodes of a show, in order.
func (p Playable) Episodes(ctx context.Context, show string) ([]model.Episode, error) {
	eps, err := p.c.Catalog.Episodes(ctx, p.resolve(show))
	if errors.Is(err, catalog.ErrUnknown) {
		return nil, play.ErrNotFound
	}
	return eps, err
}

// NextUp is the episode a person goes on with.
func (p Playable) NextUp(ctx context.Context, profile, show string, eps []model.Episode) (string, error) {
	return p.c.Browse.NextUp(ctx, model.Viewer{Profile: profile}, p.resolve(show), eps)
}

// Programs lists what a channel shows between two moments.
func (p Playable) Programs(channel string, from, to time.Time) []model.Program {
	return p.c.Current().Programs(p.resolve(channel), from, to)
}

// Listings is Programs with descriptions, dates and people.
func (p Playable) Listings(channel string, from, to time.Time) []model.Program {
	return p.c.Current().Listings(p.resolve(channel), from, to)
}

// Around names the neighbors of a channel in the everyday lineup, round its ends.
// A channel outside it has the neighbors of its own country or shelf.
func (p Playable) Around(channel string) (prev, next string) {
	s := p.c.Current()
	i, ok := s.ChannelAt(p.resolve(channel))
	if !ok {
		return "", ""
	}
	for _, sc := range s.Live.Scopes {
		for k, at := range sc.Channels {
			if int(at) != i {
				continue
			}
			n := len(sc.Channels)
			if n < 2 {
				break
			}
			return s.Live.Channels[sc.Channels[(k+n-1)%n]].Key, s.Live.Channels[sc.Channels[(k+1)%n]].Key
		}
	}
	return "", ""
}

// FirstVariant is the version of a channel an adult chose to try first.
func (p Playable) FirstVariant(channel string) model.SourceID {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	all, err := p.c.cfg.Store.FirstVariants(ctx)
	if err != nil {
		p.c.cfg.Log.Warn("catalog: the chosen versions were not read", "err", err)
		return ""
	}
	return all[p.resolve(channel)]
}

// Allowed reports whether a profile may play a key or hear about it.
func (p Playable) Allowed(profile, key string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	return p.c.Browse.Allowed(ctx, profile, key)
}

// Shut reports whether something is locked and closed on a viewer's screen.
func (p Playable) Shut(who model.Viewer, key string) bool { return p.c.Browse.Shut(who, key) }

// OpenAt reports whether a profile may watch what a channel shows at a moment.
func (p Playable) OpenAt(profile, channel string, at time.Time) (bool, time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	return p.c.Browse.OpenAt(ctx, profile, p.resolve(channel), at)
}

// Suits reports whether a program is for a profile.
func (p Playable) Suits(profile string, x model.Program) bool {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	return p.c.Browse.Suits(ctx, profile, x)
}

// FromAge implements keep.Rater.
func (p Playable) FromAge(x model.Program) int { return catalog.FromAge(&x) }

// Card is how a key looks to a profile.
func (p Playable) Card(profile, key string) (api.Card, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	return p.c.Browse.Card(ctx, p.viewer(ctx, profile), key)
}

// Mark puts this viewer's marks and places on cards that came without them.
func (p Playable) Mark(ctx context.Context, who model.Viewer, cards []*api.Card) error {
	return p.c.Browse.Mark(ctx, who, cards)
}

// InHouse lists what a profile can play without the line.
func (p Playable) InHouse(profile string, limit int) []api.Card {
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	return p.c.Browse.InHouse(ctx, p.viewer(ctx, profile), limit)
}

func (p Playable) viewer(ctx context.Context, profile string) model.Viewer {
	who := model.Viewer{Profile: profile}
	if x, err := p.c.cfg.Store.Profile(ctx, profile); err == nil {
		who.Name, who.Adult = x.Name, x.Kind == store.Adult
	}
	return who
}

// ---- what the playing side asks for beyond play.Catalog ----

var _ PlaybackCatalog = Playable{}

// Item is a key with the rows behind it. A restricted one is what any kid may see.
func (p Playable) Item(key string, restricted bool) (api.Item, bool) {
	sees := ""
	if restricted {
		sees = store.SeesKids
	}
	return p.c.Browse.Item(key, sees)
}

// Find is the channel, film, show or episode a row belongs to. The lists do not have the
// episodes: they are known once their show was asked about.
func (p Playable) Find(src model.SourceID) (key string, ok bool) {
	src = p.c.Kept(src)
	if key, ok := p.c.EpisodeKey(src); ok {
		return p.resolve(key), true
	}
	return p.c.Current().KeyOf(src)
}

// Kept is the number that what is kept about a row goes by.
func (p Playable) Kept(src model.SourceID) model.SourceID { return p.c.Catalog.Kept(src) }

// File says how to open the file a row means.
func (p Playable) File(ctx context.Context, src model.SourceID) (model.Which, error) {
	return p.c.Catalog.File(ctx, src)
}

// AboutFile is File before a question about the file.
func (p Playable) AboutFile(ctx context.Context, src model.SourceID) (model.Which, error) {
	return p.c.Catalog.AboutFile(ctx, src)
}

// HeldFile says which file a copy in the house has to be of.
func (p Playable) HeldFile(ctx context.Context, src model.SourceID, here int) int {
	return p.c.Catalog.HeldFile(ctx, src, here)
}

// FileAgain is for a file that the engine did not have where File said.
func (p Playable) FileAgain(ctx context.Context, src model.SourceID, tried model.Which) (model.Which, bool) {
	return p.c.Catalog.FileAgain(ctx, src, tried)
}

// Facts is what is known about a copy of a film or an episode.
func (p Playable) Facts(x *model.Copy) *model.Facts { return p.c.EpisodeFacts(x) }

// Learn takes in what the header of a copy says, and tells the pages that show it.
func (p Playable) Learn(ctx context.Context, src model.SourceID, f model.Facts) {
	p.c.Catalog.Learn(ctx, src, f)
	if key, ok := p.Find(src); ok {
		root, _ := catalog.Root(key)
		p.c.detailed(root)
	}
}

// Named is what a film or an episode that another app plays is called here, and its key when
// it is in the lists: the engine tells only the listed names.
func (p Playable) Named(l dispatcharr.Listed) (title, key string) {
	show := l.Show != ""
	name := l.Name
	if show {
		name = l.Show
	}
	if t := p.c.Current().Listed(name, show); t != nil {
		title, key = t.Name, t.Key
	} else {
		title = curate.Clean(name, show)
	}
	if show && l.Season > 0 && l.Episode > 0 {
		title += fmt.Sprintf(" S%d E%d", l.Season, l.Episode)
		if key != "" {
			key += fmt.Sprintf("/%d/%d", l.Season, l.Episode)
		}
	}
	return title, key
}

// ForKids says whether a title is one that every child of the house may see.
func (p Playable) ForKids(key string) bool {
	return key != "" && p.c.Current().Allows(catalog.Kids, p.resolve(key))
}

// PlayingSide is the other half of the server as Meet takes it.
type PlayingSide interface {
	Films() []model.FilmStatus
	FilmStatus(src model.SourceID) model.FilmStatus
	OnReel(channel string) []model.Stretch
	Recordings(who model.Viewer) []api.Recording
	Measured(src model.SourceID) (model.Quality, bool)
	Limits() (awayKbps int, speed int64)
	// OpenHere is the key of what plays on their screen, when it is locked and a PIN let it in there.
	OpenHere(who model.Viewer) string
}

// Meet joins the two halves: what plays, what is in the house and what was
// recorded then shows on every page. The playing side needs the catalog to be made,
// so this comes after both, and before Run and the first request. line may be nil.
func (c *Catalog) Meet(p PlayingSide, line api.LineView) { c.Browse.Meet(playing{p, line}) }

type playing struct {
	PlayingSide
	line api.LineView
}

func (p playing) Line(who model.Viewer) *api.Line {
	if p.line == nil {
		return nil
	}
	return p.line.Line(who)
}

func (p playing) Film(src model.SourceID) model.FilmStatus { return p.FilmStatus(src) }

func (p playing) Reel(channel string) []model.Stretch { return p.OnReel(channel) }
