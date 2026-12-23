// Package curatetest feeds the curator and the search index in tests and
// benchmarks: a synthetic catalog of any size, and a real one read from the
// player_api answers saved in a directory.
package curatetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// loose reads the numbers panels send as numbers, strings or nothing.
type loose string

func (l *loose) UnmarshalJSON(b []byte) error {
	s := string(b)
	if s == "null" {
		*l = ""
		return nil
	}
	if s[0] == '"' {
		return json.Unmarshal(b, (*string)(l))
	}
	*l = loose(s)
	return nil
}

func (l loose) int() int       { n, _ := strconv.Atoi(string(l)); return n }
func (l loose) float() float32 { f, _ := strconv.ParseFloat(string(l), 32); return float32(f) }
func (l loose) unix() time.Time {
	if n := l.int(); n > 0 {
		return time.Unix(int64(n), 0)
	}
	return time.Time{}
}

func ids(l []loose, one loose) []string {
	if len(l) == 0 && one != "" {
		return []string{string(one)}
	}
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = string(x)
	}
	return out
}

func read(dir, action string, v any) error {
	b, err := os.ReadFile(filepath.Join(dir, action+".json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	return nil
}

func categories(dir, action string) ([]model.RawCategory, error) {
	var rows []struct {
		ID   loose  `json:"category_id"`
		Name string `json:"category_name"`
	}
	if err := read(dir, action, &rows); err != nil {
		return nil, err
	}
	out := make([]model.RawCategory, len(rows))
	for i, r := range rows {
		out[i] = model.RawCategory{ID: string(r.ID), Name: r.Name}
	}
	return out, nil
}

// Load reads a directory with get_live_streams.json, get_vod_streams.json,
// get_series.json and their category files.
func Load(dir string) (curate.Input, error) {
	var in curate.Input
	var err error
	if in.LiveCategories, err = categories(dir, "get_live_categories"); err != nil {
		return in, err
	}
	if in.FilmCategories, err = categories(dir, "get_vod_categories"); err != nil {
		return in, err
	}
	if in.SeriesCategories, err = categories(dir, "get_series_categories"); err != nil {
		return in, err
	}
	var live []struct {
		ID      loose   `json:"stream_id"`
		Num     loose   `json:"num"`
		Name    string  `json:"name"`
		Icon    string  `json:"stream_icon"`
		EPG     loose   `json:"epg_channel_id"`
		Cat     loose   `json:"category_id"`
		Cats    []loose `json:"category_ids"`
		Archive loose   `json:"tv_archive"`
		Days    loose   `json:"tv_archive_duration"`
		Adult   loose   `json:"is_adult"`
		Added   loose   `json:"added"`
	}
	if err := read(dir, "get_live_streams", &live); err != nil {
		return in, err
	}
	for _, r := range live {
		in.Live = append(in.Live, model.RawLive{ID: r.ID.int(), Num: r.Num.int(), Name: r.Name, Icon: r.Icon, EPGID: string(r.EPG),
			CategoryIDs: ids(r.Cats, r.Cat), Archive: r.Archive.int() != 0, ArchiveDays: r.Days.int(), Adult: r.Adult.int() != 0, Added: r.Added.unix()})
	}
	live = nil
	var films []struct {
		ID       loose   `json:"stream_id"`
		Name     string  `json:"name"`
		Icon     string  `json:"stream_icon"`
		Rating   loose   `json:"rating"`
		Year     loose   `json:"year"`
		Added    loose   `json:"added"`
		Cat      loose   `json:"category_id"`
		Cats     []loose `json:"category_ids"`
		Ext      string  `json:"container_extension"`
		Adult    loose   `json:"is_adult"`
		Plot     string  `json:"plot"`
		Genre    string  `json:"genre"`
		Cast     string  `json:"cast"`
		Director string  `json:"director"`
		TMDB     loose   `json:"tmdb_id"`
	}
	if err := read(dir, "get_vod_streams", &films); err != nil {
		return in, err
	}
	for _, r := range films {
		in.Films = append(in.Films, model.RawFilm{ID: r.ID.int(), Name: r.Name, Icon: r.Icon, Rating: r.Rating.float(), Year: r.Year.int(),
			Added: r.Added.unix(), CategoryIDs: ids(r.Cats, r.Cat), Ext: strings.ToLower(r.Ext), Adult: r.Adult.int() != 0,
			Plot: r.Plot, Genre: r.Genre, Cast: r.Cast, Director: r.Director, TMDB: string(r.TMDB)})
	}
	films = nil
	var series []struct {
		ID        loose           `json:"series_id"`
		Name      string          `json:"name"`
		Cover     string          `json:"cover"`
		Backdrops json.RawMessage `json:"backdrop_path"`
		Plot      string          `json:"plot"`
		Genre     string          `json:"genre"`
		Cast      string          `json:"cast"`
		Director  string          `json:"director"`
		Released  string          `json:"release_date"`
		Rating    loose           `json:"rating"`
		Runtime   loose           `json:"episode_run_time"`
		Modified  loose           `json:"last_modified"`
		Cat       loose           `json:"category_id"`
		Cats      []loose         `json:"category_ids"`
		TMDB      loose           `json:"tmdb_id"`
	}
	if err := read(dir, "get_series", &series); err != nil {
		return in, err
	}
	for _, r := range series {
		var backdrops []string
		_ = json.Unmarshal(r.Backdrops, &backdrops) // some panels send a string or null: no backdrop then
		in.Series = append(in.Series, model.RawSeries{ID: r.ID.int(), Name: r.Name, Cover: r.Cover, Backdrops: backdrops, Plot: r.Plot,
			Genre: r.Genre, Cast: r.Cast, Director: r.Director, ReleaseDate: r.Released, Rating: r.Rating.float(), RuntimeMin: r.Runtime.int(),
			Modified: r.Modified.unix(), CategoryIDs: ids(r.Cats, r.Cat), TMDB: string(r.TMDB)})
	}
	return in, nil
}
