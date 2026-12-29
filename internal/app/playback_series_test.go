package app

import (
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/live"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// TestASeriesAndTheTV is the whole wish over real connections: a series for a show that is not in the guide, a guide
// that has it later, the TV that takes the line in the middle, and an episode with nothing missing that
// begins where the program does.
func TestASeriesAndTheTV(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	sam := h.signIn("Desk", h.sam)
	exact(sam)
	nightly := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Name == catalog.NightlyBrand })[0]
	tvs := h.cat.plain(t, 1, func(c model.Channel) bool { return c.Key != nightly.Key })[0]
	series := func() api.Series {
		var all []api.Series
		sam.do(http.MethodGet, "/api/series", nil, &all, http.StatusOK)
		if len(all) != 1 {
			t.Fatalf("series %+v", all)
		}
		return all[0]
	}

	var found api.SeriesFind
	sam.do(http.MethodGet, "/api/series/find?q=the+midnight+dispatch+with+nora+whitlock", nil, &found, http.StatusOK)
	if len(found.Shows) == 0 || found.Shows[0].Title != catalog.NightlyShow || found.Shows[0].At != "23:00" || found.Shows[0].Channel.Key != nightly.Key || !slices.Equal(found.Names, []string{"nora whitlock"}) {
		t.Errorf("found %+v", found)
	}

	// Something nobody has listed.
	begins := time.Now().Add(20 * time.Second).Truncate(time.Second)
	zone := h.p.zone()
	one, none := 1, 0
	rule := api.SeriesRule{Channel: nightly.Key, Title: "Porch Light with Ada Park", Nights: []int{int(eveningOf(begins, zone).Weekday())}, At: begins.In(zone).Format("15:04"), PadStart: &one, PadStop: &none}
	var made api.Series
	sam.do(http.MethodPost, "/api/series", rule, &made, http.StatusOK)
	if made.Wait == "" || made.Next != nil || !strings.HasPrefix(made.Say, "Porch Light with Ada Park, ") || made.Card.Title != nightly.Name {
		t.Errorf("%+v", made)
	}
	row, err := strconv.Atoi(strings.TrimPrefix(string(nightly.Variants[0].Source), "live:"))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.panel.Program(row, catalog.Programme{Title: "The Porch Light", Desc: "Ada Park hosts.", Start: begins, Stop: begins.Add(50 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	sam.do(http.MethodPost, "/api/house/refresh", struct{}{}, nil, http.StatusAccepted)
	// The rule takes the name the listing has in a step of its own, after the showing is planned.
	h.until(15*time.Second, "the guide to have it", func() bool { s := series(); return len(s.Coming) == 1 && s.Title == "The Porch Light" })
	if s := series(); s.Title != "The Porch Light" || s.Coming[0].Start != begins.Unix() || s.Coming[0].About != "Ada Park hosts." {
		t.Errorf("%+v", s)
	}
	h.until(60*time.Second, "it to record", func() bool { c := series().Coming; return len(c) == 1 && c[0].Since > 0 })
	time.Sleep(time.Until(begins.Add(24 * time.Second)))
	tv := h.tv(h.address(tvs.Variants[0].Source, "ts"))
	h.until(10*time.Second, "the TV's picture", func() bool { _, _, _, on := tv.state(); return on })
	said := ""
	h.until(20*time.Second, "the recording to say so", func() bool {
		c := series().Coming
		if len(c) == 1 {
			said = c[0].Note
		}
		return len(c) == 1 && c[0].State == "waiting" && strings.Contains(said, "saved from catch-up")
	})
	if !strings.HasPrefix(said, "The TV is streaming. ") {
		t.Errorf("it says %q", said) // unless the box is so slow that nothing of the program had come in
	}
	time.Sleep(8 * time.Second)
	tv.off()
	h.until(240*time.Second, "all of it", func() bool { return series().Kept == 1 })
	var all []api.Recording
	sam.do(http.MethodGet, "/api/recordings", nil, &all, http.StatusOK)
	if len(all) != 1 || all[0].State != "done" || all[0].Note != "" {
		t.Fatalf("recordings %+v", all)
	}
	k, err := live.ReadKept(filepath.Join(h.dir, "media", "keep", strings.TrimPrefix(all[0].Card.Key, "r:")))
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(k.Stretches)
	at := begins
	for _, s := range k.Stretches {
		if hole := s.From.Sub(at); hole > 3*time.Second {
			t.Errorf("a hole of %v at %v", hole, at.Sub(begins))
		}
		at = s.To
	}
	if short := begins.Add(50 * time.Second).Sub(at); short > 3*time.Second {
		t.Errorf("it ends %v early", short)
	}
	p := sam.play(all[0].Card.Key)
	sam.toFirst(p)
	lead := begins.Sub(k.Stretches[0].From).Seconds()
	if d := p.Session.Start - lead; d > 0.1 || d < -0.1 {
		t.Errorf("starts at %v, the program is at %v", p.Session.Start, lead)
	}
	sam.stop(p.Session.ID)
	h.noTwo()
}

func eveningOf(t time.Time, z *time.Location) time.Time { return t.In(z).Add(-5 * time.Hour) }
