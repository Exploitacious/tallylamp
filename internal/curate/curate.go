// Package curate turns the rows an engine lists into the things people watch:
// channels with their variants, events with their feeds, films and shows with
// their copies. It is pure: rows in, catalog out, no clock, disk or network.
//
// It groups and never deletes. Every row handed in has an entry in Output.Rows,
// so anything it judged wrongly can still be found and played.
package curate

import (
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Settings are the household's choices that shape the catalog.
type Settings struct {
	Languages []string // best first: "en", "fr"
	Countries []string // whose channels make the lineup, best first: "US", "CA"
	Market    string   // "Portland OR"
}

// Input is everything one run needs. Rows may be read but are never changed.
type Input struct {
	Live             []model.RawLive
	LiveCategories   []model.RawCategory
	Films            []model.RawFilm
	FilmCategories   []model.RawCategory
	Series           []model.RawSeries
	SeriesCategories []model.RawCategory
	Now              time.Time
	Zone             *time.Location // the household's; nil means UTC
	Settings         Settings
	Previous         *Previous // nil on the first run
	Regroups         []Regroup
	// Titles, when set, is an earlier run whose films and shows are still good:
	// they are taken over as they are, and Films and Series are not read. A refresh
	// of the live rows then costs a tenth of a whole run.
	Titles *Output
}

// Previous carries what one run must remember for the next: Output.Next.
type Previous struct {
	Aliases map[string]string         // old key to current key
	Rows    map[model.SourceID]string // Output.Rows
	Events  map[model.SourceID]string // slot to event key
	Numbers map[string]int            // channel key to channel number
	Health  Health
}

// Output is the curated catalog.
type Output struct {
	Channels    []model.Channel // lineup order; every type except dividers
	Dividers    []model.Channel // "##### NEWS #####" rows, only for "show everything"
	Events      []model.Event   // by start, undated last
	Titles      []model.Title   // films, then shows; best known first within each
	Markets     []Market        // cities with a local station, by name
	Teams       []Team          // everything that can be followed
	Collections []Collection
	Rows        map[model.SourceID]string // every row to the key it belongs to
	Aliases     map[string]string         // old keys to current ones, including earlier runs'
	Health      Health
	Next        Previous // pass to the following run
}

// Market is a city with local stations.
type Market struct {
	Name     string // "Portland OR"
	Channels int
}

// Team can be followed. Channels are its own feeds.
type Team struct {
	Key      string // "t:nhl:new-york-rangers"
	Name     string
	League   string // "NHL"
	Sport    string
	Channels []string
}

// Collection is a shelf the provider's categories describe, best first.
type Collection struct {
	Name   string
	Titles []string
}

// Health says how well the rules fit the provider's names. A rise in unread
// names or lost keys after a sync means the provider changed its habits.
type Health struct {
	LiveRows, Dividers, Channels       int
	Linear, Local, Loops, Teams        int
	Slots, EmptySlots, ReservedSlots   int
	Events, DatedEvents, StaleEvents   int
	UnreadEvents                       int
	Families                           []Family // by name
	FilmRows, Films, SeriesRows, Shows int
	NoLanguage                         int            // titles whose language no rule knows
	UnknownCodes                       map[string]int // short codes in front of names that no rule knows
	UnknownGenres                      map[string]int
	LostKeys                           int      // keys of the last run that lead nowhere now
	NewAliases                         int      // keys that changed and were bridged
	Warnings                           []string // what changed too much since the last run, in words
}

// Family is one kind of event slot: "ESPN+", "NHL Game".
type Family struct {
	Name                   string
	Slots, Empty, Reserved int
	Dated, Undated, Unread int
	Samples                []string // names that were not understood
}

// adoptTitles takes the films and shows of an earlier run over, unchanged.
func (out *Output) adoptTitles(from *Output) {
	out.Titles, out.Collections = from.Titles, from.Collections
	for src, key := range from.Rows {
		if strings.HasPrefix(string(src), "movie:") || strings.HasPrefix(string(src), "series:") {
			out.Rows[src] = key
		}
	}
	h, f := &out.Health, &from.Health
	h.FilmRows, h.Films, h.SeriesRows, h.Shows, h.NoLanguage, h.UnknownGenres = f.FilmRows, f.Films, f.SeriesRows, f.Shows, f.NoLanguage, f.UnknownGenres
}

// Run curates one listing.
func Run(in Input) Output {
	r := rules()
	if in.Zone == nil {
		in.Zone = time.UTC
	}
	out := Output{Rows: make(map[model.SourceID]string, len(in.Live)+len(in.Films)+len(in.Series))}
	fix := readRegroups(in.Regroups)
	if in.Titles != nil {
		out.adoptTitles(in.Titles)
	} else {
		r.runTitles(&in, &out, fix)
	}
	r.runLive(&in, &out, fix)
	bridge(&in, &out)
	out.Health.compare(in.Previous)
	return out
}
