package browse

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog/catalogtest"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// The whole house as one list, and the orders a list can be asked for.
func TestEveryChannelInEveryOrder(t *testing.T) {
	w := newWorld(t, func(e *catalogtest.Engine) {
		e.Channel("USA | LATINO", "US - UNIVISION HD", 0)
		e.Channel("XXX | FOR ADULTS", "US - MIDNIGHT UNSPEAKABLE HD", 0)
		for i := range e.Live {
			e.Live[i].Added = time.Unix(1_700_000_000, 0)
		}
		e.Live[1].Added = time.Unix(1_790_000_000, 0) // ESPN came last
		e.Live[3].Added = time.Unix(1_780_000_000, 0) // Disney before it
	})
	ask := func(q GuideAsk) []string {
		t.Helper()
		q.Limit = 100
		g, err := w.b.Guide(ctx, w.sam, q)
		w.ok(err)
		if g.Total != len(g.Channels) {
			t.Fatalf("total %d of %d", g.Total, len(g.Channels))
		}
		out := []string{}
		for _, c := range g.Channels {
			out = append(out, strings.TrimPrefix(c.Key, "c:us:"))
		}
		return out
	}
	numbers := func(q GuideAsk) []int {
		t.Helper()
		g, err := w.b.Guide(ctx, w.sam, q)
		w.ok(err)
		var out []int
		for _, c := range g.Channels {
			out = append(out, c.Number)
		}
		return out
	}
	want := func(what string, got, want []string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}

	// By number; no event slots, nothing for adults, nothing in a language they do not follow.
	all := ask(GuideAsk{Scope: "all"})
	if !slices.IsSorted(numbers(GuideAsk{Scope: "all"})) {
		t.Errorf("not in number order: %v %v", all, numbers(GuideAsk{Scope: "all"}))
	}
	sorted := slices.Sorted(slices.Values(all))
	want("all", sorted, []string{"cnn", "disney-channel", "espn", "kgw"})
	w.ok(w.st.Hide(ctx, "sam", "c:us:cnn", store.Snap{}))
	g, err := w.b.Guide(ctx, w.sam, GuideAsk{Scope: "all"})
	w.ok(err)
	if g.Total != 3 || g.Held != 2 {
		t.Errorf("with one hidden: %d channels, %d held back", g.Total, g.Held)
	}
	everything := ask(GuideAsk{Scope: "all", All: true})
	want("everything", slices.Sorted(slices.Values(everything)), []string{"cnn", "disney-channel", "espn", "kgw", "univision"})
	if !slices.IsSorted(numbers(GuideAsk{Scope: "all", All: true})) {
		t.Errorf("everything is not in number order: %v", everything)
	}
	w.ok(w.st.Unhide(ctx, "sam", "c:us:cnn"))

	want("number", ask(GuideAsk{Scope: "all", Sort: "number"}), all)
	want("name", ask(GuideAsk{Scope: "all", Sort: "name"}), []string{"cnn", "disney-channel", "espn", "kgw"})
	want("provider", ask(GuideAsk{Scope: "all", Sort: "provider"}), []string{"cnn", "espn", "kgw", "disney-channel"})
	added := ask(GuideAsk{Scope: "all", Sort: "added"})
	want("added", added[:2], []string{"espn", "disney-channel"})
	for _, key := range []string{"c:us:kgw", "c:us:espn", "c:us:kgw"} {
		secs := 600.0
		if key == "c:us:kgw" {
			secs = 400
		}
		w.ok(w.st.AddWatched(ctx, "sam", store.Watched{Key: key, At: w.at.Add(-time.Hour).Unix(), Secs: secs, Snap: store.Snap{Kind: "channel"}}))
	}
	w.at = w.at.Add(historyAge) // history is read anew after a while
	watched := ask(GuideAsk{Scope: "all", Sort: "watched"})
	want("watched, most first", watched[:2], []string{"kgw", "espn"})
	rest := slices.DeleteFunc(slices.Clone(all), func(k string) bool { return k == "kgw" || k == "espn" })
	want("the rest as before", watched[2:], rest)
	// Any list of the house's takes an order; theirs keep the one they were put in.
	want("mine by name", ask(GuideAsk{Scope: "mine", Sort: "name"}), slices.Sorted(slices.Values(ask(GuideAsk{Scope: "mine"}))))
	for _, key := range []string{"c:us:kgw", "c:us:cnn"} {
		w.ok(w.st.AddFavorite(ctx, "sam", key, store.Snap{}))
	}
	want("favorites", ask(GuideAsk{Scope: "fav", Sort: "name"}), []string{"kgw", "cnn"})
	if _, err := w.b.Guide(ctx, w.sam, GuideAsk{Scope: "all", Sort: "random"}); err == nil {
		t.Error("an order that does not exist was taken")
	}

	scopes, err := w.b.Scopes(ctx, w.sam)
	w.ok(err)
	var rail []string
	for _, s := range scopes[:4] {
		rail = append(rail, s.ID)
	}
	want("the rail", rail, []string{"fav", "mine", "local", "all"})

	// A child's whole house is what a child may see, and no more of it for asking.
	w.ok(w.st.CreateProfile(ctx, store.Profile{ID: "mila", Name: "Mila", Kind: store.Kid, Sees: store.SeesKids, Color: "kids"}))
	kid, err := w.b.Guide(ctx, model.Viewer{Profile: "mila"}, GuideAsk{Scope: "all", All: true})
	w.ok(err)
	if kid.Total != 1 || kid.Channels[0].Key != "c:us:disney-channel" {
		t.Errorf("a child's: %+v", kid.Channels)
	}
}
