package upstream

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Every field in the wrong type at least once.
const messyLive = "\xef\xbb\xbf" + `[
 {"num":1,"name":"##### NEWS #####","stream_id":10,"stream_icon":null,"epg_channel_id":1,"added":"1700000000","is_adult":0,"category_id":"7","category_ids":[7],"tv_archive":0,"tv_archive_duration":0},
 {"num":"2","name":"  XX - Harbor One HD\u0007 ","stream_id":"11","stream_icon":false,"epg_channel_id":null,"added":1700000000,"is_adult":"1","category_id":7,"category_ids":null,"tv_archive":"1","tv_archive_duration":"3","name":"XX - Harbor One FHD"},
 null, false, "junk", [1,2],
 {"num":3,"name":{"odd":true},"stream_id":12,"category_ids":["8",9],"tv_archive":true,"tv_archive_duration":99999},
 {"num":4,"name":"no id","stream_id":""}
]`

func TestLiveStreamsTolerateEveryType(t *testing.T) {
	c := serve(t, map[string]string{"get_live_streams": messyLive})
	var got []model.RawLive
	if err := c.LiveStreams(context.Background(), func(r model.RawLive) error { got = append(got, r); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("rows = %d: %+v", len(got), got)
	}
	if got[0].Icon != "" || got[0].EPGID != "1" || got[0].Added.Unix() != 1700000000 {
		t.Errorf("first row: %+v", got[0])
	}
	b := got[1]
	if b.ID != 11 || b.Num != 2 || b.Name != "XX - Harbor One FHD" || !b.Adult || !b.Archive || b.ArchiveDays != 3 ||
		!reflect.DeepEqual(b.CategoryIDs, []string{"7"}) || b.Icon != "" {
		t.Errorf("second row: %+v", b)
	}
	if got[2].Name != "" || got[2].ArchiveDays != 60 || !reflect.DeepEqual(got[2].CategoryIDs, []string{"8", "9"}) {
		t.Errorf("third row: %+v", got[2])
	}
}

func TestFilmsAndSeriesRows(t *testing.T) {
	c := serve(t, map[string]string{
		// Some panels answer with an object keyed by position.
		"get_vod_streams": `{"1":{"stream_id":5,"name":"Kite Season","rating":"","rating_5based":3.5,"year":"","release_date":"1999-03-02","container_extension":"MKV","tmdb_id":0,"plot":null,"description":"A kite."},
		                    "2":{"stream_id":6,"name":"Bad ext","container_extension":"mp4/../x","rating":99,"year":2001,"added":"x"}}`,
		"get_series": `[{"series_id":"9","name":"Tide Clock","cover":"http://art.invalid/c.jpg","backdrop_path":"http://art.invalid/b.jpg",
		  "releaseDate":"2011","rating":"7.5","episode_run_time":"45","last_modified":"1700000000","category_ids":[]}]`,
	})
	var films []model.RawFilm
	if err := c.Films(context.Background(), "", func(r model.RawFilm) error { films = append(films, r); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(films) != 2 || films[0].Year != 1999 || films[0].Rating != 7 || films[0].Ext != "mkv" ||
		films[0].TMDB != "" || films[0].Plot != "A kite." {
		t.Errorf("films: %+v", films)
	}
	if films[1].Ext != "" || films[1].Rating != 10 || films[1].Year != 2001 || !films[1].Added.IsZero() {
		t.Errorf("second film: %+v", films[1])
	}
	var shows []model.RawSeries
	if err := c.Series(context.Background(), "3", func(r model.RawSeries) error { shows = append(shows, r); return nil }); err != nil {
		t.Fatal(err)
	}
	s := shows[0]
	if s.ID != 9 || s.ReleaseDate != "2011" || s.RuntimeMin != 45 || len(s.Backdrops) != 1 || s.Rating != 7.5 {
		t.Errorf("series: %+v", s)
	}
}

func TestEmptyAndBrokenLists(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want error // nil: an empty list
	}{
		"array":      {"[]", nil},
		"object":     {"{}", nil},
		"false":      {"false", nil},
		"null":       {"null", nil},
		"nothing":    {"", model.ErrUnavailable},
		"truncated":  {`[{"stream_id":1,"name":"a"},`, model.ErrUnavailable},
		"cut in row": {`[{"stream_id":1,"na`, model.ErrUnavailable},
		"page":       {"<html>oops</html>", model.ErrUnavailable},
		"denied":     {`{"user_info":{"auth":0}}`, model.ErrDenied},
		"error":      {`{"error":"boom"}`, model.ErrUnavailable},
		"number":     {`5`, model.ErrUnavailable},
	} {
		c := serve(t, map[string]string{"get_live_streams": tc.body})
		err := c.LiveStreams(context.Background(), func(model.RawLive) error { return nil })
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestListCallbackErrorIsReturnedAsIs(t *testing.T) {
	c := serve(t, map[string]string{"get_live_streams": `[{"stream_id":1},{"stream_id":2}]`})
	stop := errors.New("enough")
	n := 0
	err := c.LiveStreams(context.Background(), func(model.RawLive) error { n++; return stop })
	if err != stop || n != 1 {
		t.Fatalf("err = %v after %d rows", err, n)
	}
}

func TestFilmInfo(t *testing.T) {
	c := serve(t, map[string]string{"get_vod_info": `{"info":{"description":"Plot here","actors":"A, B","duration":"01:42:10",
	  "releasedate":"2001-02-03","backdrop_path":["http://art.invalid/1.jpg",""],"bitrate":5200000,"tmdb_id":"42"},
	  "movie_data":{"container_extension":"mp4"}}`})
	got, err := c.FilmInfo(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Plot != "Plot here" || got.Cast != "A, B" || got.RuntimeSec != 6130 || got.Kbps != 5200 || got.Ext != "mp4" ||
		got.ReleaseDate != "2001-02-03" || len(got.Backdrops) != 1 || got.TMDB != "42" {
		t.Errorf("%+v", got)
	}
	for _, body := range []string{`[]`, `{"info":[]}`, `false`} {
		c := serve(t, map[string]string{"get_vod_info": body})
		if _, err := c.FilmInfo(context.Background(), 1); !errors.Is(err, model.ErrGone) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestSeriesInfoShapes(t *testing.T) {
	const a = `{"id":"101","episode_num":"2","title":"Two","container_extension":"mkv","info":{"overview":"second","air_date":"2020-01-09T00:00:00","duration_secs":"1500"}}`
	const b = `{"id":100,"episode_num":1,"season":1,"title":"One","info":[],"plot":"first"}`
	const c3 = `{"id":200,"title":"Show - S02E07 - Seven","info":{"movie_image":"http://art.invalid/s.jpg"}}`
	shapes := map[string]string{
		"season map":    `{"1":[` + a + `,` + b + `],"2":[` + c3 + `]}`,
		"arrays":        `[[` + a + `,` + b + `],[` + strings.Replace(c3, `"title"`, `"season":2,"title"`, 1) + `]]`,
		"flat":          `[` + a + `,` + b + `,` + strings.Replace(c3, `"title"`, `"season":"2","title"`, 1) + `,` + b + `]`,
		"object of map": `{"1":{"2":` + a + `,"1":` + b + `},"2":{"7":` + c3 + `}}`,
	}
	for name, eps := range shapes {
		c := serve(t, map[string]string{"get_series_info": `{"info":{"name":"Show","cover":"x"},"episodes":` + eps + `}`})
		got, err := c.SeriesInfo(context.Background(), 5)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		e := got.Episodes
		if got.Series.ID != 5 || got.Series.Name != "Show" || len(e) != 3 {
			t.Fatalf("%s: %+v", name, got)
		}
		if e[0].ID != 100 || e[0].Season != 1 || e[0].Plot != "first" ||
			e[1].ID != 101 || e[1].Plot != "second" || e[1].Aired != "2020-01-09" || e[1].RuntimeSec != 1500 ||
			e[2].ID != 200 || e[2].Season != 2 || e[2].Number != 7 || e[2].Still == "" {
			t.Errorf("%s: %+v", name, e)
		}
	}
	for _, empty := range []string{`[]`, `{}`, `false`, `null`} {
		c := serve(t, map[string]string{"get_series_info": `{"info":{"name":"Show"},"episodes":` + empty + `}`})
		got, err := c.SeriesInfo(context.Background(), 5)
		if err != nil || len(got.Episodes) != 0 {
			t.Errorf("episodes %s: %v %+v", empty, err, got.Episodes)
		}
	}
}

func TestAccountZone(t *testing.T) {
	for name, tc := range map[string]struct{ server, want string }{
		"named":   {`{"timezone":"Europe/Lisbon"}`, "Europe/Lisbon"},
		"offset":  {`{"timezone":"Nowhere/Else","timestamp_now":1700000000,"time_now":"2023-11-15 00:13:30"}`, "+02:00"},
		"behind":  {`{"timestamp_now":"1700000000","time_now":"2023-11-14 17:13:20"}`, "-05:00"},
		"nothing": {`false`, "UTC"},
		"local":   {`{"timezone":"Local"}`, "UTC"},
	} {
		c := serve(t, map[string]string{"": `{"user_info":{"auth":"1","status":"Active","exp_date":null,"max_connections":"1","active_cons":0},"server_info":` + tc.server + `}`})
		got, err := c.Account(context.Background())
		if err != nil || got.ServerZone != tc.want || got.MaxConnections != 1 || got.Status != "Active" || !got.Expires.IsZero() {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	c := serve(t, map[string]string{"": `{"user_info":{"auth":0}}`})
	if _, err := c.Account(context.Background()); !errors.Is(err, model.ErrDenied) {
		t.Errorf("denied: %v", err)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	for _, u := range []string{"", "ftp://h/x", "http://" + testUser + ":" + testPass + "@h", "http://h?password=" + testPass, "://" + testPass} {
		_, err := New(Config{URL: u, Username: "u", Password: "p"})
		if err == nil || strings.Contains(err.Error(), "SENTINEL") {
			t.Errorf("%q: %v", u, err)
		}
	}
}
