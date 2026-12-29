package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

// The lists make one channel of two that the house had both changed. What either was stays, a lock above all.
func TestTwoChangedChannelsThatBecomeOne(t *testing.T) {
	late := ChannelChange{Key: "c:us:late", Name: ptr("Late"), Number: ptr(7), Shift: ptr(int64(1800)), Locked: ptr(true), Snap: Snap{Title: "Late", Sources: []model.SourceID{"live:1"}}}
	night := ChannelChange{Key: "c:us:night", Name: ptr("Night"), Snap: Snap{Title: "Night TV", Sources: []model.SourceID{"live:2"}}}
	for name, to := range map[string]string{"one of the two": "c:us:night", "a third": "c:us:nights"} {
		s, _ := open(t)
		got(s.ChangeChannels(ctx, []ChannelChange{late, night}))(t)
		got(s.Reconcile(ctx, index{has: map[string]bool{to: true}, keyOf: map[model.SourceID]string{"live:1": to, "live:2": to}}))(t)
		all := edits(t, s)
		e := all[to]
		must(t, len(all) == 1 && e.Locked && e.Number == 7 && e.Shift == 1800, "%s: %+v", name, all)
		if to == night.Key {
			must(t, e.Name == "Night", "its own name went: %+v", e)
		}
		must(t, len(e.Snap.Sources) == 2, "%s: the next reading follows it by %v", name, e.Snap.Sources)
	}
}

// The lists make two of a channel that is locked: both are, and what was recorded of the one there was stays
// locked too. A lock that is taken off one of them then is not given again at every reading.
func TestALockIsOnEveryPartOfASplitChannel(t *testing.T) {
	s, _ := open(t)
	got(s.ChangeChannels(ctx, []ChannelChange{{Key: "c:us:late", Name: ptr("Late One"), Locked: ptr(true), Snap: Snap{Title: "Late", Sources: []model.SourceID{"live:1", "live:2"}}},
		{Key: "c:us:west", Name: ptr("West"), Snap: Snap{Title: "Late West"}}, {Key: "c:us:open", Name: ptr("Open"), Snap: Snap{Title: "Open", Sources: []model.SourceID{"live:3", "live:4"}}}}))(t)
	id := got(s.SaveHouseGroup(ctx, 0, HouseGroupChange{Name: ptr("Nights"), Set: []Item{{Key: "c:us:late", Snap: Snap{Title: "Late", Sources: []model.SourceID{"live:1", "live:2"}}}, {Key: "c:us:x"}}}))(t)
	idx := index{has: map[string]bool{"c:us:east": true, "c:us:west": true, "c:us:a": true, "c:us:b": true, "c:us:x": true},
		keyOf: map[model.SourceID]string{"live:1": "c:us:east", "live:2": "c:us:west", "live:3": "c:us:a", "live:4": "c:us:b"}}
	n := got(s.Reconcile(ctx, idx))(t)
	all := edits(t, s)
	must(t, all["c:us:east"].Locked && all["c:us:west"].Locked && all["c:us:west"].Name == "West" && all["c:us:late"].Locked, "%+v", all)
	must(t, n > 0, "nobody is told to read the changes again")
	must(t, !all["c:us:a"].Locked && all["c:us:open"].Name == "Open", "one that was not locked: %+v", all)
	groups := got(s.HouseGroups(ctx))(t)
	must(t, groups[0].ID == id && slices.Equal(keys(groups[0].Items), []string{"c:us:east", "c:us:late", "c:us:west", "c:us:x"}), "a group of the house has %v", keys(groups[0].Items))

	got(s.ChangeChannels(ctx, []ChannelChange{{Key: "c:us:east", Locked: ptr(false)}}))(t)
	got(s.SaveHouseGroup(ctx, id, HouseGroupChange{Drop: []string{"c:us:east"}}))(t)
	must(t, got(s.Reconcile(ctx, idx))(t) == 0, "it is split anew")
	must(t, !edits(t, s)["c:us:east"].Locked && len(got(s.HouseGroups(ctx))(t)[0].Items) == 3, "what somebody took off is back")
}

// Several writes that belong together are there together, or not at all.
func TestWritesThatAreOneStep(t *testing.T) {
	s, _ := open(t)
	no := errors.New("no")
	step := func(fail error) error {
		return s.Together(ctx, func(ctx context.Context) error {
			got(s.ChangeChannels(ctx, []ChannelChange{{Key: "c:us:cnn", Name: ptr("News One")}}))(t)
			ok(t, s.ChooseGuide(ctx, "c:us:cnn", GuideChoice{Guide: "g", Channel: "x"}, Snap{}))
			ok(t, s.HideMany(ctx, "sam", []Item{{Key: "c:us:cnn"}}, true))
			ok(t, s.RemoveFavorite(ctx, "sam", "c:us:fox"))
			got(s.SaveHouseGroup(ctx, 0, HouseGroupChange{Name: ptr("Kitchen")}))(t)
			return fail
		})
	}
	ok(t, s.AddFavorite(ctx, "sam", "c:us:fox", Snap{}))
	there := func() []int {
		return []int{len(edits(t, s)), len(got(s.GuideChoices(ctx))(t)), len(got(s.Hidden(ctx, "sam"))(t)), len(got(s.HouseGroups(ctx))(t)), 1 - len(got(s.Favorites(ctx, "sam"))(t))}
	}
	must(t, errors.Is(step(no), no) && slices.Equal(there(), []int{0, 0, 0, 0, 0}), "half of it: %v", there())
	ok(t, step(nil))
	must(t, slices.Equal(there(), []int{1, 1, 1, 1, 1}), "all of it: %v", there())
}

// Ten thousand channels get numbers in one step, and then each the next one, which is somebody else's. Nobody can save a place
// meanwhile. It takes about a second; looking in the table for whose number each is took ten and more.
func TestNumberingEveryChannelIsQuick(t *testing.T) {
	const many, most = 10_000, slowed * 5 * time.Second
	s, _ := open(t)
	began := time.Now()
	for round := range 2 {
		list := make([]ChannelChange, many)
		for i := range list {
			list[i] = ChannelChange{Key: fmt.Sprint("c:us:ch-", i), Number: ptr(1 + i + round)}
		}
		got(s.ChangeChannels(ctx, list))(t)
	}
	took := time.Since(began)
	all := edits(t, s)
	must(t, len(all) == many && all["c:us:ch-0"].Number == 2 && all["c:us:ch-9999"].Number == many+1, "numbers: %d", len(all))
	must(t, took < most, "it takes %v", took)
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
	got(s.DeleteHouseGroup(ctx, id, ""))(t)
	must(t, !got(s.AsksPIN(ctx))(t), "the lock of a deleted group stayed")
	ok(t, s.EditGroup(ctx, "group:USA | NEWS", ptr(""), nil))
	must(t, len(got(s.GroupEdits(ctx))(t)) == 0, "a group as the lists have it still has a row")
}

func givePIN(t *testing.T, s *Store) {
	t.Helper()
	p := got(s.Profile(ctx, "sam"))(t)
	p.PINHash = "test-pin-hash"
	ok(t, s.UpdateProfile(ctx, p))
}

func TestExportCarriesWhatTheHouseChanged(t *testing.T) {
	s, _ := open(t)
	givePIN(t, s)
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
	givePIN(t, other)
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

// The same for each table that came after the first exports, also those that go with a person: an import makes
// everybody anew. Who is not in the file is gone, and what was theirs with them.
func TestAnOldExportTakesNothingAwayThatItDoesNotKnow(t *testing.T) {
	s, _ := open(t)
	givePIN(t, s)
	ok(t, s.CreateProfile(ctx, Profile{ID: "ada", Name: "Ada", Kind: Adult, Color: "news"}))
	var file bytes.Buffer
	ok(t, s.Export(ctx, &file))
	var old map[string]any
	ok(t, json.Unmarshal(file.Bytes(), &old))
	tables := old["tables"].(map[string]any)
	for table := range late {
		delete(tables, table)
	}
	tables["profiles"] = slices.DeleteFunc(tables["profiles"].([]any), func(p any) bool { return p.(map[string]any)["id"] == "ada" })
	before := got(json.Marshal(old))(t)

	got(s.KeepPicture(ctx, "abc", []byte{0x89, 0, 0xff}, []ChannelChange{{Key: "c:us:cnn", Name: ptr("News One")}}))(t)
	got(s.SaveHouseGroup(ctx, 0, HouseGroupChange{Name: ptr("Kitchen"), Set: []Item{{Key: "c:us:cnn"}}}))(t)
	ok(t, s.EditGroup(ctx, "news", ptr("Headlines"), ptr(true)))
	ok(t, s.SetLocks(ctx, "tv", Locks{Minutes: 30}))
	got(s.SaveScreenConfig(ctx, ScreenConfig{Screen: "tv", Name: "TV", Body: `{"a":1}`}, 0))(t)
	got(s.AddSubtitle(ctx, Subtitle{Key: "m:x-2000", Name: "x", Cues: 1}, []byte{1}, Snap{}))(t)
	for _, who := range []string{"sam", "ada"} {
		ok(t, s.SetSort(ctx, who, "news", ByHand, []string{"c:us:cnn", "c:us:espn"}))
		ok(t, s.SaveProgram(ctx, SavedProgram{Profile: who, Channel: "c:us:cnn", Start: 1000, Stop: 2000, Title: "Harbor Report"}))
	}
	rows := func() map[string]int {
		out := map[string]int{}
		for table := range late {
			var n int
			ok(t, s.row(ctx, "SELECT COUNT(*) FROM "+table, nil, &n))
			out[table] = n
		}
		return out
	}
	had := rows()
	for table, n := range had {
		must(t, n > 0, "the test has nothing in %s", table)
	}
	ok(t, s.Import(ctx, bytes.NewReader(before)))
	had["scope_sorts"], had["scope_items"], had["saved_programs"] = had["scope_sorts"]/2, had["scope_items"]/2, had["saved_programs"]/2 // Ada's went with her
	must(t, maps.Equal(rows(), had), "%v, before %v", rows(), had)
	by, hand, err := s.Sorts(ctx, "sam")
	ok(t, err)
	must(t, by["news"] == ByHand && slices.Equal(hand["news"], []string{"c:us:cnn", "c:us:espn"}), "sorts: %v %v", by, hand)
	must(t, slices.Equal(got(s.Picture(ctx, "abc"))(t), []byte{0x89, 0, 0xff}), "the picture changed")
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

// How the house orders and names its groups is a setting that came later: a file from before says nothing about it.
func TestAnOldExportLeavesTheRulesOfTheGroups(t *testing.T) {
	s, _ := open(t)
	givePIN(t, s)
	ok(t, s.SetSetting(ctx, "house", map[string]int{"reel": 4}))
	var before, after bytes.Buffer
	ok(t, s.Export(ctx, &before))
	ok(t, s.SetSetting(ctx, GroupsSetting, map[string]bool{"clean": true}))
	ok(t, s.SetSetting(ctx, "house", map[string]int{"reel": 9}))
	ok(t, s.Export(ctx, &after))
	ok(t, s.Import(ctx, bytes.NewReader(before.Bytes())))
	var rules map[string]bool
	must(t, got(s.Setting(ctx, GroupsSetting, &rules))(t) && rules["clean"], "an old file took them away")
	var house map[string]int
	must(t, got(s.Setting(ctx, "house", &house))(t) && house["reel"] == 4, "and what the file says was not taken: %v", house)
	// One that has them brings its own.
	ok(t, s.SetSetting(ctx, GroupsSetting, map[string]bool{"clean": false}))
	ok(t, s.Import(ctx, bytes.NewReader(after.Bytes())))
	rules = nil
	must(t, got(s.Setting(ctx, GroupsSetting, &rules))(t) && rules["clean"], "the file's own rules")
}

// Somebody reads what is hidden while a step with more in it is not done yet, and keeps that. When it is done they have to
// hear of it.
func TestAStepIsHeardOfWhenItIsDone(t *testing.T) {
	s, _ := open(t)
	var during uint64
	ok(t, s.Together(ctx, func(step context.Context) error {
		ok(t, s.HideMany(step, "sam", []Item{{Key: "group:XXX"}}, true))
		during = s.Rev("sam")
		must(t, len(got(s.Hidden(ctx, "sam"))(t)) == 0, "read before it is done")
		return nil
	}))
	must(t, s.Rev("sam") != during, "what was read in the middle counts as new for good")
	rev := s.Rev("sam")
	must(t, s.Together(ctx, func(context.Context) error { return ErrNotFound }) != nil, "no error")
	must(t, s.Rev("sam") == rev, "a step that came to nothing is told of")
}
