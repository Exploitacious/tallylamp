package upstream

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

type filmInfoRow struct {
	Plot         flex.String `json:"plot"`
	Description  flex.String `json:"description"`
	Overview     flex.String `json:"overview"`
	Genre        flex.String `json:"genre"`
	Cast         flex.String `json:"cast"`
	Actors       flex.String `json:"actors"`
	Director     flex.String `json:"director"`
	TMDB         flex.String `json:"tmdb_id"`
	TMDBAlt      flex.String `json:"tmdb"`
	ReleaseDate  flex.String `json:"release_date"`
	ReleaseDate2 flex.String `json:"releasedate"`
	ReleaseDate3 flex.String `json:"releaseDate"`
	Trailer      flex.String `json:"youtube_trailer"`
	TrailerAlt   flex.String `json:"trailer"`
	DurationSecs flex.Int    `json:"duration_secs"`
	Duration     flex.String `json:"duration"`
	Backdrops    flex.List   `json:"backdrop_path"`
	Image        flex.String `json:"movie_image"`
	Cover        flex.String `json:"cover_big"`
	Bitrate      flex.Float  `json:"bitrate"`
	probe
}

// FilmInfo implements model.Lister.
func (c *Client) FilmInfo(ctx context.Context, id int) (model.RawFilmInfo, error) {
	const op = "upstream: film info"
	params := action("get_vod_info")
	params.Set("vod_id", strconv.Itoa(id))
	body, err := c.call(ctx, op, "player_api.php", params)
	if err != nil {
		return model.RawFilmInfo{}, err
	}
	defer body.Close()
	var in struct {
		Info  flex.Object[filmInfoRow] `json:"info"`
		Movie flex.Object[struct {
			Ext flex.String `json:"container_extension"`
		}] `json:"movie_data"`
	}
	if err := decodeObject(body, op, &in); err != nil {
		return model.RawFilmInfo{}, err
	}
	if !in.Info.OK && !in.Movie.OK {
		return model.RawFilmInfo{}, &neterr.Error{Op: op, Why: "no such title", Kind: model.ErrGone}
	}
	r := &in.Info.V
	out := model.RawFilmInfo{
		Plot:        first(maxPlot, r.Plot, r.Description, r.Overview),
		Genre:       clean(r.Genre, maxLine),
		Cast:        first(maxLine, r.Cast, r.Actors),
		Director:    clean(r.Director, maxName),
		TMDB:        tmdb(r.TMDB, r.TMDBAlt),
		ReleaseDate: first(32, r.ReleaseDate, r.ReleaseDate2, r.ReleaseDate3),
		Trailer:     first(maxURL, r.Trailer, r.TrailerAlt),
		RuntimeSec:  runtime(r.DurationSecs, r.Duration),
		Poster:      first(maxURL, r.Image, r.Cover),
		Ext:         ext(in.Movie.V.Ext),
		Kbps:        kbps(float64(r.Bitrate)),
	}
	out.Facts = r.facts(out.Kbps, out.RuntimeSec)
	if out.RuntimeSec == 0 && out.Facts != nil {
		out.RuntimeSec = out.Facts.Seconds
	}
	for _, b := range r.Backdrops {
		if u := clean(flex.String(b), maxURL); u != "" {
			out.Backdrops = append(out.Backdrops, u)
		}
	}
	return out, nil
}

// runtime reads seconds, else "01:42:10".
func runtime(secs flex.Int, clock flex.String) int {
	if secs > 0 {
		return bounded(int64(secs), 0, 200_000)
	}
	total := 0
	for part := range strings.SplitSeq(clean(clock, 16), ":") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 100_000 {
			return 0
		}
		total = total*60 + n
	}
	if !strings.Contains(string(clock), ":") {
		return 0
	}
	return min(total, 200_000)
}

// kbps accepts kbit/s, which the protocol means, and bit/s, which some send.
func kbps(v float64) int {
	if v > 400_000 {
		v /= 1000
	}
	if v <= 0 || v > 400_000 {
		return 0
	}
	return int(v)
}

type episodeInfo struct {
	Name         flex.String `json:"name"`
	Plot         flex.String `json:"plot"`
	Overview     flex.String `json:"overview"`
	Description  flex.String `json:"description"`
	AirDate      flex.String `json:"air_date"`
	ReleaseDate  flex.String `json:"release_date"`
	ReleaseDate2 flex.String `json:"releasedate"`
	DurationSecs flex.Int    `json:"duration_secs"`
	Duration     flex.String `json:"duration"`
	Image        flex.String `json:"movie_image"`
	Cover        flex.String `json:"cover_big"`
	Bitrate      flex.Float  `json:"bitrate"`
	probe
}

type episodeRow struct {
	ID          flex.Int                 `json:"id"`
	Season      *flex.Int                `json:"season"`
	Number      flex.Int                 `json:"episode_num"`
	Title       flex.String              `json:"title"`
	Plot        flex.String              `json:"plot"`
	Description flex.String              `json:"description"`
	Image       flex.String              `json:"movie_image"`
	Ext         flex.String              `json:"container_extension"`
	Added       flex.Int                 `json:"added"`
	Info        flex.Object[episodeInfo] `json:"info"`
}

// SeriesInfo implements model.Lister. Episodes come back ordered by season and
// number, however the server nested them.
func (c *Client) SeriesInfo(ctx context.Context, id int) (model.RawSeriesInfo, error) {
	const op = "upstream: series info"
	params := action("get_series_info")
	params.Set("series_id", strconv.Itoa(id))
	body, err := c.call(ctx, op, "player_api.php", params)
	if err != nil {
		return model.RawSeriesInfo{}, err
	}
	defer body.Close()
	var in struct {
		Info     flex.Object[seriesRow] `json:"info"`
		Episodes jsontext.Value         `json:"episodes"`
	}
	if err := decodeObject(body, op, &in); err != nil {
		return model.RawSeriesInfo{}, err
	}
	out := model.RawSeriesInfo{Series: in.Info.V.series(id)}
	seen := map[int]bool{}
	if len(in.Episodes) > 0 {
		err := walkEpisodes(in.Episodes, -1, 0, func(e model.RawEpisode) {
			if !seen[e.ID] && len(out.Episodes) < maxEpisodes {
				seen[e.ID] = true
				out.Episodes = append(out.Episodes, e)
			}
		})
		if err != nil {
			return model.RawSeriesInfo{}, &neterr.Error{Op: op, Why: "unreadable episodes", Kind: model.ErrUnavailable}
		}
	}
	if !in.Info.OK && len(out.Episodes) == 0 {
		return model.RawSeriesInfo{}, &neterr.Error{Op: op, Why: "no such title", Kind: model.ErrGone}
	}
	slices.SortStableFunc(out.Episodes, func(a, b model.RawEpisode) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

const maxEpisodes = 10_000

// walkEpisodes finds episodes in whatever shape they came: an object of season
// arrays (usual), an array of arrays, a flat array, or objects of objects.
// season is the number suggested by the container, -1 when it suggests none.
func walkEpisodes(raw jsontext.Value, season, depth int, emit func(model.RawEpisode)) error {
	if depth > 3 {
		return nil
	}
	switch raw.Kind() {
	case '[':
		var items []jsontext.Value
		if err := json.Unmarshal(raw, &items, flex.Options); err != nil {
			return err
		}
		for _, item := range items {
			if err := walkEpisodes(item, season, depth+1, emit); err != nil {
				return err
			}
		}
	case '{':
		var row episodeRow
		if err := json.Unmarshal(raw, &row, flex.Options); err != nil {
			return err
		}
		if row.ID > 0 {
			emit(row.episode(season))
			return nil
		}
		var members map[string]jsontext.Value
		if err := json.Unmarshal(raw, &members, flex.Options); err != nil {
			return err
		}
		for name, item := range members {
			hint := season
			if n, err := strconv.Atoi(name); err == nil && depth == 0 && n >= 0 {
				hint = n
			}
			if err := walkEpisodes(item, hint, depth+1, emit); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *episodeRow) episode(hint int) model.RawEpisode {
	i := &r.Info.V
	season := 1
	switch {
	case r.Season != nil && *r.Season >= 0:
		season = int(*r.Season)
	case hint >= 0:
		season = hint
	}
	title := first(maxName, r.Title, i.Name)
	number := int(r.Number)
	if number <= 0 {
		number = numberInTitle(title)
	}
	secs := runtime(i.DurationSecs, i.Duration)
	facts := i.facts(kbps(float64(i.Bitrate)), secs)
	if secs == 0 && facts != nil {
		secs = facts.Seconds
	}
	return model.RawEpisode{
		Facts:      facts,
		ID:         int(r.ID),
		Season:     min(season, 10_000),
		Number:     min(max(number, 0), 100_000),
		Title:      title,
		Plot:       first(maxPlot, i.Plot, i.Overview, i.Description, r.Plot, r.Description),
		Aired:      date(first(32, i.AirDate, i.ReleaseDate, i.ReleaseDate2)),
		RuntimeSec: secs,
		Still:      first(maxURL, i.Image, i.Cover, r.Image),
		Ext:        ext(r.Ext),
		Added:      unix(int64(r.Added)),
	}
}

// numberInTitle reads the episode from "Show - S02E05 - Name".
func numberInTitle(title string) int {
	upper := strings.ToUpper(title)
	for i := 0; i+1 < len(upper); i++ {
		if upper[i] != 'E' || i == 0 || upper[i-1] < '0' || upper[i-1] > '9' {
			continue
		}
		j := i + 1
		for j < len(upper) && upper[j] >= '0' && upper[j] <= '9' && j-i <= 4 {
			j++
		}
		if n, err := strconv.Atoi(upper[i+1 : j]); err == nil {
			return n
		}
	}
	return 0
}

// date keeps a leading YYYY-MM-DD and nothing else.
func date(s string) string {
	if len(s) < 10 {
		return ""
	}
	if _, err := time.Parse(time.DateOnly, s[:10]); err != nil {
		return ""
	}
	return s[:10]
}
