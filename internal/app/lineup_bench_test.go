package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// bigLineup is a house with more channels than any list should slow down for: bigChannels of
// them, everydayGroup of which are one group, all with listings for a day and a half.
const (
	bigChannels   = 10_000
	everydayLot   = 400
	everydayGroup = "USA | ENTERTAINMENT"
)

func newBigLineup(dir string) (*fullHouse, error) {
	log := slog.New(slog.DiscardHandler)
	st, err := store.Open(ctx, filepath.Join(dir, "lamp.db"))
	if err != nil {
		return nil, err
	}
	r := rand.New(rand.NewPCG(3, 5))
	words := strings.Fields("Quiet Crimson Hollow Silver Broken Golden Distant Hidden Harbor Lantern River Garden Mirror Orchard Station Winter Summer Machine Letter Island")
	word := func() string { return words[r.IntN(len(words))] }
	e := catalogtest.New()
	for i := range bigChannels {
		group := "USA | MORE"
		if i%(bigChannels/everydayLot) == 0 {
			group = everydayGroup
		}
		e.Channel(group, fmt.Sprintf("US - %s %s %d HD", word(), word(), i), i%5)
		e.Live[i].Added = time.Unix(1_700_000_000+int64(r.IntN(10_000_000)), 0)
	}
	var guide strings.Builder
	guide.WriteString(`<?xml version="1.0"?><tv>`)
	begin := time.Now().Add(-6 * time.Hour).Truncate(time.Hour)
	for i := range bigChannels {
		for at := begin; at.Before(begin.Add(42 * time.Hour)); {
			to := at.Add(time.Duration(1+r.IntN(3)) * 30 * time.Minute)
			sub := ""
			if r.IntN(3) == 0 {
				sub = fmt.Sprintf(`<sub-title>The %s %s</sub-title><episode-num system="xmltv_ns">%d.%d.</episode-num>`, word(), word(), r.IntN(9), r.IntN(20))
			}
			fmt.Fprintf(&guide, `<programme start="%s" stop="%s" channel="g%d"><title>%s of the %s %s</title>%s<category>Series</category></programme>`,
				at.Format("20060102150405 -0700"), to.Format("20060102150405 -0700"), i+1, word(), word(), word(), sub)
			at = to
		}
	}
	guide.WriteString(`</tv>`)
	e.XMLTV = guide.String()

	au := auth.New(st, auth.Options{Params: &auth.Params{Time: 1, Memory: 64, Threads: 1}})
	sam, err := au.Setup(ctx, "household-pass", "Sam", store.Source{URL: "http://engine.test", Username: "a", Password: "b"})
	if err != nil {
		return nil, err
	}
	token, _, err := au.NewSession(ctx, "Bench", "tv", store.TrustPersonal, sam.ID)
	if err != nil {
		return nil, err
	}
	h := &fullHouse{st: st, token: token, sam: sam.ID}
	if h.c, err = NewCatalog(ctx, CatalogConfig{Store: st, Log: log, ImageDir: dir}); err != nil {
		return nil, err
	}
	var parts api.Parts
	h.c.Parts(&parts)
	if h.srv, err = api.New(api.Config{Store: st, Auth: au, Log: log, Parts: parts, Version: "bench"}); err != nil {
		return nil, err
	}
	h.c.Browse.Routes(h.srv)
	if err := h.c.Connect(ctx, "http://engine.test", e); err != nil {
		return nil, err
	}
	go h.c.Run(context.Background())
	for h.c.Status().State != "ready" {
		time.Sleep(20 * time.Millisecond)
	}
	now := h.c.Current()
	if n := len(now.Live.Channels); n != bigChannels {
		return nil, fmt.Errorf("%d channels, not %d", n, bigChannels)
	}
	for i := range 3000 { // a year of evenings on a few hundred channels
		key := now.Live.Channels[(i*i)%500*7].Key
		if err := st.AddWatched(ctx, sam.ID, store.Watched{Key: key, At: time.Now().Add(-time.Duration(i) * 3 * time.Hour).Unix(), Secs: float64(200 + i%1500),
			Screen: fmt.Sprint(i), Snap: store.Snap{Kind: "channel", Title: key}}); err != nil {
			return nil, err
		}
	}
	for i := range 30 { // and somebody who hid a few
		if err := st.Hide(ctx, sam.ID, now.Live.Channels[i*97].Key, store.Snap{}); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// BenchmarkBigLineup times the guide over every channel of a house with 10,000 of them, in
// every order, and fails when a page misses the budget of an answer.
func BenchmarkBigLineup(b *testing.B) {
	if testing.Short() {
		b.Skip("builds a house of 10,000 channels")
	}
	h, err := newBigLineup(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	page := func(more string) func(int) string {
		return func(i int) string {
			return fmt.Sprintf("/api/guide?scope=all&offset=%d&limit=40&hours=6%s", i*377%bigChannels, more)
		}
	}
	channels := h.c.Current().Live.Channels
	for _, c := range []struct {
		name string
		path func(int) string
	}{
		{"all", page("")},
		{"everything", page("&all=1")},
		{"name", page("&sort=name")},
		{"provider", page("&sort=provider")},
		{"added", page("&sort=added")},
		{"watched", page("&sort=watched")},
		{"place", func(i int) string { // a jump anywhere in the list, in the order that costs most to make
			return "/api/guide/place?scope=all&all=1&sort=watched&channel=" + url.QueryEscape(channels[i*377%len(channels)].Key)
		}},
		{"scopes", func(int) string { return "/api/scopes" }},
		{"group", func(int) string {
			return "/api/guide?scope=" + url.QueryEscape("group:"+everydayGroup) + "&limit=40&hours=6"
		}},
	} {
		b.Run(c.name, func(b *testing.B) { timed(b, h, c.name, c.path) })
	}
}

// BenchmarkGuideCopy measures a screen taking the everyday lineup with a day of listings:
// the bytes over the wire and plain, and the time, also when nothing changed.
func BenchmarkGuideCopy(b *testing.B) {
	if testing.Short() {
		b.Skip("builds a house of 10,000 channels")
	}
	h, err := newBigLineup(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	path := "/api/guide/sync?hours=24&scope=" + url.QueryEscape("group:"+everydayGroup)
	ask := func(more string, gzipped bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path+more, nil)
		r.RemoteAddr, r.Host = "192.168.1.20:5000", "tallylamp.local"
		r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: h.token})
		if gzipped {
			r.Header.Set("Accept-Encoding", "gzip")
		}
		rec := httptest.NewRecorder()
		h.srv.ServeHTTP(rec, r)
		return rec
	}
	plain := ask("", false)
	var g api.GuideSync
	if err := json.Unmarshal(plain.Body.Bytes(), &g); err != nil || plain.Code != http.StatusOK {
		b.Fatalf("%d %v", plain.Code, err)
	}
	programs := 0
	for _, row := range g.Rows {
		programs += len(row)
	}
	if len(g.Channels) != everydayLot {
		b.Fatalf("%d channels", len(g.Channels))
	}
	b.Logf("%d channels, %d programs, %d KB plain, %d KB gzipped", len(g.Channels), programs, plain.Body.Len()>>10, ask("", true).Body.Len()>>10)
	for _, c := range []struct {
		name, more string
		status     int
	}{{"whole", "", http.StatusOK}, {"unchanged", "&since=" + g.Tag, http.StatusNotModified}} {
		b.Run(c.name, func(b *testing.B) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			var took, wall []time.Duration
			size := 0
			for b.Loop() {
				at, busy := time.Now(), worked()
				rec := ask(c.more, true)
				took, wall = append(took, worked()-busy), append(wall, time.Since(at))
				if rec.Code != c.status {
					b.Fatalf("%d", rec.Code)
				}
				size += rec.Body.Len()
			}
			slices.Sort(took)
			slices.Sort(wall)
			b.ReportMetric(float64(took[len(took)/2].Microseconds())/1000, "cpu-p50-ms")
			b.ReportMetric(float64(wall[len(wall)/2].Microseconds())/1000, "wall-p50-ms")
			b.ReportMetric(float64(size)/float64(b.N)/1024, "KB")
		})
	}
}

// timed asks over and over and holds the processor time of the 99th answer in 100 to the budget.
func timed(b *testing.B, h *fullHouse, name string, path func(int) string) {
	if rec := h.get(path(0)); rec.Code != http.StatusOK {
		b.Fatalf("%s: %d %s", path(0), rec.Code, rec.Body)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var took, wall []time.Duration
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
	b.ReportMetric(float64(wall[len(wall)/2].Microseconds())/1000, "wall-p50-ms")
	b.ReportMetric(float64(size)/float64(b.N)/1024, "KB")
	if len(took) >= 200 && p99 > budget {
		b.Errorf("%s takes %v at p99; the budget is %v", name, p99.Round(10*time.Microsecond), budget)
	}
}

// BenchmarkEditedLineup is the house of 10,000 channels after its people have been at it: a third of the
// channels has another name or number, a group of the house holds 400, two groups are locked and names are cleaned.
// It times the lists again, and how long a change takes until the next answer has it.
func BenchmarkEditedLineup(b *testing.B) {
	if testing.Short() {
		b.Skip("builds a house of 10,000 channels")
	}
	h, err := newBigLineup(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	channels := h.c.Current().Live.Channels
	var list []store.ChannelChange
	var hand []string
	var items []store.Item
	for i := range channels {
		if i%3 == 0 {
			c := store.ChannelChange{Key: channels[i].Key, Name: new(fmt.Sprintf("House name %d", i)), Snap: store.Snap{Title: channels[i].Name}}
			if i%9 == 0 {
				c.Number = new(20_000 + i)
			}
			if i%30 == 0 {
				c.Shift = new(int64(1800))
			}
			list = append(list, c)
		}
		if i%25 == 0 {
			items = append(items, store.Item{Key: channels[i].Key})
		}
		hand = append(hand, channels[(i*377)%len(channels)].Key)
	}
	for _, do := range []func() error{
		func() error { _, err := h.st.ChangeChannels(ctx, list); return err },
		func() error {
			_, err := h.st.SaveHouseGroup(ctx, 0, store.HouseGroupChange{Name: new("Ours"), Set: items})
			return err
		},
		func() error { return h.st.EditGroup(ctx, "house:1", nil, new(true)) },
		func() error { return h.st.SetSetting(ctx, catalog.GroupsSetting, catalog.GroupRules{Clean: true}) },
		func() error { return h.st.SetSort(ctx, h.sam, "all", store.ByHand, hand) },
		func() error { return h.c.Edited(ctx) },
	} {
		if err := do(); err != nil {
			b.Fatal(err)
		}
	}
	for _, c := range []struct{ name, path string }{
		{"hand", "/api/guide?scope=all&offset=%d&limit=40&hours=6"}, {"numbers", "/api/guide?scope=all&sort=numbers&favs=first&offset=%d&limit=40&hours=6"},
		{"everything", "/api/guide?scope=all&all=1&offset=%d&limit=40&hours=6"},
	} {
		b.Run(c.name, func(b *testing.B) {
			timed(b, h, c.name, func(i int) string { return fmt.Sprintf(c.path, i*377%bigChannels) })
		})
	}
	b.Run("scopes", func(b *testing.B) { timed(b, h, "scopes", func(int) string { return "/api/scopes" }) })
	b.Run("change", func(b *testing.B) {
		var took []time.Duration
		for i := 0; b.Loop(); i++ {
			at := time.Now()
			key := channels[i*377%len(channels)].Key
			if _, err := h.st.ChangeChannels(ctx, []store.ChannelChange{{Key: key, Name: new(fmt.Sprint("Now ", i))}}); err != nil {
				b.Fatal(err)
			}
			if err := h.c.Edited(ctx); err != nil {
				b.Fatal(err)
			}
			took = append(took, time.Since(at))
		}
		slices.Sort(took)
		b.ReportMetric(float64(took[len(took)/2].Microseconds())/1000, "wall-p50-ms")
	})
}
