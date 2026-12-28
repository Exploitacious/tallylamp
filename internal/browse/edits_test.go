package browse

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func (w *world) change(list ...store.ChannelChange) {
	w.t.Helper()
	_, err := w.st.ChangeChannels(ctx, list)
	w.ok(err)
	w.ok(w.b.cat.Edited(ctx))
}

func (w *world) list(who model.Viewer, q GuideAsk) []string {
	w.t.Helper()
	g, err := w.b.Guide(ctx, who, q)
	w.ok(err)
	out := []string{}
	for _, c := range g.Channels {
		out = append(out, c.Key)
	}
	return out
}

func (w *world) rail(who model.Viewer) []string {
	w.t.Helper()
	all, err := w.b.Scopes(ctx, who)
	w.ok(err)
	out := []string{}
	for _, s := range all {
		out = append(out, s.ID)
	}
	return out
}

// Everything a screen without the PIN can ask for, after a channel, and the slot of a game, were locked:
// nowhere is a word about what is on there.
func TestNothingTellsWhatIsOnALockedChannel(t *testing.T) {
	const cnn, slot, game = "c:us:cnn", "c:us:espn-plus-1", "devils"
	w := newWorld(t)
	w.ok(w.st.AddFavorite(ctx, "sam", cnn, store.Snap{}))
	for d := range 5 { // what they always have on at this hour
		w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: cnn, At: w.at.AddDate(0, 0, -d).Unix(), Secs: 5000, Screen: string(rune('a' + d)), Snap: store.Snap{Kind: "channel"}}))
	}
	w.h.reel[cnn] = []model.Stretch{{From: w.at.Add(-time.Hour), To: w.at}}
	on, err := w.b.Channel(ctx, w.sam, cnn, 0) // and what is on there now is saved for later
	w.ok(err)
	for _, p := range on.Schedule {
		if p.Start <= w.at.Unix() && w.at.Unix() < p.Stop {
			kept, err := w.b.ToSave(ctx, w.sam, cnn, p.Start)
			w.ok(err)
			w.ok(w.st.SaveProgram(ctx, kept))
		}
	}
	shut := w.sam
	shut.Shut = true
	ask := func(who model.Viewer) map[string]string {
		out := map[string]string{}
		put := func(name string, v any, err error) {
			t.Helper()
			w.ok(err)
			b, err := json.Marshal(v)
			w.ok(err)
			out[name] = string(b)
		}
		home, err := w.b.Home(ctx, who)
		put("home", home, err)
		for _, scope := range []string{"mine", "fav", "all", "news", "recent", "group:USA | NEWS", "group:USA | ESPN PLUS"} {
			g, err := w.b.Guide(ctx, who, GuideAsk{Scope: scope, Hours: 24})
			put("guide "+scope, g, err)
		}
		found, err := w.b.Guide(ctx, who, GuideAsk{Scope: "mine", Words: "evening watch", Hours: 24})
		put("the filter", found, err)
		sync, err := w.b.Sync(ctx, who, GuideAsk{Scope: "mine"})
		put("the copy", sync, err)
		for _, words := range []string{"evening watch", "devils", "cnn", "late"} {
			r, err := w.b.Search(ctx, who, words, true)
			if err == nil {
				r.Query, r.Took = "", 0
			}
			put("search "+words, r, err)
		}
		tune, err := w.b.Tune(ctx, who, "2")
		put("digits", tune, err)
		for _, when := range []string{"now", "today", "week"} {
			e, err := w.b.Events(ctx, who, when, "", "")
			put("events "+when, e, err)
		}
		lib, err := w.b.Library(ctx, who)
		put("library", lib, err)
		for _, key := range []string{cnn, slot} {
			d, err := w.b.Channel(ctx, who, key, 0)
			put("channel "+key, d, err)
		}
		card, _ := w.b.Card(ctx, who, cnn)
		put("card", card, nil)
		airing, err := w.b.Airing(ctx, who, "Evening", 9, func(a, b string) bool { return a == b })
		put("series", airing, err)
		return out
	}
	before := ask(shut)
	w.change(store.ChannelChange{Key: cnn, Locked: new(true)}, store.ChannelChange{Key: slot, Locked: new(true)})
	told := func(all map[string]string) (names []string) {
		for name, body := range all {
			if strings.Contains(body, "Evening Watch") || strings.Contains(body, "Late Watch") || strings.Contains(strings.ToLower(body), game) {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		return names
	}
	if n := told(before); len(n) < 12 {
		t.Fatalf("the test looks at nothing: %v", n)
	}
	after := ask(shut)
	if n := told(after); len(n) > 0 {
		t.Errorf("told by %v", n)
		for _, name := range n {
			t.Logf("%s: %.600s", name, after[name])
		}
	}
	if !strings.Contains(after["guide mine"], `"lock":"shut"`) || !strings.Contains(after["search cnn"], cnn) || !strings.Contains(after["digits"], `"lock":"shut"`) {
		t.Error("the channel itself is gone from the lists")
	}
	_, err = w.b.Program(ctx, shut, cnn, w.at.Unix())
	if no, ok := errors.AsType[*api.Fail](err); !ok || no.Code != "locked" || no.Key != cnn {
		t.Errorf("a program's page: %v", err)
	}
	if !w.b.Shut(shut, cnn) || w.b.Shut(w.sam, cnn) {
		t.Error("shut, or not")
	}
	// On a grown-up's own screen all is as it was, with the mark.
	own := ask(w.sam)
	if n, was := told(own), told(before); !slices.Equal(n, was) {
		t.Errorf("their own screen: %v, before %v", n, was)
	}
	// A screen takes an answer away when the PIN's time is over by the mark in it.
	for _, name := range told(own) {
		if !strings.Contains(own[name], `"lock":"open"`) {
			t.Errorf("no mark in %s: %.400s", name, own[name])
		}
	}
	// Also on a card that comes with no card of its channel: a program's, a game's.
	for name, body := range own {
		var answer any
		w.ok(json.Unmarshal([]byte(body), &answer))
		var walk func(any)
		walk = func(v any) {
			switch v := v.(type) {
			case []any:
				for _, x := range v {
					walk(x)
				}
			case map[string]any:
				title, _ := v["title"].(string)
				if (v["kind"] == "program" || v["kind"] == "event") && (strings.HasSuffix(title, " Watch") || strings.HasPrefix(title, "Devils")) && v["lock"] != api.LockOpen {
					t.Errorf("%s: %s %q has no mark", name, v["kind"], title)
				}
				for _, x := range v {
					walk(x)
				}
			}
		}
		walk(answer)
	}
	// And on a program's card, which a search and the shelves give out.
	v, err := w.b.view(ctx, w.sam)
	w.ok(err)
	i, _ := v.s.ChannelAt(cnn)
	if c := v.program(i, on.Schedule[0]); c.Lock != api.LockOpen {
		t.Errorf("a program's card: %+v", c)
	}
	// A PIN for this one channel opens this one.
	with := shut
	with.Opened = cnn
	g, err := w.b.Guide(ctx, with, GuideAsk{Scope: "news"})
	w.ok(err)
	if g.Channels[0].Lock != api.LockOpen || len(g.Rows[0]) == 0 {
		t.Errorf("opened: %+v", g.Channels[0])
	}
}

func TestSortsArePerPersonAndPerList(t *testing.T) {
	w := newWorld(t)
	base := w.list(w.sam, GuideAsk{Scope: "mine"})
	w.ok(w.b.SortScope(ctx, w.sam, "mine", api.ScopeChoice{Sort: new("hand"), Keys: []string{base[2], base[0]}}))
	want := append([]string{base[2], base[0], base[1]}, base[3:]...)
	if got := w.list(w.sam, GuideAsk{Scope: "mine"}); !slices.Equal(got, want) {
		t.Errorf("by hand: %v, want %v", got, want)
	}
	if got := w.list(w.sam, GuideAsk{Scope: "mine", Sort: "number"}); !slices.Equal(got, base) {
		t.Errorf("asked for the list's own: %v", got)
	}
	w.ok(w.b.SortScope(ctx, w.sam, "mine", api.ScopeChoice{Sort: new("name")}))
	if got := w.list(w.sam, GuideAsk{Scope: "mine", Sort: "hand"}); !slices.Equal(got, want) {
		t.Errorf("the order by hand is forgotten: %v", got)
	}
	if err := w.b.SortScope(ctx, w.sam, "mine", api.ScopeChoice{Sort: new("mood")}); err == nil {
		t.Error("a sort nobody knows")
	}
	if err := w.b.SortScope(ctx, w.sam, "fav", api.ScopeChoice{Sort: new("name")}); err == nil {
		t.Error("favorites have an order of their own")
	}
	w.ok(w.b.SortScope(ctx, w.sam, "mine", api.ScopeChoice{Sort: new("")}))

	w.ok(w.st.AddFavorite(ctx, "sam", base[1], store.Snap{}))
	if got := w.list(w.sam, GuideAsk{Scope: "mine", Favs: "only"}); !slices.Equal(got, base[1:2]) {
		t.Errorf("favorites only: %v", got)
	}
	w.ok(w.st.SetPrefs(ctx, "sam", api.Prefs{Languages: []string{"en"}, FavsFirst: true}))
	if got := w.list(w.sam, GuideAsk{Scope: "mine"}); got[0] != base[1] {
		t.Errorf("favorites first: %v", got)
	}
	if got := w.list(w.sam, GuideAsk{Scope: "mine", Favs: "mixed"}); !slices.Equal(got, base) {
		t.Errorf("as they come: %v", got)
	}
	bare := w.list(w.sam, GuideAsk{Scope: "all", Bare: true})
	if !slices.Contains(bare, "c:us:espn") || slices.Contains(bare, "c:us:cnn") {
		t.Errorf("without listings: %v", bare)
	}
	w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: base[2], At: w.at.Unix(), Secs: 60, Snap: store.Snap{Kind: "channel"}}))
	w.at = w.at.Add(historyAge)
	if got := w.list(w.sam, GuideAsk{Scope: "recent"}); !slices.Equal(got, base[2:3]) {
		t.Errorf("recent: %v", got)
	}
}

func TestTheRailInTheOrderSomebodyWants(t *testing.T) {
	w := newWorld(t)
	rules := func(r catalog.GroupRules) {
		t.Helper()
		w.ok(w.st.SetSetting(ctx, catalog.GroupsSetting, r))
		w.ok(w.b.cat.Edited(ctx))
	}
	groups := func(who model.Viewer) []string {
		return slices.DeleteFunc(w.rail(who), func(id string) bool { return !strings.HasPrefix(id, "group:") })
	}
	if got := groups(w.sam); got[0] != "group:USA | ESPN PLUS" {
		t.Errorf("ours: %v", got)
	}
	rules(catalog.GroupRules{By: catalog.GroupsProvider, Clean: true})
	if got := groups(w.sam); got[0] != "group:USA | NEWS" || got[1] != "group:USA | SPORTS" {
		t.Errorf("the provider's: %v", got)
	}
	// A screen that keeps an order of its own is told the provider's too, whatever this answer is sorted by.
	rules(catalog.GroupRules{Clean: true})
	all, err := w.b.Scopes(ctx, w.sam)
	w.ok(err)
	place := map[string]int{}
	for _, x := range all {
		if place[x.ID] = x.Place; (x.Kind == "group") != (x.Place > 0) {
			t.Errorf("%s has the place %d", x.ID, x.Place)
		}
	}
	if place["group:USA | NEWS"] >= place["group:USA | SPORTS"] || place["group:USA | SPORTS"] >= place["group:USA | ESPN PLUS"] {
		t.Errorf("the provider's order: %v", place)
	}
	rules(catalog.GroupRules{By: catalog.GroupsHand, Keys: []string{"group:USA | KIDS", "mine"}})
	if got := w.rail(w.sam); got[0] != "group:USA | KIDS" || got[1] != "mine" || got[2] != "fav" {
		t.Errorf("by hand: %v", got)
	}
	// Somebody's own order wins over the house's.
	w.ok(w.st.SetPrefs(ctx, "sam", api.Prefs{Languages: []string{"en"}, GroupsBy: catalog.GroupsHand, Groups: []string{"news"}}))
	if got := w.rail(w.sam); got[0] != "news" || got[1] != "fav" {
		t.Errorf("their own: %v", got)
	}
	// A built-in list out of the rail, and back.
	w.ok(w.b.SortScope(ctx, w.sam, "news", api.ScopeChoice{Hidden: new(true)}))
	if slices.Contains(w.rail(w.sam), "news") || !slices.Contains(w.list(w.sam, GuideAsk{Scope: "all"}), "c:us:cnn") {
		t.Error("the list is still there, or its channels went with it")
	}
	h, err := w.b.Hidden(ctx, w.sam)
	w.ok(err)
	if len(h.Groups) != 1 || h.Groups[0].Key != "scope:news" || h.Groups[0].Name != "News" || h.Groups[0].Count != 1 {
		t.Errorf("what is hidden: %+v", h.Groups)
	}
	w.ok(w.st.Unhide(ctx, "sam", h.Groups[0].Key))
	if !slices.Contains(w.rail(w.sam), "news") {
		t.Error("it did not come back")
	}
}

func TestAHiddenKindOfMovie(t *testing.T) {
	w := newWorld(t)
	has := func(kind model.TitleKind) bool {
		b, err := w.b.Wall(ctx, w.sam, WallAsk{Kind: kind})
		w.ok(err)
		return slices.ContainsFunc(b.Genres, func(f api.Facet) bool { return f.ID == "drama" })
	}
	if !has(model.Film) || !has(model.Show) {
		t.Fatal("no dramas")
	}
	w.ok(w.st.HideMany(ctx, "sam", []store.Item{{Key: "films:drama"}}, true))
	h, err := w.b.Hidden(ctx, w.sam)
	w.ok(err)
	if len(h.Groups) != 1 || h.Groups[0].Name != "Drama" {
		t.Errorf("turned off, it keeps the name it had in the list: %+v", h.Groups)
	}
	if has(model.Film) || !has(model.Show) {
		t.Error("hidden for movies means for movies")
	}
	home, err := w.b.Home(ctx, w.sam)
	w.ok(err)
	if slices.ContainsFunc(home.Rows, func(r api.Row) bool { return r.ID == "genre-drama" && strings.HasPrefix(r.More, "/movies") }) {
		t.Error("it still has a shelf")
	}
}

// The PIN's time is over and the channel it was for still plays: the lists name what is on there, on that screen, and nothing may be done
// with it that wants a PIN.
func TestTheListsNameWhatPlaysBehindAPIN(t *testing.T) {
	const cnn = "c:us:cnn"
	w := newWorld(t)
	w.change(store.ChannelChange{Key: cnn, Locked: new(true)})
	shut := w.sam
	shut.Shut = true
	told := func() string {
		g, err := w.b.Guide(ctx, shut, GuideAsk{Words: "cnn", Hours: 0.5})
		w.ok(err)
		d, err := w.b.Channel(ctx, shut, cnn, 0)
		w.ok(err)
		return fmt.Sprint(g.Channels[0].Lock, len(g.Rows[0]), " ", d.Card.Lock, len(d.Schedule))
	}
	if got := told(); got != "shut0 shut0" {
		t.Errorf("nothing plays: %s", got)
	}
	w.h.open = cnn
	if got := told(); got != "open1 open2" {
		t.Errorf("it plays: %s", got)
	}
	if !w.b.Shut(shut, cnn) {
		t.Error("what is done with it wants no PIN any more")
	}
}

// Whoever moves the listings of a channel sees what would be on now, also where nothing keeps what was on.
func TestAChannelsPageGoesBackWhenAsked(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		e.Program(4, "Harbor Quiz", evening.Add(-3*time.Hour), evening.Add(-2*time.Hour))
		e.Program(4, "Two Days Ago", evening.Add(-49*time.Hour), evening.Add(-48*time.Hour))
	})
	for back, want := range map[int]string{0: "Harbor Pups", 24: "Harbor Quiz, Harbor Pups", 900: "Harbor Quiz, Harbor Pups"} {
		d, err := w.b.Channel(ctx, w.sam, "c:us:disney-channel", back)
		w.ok(err)
		var got []string
		for _, p := range d.Schedule {
			got = append(got, p.Title)
		}
		if s := strings.Join(got, ", "); s != want {
			t.Errorf("%d hours back: %s, want %s", back, s, want)
		}
	}
	shut := w.sam
	shut.Shut = true
	w.change(store.ChannelChange{Key: "c:us:disney-channel", Locked: new(true)})
	if d, err := w.b.Channel(ctx, shut, "c:us:disney-channel", 24); err != nil || len(d.Schedule) > 0 {
		t.Errorf("a locked channel tells what was on: %+v %v", d.Schedule, err)
	}
}

func TestAChannelsPageSaysWhatWasChanged(t *testing.T) {
	w := newWorld(t)
	w.change(store.ChannelChange{Key: "c:us:cnn", Name: new("News One"), Number: new(77), Shift: new(int64(1800)), Snap: store.Snap{Title: "CNN"}},
		store.ChannelChange{Key: "c:us:away", Name: new("Away"), Snap: store.Snap{Title: "Away TV"}})
	d, err := w.b.Channel(ctx, w.sam, "c:us:cnn", 0)
	w.ok(err)
	if d.Edit == nil || d.Edit.Shift != 30 || d.Was.Name != "CNN" || d.Card.Title != "News One" || d.Card.Number != 77 {
		t.Errorf("%+v %+v", d.Edit, d.Was)
	}
	if cards, err := w.b.Tune(ctx, w.sam, "77"); err != nil || len(cards) != 1 || cards[0].Key != "c:us:cnn" {
		t.Errorf("the number typed on a remote: %+v %v", cards, err)
	}
	all, err := w.b.Edits(ctx, w.sam)
	w.ok(err)
	if len(all.Channels) != 2 || all.Channels[0].Card.Key != "c:us:cnn" || !all.Channels[1].Gone || all.Channels[1].Was.Name != "Away TV" {
		t.Errorf("%+v", all.Channels)
	}
}
