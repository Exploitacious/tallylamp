package app

// What was counted, ticked or changed is what goes and what comes back: the Watchlist page, the channels of a household,
// and the extra minutes of a recording.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// A saved program and a reminder of one broadcast go by one key and are two things. A removal takes what it names, and
// its Undo brings that back and nothing else.
func TestTheWatchlistLosesWhatWasNamed(t *testing.T) {
	h := newListsHouse(t)
	const film, show = "m:the-forbidden-lantern-2026", "s:forbidden-floor-2020"
	next := fmt.Sprintf("%s@%d", news, h.next)
	h.want(204, "PUT", "/api/watchlist/"+film, "sam", "", nil)
	h.want(204, "PUT", "/api/watchlist/"+next, "sam", "", nil)
	remind := fmt.Sprintf(`{"channel":%q,"start":%d,"title":"Harbor Tomorrow","before":5}`, news, h.next)
	h.want(204, "PUT", "/api/reminders/"+next, "sam", remind, nil)
	reminders := func() (out []api.Reminder) {
		h.want(200, "GET", "/api/reminders", "sam", "", &out)
		return out
	}
	had := func() (out []string) {
		l := h.library("sam")
		for _, c := range l.Watchlist {
			out = append(out, c.Key)
		}
		for _, p := range l.Programs {
			out = append(out, p.Key)
		}
		for _, r := range reminders() {
			out = append(out, "reminder "+r.Key)
		}
		slices.Sort(out)
		return out
	}

	var gone api.WatchlistRemoved
	h.want(200, "POST", "/api/watchlist/remove", "sam", fmt.Sprintf(`{"programs":[%q]}`, next), &gone)
	if gone.Programs != 1 || gone.Reminders != 0 || gone.Undo == "" || !slices.Equal(had(), []string{film, "reminder " + next}) {
		t.Fatalf("the saved program alone: %+v %v", gone, had())
	}
	h.want(204, "POST", "/api/undo/"+gone.Undo, "sam", "", nil)

	// The film is named twice and one thing that is not there: each that went is counted once.
	h.want(200, "POST", "/api/watchlist/remove", "sam", fmt.Sprintf(`{"titles":[%q,%q,"m:not-there"],"reminders":[%q]}`, film, film, next), &gone)
	if gone.Titles != 1 || gone.Programs != 0 || gone.Reminders != 1 || !slices.Equal(had(), []string{next}) {
		t.Fatalf("%+v %v", gone, had())
	}
	// Added since, and saved again since: the one stays, and the other stays as it is now.
	h.want(204, "PUT", "/api/watchlist/"+show, "sam", "", nil)
	h.want(204, "PUT", "/api/reminders/"+next, "sam", strings.Replace(remind, `"before":5`, `"before":30`, 1), nil)
	h.want(204, "POST", "/api/undo/"+gone.Undo, "sam", "", nil)
	if got := reminders(); !slices.Equal(had(), []string{next, film, "reminder " + next, show}) || got[0].Before != 30 {
		t.Errorf("after Undo: %v %+v", had(), got)
	}
	refusedWith(t, h.do("POST", "/api/undo/"+gone.Undo, "sam", ""), 410, "gone")

	// Nothing there: nothing to take back.
	h.want(200, "POST", "/api/watchlist/remove", "sam", `{"titles":["m:not-there"]}`, &gone)
	if gone != (api.WatchlistRemoved{}) {
		t.Errorf("%+v", gone)
	}
	refusedWith(t, h.do("POST", "/api/watchlist/remove", "sam", `{"programs":["m:one"]}`), 400, "bad_request")
}

// An Undo puts a canceled reminder back only where there is none for it by now.
func TestAReminderComesBackOnlyWhereThereIsNone(t *testing.T) {
	h := newListsHouse(t)
	path := fmt.Sprintf("/api/reminders/%s@%d", news, h.next)
	body := func(before int, more string) string {
		return fmt.Sprintf(`{"channel":%q,"start":%d,"title":"Harbor Tomorrow","before":%d%s}`, news, h.next, before, more)
	}
	before := func() int {
		var out []api.Reminder
		h.want(200, "GET", "/api/reminders", "sam", "", &out)
		if len(out) != 1 {
			t.Fatalf("%+v", out)
		}
		return out[0].Before
	}
	var back api.Undoable
	h.want(200, "PUT", path+"?undo=1", "sam", body(5, `,"ifNone":true`), &back)
	if back.Undo == "" || before() != 5 {
		t.Fatalf("put back: %+v", back)
	}
	h.want(204, "DELETE", path, "sam", "", nil)
	h.want(204, "PUT", path, "sam", body(30, ""), nil) // set again elsewhere, before the Undo
	h.want(200, "PUT", path+"?undo=1", "sam", body(5, `,"ifNone":true`), &back)
	if back.Undo != "" || before() != 30 {
		t.Errorf("over the one that is there: %+v %d", back, before())
	}
	h.want(204, "PUT", path, "sam", body(10, ""), nil) // as it always did, without it
	if before() != 10 {
		t.Errorf("a plain PUT: %d", before())
	}
}

// One change to many channels is named by the write itself, and its Undo gives each channel that it changed what it had:
// not one that joined the group since, and not one that was changed again.
func TestAChangeToChannelsIsUndoneExactly(t *testing.T) {
	h := newKidsHouse(t)
	const third = "c:us:unspeakable-tv"
	shift := func(key string) int {
		var all api.ChannelEdits
		h.want(200, "GET", "/api/channels/edits", "sam", "", &all)
		for _, c := range all.Channels {
			if c.Card.Key == key {
				return c.Edit.Shift
			}
		}
		return 0
	}
	group := func(id string) []string {
		var all api.Groups
		h.want(200, "GET", "/api/groups", "sam", "", &all)
		for _, g := range all.Groups {
			if g.ID == id {
				return g.Keys
			}
		}
		return nil
	}
	var g api.Group
	h.want(200, "POST", "/api/groups", "sam", fmt.Sprintf(`{"name":"Evenings","keys":[%q,%q]}`, news, toons), &g)
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"shift":15}`, nil)

	var done, back api.ChannelsChanged
	h.want(200, "POST", "/api/channels/edit?undo=1", "sam", fmt.Sprintf(`{"where":{"scope":%q},"set":{"shift":60}}`, g.ID), &done)
	if done.Count != 2 || done.Undo == "" || shift(news) != 60 || shift(toons) != 60 {
		t.Fatalf("%+v %d %d", done, shift(news), shift(toons))
	}
	h.want(200, "PUT", "/api/groups/"+g.ID, "sam", fmt.Sprintf(`{"add":[%q]}`, third), nil)
	h.want(200, "PUT", "/api/channels/"+third, "sam", `{"shift":30}`, nil)
	h.want(200, "PUT", "/api/channels/"+toons, "sam", `{"shift":-15}`, nil)

	// Only the route that asks what a change asks gives it back.
	refusedWith(t, h.do("POST", "/api/undo/"+done.Undo, "sam", ""), 410, "gone")
	refusedWith(t, h.do("POST", "/api/channels/undo/"+done.Undo, "mila", ""), 403, "adult_needed")
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", &back)
	if back.Count != 1 || shift(news) != 15 || shift(toons) != -15 || shift(third) != 30 {
		t.Errorf("%+v: %d %d %d", back, shift(news), shift(toons), shift(third))
	}
	refusedWith(t, h.do("POST", "/api/channels/undo/"+done.Undo, "sam", ""), 410, "gone")
	// What changes nothing has nothing to give back, and without ?undo=1 the answer is as it was.
	done = api.ChannelsChanged{}
	h.want(200, "PUT", "/api/channels/"+news+"?undo=1", "sam", `{"shift":15}`, &done)
	if done.Undo != "" {
		t.Errorf("nothing changed: %+v", done)
	}
	if rec := h.want(200, "PUT", "/api/channels/"+news, "sam", `{"shift":0}`, nil); strings.Contains(rec.Body.String(), "undo") {
		t.Errorf("not asked for: %s", rec.Body)
	}

	// A number that was swapped goes back to both.
	number := func(key string) int { c, _ := h.c.Playable().Channel(key); return c.Number }
	was, other := number(news), number(toons)
	h.want(200, "PUT", "/api/channels/"+news+"?undo=1", "sam", fmt.Sprintf(`{"number":%d,"name":"Night News"}`, other), &done)
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", nil)
	if c, _ := h.c.Playable().Channel(news); c.Number != was || number(toons) != other || c.Name == "Night News" {
		t.Errorf("%d %d %q", number(news), number(toons), c.Name)
	}
	// Given to a third channel since, the number stays with that one.
	h.want(200, "PUT", "/api/channels/"+news, "sam", `{"number":700}`, nil)
	h.want(200, "PUT", "/api/channels/"+news+"?undo=1", "sam", `{"number":701,"shift":45}`, &done)
	h.want(200, "PUT", "/api/channels/"+third, "sam", `{"number":700}`, nil)
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", nil)
	if number(third) != 700 || number(news) == 700 || number(news) == 701 || shift(news) != 0 {
		t.Errorf("%d %d %d", number(news), number(third), shift(news))
	}

	// Places in a group and in Favorites: only what the change put there goes, and what it took out comes back.
	h.want(204, "PUT", "/api/favorites/"+news, "sam", "", nil)
	favorites := func() (out []string) {
		var l api.Library
		h.want(200, "GET", "/api/library", "sam", "", &l)
		for _, c := range l.Favorites {
			out = append(out, c.Key)
		}
		return out
	}
	var other2 api.Group
	h.want(200, "POST", "/api/groups", "sam", fmt.Sprintf(`{"name":"Kitchen","keys":[%q]}`, news), &other2)
	h.want(200, "POST", "/api/channels/edit?undo=1", "sam",
		fmt.Sprintf(`{"keys":[%q,%q],"set":{"hidden":true},"into":[%q,"fav"],"outOf":[%q]}`, news, toons, other2.ID, g.ID), &done)
	if got := group(other2.ID); !slices.Equal(got, []string{news, toons}) || !slices.Equal(group(g.ID), []string{third}) || !slices.Equal(favorites(), []string{news, toons}) {
		t.Fatalf("%v %v %v", got, group(g.ID), favorites())
	}
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", nil)
	hidden, err := h.st.Hidden(ctx, h.ids["sam"])
	if err != nil || len(hidden) != 0 || !slices.Equal(group(other2.ID), []string{news}) || !slices.Equal(group(g.ID), []string{news, toons, third}) || !slices.Equal(favorites(), []string{news}) {
		t.Errorf("%v %v %v %v %v", hidden, err, group(other2.ID), group(g.ID), favorites())
	}
	// A group that is deleted meanwhile has nowhere to put a channel back into.
	h.want(200, "POST", "/api/channels/edit?undo=1", "sam", fmt.Sprintf(`{"keys":[%q],"set":{"shift":90},"outOf":[%q]}`, news, other2.ID), &done)
	h.want(204, "DELETE", "/api/groups/"+other2.ID, "sam", "", nil)
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", nil)
	if shift(news) != 0 || group(other2.ID) != nil {
		t.Errorf("%d %v", shift(news), group(other2.ID))
	}

	// A lock that it lifted is put back, and one that it set is lifted only with the PIN. What is refused is kept.
	h.want(200, "PUT", "/api/channels/"+news+"?undo=1", "sam", `{"locked":true}`, &done)
	refusedWith(t, h.do("POST", "/api/channels/undo/"+done.Undo, "sam", ""), 403, "settings_locked")
	h.want(200, "POST", "/api/unlock", "sam", `{"pin":"1234","what":"settings"}`, nil)
	h.want(200, "POST", "/api/channels/undo/"+done.Undo, "sam", "", nil)
	var d api.ChannelDetail
	h.want(200, "GET", "/api/channels/"+news, "sam", "", &d)
	if d.Card.Lock != "" {
		t.Errorf("still locked: %+v", d.Card)
	}
}

// "Default" is the household's minutes, in a new booking and in a changed one, and 0 is none.
func TestDefaultIsTheHouseholdsMinutes(t *testing.T) {
	h := newKidsHouse(t)
	h.want(200, "PUT", "/api/house", "sam", `{"padStart":3,"padStop":4}`, nil)
	start := time.Now().Add(30 * time.Hour).Unix()
	var r api.Recording
	pads := func(want ...int) {
		t.Helper()
		if r.PadStart != want[0] || r.PadStop != want[1] {
			t.Errorf("start early %d and end late %d, want %v", r.PadStart, r.PadStop, want)
		}
		r = api.Recording{}
	}
	body := func(more string) string {
		return fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":"Lamp","fromReel":false%s}`, news, start, start+3600, more)
	}
	h.want(200, "POST", "/api/recordings", "sam", body(`,"padStart":0,"padStop":-1`), &r)
	one := fmt.Sprintf("/api/recordings/%d", r.ID)
	pads(0, 4)
	h.want(200, "PUT", one, "sam", body(`,"padStart":-1,"padStop":9`), &r)
	pads(3, 9)
	h.want(200, "PUT", one, "sam", body(""), &r) // left out: as it was
	pads(3, 9)
	h.want(200, "PUT", "/api/house", "sam", `{"padStart":6,"padStop":7}`, nil)
	h.want(200, "PUT", one, "sam", body(`,"padStart":-1,"padStop":0`), &r)
	pads(6, 0)
	h.want(200, "PUT", one, "sam", body(`,"padStop":-1`), &r)
	pads(6, 7)

	for _, rule := range []string{
		fmt.Sprintf(`{"channel":%q,"title":"The Harbor Show"`, news),
		fmt.Sprintf(`{"channel":%q,"title":"Lamp hour","at":"12:00","minutes":30`, news),
	} {
		var s api.Series
		h.want(200, "POST", "/api/series", "sam", rule+`,"padStart":0,"padStop":0}`, &s)
		at := fmt.Sprintf("/api/series/%d", s.ID)
		if *s.Rule.PadStart != 0 || *s.Rule.PadStop != 0 {
			t.Errorf("none: %d %d", *s.Rule.PadStart, *s.Rule.PadStop)
		}
		h.want(200, "PUT", at, "sam", rule+`,"padStart":-1,"padStop":-1}`, &s)
		if *s.Rule.PadStart != 6 || *s.Rule.PadStop != 7 {
			t.Errorf("default: %d %d", *s.Rule.PadStart, *s.Rule.PadStop)
		}
		var tried api.SeriesTry
		h.want(200, "POST", "/api/series/try", "sam", rule+`,"padStart":-1}`, &tried)
		if *tried.Rule.PadStart != 6 {
			t.Errorf("tried: %d", *tried.Rule.PadStart)
		}
	}
}

// One booked by hand that nobody named goes by its channel. The sentences say its hour, which the name does not.
func TestOneCalledAfterItsChannelSaysItsHour(t *testing.T) {
	h := newKidsHouse(t)
	ch, _ := h.c.Playable().Channel(news)
	start := time.Now().Add(30 * time.Hour).Truncate(time.Minute)
	var r api.Recording
	h.want(200, "POST", "/api/recordings", "sam", fmt.Sprintf(`{"channel":%q,"start":%d,"stop":%d,"title":%q,"fromReel":false}`, news, start.Unix(), start.Unix()+3600, ch.Name), &r)
	// The moment, for a screen with a clock of its own, and the household's clock beside it.
	if said := ch.Name + " at " + play.Stamp(start) + " will be recorded."; r.Card.Title != ch.Name || r.SayTimed != said ||
		!strings.HasPrefix(r.Say, ch.Name+" at ") || r.Say == ch.Name+" will be recorded." {
		t.Errorf("%q: %q, %q", r.Card.Title, r.Say, r.SayTimed)
	}
	rule := fmt.Sprintf(`{"channel":%q,"title":%q,"at":"12:00","minutes":30}`, news, ch.Name)
	h.want(200, "POST", "/api/series", "sam", rule, nil)
	refused := h.do("POST", "/api/series", "sam", rule)
	if refused.Code != 409 || !strings.Contains(refused.Body.String(), ch.Name+" is already set to record at that time.") {
		t.Errorf("%d %s", refused.Code, refused.Body)
	}
}
