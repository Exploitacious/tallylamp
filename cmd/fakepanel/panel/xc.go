package panel

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// The answers copy the shapes Dispatcharr's Xtream output uses, including its
// habit of sending numbers as strings in some places.

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // a client gone mid-answer is its own report
}

// writeList streams a JSON array row by row, so 157,000 films need no buffer.
func writeList(w http.ResponseWriter, each func(yield func(any) bool)) {
	w.Header().Set("Content-Type", "application/json")
	bw := bufio.NewWriterSize(w, 64<<10)
	enc := json.NewEncoder(bw)
	bw.WriteByte('[')
	first := true
	each(func(v any) bool {
		if !first {
			bw.WriteByte(',')
		}
		first = false
		return enc.Encode(v) == nil
	})
	bw.WriteByte(']')
	_ = bw.Flush()
}

type obj = map[string]any

func (p *Panel) playerAPI(w http.ResponseWriter, r *http.Request) {
	q := r.FormValue
	account, ok := p.account(q("username"), q("password"))
	if !ok {
		writeJSON(w, http.StatusUnauthorized, obj{"error": "Invalid credentials"})
		return
	}
	if f := p.fault("api"); f != nil {
		if f.Mode == "stall" {
			select {
			case <-r.Context().Done():
			case <-time.After(stallLimit):
			}
			return
		}
		if f.Mode == "slow" {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(f.after(5 * time.Second)):
			}
		} else if refuse(w, f) {
			return
		}
	}
	categoryID, _ := strconv.Atoi(q("category_id"))
	want := func(c *catalog.Category) bool { return categoryID == 0 || c.ID == categoryID }
	root := base(r)

	switch q("action") {
	case "get_live_categories":
		categories(w, p.cat.LiveCategories)
	case "get_vod_categories":
		categories(w, p.cat.FilmCategories)
	case "get_series_categories":
		categories(w, p.cat.SeriesCategories)
	case "get_live_streams":
		writeList(w, func(yield func(any) bool) {
			for _, ch := range p.cat.Channels {
				if want(ch.Cat) && !yield(p.liveEntry(root, ch)) {
					return
				}
			}
		})
	case "get_vod_streams":
		writeList(w, func(yield func(any) bool) {
			for i, m := range p.cat.Movies {
				if want(m.Cat) && !p.isGone(m.ID) && !yield(p.movieEntry(root, i+1, m)) {
					return
				}
			}
		})
	case "get_series":
		writeList(w, func(yield func(any) bool) {
			for i, s := range p.cat.Series {
				if want(s.Cat) && !yield(p.seriesEntry(root, i+1, s)) {
					return
				}
			}
		})
	case "get_vod_info":
		id, _ := strconv.Atoi(q("vod_id"))
		// The provider knows its files by its own numbers, and nothing of what the engine did with them.
		if account == providerUser {
			if m := p.cat.Movie(id); m != nil {
				writeJSON(w, http.StatusOK, p.movieInfo(root, m))
				return
			}
		} else if m := p.film(id); m != nil {
			out := p.movieInfo(root, p.cat.Movie(p.files(m.ID)[0])) // about the file it would hand out
			p.asked(m, account)
			writeJSON(w, http.StatusOK, out)
			return
		}
		writeJSON(w, http.StatusNotFound, obj{"error": "not found"})
	case "get_series_info":
		id, _ := strconv.Atoi(q("series_id"))
		if id, ok := p.real("series", id); ok {
			if s := p.cat.SeriesRow(id); s != nil {
				writeJSON(w, http.StatusOK, p.seriesInfo(root, s))
				return
			}
		}
		writeJSON(w, http.StatusNotFound, obj{"error": "not found"})
	case "get_short_epg", "get_simple_data_table":
		id, _ := strconv.Atoi(q("stream_id"))
		ch := p.cat.Channel(id)
		if ch == nil {
			writeJSON(w, http.StatusNotFound, obj{"error": "not found"})
			return
		}
		limit := 0
		if q("action") == "get_short_epg" {
			limit, _ = strconv.Atoi(q("limit"))
			if limit <= 0 {
				limit = 4
			}
		}
		writeJSON(w, http.StatusOK, obj{"epg_listings": p.listings(ch, limit)})
	default:
		writeJSON(w, http.StatusOK, p.accountInfo(r, account, q("password")))
	}
}

func (p *Panel) accountInfo(r *http.Request, user, password string) obj {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, "80"
	}
	active, _, _ := p.line.snapshot()
	now := time.Now().UTC()
	ends, most := now.AddDate(0, 3, 0), p.line.max
	if p.cfg.ExpiresIn != 0 {
		ends = now.AddDate(0, 0, p.cfg.ExpiresIn)
	}
	if p.cfg.Connections > 0 {
		most = p.cfg.Connections
	}
	return obj{
		"user_info": obj{
			"username": user, "password": password, "message": "Tallylamp fakepanel", "auth": 1,
			"status": "Active", "exp_date": strconv.FormatInt(ends.Unix(), 10),
			"is_trial": "0", "active_cons": strconv.Itoa(len(active)), "max_connections": strconv.Itoa(most),
			"allowed_output_formats": []string{"ts"},
		},
		"server_info": obj{
			"url": host, "port": port, "https_port": "443", "server_protocol": "http", "rtmp_port": "0",
			"timezone": "UTC", "timestamp_now": now.Unix(), "time_now": now.Format("2006-01-02 15:04:05"),
			"process": true,
		},
	}
}

func categories(w http.ResponseWriter, list []*catalog.Category) {
	writeList(w, func(yield func(any) bool) {
		for _, c := range list {
			if !yield(obj{"category_id": strconv.Itoa(c.ID), "category_name": c.Name, "parent_id": 0}) {
				return
			}
		}
	})
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func logoURL(root string, ch *catalog.Channel) any {
	if ch.NoIcon {
		return nil
	}
	return fmt.Sprintf("%s/api/channels/logos/%d/cache/", root, ch.Brand.LogoID)
}

func (p *Panel) liveEntry(root string, ch *catalog.Channel) obj {
	return obj{
		"num": ch.Num, "name": p.name(ch), "stream_type": "live", "stream_id": ch.ID,
		"stream_icon": logoURL(root, ch), "epg_channel_id": strconv.Itoa(ch.Num),
		"added": strconv.FormatInt(p.cat.Now.AddDate(0, -2, 0).Unix(), 10), "is_adult": flag(ch.Adult),
		"category_id": strconv.Itoa(ch.Cat.ID), "category_ids": []int{ch.Cat.ID}, "custom_sid": "",
		"tv_archive": flag(ch.ArchiveDays > 0), "direct_source": "", "tv_archive_duration": ch.ArchiveDays,
	}
}

// moviePoster is the image URL of a film row; copies of a film share its hash.
func moviePoster(root string, m *catalog.Movie) string {
	if m.NoPoster {
		return ""
	}
	return fmt.Sprintf("%s/api/vod/movies/%d/image/?kind=movie_image&v=%s", root, m.ID, m.Film.Art)
}

func seriesCover(root string, s *catalog.Series) string {
	if s.NoCover {
		return ""
	}
	return fmt.Sprintf("%s/api/vod/series/%d/image/?kind=movie_image&v=%s", root, s.ID, s.Show.Art)
}

func seriesBackdrop(root string, s *catalog.Series) []string {
	// A few rows have none.
	if s.ID%12 == 0 {
		return []string{}
	}
	return []string{fmt.Sprintf("%s/api/vod/series/%d/image/?kind=backdrop&index=0&v=%s", root, s.ID, catalog.ArtHash("backdrop", s.Show.Art))}
}

func five(rating string) float64 {
	f, _ := strconv.ParseFloat(rating, 64)
	return float64(int(f*50+0.5)) / 100
}

func yearValue(y int) any {
	if y == 0 {
		return ""
	}
	return y
}

func (p *Panel) movieEntry(root string, num int, m *catalog.Movie) obj {
	return obj{
		"num": num, "name": m.Name, "stream_type": "movie", "stream_id": p.number("movie", m.ID),
		"stream_icon": orNull(moviePoster(root, m)), "rating": m.Rating, "rating_5based": five(m.Rating),
		"added": strconv.FormatInt(m.Added, 10), "is_adult": flag(m.Adult), "tmdb_id": tmdbNumber(m.Film.Art), "imdb_id": "",
		"trailer": "", "plot": "", "genre": "", "year": yearValue(m.Year), "director": "", "cast": "",
		"release_date": "", "category_id": strconv.Itoa(m.Cat.ID), "category_ids": []int{m.Cat.ID},
		"container_extension": m.Ext, "custom_sid": nil, "direct_source": "",
	}
}

func releaseDate(sh *catalog.Show) string {
	if sh.Year == 0 {
		return ""
	}
	return strconv.Itoa(sh.Year)
}

// trailer is a video id of the length YouTube has, for about half of the titles; nothing is behind it.
func trailer(art string) string {
	if art[0] > '7' {
		return ""
	}
	return "tl-" + art
}

func (p *Panel) seriesEntry(root string, num int, s *catalog.Series) obj {
	sh := s.Show
	plot, castList := sh.Plot, strings.Join(sh.Cast, ", ")
	if s.ID%9 == 0 {
		plot, castList = "", ""
	}
	return obj{
		"num": num, "name": s.Name, "series_id": p.number("series", s.ID), "cover": orNull(seriesCover(root, s)),
		"plot": plot, "cast": castList, "director": sh.Director, "genre": catalog.GenreList(sh.Genre, sh.Second),
		"release_date": releaseDate(sh), "releaseDate": releaseDate(sh),
		"last_modified": strconv.FormatInt(s.Modified, 10), "rating": s.Rating,
		"rating_5based": strconv.FormatFloat(five(s.Rating), 'f', -1, 64), "backdrop_path": seriesBackdrop(root, s),
		"youtube_trailer": trailer(sh.Art), "episode_run_time": strconv.Itoa(sh.Runtime),
		"category_id": strconv.Itoa(s.Cat.ID), "category_ids": []int{s.Cat.ID}, "tmdb_id": tmdbNumber(sh.Art), "imdb_id": "",
	}
}

func clockDuration(secs int) string {
	return fmt.Sprintf("%02d:%02d:%02d", secs/3600, secs/60%60, secs%60)
}

func (p *Panel) movieInfo(root string, m *catalog.Movie) obj {
	f, reel := m.Film, p.MovieReel(m)
	secs := p.oddLength(m.ID, int(reel.Duration.Seconds()))
	row := m.ID
	if m.Reel != "" {
		row = 1 // the ones to compare by are looked at properly
	}
	video, audio := probed(reel, row)
	cover := orNull(moviePoster(root, m))
	backdrop := []string{fmt.Sprintf("%s/api/vod/movies/%d/image/?kind=backdrop&index=0&v=%s", root, m.ID, catalog.ArtHash("backdrop", f.Art))}
	return obj{
		"info": obj{
			"name": f.Title, "o_name": f.Title, "cover_big": cover, "movie_image": cover, "cover": cover,
			"description": f.Plot, "plot": f.Plot, "year": yearValue(f.Year), "release_date": fmt.Sprintf("%d-06-15", f.Year),
			"genre": catalog.GenreList(f.Genre, f.Second), "director": f.Director, "actors": strings.Join(f.Cast, ", "),
			"cast": strings.Join(f.Cast, ", "), "country": "", "rating": m.Rating, "imdb_id": "", "tmdb_id": tmdbNumber(f.Art),
			"youtube_trailer": trailer(f.Art), "backdrop_path": backdrop, "bitrate": reel.Kbps,
			"duration_secs": secs, "duration": clockDuration(secs),
			"video": video, "audio": audio,
		},
		"movie_data": obj{
			"stream_id": m.ID, "name": m.Name, "added": strconv.FormatInt(m.Added, 10),
			"category_id": strconv.Itoa(m.Cat.ID), "category_ids": []int{m.Cat.ID},
			"container_extension": m.Ext, "custom_sid": "", "direct_source": "",
		},
	}
}

func (p *Panel) seriesInfo(root string, s *catalog.Series) obj {
	sh := s.Show
	episodes := obj{}
	bySeason := map[int][]obj{}
	for _, e := range p.cat.Episodes(s) {
		if p.isLost(sh.Art, e.Season, e.Number) {
			continue
		}
		reel := p.EpisodeReel(s, e)
		secs := int(reel.Duration.Seconds())
		video, audio := probed(reel, e.ID)
		still := ""
		secs = p.oddLength(e.ID, secs)
		if !e.NoStill {
			still = fmt.Sprintf("%s/api/vod/episodes/%d/image/?kind=movie_image&v=%s", root, e.ID, e.StillArt)
		}
		bySeason[e.Season] = append(bySeason[e.Season], obj{
			"id": p.number("episode", e.ID), "season": e.Season, "episode_num": e.Number, "title": e.Title,
			"container_extension": e.Ext, "added": strconv.FormatInt(e.Added, 10), "custom_sid": nil, "direct_source": "",
			"info": obj{
				"id": e.ID, "name": e.Name, "overview": e.Plot, "air_date": e.Aired, "release_date": e.Aired,
				"movie_image": orNull(still), "duration_secs": secs, "duration": clockDuration(secs),
				"video": video, "audio": audio,
				"bitrate": reel.Kbps, "rating": float32(0), "crew": "", "directed_by": "", "imdb_id": "", "backdrop_path": []string{},
			},
		})
	}
	seasonList := []obj{}
	var numbers []int
	for n := range bySeason {
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	if s.Unnumbered {
		all := []obj{}
		for _, n := range numbers {
			for _, e := range bySeason[n] {
				e["season"], e["episode_num"] = nil, ""
				all = append(all, e)
			}
		}
		numbers, episodes[""] = nil, all
	}
	for _, n := range numbers {
		seasonList = append(seasonList, obj{"season_number": n, "name": fmt.Sprintf("Season %d", n)})
		episodes[strconv.Itoa(n)] = bySeason[n]
	}
	return obj{
		"seasons": seasonList,
		"info": obj{
			"name": s.Name, "cover": orNull(seriesCover(root, s)), "plot": sh.Plot, "cast": strings.Join(sh.Cast, ", "),
			"director": sh.Director, "genre": catalog.GenreList(sh.Genre, sh.Second),
			"release_date": releaseDate(sh), "releaseDate": releaseDate(sh), "added": strconv.FormatInt(s.Added, 10),
			"last_modified": strconv.FormatInt(s.Modified, 10), "rating": s.Rating,
			"rating_5based": strconv.FormatFloat(five(s.Rating), 'f', -1, 64), "backdrop_path": seriesBackdrop(root, s),
			"youtube_trailer": trailer(sh.Art), "imdb": "", "tmdb": tmdbNumber(sh.Art), "episode_run_time": strconv.Itoa(sh.Runtime),
			"category_id": strconv.Itoa(s.Cat.ID), "category_ids": []int{s.Cat.ID},
		},
		"episodes": episodes,
	}
}

// oddLength is how long an awkward provider says a film is: often nothing, or less than that.
func (p *Panel) oddLength(id, secs int) int {
	if p.cat.Awkward {
		switch id % 4 {
		case 0:
			return 0
		case 1:
			return -secs
		}
	}
	return secs
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// listings is get_short_epg and get_simple_data_table. limit 0 is everything.
func (p *Panel) listings(ch *catalog.Channel, limit int) []obj {
	from, to := p.cat.GuideWindow()
	now := time.Now()
	if limit > 0 {
		from = now
	}
	out := []obj{}
	const layout = "2006-01-02 15:04:05"
	p.programmes(ch, from, to, func(e catalog.Programme) {
		if limit > 0 && len(out) >= limit {
			return
		}
		archived := ch.ArchiveDays > 0 && e.Stop.Before(now) && e.Start.After(now.AddDate(0, 0, -ch.ArchiveDays))
		out = append(out, obj{
			"id": strconv.FormatInt(e.Start.Unix(), 10), "epg_id": strconv.Itoa(ch.Num), "title": b64(e.Title), "lang": "",
			"start": e.Start.UTC().Format(layout), "end": e.Stop.UTC().Format(layout), "description": b64(e.Desc),
			"channel_id": strconv.Itoa(ch.Num), "start_timestamp": strconv.FormatInt(e.Start.Unix(), 10),
			"stop_timestamp": strconv.FormatInt(e.Stop.Unix(), 10), "stream_id": strconv.Itoa(ch.ID),
			"now_playing": flag(!e.Start.After(now) && e.Stop.After(now)), "has_archive": flag(archived),
		})
	})
	return out
}

// playlist is get.php: the live rows as M3U.
func (p *Panel) playlist(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	user, pass := q.Get("username"), q.Get("password")
	if _, ok := p.account(user, pass); !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	root := base(r)
	w.Header().Set("Content-Type", "audio/x-mpegurl")
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "#EXTM3U url-tvg=\"%s/xmltv.php?username=%s&password=%s\"\n", root, user, pass)
	quote := strings.NewReplacer(`"`, "'", "\n", " ")
	for _, ch := range p.cat.Channels {
		name := quote.Replace(p.name(ch))
		logo := ""
		if !ch.NoIcon {
			logo = fmt.Sprintf("%s/api/channels/logos/%d/cache/", root, ch.Brand.LogoID)
		}
		fmt.Fprintf(bw, "#EXTINF:-1 tvg-id=\"%d\" tvg-name=\"%s\" tvg-logo=\"%s\" group-title=\"%s\",%s\n%s/live/%s/%s/%d.ts\n",
			ch.Num, name, logo, quote.Replace(ch.Cat.Name), name, root, user, pass, ch.ID)
	}
	_ = bw.Flush()
}
