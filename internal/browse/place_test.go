package browse

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// keys are the channels of a window, without what every key starts with.
func keys(g *api.GuideWindow) []string {
	out := []string{}
	for _, c := range g.Channels {
		out = append(out, strings.TrimPrefix(c.Key, "c:us:"))
	}
	return out
}

func (w *world) page(q GuideAsk) *api.GuideWindow {
	w.t.Helper()
	g, err := w.b.Guide(ctx, w.sam, q)
	w.ok(err)
	return g
}

// sat watched a channel for so many seconds.
func (w *world) sat(key string, secs float64) {
	w.t.Helper()
	w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: "c:us:" + key, At: w.at.Add(-time.Hour).Unix(), Secs: secs, Snap: store.Snap{Kind: "channel"}}))
}

// The places of a list are only good for the order it had. A page from another order, or from
// another set of channels, says so by its version: two pages that agree on it fit together.
func TestAPageFromAnotherListSaysSo(t *testing.T) {
	w := newWorld(t)
	w.sat("cnn", 900)
	w.sat("espn", 600)
	w.at = w.at.Add(historyAge)
	all := func(offset int) GuideAsk { return GuideAsk{Scope: "all", Sort: "watched", Offset: offset, Limit: 2} }
	one, two := w.page(all(0)), w.page(all(2))
	if !slices.Equal(keys(one), []string{"cnn", "espn"}) {
		t.Fatalf("the first page: %v", keys(one))
	}
	if one.Version != two.Version || one.Version <= 0 || one.Version >= 1<<53 {
		t.Fatalf("two pages of one list, versions %d and %d (a browser holds 53 bits)", one.Version, two.Version)
	}
	// The same list in other hours is the same list, also when words are filtered for.
	later := all(2)
	later.From, later.Hours = w.at.Unix()+8*3600, 2
	if g := w.page(later); g.Version != one.Version {
		t.Errorf("other hours, another version: %d, %d", one.Version, g.Version)
	}
	found := GuideAsk{Scope: "all", Words: "watch"} // a title on CNN, for this evening only
	tonight := w.page(found)
	found.From = w.at.Unix() + 24*3600
	if g := w.page(found); g.Version != tonight.Version {
		t.Errorf("a search in other hours, another version: %d, %d", tonight.Version, g.Version)
	}

	// What they watch meanwhile does not move anything while the history is not read anew...
	w.sat("kgw", 1200)
	if g := w.page(all(2)); g.Version != one.Version || !slices.Equal(keys(g), keys(two)) {
		t.Fatalf("moved by watching alone: %v %d", keys(g), g.Version)
	}
	// ...but saving a film on a phone reads it anew, and then the next page is of another order.
	w.ok(w.st.AddWatch(ctx, "sam", "m:the-lantern-1978", store.Snap{}))
	moved := w.page(all(2))
	if slices.Equal(keys(moved), keys(two)) {
		t.Fatalf("the order did not change: %v", keys(moved))
	}
	if moved.Version == one.Version {
		t.Errorf("page one was %v, page two is now %v, under the same version %d", keys(one), keys(moved), moved.Version)
	}
	// Read anew with nothing moved, it is the same list: nobody has to fetch it again.
	w.ok(w.st.RemoveWatch(ctx, "sam", "m:the-lantern-1978"))
	if g := w.page(all(2)); g.Version != moved.Version {
		t.Errorf("the same list under another version: %d, %d", moved.Version, g.Version)
	}

	// The same for whatever else they change that moves a place, in whatever order.
	changes := func(what string, q GuideAsk, change func() error) {
		t.Helper()
		before := w.page(q)
		w.ok(change())
		after := w.page(q)
		if slices.Equal(keys(before), keys(after)) {
			t.Fatalf("%s: nothing moved: %v", what, keys(after))
		}
		if before.Version == after.Version {
			t.Errorf("%s: %v became %v under the same version %d", what, keys(before), keys(after), after.Version)
		}
	}
	changes("hiding a channel", GuideAsk{Scope: "all"}, func() error { return w.st.Hide(ctx, "sam", "c:us:cnn", store.Snap{}) })
	changes("showing it again", GuideAsk{Scope: "all"}, func() error { return w.st.Unhide(ctx, "sam", "c:us:cnn") })
	w.ok(w.st.AddFavorite(ctx, "sam", "c:us:kgw", store.Snap{}))
	changes("a new favorite", GuideAsk{Scope: "fav"}, func() error { return w.st.AddFavorite(ctx, "sam", "c:us:cnn", store.Snap{}) })
	changes("favorites in another order", GuideAsk{Scope: "fav"}, func() error { return w.st.OrderFavorites(ctx, "sam", []string{"c:us:cnn", "c:us:kgw"}) })
}

// A jump into a long list: the place of a channel is where the pages have it, under the same
// scope, order, filters and words.
func TestThePlaceOfAChannel(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		e.Channel("USA | LATINO", "US - UNIVISION HD", 0)
		for i := range 130 {
			e.Channel("USA | MANY", "US - STATION "+words(i)+" HD", 0)
		}
	})
	w.sat("kgw", 900)
	w.sat("espn", 600)
	w.ok(w.st.AddFavorite(ctx, "sam", "c:us:kgw", store.Snap{}))
	w.ok(w.st.AddFavorite(ctx, "sam", "c:us:cnn", store.Snap{}))
	w.ok(w.st.Hide(ctx, "sam", "c:us:disney-channel", store.Snap{}))
	w.at = w.at.Add(historyAge)

	// every reads a list as a screen would, page by page.
	every := func(q GuideAsk) (all []api.GuideChannel, version int64) {
		t.Helper()
		q.Limit = 30
		for {
			q.Offset = len(all)
			g := w.page(q)
			all, version = append(all, g.Channels...), g.Version
			if len(all) >= g.Total {
				return all, version
			}
		}
	}
	for _, q := range []GuideAsk{
		{}, {Scope: "all"}, {Scope: "all", Sort: "name"}, {Scope: "all", Sort: "watched"}, {Scope: "all", All: true, Sort: "provider"},
		{Scope: "fav"}, {Scope: "all", Words: "station birch"}, {Scope: "group:USA | MANY", Sort: "added"},
	} {
		list, version := every(q)
		if len(list) < 2 {
			t.Fatalf("%+v: a list of %d", q, len(list))
		}
		numbered := map[int]bool{}
		for i, c := range list {
			at, err := w.b.Place(ctx, w.sam, q, c.Key, 0)
			w.ok(err)
			if at.Index != i || at.Key != c.Key || at.Number != c.Number || at.Total != len(list) || at.Version != version || at.Scope == "" {
				t.Fatalf("%+v: %s is row %d of %d, version %d; told %+v", q, c.Key, i, len(list), version, at)
			}
			if c.Number == 0 || numbered[c.Number] {
				continue
			}
			numbered[c.Number] = true
			at, err = w.b.Place(ctx, w.sam, q, "", c.Number)
			w.ok(err)
			if at.Index != i || at.Key != c.Key {
				t.Fatalf("%+v: number %d is row %d (%s); told %+v", q, c.Number, i, c.Key, at)
			}
		}
	}

	refused := func(what string, q GuideAsk, key string, number, status int) {
		t.Helper()
		at, err := w.b.Place(ctx, w.sam, q, key, number)
		var f *api.Fail
		if !errors.As(err, &f) || f.Status != status || f.Message == "" {
			t.Errorf("%s: %+v, %v, want %d", what, at, err, status)
		}
	}
	all := GuideAsk{Scope: "all"}
	refused("what they hid", all, "c:us:disney-channel", 0, 404)
	if _, err := w.b.Place(ctx, w.sam, GuideAsk{Scope: "all", All: true}, "c:us:disney-channel", 0); err != nil {
		t.Errorf("what they hid, with all of it: %v", err)
	}
	refused("not one of the list", GuideAsk{Scope: "fav"}, "c:us:espn", 0, 404)
	refused("no such channel", all, "c:us:nobody", 0, 404)
	refused("no such number", all, "", 99999, 404)
	refused("no such list", GuideAsk{Scope: "list:9"}, "c:us:cnn", 0, 404)
	refused("no such order", GuideAsk{Scope: "all", Sort: "random"}, "c:us:cnn", 0, 400)
	refused("nothing asked for", all, "", 0, 400)
	refused("two things asked for", all, "c:us:cnn", 2, 400)

	// A child is told nothing of what is beyond them.
	w.ok(w.st.CreateProfile(ctx, store.Profile{ID: "mila", Name: "Mila", Kind: store.Kid, Sees: store.SeesKids, Color: "kids"}))
	mila := model.Viewer{Profile: "mila"}
	_, err := w.b.Place(ctx, mila, GuideAsk{Scope: "all", All: true}, "c:us:cnn", 0)
	var f *api.Fail
	if !errors.As(err, &f) || f.Status != 404 {
		t.Errorf("a child asking for the news: %v", err)
	}
}
