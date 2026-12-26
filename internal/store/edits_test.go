package store

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func ptr[T any](v T) *T { return &v }

func edits(t *testing.T, s *Store) map[string]ChannelEdit {
	t.Helper()
	out := map[string]ChannelEdit{}
	for _, e := range got(s.ChannelEdits(ctx))(t) {
		out[e.Key] = e
	}
	return out
}

func TestAChannelsChangesArePartsAndGoBack(t *testing.T) {
	s, _ := open(t)
	change := func(c ChannelChange) []ChannelEdit {
		t.Helper()
		return got(s.ChangeChannels(ctx, []ChannelChange{c}))(t)
	}
	change(ChannelChange{Key: "c:us:cnn", Name: ptr("News One"), Snap: Snap{Title: "CNN"}})
	change(ChannelChange{Key: "c:us:cnn", Number: ptr(5), Locked: ptr(true)})
	e := edits(t, s)["c:us:cnn"]
	must(t, e.Name == "News One" && e.Number == 5 && e.Locked && e.Snap.Title == "CNN", "both parts: %+v", e)
	change(ChannelChange{Key: "c:us:cnn", Name: ptr(""), Locked: ptr(false)})
	e = edits(t, s)["c:us:cnn"]
	must(t, e.Name == "" && e.Number == 5 && !e.Locked, "the number alone is left: %+v", e)

	// An own number is one channel's. Who had it is said, and a row that was only that is gone.
	lost := change(ChannelChange{Key: "c:us:espn", Number: ptr(5)})
	must(t, len(lost) == 1 && lost[0].Key == "c:us:cnn" && lost[0].Snap.Title == "CNN", "who lost it: %+v", lost)
	all := edits(t, s)
	must(t, len(all) == 1 && all["c:us:espn"].Number == 5, "rows: %+v", all)
	must(t, len(change(ChannelChange{Key: "c:us:espn", Number: ptr(5)})) == 0, "its own number was taken from itself")
	change(ChannelChange{Key: "c:us:espn", Number: ptr(0)})
	must(t, len(edits(t, s)) == 0, "a channel as the lists have it still has a row")
}

func TestEditsFollowAChannelToItsNewName(t *testing.T) {
	s, _ := open(t)
	got(s.ChangeChannels(ctx, []ChannelChange{
		{Key: "c:us:cnn", Name: ptr("News One"), Snap: Snap{Title: "CNN", Sources: []model.SourceID{"live:1"}}},
		{Key: "c:us:espn", Logo: ptr("c:us:cnn")},
	}))(t)
	id := got(s.SaveHouseGroup(ctx, 0, HouseGroupChange{Name: ptr("Kitchen"), Set: []Item{{Key: "c:us:espn"}, {Key: "c:us:cnn"}}}))(t)
	ok(t, s.SetSort(ctx, "sam", "news", ByHand, []string{"c:us:cnn", "c:us:fox"}))
	// The provider renamed the row, and the lists know it by another key now.
	n := got(s.Reconcile(ctx, index{has: map[string]bool{"c:us:cable-news": true}, keyOf: map[model.SourceID]string{"live:1": "c:us:cable-news"}}))(t)
	must(t, n == 1, "%d keys moved", n)
	all := edits(t, s)
	must(t, all["c:us:cable-news"].Name == "News One" && all["c:us:espn"].Logo == "c:us:cable-news", "edits: %+v", all)
	groups := got(s.HouseGroups(ctx))(t)
	must(t, len(groups) == 1 && groups[0].ID == id && slices.Equal(keys(groups[0].Items), []string{"c:us:espn", "c:us:cable-news"}), "groups: %+v", groups)
	_, hand, err := s.Sorts(ctx, "sam")
	ok(t, err)
	must(t, slices.Equal(hand["news"], []string{"c:us:cable-news", "c:us:fox"}), "by hand: %v", hand)
}

func TestAPictureLivesAsLongAsAChannelHasIt(t *testing.T) {
	s, _ := open(t)
	got(s.KeepPicture(ctx, "abc", []byte("\x89PNG"), []ChannelChange{{Key: "c:us:cnn"}, {Key: "c:us:espn"}}))(t)
	must(t, edits(t, s)["c:us:cnn"].Logo == OwnLogo+"abc", "%+v", edits(t, s))
	got(s.ChangeChannels(ctx, []ChannelChange{{Key: "c:us:cnn", Logo: ptr("")}}))(t)
	must(t, string(got(s.Picture(ctx, "abc"))(t)) == "\x89PNG", "the picture went while a channel has it")
	got(s.ChangeChannels(ctx, []ChannelChange{{Key: "c:us:espn", Logo: ptr(NoLogo)}}))(t)
	_, err := s.Picture(ctx, "abc")
	must(t, errors.Is(err, ErrNotFound), "a picture nobody has: %v", err)
}

func TestGroupsOfTheHouse(t *testing.T) {
	s, _ := open(t)
	id := got(s.SaveHouseGroup(ctx, 0, HouseGroupChange{Name: ptr("Sunday 🏈"), Set: []Item{{Key: "c:a"}, {Key: "c:b"}}}))(t)
	got(s.SaveHouseGroup(ctx, id, HouseGroupChange{Add: []Item{{Key: "c:c"}, {Key: "c:a"}}, Drop: []string{"c:b"}}))(t)
	g := got(s.HouseGroups(ctx))(t)
	must(t, len(g) == 1 && g[0].Name == "Sunday 🏈" && slices.Equal(keys(g[0].Items), []string{"c:a", "c:c"}), "%+v", g)
	got(s.SaveHouseGroup(ctx, id, HouseGroupChange{Set: []Item{{Key: "c:c"}, {Key: "c:a"}}}))(t)
	must(t, slices.Equal(keys(got(s.HouseGroups(ctx))(t)[0].Items), []string{"c:c", "c:a"}), "the new order")
	_, err := s.SaveHouseGroup(ctx, id+1, HouseGroupChange{Name: ptr("x")})
	must(t, errors.Is(err, ErrNotFound), "a group nobody made: %v", err)

	ok(t, s.EditGroup(ctx, "house:1", nil, ptr(true)))
	ok(t, s.EditGroup(ctx, "group:USA | NEWS", ptr("News"), nil))
	must(t, got(s.AsksPIN(ctx))(t), "a locked group is a lock")
	ok(t, s.DeleteHouseGroup(ctx, id))
	must(t, !got(s.AsksPIN(ctx))(t), "the lock of a deleted group stayed")
	ok(t, s.EditGroup(ctx, "group:USA | NEWS", ptr(""), nil))
	must(t, len(got(s.GroupEdits(ctx))(t)) == 0, "a group as the lists have it still has a row")
}

func TestExportCarriesWhatTheHouseChanged(t *testing.T) {
	s, _ := open(t)
	got(s.ChangeChannels(ctx, []ChannelChange{{Key: "c:us:cnn", Name: ptr("News One"), Number: ptr(4), Shift: ptr(int64(1800)), Locked: ptr(true)}}))(t)
	got(s.KeepPicture(ctx, "abc", []byte{0x89, 0, 0xff}, []ChannelChange{{Key: "c:us:cnn"}}))(t)
	got(s.SaveHouseGroup(ctx, 0, HouseGroupChange{Name: ptr("Kitchen"), Set: []Item{{Key: "c:us:cnn"}}}))(t)
	ok(t, s.EditGroup(ctx, "news", ptr("Headlines"), nil))
	ok(t, s.SetSort(ctx, "sam", "news", ByHand, []string{"c:us:cnn"}))
	ok(t, s.CreateDevice(ctx, Device{ID: "tv", Name: "TV", Kind: "tv", Trust: TrustShared}, []byte("hash")))
	ok(t, s.SetLocks(ctx, "tv", Locks{Minutes: 30, Start: true}))
	ok(t, s.SetOpened(ctx, "tv", Opened{Until: 99}))
	var file, old bytes.Buffer
	ok(t, s.Export(ctx, &file))
	must(t, !bytes.Contains(file.Bytes(), []byte("open_until")), "what is open on a screen is in the export")

	other, _ := open(t)
	ok(t, other.Export(ctx, &old))
	ok(t, other.Import(ctx, bytes.NewReader(file.Bytes())))
	e := edits(t, other)["c:us:cnn"]
	must(t, e.Name == "News One" && e.Number == 4 && e.Shift == 1800 && e.Locked && e.Logo == OwnLogo+"abc", "%+v", e)
	must(t, slices.Equal(got(other.Picture(ctx, "abc"))(t), []byte{0x89, 0, 0xff}), "the picture came over changed")
	must(t, len(got(other.HouseGroups(ctx))(t)[0].Items) == 1 && got(other.GroupEdits(ctx))(t)[0].Name == "Headlines", "groups")
	by, hand, err := other.Sorts(ctx, "sam")
	ok(t, err)
	must(t, by["news"] == ByHand && len(hand["news"]) == 1, "sorts: %v %v", by, hand)
	ok(t, other.CreateDevice(ctx, Device{ID: "tv", Name: "TV", Kind: "tv", Trust: TrustShared}, []byte("hash")))
	must(t, got(other.Device(ctx, "tv"))(t).Locks == Locks{Minutes: 30, Start: true}, "how the screen asks")

	// A file from before there were any leaves them alone.
	text := bytes.ReplaceAll(old.Bytes(), []byte(`"channel_edits"`), []byte(`"unheard_of"`))
	ok(t, other.Import(ctx, bytes.NewReader(text)))
	must(t, edits(t, other)["c:us:cnn"].Name == "News One", "an old export took the names away")
}

func TestWatchTimeStartsOver(t *testing.T) {
	s, c := open(t)
	ok(t, s.AddWatched(ctx, "sam", Watched{Key: "c:us:cnn", At: c.now().Unix(), Secs: 600, Screen: "tv"}))
	then := c.now().Unix()
	c.advance(time.Hour)
	ok(t, s.AddWatched(ctx, "sam", Watched{Key: "c:us:espn", At: c.now().Unix(), Secs: 60, Screen: "tv"}))
	must(t, len(got(s.ChannelSeconds(ctx, "sam", 0))(t)) == 2, "all of it")
	must(t, len(got(s.ChannelSeconds(ctx, "sam", then))(t)) == 1, "since then")
	must(t, slices.Equal(got(s.RecentChannels(ctx, "sam", 5))(t), []string{"c:us:espn", "c:us:cnn"}), "the last ones first")
}

func TestBringingAddsAndTakesNothingAway(t *testing.T) {
	s, _ := open(t)
	ok(t, s.AddFavorite(ctx, "sam", "c:mine", Snap{}))
	got(s.SaveList(ctx, "sam", 0, "Sports", []Item{{Key: "c:a"}}))(t)
	b := Brought{Favorites: []Item{{Key: "c:x"}, {Key: "c:mine"}, {Key: "c:y"}}, Hidden: []Item{{Key: "group:XXX"}}, Lists: []List{{Name: "Sports", Items: []Item{{Key: "c:b"}, {Key: "c:a"}}}, {Name: "Kids", Items: []Item{{Key: "c:k"}}}}}
	rev := s.Rev("sam")
	ok(t, s.Bring(ctx, "sam", b))
	ok(t, s.Bring(ctx, "sam", b)) // twice is once
	must(t, s.Rev("sam") != rev, "nobody hears of it")
	must(t, slices.Equal(keys(got(s.Favorites(ctx, "sam"))(t)), []string{"c:mine", "c:x", "c:y"}), "%v", keys(got(s.Favorites(ctx, "sam"))(t)))
	lists := got(s.Lists(ctx, "sam"))(t)
	must(t, len(lists) == 2 && slices.Equal(keys(lists[0].Items), []string{"c:a", "c:b"}) && len(lists[1].Items) == 1, "%+v", lists)
	must(t, slices.Equal(keys(got(s.Hidden(ctx, "sam"))(t)), []string{"group:XXX"}), "hidden")
	ok(t, s.HideMany(ctx, "sam", []Item{{Key: "group:XXX"}}, false))
	must(t, len(got(s.Hidden(ctx, "sam"))(t)) == 0, "brought back")
}
