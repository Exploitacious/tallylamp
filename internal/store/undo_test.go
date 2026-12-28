package store

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

const lamp = "s:the-lamp-2020"

// everything is every row of the tables a press can change, as text: an Undo gives back exactly this.
func everything(t *testing.T, s *Store) []string {
	t.Helper()
	var out []string
	for _, table := range []string{"seen", "progress", "places", "favorites", "watchlist", "saved_programs", "follows", "taste"} {
		rs, err := s.w.QueryContext(ctx, "SELECT * FROM "+table)
		ok(t, err)
		cols, err := rs.Columns()
		ok(t, err)
		for rs.Next() {
			row := make([]any, len(cols))
			into := make([]any, len(cols))
			for i := range row {
				into[i] = &row[i]
			}
			ok(t, rs.Scan(into...))
			out = append(out, fmt.Sprint(table, " ", row))
		}
		ok(t, rs.Err())
		ok(t, rs.Close())
	}
	slices.Sort(out)
	return out
}

func same(t *testing.T, s *Store, want []string) {
	t.Helper()
	if got := everything(t, s); !slices.Equal(got, want) {
		t.Errorf("not as it was:\n got %v\nwant %v", got, want)
	}
}

// halfSeen is a show as somebody really has it: one episode marked, one marked not watched, two in the middle, one finished
// by watching, and a former place.
func halfSeen(t *testing.T, s *Store, c *clock) {
	t.Helper()
	ok(t, s.MarkSeen(ctx, "sam", lamp+"/1/1", true, Snap{Title: "The Lamp"}))
	ok(t, s.MarkSeen(ctx, "sam", lamp+"/2/1", false, Snap{Title: "The Lamp"}))
	c.advance(time.Hour)
	for _, p := range []Progress{
		{Key: lamp + "/1/3", Source: "episode:3", Pos: 600, Dur: 1800, Screen: "a", Place: "Kitchen iPad", Acted: c.now(), Fresh: true},
		{Key: lamp + "/2/2", Source: "episode:5", Pos: 95, Dur: 1800, Screen: "b", Place: "Desk", Acted: c.now(), Left: &Spot{Pos: 900, Dur: 1800, Place: "Desk", At: c.now()}},
		{Key: lamp + "/1/4", Source: "episode:4", Pos: 1800, Dur: 1800, Finished: true, Screen: "b", Acted: c.now()},
	} {
		_, err := s.SaveProgress(ctx, "sam", p)
		ok(t, err)
		c.advance(time.Minute)
	}
}

func TestUndoGivesBackEveryMarkAndPlaceUnderWhatWasMarked(t *testing.T) {
	season := []string{lamp + "/1"}
	upTo := []string{lamp + "/1/2", lamp + "/1/3", lamp + "/2/2"}
	for name, press := range map[string]struct {
		keys []string
		seen bool
	}{
		"a whole show watched":            {[]string{lamp}, true},
		"a whole show started over":       {[]string{lamp}, false},
		"a season":                        {season, true},
		"a season not watched":            {season, false},
		"one episode begun":               {[]string{lamp + "/1/3"}, true},
		"one episode marked, not watched": {[]string{lamp + "/1/1"}, false},
		"up to an episode":                {upTo, true},
		"keys inside one another":         {[]string{lamp + "/2", lamp + "/2/2", lamp}, true},
	} {
		t.Run(name, func(t *testing.T) {
			s, c := open(t)
			halfSeen(t, s, c)
			before := everything(t, s)
			id, err := s.MarkSeenUndoable(ctx, "sam", press.keys, press.seen, make([]Snap, len(press.keys)))
			ok(t, err)
			if slices.Equal(everything(t, s), before) {
				t.Fatal("the press changed nothing, so this proves nothing")
			}
			c.advance(5 * time.Second)
			_, err = s.Undo(ctx, "sam", id)
			ok(t, err)
			same(t, s, before)
		})
	}
}

func TestUndoLeavesWhatWasDoneSince(t *testing.T) {
	s, c := open(t)
	halfSeen(t, s, c)
	id, err := s.MarkSeenUndoable(ctx, "sam", []string{lamp}, true, []Snap{{}})
	ok(t, err)
	c.advance(time.Second)
	// Somebody starts the third episode on another screen before Undo is pressed: where they are now counts.
	_, err = s.SaveProgress(ctx, "sam", Progress{Key: lamp + "/1/3", Pos: 40, Dur: 1800, Screen: "tv", Acted: c.now(), Meant: true})
	ok(t, err)
	_, err = s.Undo(ctx, "sam", id)
	ok(t, err)
	at, err := s.Progress(ctx, "sam", lamp+"/1/3")
	ok(t, err)
	if at.Pos != 40 || at.Screen != "tv" {
		t.Errorf("the newer place was taken away: %+v", at)
	}
	if at, err = s.Progress(ctx, "sam", lamp+"/2/2"); err != nil || at.Pos != 95 {
		t.Errorf("the other place did not come back: %+v %v", at, err)
	}
	marks, err := s.SeenMarks(ctx, "sam")
	ok(t, err)
	want := []string{lamp + "/1/1", lamp + "/1/4", lamp + "/2/1"}
	if got := slices.Sorted(maps.Keys(marks)); !slices.Equal(got, want) {
		t.Errorf("marks %v, want %v", got, want)
	}
}

func TestUndoIsGoodOnceForAWhileAndOnlyForWhoPressed(t *testing.T) {
	s, c := open(t)
	ok(t, s.CreateProfile(ctx, Profile{ID: "mila", Name: "Mila", Kind: Adult, Color: "film"}))
	mark := func(seen bool) string {
		t.Helper()
		id, err := s.MarkSeenUndoable(ctx, "sam", []string{lamp}, seen, []Snap{{}})
		ok(t, err)
		return id
	}
	gone := func(profile, id string) {
		t.Helper()
		if _, err := s.Undo(ctx, profile, id); !errors.Is(err, ErrUndoGone) {
			t.Errorf("undo: %v, want gone", err)
		}
	}
	id := mark(true)
	gone("mila", id)
	gone("sam", "no-such-thing")
	_, err := s.Undo(ctx, "sam", id)
	ok(t, err)
	gone("sam", id)

	old := mark(true)
	c.advance(UndoFor)
	gone("sam", old)

	// Marked the other way since: the Undo of the first press would put back what is not wanted anymore.
	first := mark(true)
	c.advance(time.Second)
	mark(false)
	before := everything(t, s)
	if _, err := s.Undo(ctx, "sam", first); !errors.Is(err, ErrUndoStale) {
		t.Errorf("undo of a press that was overtaken: %v, want stale", err)
	}
	same(t, s, before)

	// A restore in between: nothing from before it is put back over what the file brought.
	var file bytes.Buffer
	ok(t, s.Export(ctx, &file))
	last := mark(true)
	ok(t, s.Import(ctx, &file))
	restored := everything(t, s)
	gone("sam", last)
	same(t, s, restored)

	// What is kept is bounded for each person.
	ids := []string{}
	for range undoMost + 1 {
		c.advance(time.Second)
		ids = append(ids, mark(true))
	}
	gone("sam", ids[0])
}

func TestUndoPutsBackWhatWasTakenOffASetWhereItWas(t *testing.T) {
	s, c := open(t)
	for _, k := range []string{"c:us:a", "c:us:b", "c:us:c"} {
		ok(t, s.AddFavorite(ctx, "sam", k, Snap{Title: k}))
		c.advance(time.Minute)
	}
	for _, k := range []string{"m:one", "m:two", "m:three"} {
		ok(t, s.AddWatch(ctx, "sam", k, Snap{Title: k}))
		c.advance(time.Minute)
	}
	ok(t, s.Follow(ctx, "sam", "t:nhl:rangers", Snap{Title: "Rangers"}))
	ok(t, s.Judge(ctx, "sam", "m:one", false, Snap{Title: "One"}))
	ok(t, s.SaveProgram(ctx, SavedProgram{Profile: "sam", Channel: "c:us:a", Start: 1_800_000_600, Stop: 1_800_002_400, Title: "Hour"}))
	c.advance(time.Hour)
	before := everything(t, s)
	for _, off := range []func() (string, error){
		func() (string, error) { return s.RemoveUndoable(ctx, "sam", OffFavorites, "c:us:a") },
		func() (string, error) { return s.RemoveUndoable(ctx, "sam", OffWatchlist, "m:two") },
		func() (string, error) { return s.RemoveUndoable(ctx, "sam", OffFollows, "t:nhl:rangers") },
		func() (string, error) { return s.RemoveUndoable(ctx, "sam", OffTaste, "m:one") },
		func() (string, error) { return s.RemoveProgramUndoable(ctx, "sam", "c:us:a", 1_800_000_600) },
	} {
		id, err := off()
		ok(t, err)
		if slices.Equal(everything(t, s), before) {
			t.Fatal("nothing was taken off")
		}
		c.advance(time.Second)
		_, err = s.Undo(ctx, "sam", id)
		ok(t, err)
		same(t, s, before)
	}
}
