package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// budget is what any answer may take, 99 times in 100 (docs/PERFORMANCE.md).
const budget = 5 * time.Millisecond

var full = sync.OnceValues(func() (*fullHouse, error) { return newFullHouse() })

type fullHouse struct {
	srv   *api.Server
	c     *Catalog
	st    *store.Store
	dir   string
	token string
	sam   string
	read  time.Duration
}

// newFullHouse is the catalog at the size of a large provider, with somebody who
// has used it for a year.
func newFullHouse() (*fullHouse, error) {
	dir, err := filepath.Abs(filepath.Join(benchDir, "house"))
	if err != nil {
		return nil, err
	}
	log := slog.New(slog.DiscardHandler)
	st, err := store.Open(ctx, filepath.Join(benchDir, "lamp.db"))
	if err != nil {
		return nil, err
	}
	in := curatetest.Synthetic(1, curatetest.FullLive, curatetest.FullFilms, curatetest.FullSeries, time.Now())
	e := catalogtest.New()
	e.Live, e.Films_, e.Series_ = in.Live, in.Films, in.Series
	e.Categories["live"], e.Categories["film"], e.Categories["series"] = in.LiveCategories, in.FilmCategories, in.SeriesCategories
	var guide strings.Builder
	guide.WriteString(`<?xml version="1.0"?><tv>`)
	begin, programs := time.Now().Add(-24*time.Hour).Truncate(time.Hour), 0
	for i := range e.Live {
		if e.Live[i].EPGID == "" {
			e.Live[i].EPGID = fmt.Sprint("bench", i)
		}
		for k := range 80 {
			if programs == 140_000 {
				break
			}
			programs++
			at := begin.Add(time.Duration(k) * time.Hour)
			fmt.Fprintf(&guide, `<programme start="%s" stop="%s" channel="%s"><title>%s</title><desc>One of many.</desc></programme>`,
				at.Format("20060102150405 -0700"), at.Add(time.Hour).Format("20060102150405 -0700"), e.Live[i].EPGID, e.Series_[(i*7+k*k)%5000].Name)
		}
	}
	guide.WriteString(`</tv>`)
	e.XMLTV = guide.String()

	au := auth.New(st, auth.Options{Params: &auth.Params{Time: 1, Memory: 64, Threads: 1}})
	sam, err := au.Setup(ctx, "household-pass", "Sam", store.Source{URL: "http://engine.test", Username: "a", Password: "b"})
	if err != nil {
		return nil, err
	}
	token, _, err := au.NewSession(ctx, "Bench", "desktop", store.TrustPersonal, sam.ID)
	if err != nil {
		return nil, err
	}
	h := &fullHouse{st: st, dir: dir, token: token, sam: sam.ID}
	if h.c, err = NewCatalog(ctx, CatalogConfig{Store: st, Log: log, ImageDir: dir}); err != nil {
		return nil, err
	}
	var parts api.Parts
	h.c.Parts(&parts)
	if h.srv, err = api.New(api.Config{Store: st, Auth: au, Log: log, Parts: parts, Version: "bench"}); err != nil {
		return nil, err
	}
	h.c.Browse.Routes(h.srv)
	began := time.Now()
	if err := h.c.Connect(ctx, "http://engine.test", e); err != nil {
		return nil, err
	}
	go h.c.Run(context.Background())
	for h.c.Status().State != "ready" {
		time.Sleep(20 * time.Millisecond)
	}
	h.read = time.Since(began)
	now := h.c.Current()
	for i := range 40 {
		key := now.Live.Channels[i*11].Key
		if err := st.AddFavorite(ctx, sam.ID, key, store.Snap{Title: key}); err != nil {
			return nil, err
		}
	}
	for i := range 3000 { // a year of evenings
		film := now.Titles.Films.Titles[i*3].Key
		ago := time.Duration(i) * 3 * time.Hour
		if _, err := st.SaveProgress(ctx, sam.ID, store.Progress{Key: film, Pos: float64(100 + i%5400), Dur: 5400, Updated: time.Now().Add(-ago), Snap: store.Snap{Title: film}}); err != nil {
			return nil, err
		}
		key := now.Live.Channels[i%37].Key
		if err := st.AddWatched(ctx, sam.ID, store.Watched{Key: key, At: time.Now().Add(-ago).Unix(), Secs: 1500, Screen: fmt.Sprint(i), Snap: store.Snap{Kind: "channel", Title: key}}); err != nil {
			return nil, err
		}
	}
	return h, nil
}

var benchDir string

// worked is the processor time this thread has used.
func worked() time.Duration {
	const thisThread = 1 // RUSAGE_THREAD
	var u syscall.Rusage
	if err := syscall.Getrusage(thisThread, &u); err != nil {
		return time.Duration(time.Now().UnixNano()) // not on Linux: the clock will do
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func (h *fullHouse) get(path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.RemoteAddr, r.Host = "192.168.1.20:5000", "tallylamp.local"
	r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: h.token})
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, r)
	return rec
}

// BenchmarkAnswers times whole requests, sign-in and JSON included, and fails when
// one misses its budget.
func BenchmarkAnswers(b *testing.B) {
	if testing.Short() {
		b.Skip("builds a catalog of 217,000 rows")
	}
	benchDir = b.TempDir()
	h, err := full()
	if err != nil {
		b.Fatal(err)
	}
	s := h.c.Current()
	film := func(i int) string { return s.Titles.Films.Titles[i%5000].Key }
	words := strings.Fields("the har lantern of oslo dog espn+ riv godf brid cnn s th news lan harbour rivr")
	for name, path := range map[string]func(i int) string{
		"home":   func(int) string { return "/api/home" },
		"boot":   func(int) string { return "/api/boot?with=home" },
		"scopes": func(int) string { return "/api/scopes" },
		"guide": func(i int) string {
			return fmt.Sprintf("/api/guide?scope=country:us&offset=%d&limit=40&hours=6", i*7%800)
		},
		"guide-q": func(i int) string { return "/api/guide?scope=country:us&q=" + words[i%len(words)][:1] + "a" },
		"events":  func(int) string { return "/api/events?when=today" },
		"browse":  func(i int) string { return fmt.Sprintf("/api/browse/films?offset=%d", i%50*60) },
		"filtered": func(i int) string {
			return fmt.Sprintf("/api/browse/films?genre=drama&decade=%d&unseen=1&sort=rating", 1970+i%6*10)
		},
		"browse-q": func(i int) string { return "/api/browse/films?q=" + words[i%len(words)] },
		"a-to-z":   func(int) string { return "/api/browse/films?sort=title&lang=any" },
		"shelves":  func(int) string { return "/api/shelves/films" },
		"title":    func(i int) string { return "/api/titles/" + film(i) },
		"search":   func(i int) string { return "/api/search?q=" + strings.ReplaceAll(words[i%len(words)], "+", "%2B") },
		"library":  func(int) string { return "/api/library" },
		"channel":  func(i int) string { return "/api/channels/" + s.Live.Channels[i%1000].Key },
		"tune":     func(i int) string { return fmt.Sprint("/api/tune?n=", i%900+1) },
	} {
		b.Run(name, func(b *testing.B) {
			if rec := h.get(path(0)); rec.Code != http.StatusOK {
				b.Fatalf("%s: %d %s", path(0), rec.Code, rec.Body)
			}
			// Processor time decides: the clock also counts what else the machine is doing.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			took, wall := make([]time.Duration, 0, b.N), make([]time.Duration, 0, b.N)
			size := 0
			for i := 0; b.Loop(); i++ {
				at, busy := time.Now(), worked()
				rec := h.get(path(i))
				took, wall = append(took, worked()-busy), append(wall, time.Since(at))
				size += rec.Body.Len()
			}
			slices.Sort(took)
			slices.Sort(wall)
			p99 := took[len(took)*99/100]
			b.ReportMetric(float64(p99.Microseconds())/1000, "p99-ms")
			b.ReportMetric(float64(wall[len(wall)*99/100].Microseconds())/1000, "wall-p99-ms")
			b.ReportMetric(float64(size)/float64(b.N)/1024, "KB")
			if len(took) >= 200 && p99 > budget {
				b.Errorf("%s takes %v at p99; the budget is %v", name, p99.Round(10*time.Microsecond), budget)
			}
		})
	}
	var restart time.Duration
	for range 3 {
		at := time.Now()
		c, err := NewCatalog(ctx, CatalogConfig{Store: h.st, Log: slog.New(slog.DiscardHandler), ImageDir: b.TempDir()})
		if err != nil {
			b.Fatal(err)
		}
		if len(c.Current().Titles.All) == 0 {
			b.Fatal("nothing came back")
		}
		restart = max(restart, time.Since(at))
		if err := c.Close(); err != nil {
			b.Fatal(err)
		}
	}
	if restart > 2*time.Second {
		b.Errorf("a restart answers after %v; the budget is 2 s", restart)
	}
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	b.Logf("read and sorted in %v; back after a restart in %v; %d MB in use", h.read.Round(time.Millisecond), restart.Round(time.Millisecond), m.HeapAlloc>>20)
}
