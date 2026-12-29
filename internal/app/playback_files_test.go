package app

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// harbor is a film of the stand-in with two plain copies in English, the one with the lower number first.
func (h *house) harbor() (film model.Title, low, high model.Copy) {
	h.t.Helper()
	for _, x := range h.cat.c.Current().Titles.Films.Titles {
		if x.Name == "The Glass Harbor" {
			film = x
		}
	}
	plain := slices.DeleteFunc(slices.Clone(film.Copies), func(c model.Copy) bool { return c.Lang != "en" || slices.Contains(c.Tags, "4K") })
	slices.SortFunc(plain, func(a, b model.Copy) int { return strings.Compare(string(a.Source), string(b.Source)) })
	if len(plain) != 2 {
		h.t.Fatalf("copies: %+v", film.Copies)
	}
	return film, plain[0], plain[1]
}

// delivered are the files the provider sent since a place in its log, by the number of its own.
func (h *house) delivered(since int) (files []int) {
	for _, e := range h.panel.Events()[since:] {
		if (e.Event == "open" || e.Event == "handover") && e.File != 0 && !slices.Contains(files, e.File) {
			files = append(files, e.File)
		}
	}
	return files
}

func quick(s *setting) {
	s.panel.Timing = panel.FastTiming()
	s.panel.Timing.MovieRate = 400_000 // so that a jump has something to fetch
}

// Seen at home: two files that the provider lists under one number were joined at the engine, the entry of the
// right movie handed out the other one's file, and a movie of another length played. What is opened for a row is
// its own file: to play it, to jump in it, to read its header and to bring it into the house.
func TestTheRightEntryPlaysItsOwnFile(t *testing.T) {
	t.Parallel()
	h := newHouse(t, quick)
	sam := h.signIn("Desk", h.sam)
	film, low, high := h.harbor()
	h.panel.Join("movie", rowOf(t, high.Source), rowOf(t, low.Source))

	p := sam.play(film.Key, func(r *api.PlayRequest) { r.Target.Source = high.Source })
	sam.toFirst(p)
	// A jump: the far end of it.
	url, rng := p.Session.URL, "bytes=-65536"
	if p.Session.Mode != "file" {
		v := sam.open(p)
		if err := v.reload(t.Context()); err != nil {
			t.Fatal(err)
		}
		url, rng = v.base+v.names[max(len(v.names)-2, 0)], ""
	}
	if _, _, err := sam.get(t.Context(), url, rng); err != nil {
		t.Fatal(err)
	}
	sam.stop(p.Session.ID)
	sam.do(http.MethodPost, "/api/titles/"+film.Key+"/fetch", map[string]string{"source": string(high.Source)}, nil, http.StatusOK)
	h.until(90*time.Second, "it to be in the house", func() bool { return h.p.FilmStatus(high.Source).Complete })
	if got, want := h.delivered(0), []int{rowOf(t, high.Source)}; !slices.Equal(got, want) || p.Session.Source != high.Source {
		t.Errorf("plays %s; the provider sent %v, want %v\n%s", p.Session.Source, got, want, h.story())
	}
	for _, secret := range []string{"stream_id", "CANARY-PROVIDER"} {
		if strings.Contains(h.log.String(), secret) {
			t.Errorf("the log says %q", secret)
		}
	}
	h.noTwo()
}

// A row whose entry was joined away is found under the other's, and after a refresh of the engine's library
// under its new number.
func TestARowThatWasJoinedAwayPlays(t *testing.T) {
	t.Parallel()
	h := newHouse(t, quick)
	sam := h.signIn("Desk", h.sam)
	film, low, high := h.harbor()
	play := func(source model.SourceID, when string) {
		t.Helper()
		before := len(h.panel.Events())
		began := time.Now()
		p := sam.play(film.Key, func(r *api.PlayRequest) { r.Target.Source = source })
		sam.toFirst(p)
		sam.stop(p.Session.ID)
		if got, want := h.delivered(before), []int{rowOf(t, source)}; !slices.Equal(got, want) || p.Session.Source != source {
			t.Errorf("%s: plays %s after %v; the provider sent %v, want %v\n%s", when, p.Session.Source, time.Since(began), got, want, h.story())
		}
		h.until(15*time.Second, "the line to be free", func() bool { return len(h.panel.Active()) == 0 })
	}
	h.panel.Join("movie", rowOf(t, low.Source), rowOf(t, high.Source))
	play(high.Source, "joined away")
	h.panel.Refresh()
	h.cat.c.Refresh() // nothing: what was said about the file still stands for a while
	play(low.Source, "the one that stayed")
	h.noTwo()
}

// The same for an episode: one entry can hold the files of two rows of a show.
func TestAnEpisodeEntryPlaysItsOwnFile(t *testing.T) {
	t.Parallel()
	h := newHouse(t, quick)
	sam := h.signIn("Desk", h.sam)
	// Only copies the household would play are asked about, so another language is added to what it
	// understands, and a show is taken that nothing has asked about yet.
	var set api.House
	sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
	set.Languages = []string{"en", "es", "de", "fr", "it"}
	sam.do(http.MethodPut, "/api/house", set, nil, http.StatusOK)
	h.until(30*time.Second, "the languages", func() bool { return len(h.cat.c.Current().Settings.Languages) == len(set.Languages) })
	var show model.Title
	for _, x := range slices.Backward(h.cat.c.Current().Titles.Shows.Titles) {
		if _, asked := h.cat.c.Detail(t.Context(), x.Key); !asked && len(x.Copies) > 1 && x.Copies[1].Lang != "" && slices.Contains(set.Languages, x.Copies[1].Lang) {
			show = x
			break
		}
	}
	eps, err := h.cat.c.Playable().Episodes(t.Context(), show.Key)
	if err != nil || len(eps) < 2 || len(eps[0].Copies) < 2 || len(eps[1].Copies) < 2 {
		t.Fatalf("%q: %v, %d episodes: %+v", show.Name, err, len(eps), eps)
	}
	play := func(e model.Episode, source model.SourceID, when string) {
		t.Helper()
		before := len(h.panel.Events())
		p := sam.play(e.Key, func(r *api.PlayRequest) { r.Target.Source = source })
		sam.toFirst(p)
		sam.stop(p.Session.ID)
		if got, want := h.delivered(before), []int{rowOf(t, source)}; !slices.Equal(got, want) {
			t.Errorf("%s: the provider sent %v, want %v\n%s", when, got, want, h.story())
		}
		h.until(15*time.Second, "the line to be free", func() bool { return len(h.panel.Active()) == 0 })
	}
	two := func(i int) (low, high model.SourceID) {
		a, b := eps[i].Copies[0].Source, eps[i].Copies[1].Source
		return min(a, b), max(a, b)
	}
	low, high := two(0)
	h.panel.Join("episode", rowOf(t, high), rowOf(t, low))
	play(eps[0], high, "the entry of the later row")
	low, high = two(1)
	h.panel.Join("episode", rowOf(t, low), rowOf(t, high))
	play(eps[1], high, "joined away")
	h.noTwo()
}

// What is asked of the provider about a movie is asked about the row's own file, also of one that was joined
// with another, and so it is kept for the right row.
func TestTheProviderIsAskedAboutTheRowsOwnFile(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var asked []string
	h := newHouse(t, quick, func(s *setting) {
		s.provider = config.Provider{Username: "provider", Password: "provider"}
		s.wrap = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.FormValue("action") == "get_vod_info" && r.FormValue("username") == "provider" {
					mu.Lock()
					asked = append(asked, r.FormValue("vod_id"))
					mu.Unlock()
				}
				next.ServeHTTP(w, r)
			})
		}
	})
	sam := h.signIn("Desk", h.sam)
	film, low, high := h.harbor()
	h.panel.Join("movie", rowOf(t, high.Source), rowOf(t, low.Source))
	var page api.TitlePage
	h.until(30*time.Second, "both copies to be looked into", func() bool {
		sam.do(http.MethodGet, "/api/titles/"+film.Key, nil, &page, http.StatusOK)
		return h.cat.c.Facts(low.Source) != nil && h.cat.c.Facts(high.Source) != nil
	})
	mu.Lock()
	defer mu.Unlock()
	for _, x := range []model.Copy{low, high} {
		if !slices.Contains(asked, fmt.Sprint(rowOf(t, x.Source))) {
			t.Errorf("the provider was not asked about %s: %v", x.Source, asked)
		}
	}
}

// Without the provider's login the engine is asked about a movie, and it answers for the file it would hand
// out. What it says of another file than the row's is not kept for the row.
func TestTheEnginesWordAboutAnotherFileIsNotKept(t *testing.T) {
	t.Parallel()
	h := newHouse(t, quick)
	sam := h.signIn("Desk", h.sam)
	film, _, _ := h.harbor()
	first := film.Copies[0] // the one that is asked about
	other := slices.MinFunc(film.Copies, func(a, b model.Copy) int { return strings.Compare(string(a.Source), string(b.Source)) })
	if other.Source == first.Source {
		t.Fatalf("copies: %+v", film.Copies)
	}
	h.panel.Join("movie", rowOf(t, first.Source), rowOf(t, other.Source))
	var page api.TitlePage
	h.until(30*time.Second, "the movie to be looked into", func() bool {
		sam.do(http.MethodGet, "/api/titles/"+film.Key, nil, &page, http.StatusOK)
		_, asked := h.cat.c.Detail(t.Context(), film.Key)
		return asked
	})
	if f := h.cat.c.Facts(first.Source); f != nil {
		t.Errorf("the other file's facts are kept for %s: %+v", first.Source, f)
	}
}

// brought has the copy high, whose entry at the engine also holds the file of low, fetched into the house, and
// says which files the provider sent for that.
func (h *house) brought(film model.Title, high model.Copy) []int {
	h.t.Helper()
	sam := h.signIn("Desk", h.sam)
	var set api.House
	sam.do(http.MethodGet, "/api/house", nil, &set, http.StatusOK)
	set.FetchWhen, set.FetchFrom, set.FetchTo = "hours", 0, 0 // all day, also without the TV's rule
	sam.do(http.MethodPut, "/api/house", set, nil, http.StatusOK)
	before := len(h.panel.Events())
	sam.do(http.MethodPost, "/api/titles/"+film.Key+"/fetch", map[string]string{"source": string(high.Source)}, nil, http.StatusOK)
	h.until(90*time.Second, "it to be in the house", func() bool { return h.p.FilmStatus(high.Source).Complete })
	h.until(15*time.Second, "the line to be free", func() bool { return len(h.panel.Active()) == 0 })
	return h.delivered(before)
}

// pressed presses play on it, and says which files the provider sent from then to the first picture.
func (h *house) pressed(film model.Title, high model.Copy) []int {
	h.t.Helper()
	sam := h.signIn("Desk", h.sam)
	before := len(h.panel.Events())
	p := sam.play(film.Key, func(r *api.PlayRequest) { r.Target.Source = high.Source })
	sam.toFirst(p)
	sam.stop(p.Session.ID)
	h.until(15*time.Second, "the line to be free", func() bool { return len(h.panel.Active()) == 0 })
	return h.delivered(before)
}

// restart is the same house started anew, with the engine's key.
func (h *house) restart() {
	h.t.Helper()
	h.down()
	h.start(store.Source{URL: h.where, Username: sourceUser, Password: sourcePass, AdminKey: adminKey, TVUsername: "tv", TVPassword: "tv"}, h.dial)
}

// A copy in the house that may be of another file is not played for the row: one that came while nothing named the
// files, as every copy did before they were named. The row's own is fetched in its place.
func TestAHouseCopyFromBeforeFilesWereNamedIsFetchedAnew(t *testing.T) {
	t.Parallel()
	h := newHouse(t, quick, func(s *setting) { s.noAdmin = true })
	film, low, high := h.harbor()
	h.panel.Join("movie", rowOf(t, high.Source), rowOf(t, low.Source))
	if got, want := h.brought(film, high), []int{rowOf(t, low.Source)}; !slices.Equal(got, want) {
		t.Fatalf("without the key the provider sent %v, want %v", got, want)
	}
	// There is nobody to ask, so what plays is taken for the row's, header and all, as before.
	h.until(10*time.Second, "its header", func() bool { return h.cat.c.Facts(high.Source).Whole() })
	h.restart()
	if got, want := h.pressed(film, high), []int{rowOf(t, high.Source)}; !slices.Equal(got, want) {
		t.Errorf("with the key the provider sent %v, want %v\n%s", got, want, h.story())
	}
	h.noTwo()
}

// A movie is brought into the house while the list of files is slower than an opening waits. It comes as it would
// without all this, what the header of that says is not kept for the row, and the copy is not taken for the row's
// later.
func TestAFilePlayedUnnamedIsNotKeptForItsRow(t *testing.T) {
	t.Parallel()
	var slow atomic.Bool
	slow.Store(true)
	h := newHouse(t, quick, func(s *setting) {
		s.wrap = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if slow.Load() && strings.HasSuffix(r.URL.Path, "/providers/") {
					time.Sleep(1500 * time.Millisecond)
				}
				next.ServeHTTP(w, r)
			})
		}
	})
	film, low, high := h.harbor()
	h.panel.Join("movie", rowOf(t, high.Source), rowOf(t, low.Source))
	if got, want := h.brought(film, high), []int{rowOf(t, low.Source)}; !slices.Equal(got, want) {
		t.Fatalf("unnamed, the provider sent %v, want %v\n%s", got, want, h.story())
	}
	// Its header is read once it is all in. Long enough for that to have been told, had it been.
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if f := h.cat.c.Facts(high.Source); f != nil {
			t.Errorf("the other file's header is kept: %+v", f)
			break
		}
	}
	slow.Store(false)
	h.restart()
	if got, want := h.pressed(film, high), []int{rowOf(t, high.Source)}; !slices.Equal(got, want) {
		t.Errorf("and then the provider sent %v, want %v\n%s", got, want, h.story())
	}
	h.until(10*time.Second, "its own header", func() bool { return h.cat.c.Facts(high.Source).Whole() })
	h.noTwo()
}

// A list of files that takes more than the second an opening waits still tells a page what the provider knows of
// every copy: a question about a file is nobody's wait for a picture.
func TestASlowListOfFilesStillTellsAboutTheCopies(t *testing.T) {
	t.Parallel()
	h := newHouse(t, quick, func(s *setting) {
		s.provider = config.Provider{Username: "provider", Password: "provider"}
		s.wrap = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/providers/") {
					time.Sleep(1500 * time.Millisecond)
				}
				next.ServeHTTP(w, r)
			})
		}
	})
	sam := h.signIn("Desk", h.sam)
	film, low, high := h.harbor()
	var page api.TitlePage
	h.until(60*time.Second, "the page to say what there is", func() bool {
		sam.do(http.MethodGet, "/api/titles/"+film.Key, nil, &page, http.StatusOK)
		return page.Title.Plot != "" && h.cat.c.Facts(low.Source) != nil && h.cat.c.Facts(high.Source) != nil
	})
}
