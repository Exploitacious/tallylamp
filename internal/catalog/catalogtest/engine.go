// Package catalogtest is an engine in memory for tests of what reads one.
package catalogtest

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Engine implements model.Lister. Change its fields under Edit.
type Engine struct {
	mu         sync.Mutex
	Categories map[string][]model.RawCategory // "live", "film", "series"
	Live       []model.RawLive
	Films_     []model.RawFilm
	Series_    []model.RawSeries
	Info       map[int]model.RawSeriesInfo
	Film       map[int]model.RawFilmInfo
	XMLTV      string
	Fail       map[string]error // by call: "live", "films", "series", "guide", "info"
	Cut        map[string]int   // rows after which a list breaks off with an error
	Wait       chan struct{}    // while set, "info" calls wait for it to close
	Blind      bool             // it cannot be asked where a row is

	Held map[model.SourceID][]model.File // the files under each number, for Files; a number not in it has none
	Mute bool                            // Files gets no answer until it is given up

	calls   map[string]int
	asked   []int // films, in the order they were asked about
	running int
	most    int
}

// New returns an engine with nothing in it.
func New() *Engine {
	return &Engine{Categories: map[string][]model.RawCategory{}, Info: map[int]model.RawSeriesInfo{}, Film: map[int]model.RawFilmInfo{},
		Fail: map[string]error{}, Cut: map[string]int{}, calls: map[string]int{}}
}

// Edit changes the engine.
func (e *Engine) Edit(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	fn()
}

// Calls counts the calls of one kind.
func (e *Engine) Calls(kind string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[kind]
}

// MostAtOnce is how many "info" calls were ever open together.
func (e *Engine) MostAtOnce() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.most
}

func (e *Engine) call(kind string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls[kind]++
	return e.Fail[kind]
}

func list[T any](e *Engine, kind string, rows []T, fn func(T) error) error {
	if err := e.call(kind); err != nil {
		return err
	}
	e.mu.Lock()
	cut, broken := e.Cut[kind]
	e.mu.Unlock()
	for i, r := range rows {
		if broken && i == cut {
			return fmt.Errorf("the list broke off: %w", model.ErrUnavailable)
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	return nil
}

func in(ids []string, want string) bool { return want == "" || len(ids) > 0 && ids[0] == want }

// The methods of model.Lister.

func (e *Engine) LiveCategories(context.Context) ([]model.RawCategory, error) {
	return e.Categories["live"], e.call("live-categories")
}

func (e *Engine) FilmCategories(context.Context) ([]model.RawCategory, error) {
	return e.Categories["film"], e.call("film-categories")
}

func (e *Engine) SeriesCategories(context.Context) ([]model.RawCategory, error) {
	return e.Categories["series"], e.call("series-categories")
}

func (e *Engine) LiveStreams(_ context.Context, fn func(model.RawLive) error) error {
	return list(e, "live", e.Live, fn)
}

func (e *Engine) Films(_ context.Context, category string, fn func(model.RawFilm) error) error {
	return list(e, "films", e.Films_, func(r model.RawFilm) error {
		if !in(r.CategoryIDs, category) {
			return nil
		}
		return fn(r)
	})
}

func (e *Engine) Series(_ context.Context, category string, fn func(model.RawSeries) error) error {
	return list(e, "series", e.Series_, func(r model.RawSeries) error {
		if !in(r.CategoryIDs, category) {
			return nil
		}
		return fn(r)
	})
}

func (e *Engine) info() (func(), error) {
	e.mu.Lock()
	e.calls["info"]++
	e.running++
	e.most = max(e.most, e.running)
	wait, err := e.Wait, e.Fail["info"]
	e.mu.Unlock()
	if wait != nil {
		<-wait
	}
	return func() { e.mu.Lock(); e.running--; e.mu.Unlock() }, err
}

func (e *Engine) FilmInfo(_ context.Context, id int) (model.RawFilmInfo, error) {
	done, err := e.info()
	defer done()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, id)
	return e.Film[id], err
}

// Asked are the films that were asked about.
func (e *Engine) Asked() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]int(nil), e.asked...)
}

func (e *Engine) SeriesInfo(_ context.Context, id int) (model.RawSeriesInfo, error) {
	done, err := e.info()
	defer done()
	e.mu.Lock()
	defer e.mu.Unlock()
	info, ok := e.Info[id]
	if !ok && err == nil {
		err = model.ErrGone
	}
	return info, err
}

// Find is catalog.Finder: the rows of this name.
func (e *Engine) Find(_ context.Context, kind model.TitleKind, name string) ([]model.ListedRow, error) {
	if err := e.call("find"); err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Blind {
		return nil, fmt.Errorf("no key: %w", model.ErrUnavailable)
	}
	var found []model.ListedRow
	for _, r := range e.Films_ {
		if kind == model.Film && r.Name == name {
			found = append(found, model.ListedRow{ID: r.ID, Year: r.Year})
		}
	}
	for _, r := range e.Series_ {
		if kind == model.Show && r.Name == name {
			year, _ := strconv.Atoi(r.ReleaseDate)
			found = append(found, model.ListedRow{ID: r.ID, Year: year})
		}
	}
	return found, nil
}

// Files is catalog.Filer. Fail["files"] is an engine that cannot say.
func (e *Engine) Files(ctx context.Context, src, _ model.SourceID) ([]model.File, error) {
	err := e.call("files")
	e.mu.Lock()
	files, ok, mute := slices.Clone(e.Held[src]), e.Held[src] != nil, e.Mute
	e.mu.Unlock()
	switch {
	case mute:
		<-ctx.Done()
		return nil, fmt.Errorf("no answer: %w", model.ErrUnavailable)
	case err != nil:
		return nil, err
	case !ok:
		return nil, fmt.Errorf("nothing under this number: %w", model.ErrGone)
	}
	return files, nil
}

// Renumber gives the films and shows that match other numbers: from on, one after the other.
func (e *Engine) Renumber(from int, match func(name string) bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	films := append([]model.RawFilm(nil), e.Films_...) // a reader may still have the old list
	for i := range films {
		if match(films[i].Name) {
			films[i].ID, from = from, from+1
		}
	}
	shows := append([]model.RawSeries(nil), e.Series_...)
	for i := range shows {
		if match(shows[i].Name) {
			info := e.Info[shows[i].ID]
			delete(e.Info, shows[i].ID)
			info.Episodes = append([]model.RawEpisode(nil), info.Episodes...)
			for k := range info.Episodes {
				info.Episodes[k].ID = from*10_000 + k
			}
			e.Info[from] = info
			shows[i].ID, from = from, from+1
		}
	}
	e.Films_, e.Series_ = films, shows
}

func (e *Engine) Guide(context.Context) (io.ReadCloser, error) {
	if err := e.call("guide"); err != nil {
		return nil, err
	}
	return io.NopCloser(strings.NewReader(e.XMLTV)), nil
}

func (e *Engine) Account(context.Context) (model.Account, error) {
	return model.Account{Status: "Active", MaxConnections: 1}, e.call("account")
}

// Channel adds a live row to a group.
func (e *Engine) Channel(group, name string, catchup int) {
	e.Live = append(e.Live, model.RawLive{ID: len(e.Live) + 1, Name: name, EPGID: fmt.Sprint("g", len(e.Live)+1), CategoryIDs: []string{e.category("live", group)}, Archive: catchup > 0, ArchiveDays: catchup})
}

// Movie adds a film row to a shelf, with a poster.
func (e *Engine) Movie(shelf, name string, year int, rating float32, added time.Time) {
	id := len(e.Films_) + 1
	e.Films_ = append(e.Films_, model.RawFilm{ID: id, Name: name, Year: year, Rating: rating, Icon: fmt.Sprintf("http://engine.test/art/%d.jpg", id), Added: added, CategoryIDs: []string{e.category("film", shelf)}, Ext: "mkv"})
}

// Show adds a series row with the episodes "season x count".
func (e *Engine) Show(shelf, name, genre string, seasons ...int) {
	id := len(e.Series_) + 1
	e.Series_ = append(e.Series_, model.RawSeries{ID: id, Name: name, Genre: genre, ReleaseDate: "2020", Rating: 8, RuntimeMin: 45, Cast: "Ada Marlow, Milo Quill", Director: "Nora Birch", Plot: "What " + name + " is about, in short.",
		Modified: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Backdrops: []string{fmt.Sprintf("http://engine.test/wide/%d.jpg", id)}, Cover: fmt.Sprintf("http://engine.test/cover/%d.jpg", id), CategoryIDs: []string{e.category("series", shelf)}})
	var info model.RawSeriesInfo
	info.Series.Plot = "What " + name + " is about."
	for s, n := range seasons {
		for k := 1; k <= n; k++ {
			info.Episodes = append(info.Episodes, model.RawEpisode{ID: id*10000 + s*100 + k, Season: s + 1, Number: k, Title: fmt.Sprintf("Part %d of %d", k, s+1), RuntimeSec: 2700, Ext: "mkv"})
		}
	}
	e.Info[id] = info
}

func (e *Engine) category(kind, name string) string {
	for _, c := range e.Categories[kind] {
		if c.Name == name {
			return c.ID
		}
	}
	id := fmt.Sprint(kind, len(e.Categories[kind])+1)
	e.Categories[kind] = append(e.Categories[kind], model.RawCategory{ID: id, Name: name})
	return id
}

// Program adds a guide entry to the channel that was added n-th.
func (e *Engine) Program(n int, title string, start, stop time.Time) {
	e.Entry(n, title, "", start, stop)
}

// Entry is Program with more XMLTV elements inside, such as a rating.
func (e *Engine) Entry(n int, title, inner string, start, stop time.Time) {
	const stamp = "20060102150405 -0700"
	if e.XMLTV == "" {
		e.XMLTV = `<?xml version="1.0" encoding="UTF-8"?><tv></tv>`
	}
	p := fmt.Sprintf(`<programme start="%s" stop="%s" channel="g%d"><title>%s</title><desc>About %s.</desc>%s</programme></tv>`, start.Format(stamp), stop.Format(stamp), n, title, title, inner)
	e.XMLTV = strings.Replace(e.XMLTV, "</tv>", p, 1)
}
