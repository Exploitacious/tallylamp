package catalog

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/netguard"
)

// liveRows are the live rows as last read.
type liveRows struct {
	Rows       []model.RawLive
	Categories []model.RawCategory
}

// titleRows are the film and show rows as last read. They are several times the
// size of the titles made from them, so they live in the store and are fetched
// when a setting changes.
type titleRows struct {
	Films            []model.RawFilm
	FilmCategories   []model.RawCategory
	Series           []model.RawSeries
	SeriesCategories []model.RawCategory
}

// readLimit is the longest any list may take. An engine that builds a list of
// 150,000 films on request needs a few minutes.
const readLimit = 25 * time.Minute

// What the lists may come to: far above any provider's. One with 28,772 channels and
// 208,641 movies and shows takes 100 MB as it comes, and some have ten times as many.
const (
	mostChannels = 500_000
	mostTitles   = 2_500_000 // movies and shows
	rowCost      = 256       // bytes of memory of a row beside its words
)

// mostHeld is how many bytes of memory the rows of a list may take. Making a catalog of them
// takes up to seven times that for a moment, so it is an eighth of what there is: a list
// that is too large for this server is refused, and does not end it again and again.
var mostHeld = sync.OnceValue(func() int64 { return min(1536<<20, memory()/8) })

var errTooMuch = fmt.Errorf("catalog: too much for one list: %w", model.ErrTooLarge)

// load is what a list has come to so far.
type load struct{ rows, bytes int64 }

// add takes a row in, or ends the reading of a list that no provider has.
func (l *load) add(most int64, lists [2][]string, words ...string) error {
	l.rows++
	l.bytes += rowCost
	for _, list := range [][]string{words, lists[0], lists[1]} {
		for _, w := range list {
			l.bytes += int64(len(w))
		}
	}
	l.bytes += 16 * int64(len(lists[0])+len(lists[1]))
	if l.rows > most || l.bytes > mostHeld() {
		return errTooMuch
	}
	return nil
}

func (l *load) film(r *model.RawFilm) error {
	return l.add(mostTitles, [2][]string{r.CategoryIDs}, r.Name, r.Icon, r.Ext, r.Plot, r.Genre, r.Cast, r.Director, r.TMDB)
}

func (l *load) series(r *model.RawSeries) error {
	return l.add(mostTitles, [2][]string{r.CategoryIDs, r.Backdrops}, r.Name, r.Cover, r.Plot, r.Genre, r.Cast, r.Director, r.ReleaseDate, r.TMDB)
}

func readLive(ctx context.Context, l model.Lister) (liveRows, error) {
	var out liveRows
	var sum load
	var err error
	if out.Categories, err = l.LiveCategories(ctx); err != nil {
		return out, err
	}
	err = l.LiveStreams(ctx, func(r model.RawLive) error {
		out.Rows = append(out.Rows, r)
		return sum.add(mostChannels, [2][]string{r.CategoryIDs}, r.Name, r.Icon, r.EPGID)
	})
	return out, err
}

func readTitles(ctx context.Context, l model.Lister) (titleRows, error) {
	var out titleRows
	var sum load
	var err error
	if out.FilmCategories, err = l.FilmCategories(ctx); err != nil {
		return out, err
	}
	if out.SeriesCategories, err = l.SeriesCategories(ctx); err != nil {
		return out, err
	}
	if err = l.Films(ctx, "", func(r model.RawFilm) error { out.Films = append(out.Films, r); return sum.film(&r) }); err != nil {
		return out, err
	}
	err = l.Series(ctx, "", func(r model.RawSeries) error { out.Series = append(out.Series, r); return sum.series(&r) })
	return out, err
}

func readGuide(ctx context.Context, l model.Lister) (g *guide.Guide, err error) {
	body, err := l.Guide(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, body.Close()) }()
	return guide.Parse(ctx, body)
}

// ownCategories picks the film and show categories in the household's languages,
// the ones with new things first. A first run reads these before everything else.
func ownCategories(cats []model.RawCategory, languages []string) []string {
	spoken := curate.CategoryLanguages(cats)
	type pick struct {
		id   string
		rank int
	}
	var picks []pick
	for _, c := range cats {
		at := slices.Index(languages, spoken[c.ID])
		if at < 0 {
			continue
		}
		p := pick{c.ID, at * 2}
		name := strings.ToLower(c.Name)
		if !strings.Contains(name, "latest") && !strings.Contains(name, "new") {
			p.rank++
		}
		picks = append(picks, p)
	}
	slices.SortStableFunc(picks, func(a, b pick) int { return a.rank - b.rank })
	const enough = 60
	out := make([]string, 0, len(picks))
	for _, p := range picks[:min(len(picks), enough)] {
		out = append(out, p.id)
	}
	return out
}

// hashOf tells two readings of the live list apart.
func hashOf(r liveRows) uint64 {
	h := fnv.New64a()
	w := func(parts ...string) {
		for _, p := range parts {
			_, _ = io.WriteString(h, p) // a hash does not fail
			_, _ = h.Write([]byte{0})
		}
	}
	for _, c := range r.Categories {
		w(c.ID, c.Name)
	}
	for i := range r.Rows {
		x := &r.Rows[i]
		w(fmt.Sprint(x.ID, x.Archive, x.ArchiveDays, x.Adult), x.Name, x.Icon, x.EPGID, strings.Join(x.CategoryIDs, ","))
	}
	return h.Sum64()
}

// believe is how many times in a row a list has to come back short before it is
// taken for the truth. Engines answer with half a list while they read their own
// provider again.
const believe = 4

// fell reports whether a list lost so much that it is more likely broken than true.
func fell(was, is int) bool { return was >= 50 && is*2 < was }

// errShort is a list that came whole by its own account and yet lost most of what
// it had.
var errShort = errors.New("catalog: the list is much shorter than before")

// say puts a failure in words for the people of the house.
func say(l feed, err error) string {
	what := [lists]string{liveList: "channel list", guideList: "guide", titleList: "movie list"}[l]
	switch {
	case errors.Is(err, errShort):
		return "The provider sent only a small part of its " + what + ", so it wasn't used."
	case errors.Is(err, model.ErrTooLarge):
		return "The provider's " + what + " is too large for this server, so it wasn't used."
	case errors.Is(err, model.ErrDenied):
		return "The provider rejected the username or password. Check them in Settings under Provider connection."
	case errors.Is(err, model.ErrGone):
		return "The provider has no " + what + " at that URL. Check it in Settings under Provider connection."
	case errors.Is(err, model.ErrLineBusy):
		return "The provider is too busy to send its " + what + "."
	case errors.Is(err, netguard.ErrPrivate):
		return "The provider pointed to another address on your network, so it wasn't followed. If the provider moved there, save its URL again in Settings under Provider connection."
	case errors.Is(err, model.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		return "Can't reach the provider."
	}
	return "The provider's " + what + " couldn't be read."
}
