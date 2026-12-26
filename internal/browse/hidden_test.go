package browse

import (
	"slices"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func TestWhatSomebodyHidIsNamed(t *testing.T) {
	w := newWorld(t)
	hide := func(profile, key, title string) {
		t.Helper()
		w.ok(w.st.Hide(ctx, profile, key, store.Snap{Title: title}))
	}
	hide("sam", "c:us:espn", "ESPN")
	hide("sam", "group:USA | NEWS", "USA | NEWS")
	hide("sam", "c:us:long-gone", "Long Gone TV")
	hide("sam", store.SetAside+"s:harbor-lights-2020", "Harbor Lights") // no channel: not named here

	got, err := w.b.Hidden(ctx, w.sam)
	w.ok(err)
	var channels, groups []string
	for _, c := range got.Channels {
		channels = append(channels, c.Key+" "+c.Title)
	}
	for _, g := range got.Groups {
		groups = append(groups, g.Key+" "+g.Name)
	}
	if !slices.Equal(channels, []string{"c:us:espn ESPN", "c:us:long-gone Long Gone TV"}) || got.Channels[0].Number == 0 {
		t.Errorf("channels: %v", channels)
	}
	if !slices.Equal(groups, []string{"group:USA | NEWS USA | NEWS"}) || got.Groups[0].Count != 1 {
		t.Errorf("groups: %v %+v", groups, got.Groups)
	}
	// And the rail and the guide go by it as before.
	scopes, err := w.b.Scopes(ctx, w.sam)
	w.ok(err)
	for _, s := range scopes {
		if s.ID == "group:USA | NEWS" {
			t.Error("the hidden group is still in the rail")
		}
	}
	g, err := w.b.Guide(ctx, w.sam, GuideAsk{Scope: "mine"})
	w.ok(err)
	for _, c := range g.Channels {
		if c.Key == "c:us:cnn" || c.Key == "c:us:espn" {
			t.Errorf("%s is hidden and in the guide", c.Key)
		}
	}

	// A child hears of no group and of no channel that is not for them.
	w.ok(w.st.CreateProfile(ctx, store.Profile{ID: "mila", Name: "Mila", Kind: store.Kid, Sees: store.SeesKids, Color: "kids"}))
	for _, key := range []string{"c:us:espn", "c:us:disney-channel", "group:USA | NEWS"} {
		hide("mila", key, key)
	}
	mila, err := w.b.Hidden(ctx, model.Viewer{Profile: "mila", Screen: "there"})
	w.ok(err)
	if len(mila.Groups) != 0 || len(mila.Channels) != 1 || mila.Channels[0].Key != "c:us:disney-channel" {
		t.Errorf("a child's: %+v", mila)
	}
}
