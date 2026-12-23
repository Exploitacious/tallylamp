package upstream

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func action(name string) url.Values { return url.Values{"action": {name}} }

type categoryRow struct {
	ID   flex.String `json:"category_id"`
	Name flex.String `json:"category_name"`
}

func (c *Client) categories(ctx context.Context, op, name string) ([]model.RawCategory, error) {
	body, err := c.call(ctx, op, "player_api.php", action(name))
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var out []model.RawCategory
	err = streamRows(ctx, body, op, func(r *categoryRow) error {
		if len(out) == maxCategories {
			return tooLarge(op)
		}
		if id := clean(r.ID, maxName); id != "" {
			out = append(out, model.RawCategory{ID: id, Name: clean(r.Name, maxName)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// LiveCategories implements model.Lister.
func (c *Client) LiveCategories(ctx context.Context) ([]model.RawCategory, error) {
	return c.categories(ctx, "upstream: live categories", "get_live_categories")
}

// FilmCategories implements model.Lister.
func (c *Client) FilmCategories(ctx context.Context) ([]model.RawCategory, error) {
	return c.categories(ctx, "upstream: film categories", "get_vod_categories")
}

// SeriesCategories implements model.Lister.
func (c *Client) SeriesCategories(ctx context.Context) ([]model.RawCategory, error) {
	return c.categories(ctx, "upstream: series categories", "get_series_categories")
}

func categoryIDs(one flex.String, many flex.List) []string {
	if len(many) == 0 && one != "" {
		many = flex.List{string(one)}
	}
	for i, id := range many {
		many[i] = clean(flex.String(id), maxName) // as in categories
	}
	return many
}

type liveRow struct {
	ID          flex.Int    `json:"stream_id"`
	Num         flex.Int    `json:"num"`
	Name        flex.String `json:"name"`
	Icon        flex.String `json:"stream_icon"`
	EPGID       flex.String `json:"epg_channel_id"`
	CategoryID  flex.String `json:"category_id"`
	CategoryIDs flex.List   `json:"category_ids"`
	Archive     flex.Bool   `json:"tv_archive"`
	ArchiveDays flex.Int    `json:"tv_archive_duration"`
	Adult       flex.Bool   `json:"is_adult"`
	Added       flex.Int    `json:"added"`
}

// LiveStreams implements model.Lister. It returns fn's first error unchanged.
func (c *Client) LiveStreams(ctx context.Context, fn func(model.RawLive) error) error {
	const op = "upstream: live list"
	body, err := c.call(ctx, op, "player_api.php", action("get_live_streams"))
	if err != nil {
		return err
	}
	defer body.Close()
	return streamRows(ctx, body, op, func(r *liveRow) error {
		if r.ID <= 0 {
			return nil // nothing could ever open it
		}
		return fn(model.RawLive{
			ID:          int(r.ID),
			Num:         int(r.Num),
			Name:        clean(r.Name, maxName),
			Icon:        clean(r.Icon, maxURL),
			EPGID:       clean(r.EPGID, maxName),
			CategoryIDs: categoryIDs(r.CategoryID, r.CategoryIDs),
			Archive:     bool(r.Archive),
			ArchiveDays: bounded(int64(r.ArchiveDays), 0, 60),
			Adult:       bool(r.Adult),
			Added:       unix(int64(r.Added)),
		})
	})
}

type filmRow struct {
	ID          flex.Int    `json:"stream_id"`
	Name        flex.String `json:"name"`
	Icon        flex.String `json:"stream_icon"`
	Rating      flex.Float  `json:"rating"`
	Rating5     flex.Float  `json:"rating_5based"`
	Year        flex.String `json:"year"`
	ReleaseDate flex.String `json:"release_date"`
	Added       flex.Int    `json:"added"`
	CategoryID  flex.String `json:"category_id"`
	CategoryIDs flex.List   `json:"category_ids"`
	Ext         flex.String `json:"container_extension"`
	Adult       flex.Bool   `json:"is_adult"`
	Plot        flex.String `json:"plot"`
	Description flex.String `json:"description"`
	Genre       flex.String `json:"genre"`
	Cast        flex.String `json:"cast"`
	Director    flex.String `json:"director"`
	TMDB        flex.String `json:"tmdb_id"`
	TMDBAlt     flex.String `json:"tmdb"`
}

// Films implements model.Lister. It returns fn's first error unchanged.
func (c *Client) Films(ctx context.Context, categoryID string, fn func(model.RawFilm) error) error {
	const op = "upstream: film list"
	params := action("get_vod_streams")
	if categoryID != "" {
		params.Set("category_id", categoryID)
	}
	body, err := c.call(ctx, op, "player_api.php", params)
	if err != nil {
		return err
	}
	defer body.Close()
	return streamRows(ctx, body, op, func(r *filmRow) error {
		if r.ID <= 0 {
			return nil
		}
		return fn(model.RawFilm{
			ID:          int(r.ID),
			Name:        clean(r.Name, maxName),
			Icon:        clean(r.Icon, maxURL),
			Rating:      rating(r.Rating, r.Rating5),
			Year:        year(clean(r.Year, 16), clean(r.ReleaseDate, 32)),
			Added:       unix(int64(r.Added)),
			CategoryIDs: categoryIDs(r.CategoryID, r.CategoryIDs),
			Ext:         ext(r.Ext),
			Adult:       bool(r.Adult),
			Plot:        first(maxPlot, r.Plot, r.Description),
			Genre:       clean(r.Genre, maxLine),
			Cast:        clean(r.Cast, maxLine),
			Director:    clean(r.Director, maxName),
			TMDB:        tmdb(r.TMDB, r.TMDBAlt),
		})
	})
}

type seriesRow struct {
	ID            flex.Int    `json:"series_id"`
	Name          flex.String `json:"name"`
	Cover         flex.String `json:"cover"`
	Backdrops     flex.List   `json:"backdrop_path"`
	Plot          flex.String `json:"plot"`
	Description   flex.String `json:"description"`
	Genre         flex.String `json:"genre"`
	Cast          flex.String `json:"cast"`
	Director      flex.String `json:"director"`
	ReleaseDate   flex.String `json:"release_date"`
	ReleaseDateJS flex.String `json:"releaseDate"`
	Year          flex.String `json:"year"`
	Rating        flex.Float  `json:"rating"`
	Rating5       flex.Float  `json:"rating_5based"`
	RunTime       flex.Int    `json:"episode_run_time"`
	Modified      flex.Int    `json:"last_modified"`
	CategoryID    flex.String `json:"category_id"`
	CategoryIDs   flex.List   `json:"category_ids"`
	TMDB          flex.String `json:"tmdb_id"`
	TMDBAlt       flex.String `json:"tmdb"`
}

func (r *seriesRow) series(id int) model.RawSeries {
	var backdrops []string
	for _, b := range r.Backdrops {
		if u := clean(flex.String(b), maxURL); u != "" {
			backdrops = append(backdrops, u)
		}
	}
	return model.RawSeries{
		ID:          id,
		Name:        clean(r.Name, maxName),
		Cover:       clean(r.Cover, maxURL),
		Backdrops:   backdrops,
		Plot:        first(maxPlot, r.Plot, r.Description),
		Genre:       clean(r.Genre, maxLine),
		Cast:        clean(r.Cast, maxLine),
		Director:    clean(r.Director, maxName),
		ReleaseDate: first(32, r.ReleaseDate, r.ReleaseDateJS, r.Year),
		Rating:      rating(r.Rating, r.Rating5),
		RuntimeMin:  bounded(int64(r.RunTime), 0, 1000),
		Modified:    unix(int64(r.Modified)),
		CategoryIDs: categoryIDs(r.CategoryID, r.CategoryIDs),
		TMDB:        tmdb(r.TMDB, r.TMDBAlt),
	}
}

// Series implements model.Lister. It returns fn's first error unchanged.
func (c *Client) Series(ctx context.Context, categoryID string, fn func(model.RawSeries) error) error {
	const op = "upstream: series list"
	params := action("get_series")
	if categoryID != "" {
		params.Set("category_id", categoryID)
	}
	body, err := c.call(ctx, op, "player_api.php", params)
	if err != nil {
		return err
	}
	defer body.Close()
	return streamRows(ctx, body, op, func(r *seriesRow) error {
		if r.ID <= 0 {
			return nil
		}
		return fn(r.series(int(r.ID)))
	})
}

func ext(s flex.String) string {
	if s == "" {
		return ""
	}
	e, ok := cleanExt(string(s))
	if !ok {
		return ""
	}
	return e
}

func tmdb(a, b flex.String) string {
	if v := first(20, a, b); v != "0" {
		return v
	}
	return ""
}

func rating(ten, five flex.Float) float32 {
	v := float64(ten)
	if v <= 0 {
		v = float64(five) * 2
	}
	return float32(min(max(v, 0), 10))
}

// year takes the listed year, else the start of the release date.
func year(listed, released string) int {
	for _, s := range []string{listed, released} {
		if len(s) < 4 {
			continue
		}
		if y, err := strconv.Atoi(s[:4]); err == nil && y >= 1870 && y <= 2100 {
			return y
		}
	}
	return 0
}

func bounded(v, lo, hi int64) int { return int(min(max(v, lo), hi)) }

// unix turns a listed time into a time, zero when there is none.
func unix(v int64) time.Time {
	if v <= 0 || v > 1<<40 {
		return time.Time{}
	}
	return time.Unix(v, 0).UTC()
}
