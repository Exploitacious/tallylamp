package browse

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func (w *world) prefer(who model.Viewer, change func(p *api.Prefs)) {
	w.t.Helper()
	p, err := api.ReadPrefs(ctx, w.st, who.Profile)
	w.ok(err)
	change(&p)
	w.ok(w.st.SetPrefs(ctx, who.Profile, p))
}

func (w *world) kid() model.Viewer {
	w.t.Helper()
	w.ok(w.st.CreateProfile(ctx, store.Profile{ID: "theo", Name: "Theo", Kind: store.Kid, Sees: store.SeesKids, Color: "kids"}))
	return model.Viewer{Profile: "theo", Name: "Theo", Screen: "here"}
}

// found are the keys that a search shows, and how many it says it holds back.
func (w *world) found(who model.Viewer, q string, all bool) string {
	w.t.Helper()
	r, err := w.b.Search(ctx, who, q, all)
	w.ok(err)
	var keys []string
	for _, g := range r.Groups {
		for _, c := range g.Cards {
			keys = append(keys, c.Key)
		}
	}
	slices.Sort(keys)
	return fmt.Sprint(strings.Join(slices.Compact(keys), " "), " +", r.Hidden)
}

// Three films labelled English: one is Korean and nothing else, one is Turkish with English
// subtitles, and one nobody has looked at.
func TestWhatSomebodyCannotFollowLeavesTheLists(t *testing.T) {
	const ferry, quay, orchard = "m:paper-ferry-2026", "m:paper-quay-2026", "m:paper-orchard-2026"
	w := newWorld(t, func(e *catalogtest.Engine) {
		for _, n := range []string{"Ferry", "Quay", "Orchard"} {
			e.Movie("VOD | EN - WESTERN", "EN - Paper "+n+" - 2026", 2026, 8, evening.AddDate(0, 0, -1))
		}
		e.Movie("VOD | EN - DRAMA", "EN - Parasite - 2019", 2019, 8, evening.AddDate(0, 0, -1))
	})
	file := func(lang string, text ...string) model.Facts {
		f := model.Facts{From: model.FromFile, Video: "h264", Width: 1920, Height: 1080, Audio: []model.Sound{{Codec: "aac", Channels: 2, Lang: lang}}}
		for _, l := range text {
			f.Text = append(f.Text, model.Words{Lang: l})
		}
		return f
	}
	w.b.cat.Learn(ctx, "movie:44", file("ko"))
	w.b.cat.Learn(ctx, "movie:45", file("tr", "es", "en"))

	wall := func(lang string) string {
		p, err := w.b.Wall(ctx, w.sam, WallAsk{Kind: model.Film, Words: "paper", Sort: "title", Lang: lang})
		w.ok(err)
		var s []string
		for _, c := range p.Cards {
			s = append(s, strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(c.Key, "m:paper-"), "-2026")+" "+c.Speech))
		}
		return fmt.Sprint(strings.Join(s, ", "), "; ", p.Total, " +", p.Held)
	}
	shelf := func() string {
		rows, err := w.b.Shelves(ctx, w.sam, model.Film)
		w.ok(err)
		var s []string
		for _, r := range rows {
			for _, c := range r.Cards {
				if strings.HasPrefix(c.Key, "m:paper-") && !slices.Contains(s, c.Key) {
					s = append(s, c.Key)
				}
			}
		}
		slices.Sort(s)
		return strings.Join(s, " ")
	}
	const everything = "ferry Korean, orchard, quay Turkish; 3 +0"
	for _, c := range []struct{ follow, wall, search, shelf string }{
		{"read", "orchard, quay Turkish; 2 +1", orchard + " " + quay + " +1", orchard + " " + quay},
		{"spoken", "orchard; 1 +2", orchard + " +2", orchard},
		{"all", everything, ferry + " " + orchard + " " + quay + " +0", ferry + " " + orchard + " " + quay},
	} {
		w.prefer(w.sam, func(p *api.Prefs) { p.Follow = c.follow })
		if got := wall(""); got != c.wall {
			t.Errorf("%s: the wall has %q, want %q", c.follow, got, c.wall)
		}
		if got := w.found(w.sam, "paper", false); got != c.search {
			t.Errorf("%s: the search has %q, want %q", c.follow, got, c.search)
		}
		if got := shelf(); got != c.shelf {
			t.Errorf("%s: the shelves have %q, want %q", c.follow, got, c.shelf)
		}
		// The ways back (T5): every language on the wall, everything in the search, and its page.
		if got := wall("any"); got != everything {
			t.Errorf("%s: the wall in any language has %q", c.follow, got)
		}
		if got := wall("en"); got != everything {
			t.Errorf("%s: what is labelled English is %q", c.follow, got)
		}
		if got := w.found(w.sam, "paper", true); !strings.Contains(got, ferry) || !strings.Contains(got, quay) {
			t.Errorf("%s: the search for everything has %q", c.follow, got)
		}
	}
	w.prefer(w.sam, func(p *api.Prefs) { p.Follow = "read" })
	for key, want := range map[string]string{ferry: "Korean. No English sound or subtitles in it", quay: "Turkish with English subtitles", orchard: ""} {
		p, err := w.b.Title(ctx, w.sam, key, copies.Ask{})
		w.ok(err)
		if p.Speech != want {
			t.Errorf("%s says %q, want %q", key, p.Speech, want)
		}
	}

	// Nobody has looked at this one. Many like it have English subtitles that no label mentions, so it
	// stays in the lists, but no shelf promises it.
	if h, err := w.b.Shelves(ctx, w.sam, model.Film); err != nil || slices.ContainsFunc(h, func(r api.Row) bool {
		return slices.ContainsFunc(r.Cards, func(c api.Card) bool { return c.Key == "m:parasite-2019" })
	}) {
		t.Errorf("a shelf has a film of which nobody knows whether they can follow it (%v)", err)
	}
	for lang, want := range map[string]string{"": "1 +0", "ko": "1 +0", "fr": "0 +0"} {
		p, err := w.b.Wall(ctx, w.sam, WallAsk{Kind: model.Film, Words: "parasite", Lang: lang})
		w.ok(err)
		if got := fmt.Sprint(p.Total, " +", p.Held); got != want {
			t.Errorf("Parasite in %q: %s, want %s", lang, got, want)
		}
	}

	// What is theirs is never hidden.
	w.ok(w.st.AddWatch(ctx, "sam", ferry, store.Snap{Title: "Paper Ferry"}))
	if got := wall(""); got != everything {
		t.Errorf("with one of them saved the wall has %q", got)
	}
	if got := w.found(w.sam, "paper", false); !strings.Contains(got, ferry) {
		t.Errorf("with one of them saved the search has %q", got)
	}
	if got := row(w.home(), "watchlist"); !slices.Equal(got, []string{ferry}) {
		t.Errorf("their list on Home: %v", got)
	}
}

func TestChannelsInOtherLanguagesStandApart(t *testing.T) {
	const univision, tumble = "c:us:univision", "c:us:tumble-en-espanol"
	w := newWorld(t, func(e *catalogtest.Engine) {
		e.Channel("USA | ENTERTAINMENT", "US - UNIVISION HD", 0)
		e.Channel("USA | KIDS", "US - TUMBLE EN ESPAÑOL HD", 0)
		e.Channel("USA | ENTERTAINMENT", "US - STINGRAY COUNTRY HD", 0) // music
	})
	theo := w.kid()
	list := func(who model.Viewer, scope string) string {
		g, err := w.b.Guide(ctx, who, GuideAsk{Scope: scope, Limit: 90})
		if err != nil {
			return err.Error()
		}
		var s []string
		for _, c := range g.Channels {
			s = append(s, c.Key)
		}
		slices.Sort(s)
		return strings.Join(s, " ")
	}
	rail := func(who model.Viewer) int {
		all, err := w.b.Scopes(ctx, who)
		w.ok(err)
		for _, s := range all {
			if s.ID == otherLanguages {
				if s.Name != "Other languages" || s.Kind != "personal" {
					t.Errorf("the scope is %+v", s)
				}
				return s.Count
			}
		}
		return 0
	}
	has := func(scope, key string, want bool) {
		t.Helper()
		if got := list(w.sam, scope); strings.Contains(got, key) != want {
			t.Errorf("%s has %q; %s there: want %v", scope, got, key, want)
		}
	}
	for _, scope := range []string{"mine", "country:us"} {
		has(scope, univision, false)
		has(scope, "c:us:stingray-country", true) // nobody can say what it speaks
	}
	has("general", univision, false)
	has("kids", tumble, false)
	has("group:USA | ENTERTAINMENT", univision, true)
	if got := list(w.sam, otherLanguages); got != tumble+" "+univision || rail(w.sam) != 2 {
		t.Errorf("other languages: %q, %d in the rail", got, rail(w.sam))
	}
	if got := row(w.home(), "favorites"); slices.Contains(got, univision) || len(got) == 0 {
		t.Errorf("to start with: %v", got)
	}
	if got := w.found(w.sam, "univision", false); got != " +1" {
		t.Errorf("the search has %q", got)
	}
	if got := w.found(w.sam, "univision", true); !strings.Contains(got, univision) {
		t.Errorf("the search in everything has %q", got)
	}
	if key, _ := w.b.Called(ctx, w.sam, "univision"); key != univision {
		t.Errorf("asked for by its name it is %q", key)
	}
	if _, err := w.b.Channel(ctx, w.sam, univision, 0); err != nil {
		t.Errorf("its page: %v", err)
	}

	// A kid gets the same rules on top of their reach, and nothing by them (T4).
	if got := list(theo, "mine"); got != "c:us:disney-channel" {
		t.Errorf("a kid's channels: %q", got)
	}
	if got := list(theo, otherLanguages); got != tumble || rail(theo) != 1 {
		t.Errorf("a kid's other languages: %q, %d in the rail", got, rail(theo))
	}
	if got := w.found(theo, "univision", true); got != " +0" {
		t.Errorf("a kid finds %q", got)
	}
	w.prefer(theo, func(p *api.Prefs) { p.Follow = "all" })
	if got := list(theo, "mine"); got != "c:us:disney-channel "+tumble {
		t.Errorf("a kid who wants every language has %q", got)
	}
	if got := w.found(theo, "univision", true); got != " +0" {
		t.Errorf("a kid who wants every language finds %q", got)
	}

	// A favorite is found, and in its own scope.
	w.ok(w.st.AddFavorite(ctx, "sam", univision, store.Snap{Title: "Univision"}))
	has("fav", univision, true)
	if got := w.found(w.sam, "univision", false); !strings.Contains(got, univision) {
		t.Errorf("the search for a favorite has %q", got)
	}
	w.prefer(w.sam, func(p *api.Prefs) { p.Languages = []string{"en", "es"} })
	has("mine", univision, true)
	w.prefer(w.sam, func(p *api.Prefs) { p.Languages, p.Follow = []string{"en"}, "all" })
	has("mine", univision, true)
	if n := rail(w.sam); n != 0 {
		t.Errorf("with every language wanted there are %d others", n)
	}
}
