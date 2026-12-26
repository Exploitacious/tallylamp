package catalog

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/store"
)

func ptr[T any](v T) *T { return &v }

func (w *world) change(list ...store.ChannelChange) []store.ChannelEdit {
	w.t.Helper()
	lost, err := w.st.ChangeChannels(ctx, list)
	if err != nil {
		w.t.Fatal(err)
	}
	w.edited()
	return lost
}

func (w *world) edited() {
	w.t.Helper()
	if err := w.c.Edited(ctx); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) channel(key string) model.Channel {
	w.t.Helper()
	c, ok := w.c.Current().Channel(key)
	if !ok {
		w.t.Fatalf("no channel %s", key)
	}
	return *c
}

const (
	first  = "c:us:harbor-news-100"
	second = "c:us:harbor-news-101"
	third  = "c:us:harbor-news-102"
)

func TestTheHouseNamesAndNumbersItsChannels(t *testing.T) {
	w := newWorld(t)
	w.e.Edit(func() {
		w.e.Live[0].Icon, w.e.Live[1].Icon = "http://pictures.test/a.png", "http://pictures.test/b.png"
	})
	w.all()
	was, other := w.channel(first), w.channel(second)
	version := w.c.Current().Version
	w.change(store.ChannelChange{Key: first, Name: ptr("Harbor ⚓"), Number: ptr(other.Number)})
	now := w.channel(first)
	if now.Name != "Harbor ⚓" || now.Number != other.Number || w.c.Current().Version <= version {
		t.Fatalf("%q %d", now.Name, now.Number)
	}
	// Whoever had the number has the one that is free now, nobody has none, and a remote finds both.
	if got := w.channel(second).Number; got != was.Number {
		t.Errorf("the other one has %d, want %d", got, was.Number)
	}
	if i, _ := w.c.Current().Numbered(other.Number); w.c.Current().Live.Channels[i].Key != first {
		t.Error("the number leads to the old channel")
	}
	if !w.c.Current().Live.Matches(place(w, first), []string{"harbor", "100"}) {
		t.Error("the filter no longer finds it by the name in the lists")
	}
	// What the curator made is still there, to go back to.
	if p := w.c.Current().Live.Plain[place(w, first)]; p.Name != was.Name || p.Number != was.Number {
		t.Errorf("the original is %q %d", p.Name, p.Number)
	}
	// Another reading of the lists, and one in which the channel is missing, change nothing about it.
	row := w.e.Live[0]
	w.e.Edit(func() { w.e.Live = w.e.Live[1:] })
	w.read(liveList)
	if _, ok := w.c.Current().Channel(first); ok {
		t.Fatal("the test took nothing away")
	}
	w.open()
	w.c.Connect(w.e)
	w.at = w.at.AddDate(0, 0, 7)
	w.e.Edit(func() { w.e.Live = append([]model.RawLive{row}, w.e.Live...) })
	w.read(liveList)
	if c := w.channel(first); c.Name != "Harbor ⚓" || c.Number != other.Number {
		t.Errorf("a week later: %q %d", c.Name, c.Number)
	}
	w.change(store.ChannelChange{Key: first, Name: ptr(""), Number: ptr(0)})
	if c := w.channel(first); c.Name != was.Name || c.Number != was.Number || w.channel(second).Number != other.Number {
		t.Errorf("back: %q %d", c.Name, c.Number)
	}
}

func place(w *world, key string) int {
	i, _ := w.c.Current().ChannelAt(key)
	return i
}

func TestNumbered(t *testing.T) {
	for name, c := range map[string]struct{ auto, own, want []int }{
		"nothing":                       {[]int{1, 2, 3}, []int{0, 0, 0}, []int{1, 2, 3}},
		"two trade places":              {[]int{1, 2, 3}, []int{0, 0, 1}, []int{3, 2, 1}},
		"a number nobody has":           {[]int{1, 2, 3}, []int{0, 40, 0}, []int{1, 40, 3}},
		"what was given up is taken":    {[]int{1, 2, 3, 4}, []int{0, 1, 2, 0}, []int{3, 1, 2, 4}},
		"each has the other's":          {[]int{1, 2}, []int{2, 1}, []int{2, 1}},
		"the new holder had none":       {[]int{1, 2, 0}, []int{0, 0, 2}, []int{1, 3, 2}},
		"a provider's twice":            {[]int{5, 5, 6}, []int{0, 0, 5}, []int{6, 6, 5}},
		"its own is what it had anyway": {[]int{1, 2}, []int{1, 0}, []int{1, 2}},
		// A provider may have one number twice. Then what was given up can lead back to where it began.
		"twice, and one has it as its own":     {[]int{5, 5}, []int{5, 0}, []int{5, 6}},
		"three times, and one has it":          {[]int{5, 5, 5, 6}, []int{0, 5, 0, 0}, []int{7, 5, 8, 6}},
		"a third has one of two that trade":    {[]int{5, 7, 5}, []int{7, 5, 0}, []int{7, 5, 8}},
		"the next free one is nobody's own":    {[]int{5, 5, 0}, []int{5, 0, 6}, []int{5, 7, 6}},
		"nor behind the highest anybody typed": {[]int{5, 5, 6}, []int{5, 0, 99_999}, []int{5, 7, 99_999}},
	} {
		var got []int
		within(t, name, func() { got = numbered(c.auto, c.own) })
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// Whatever the provider lists and whatever somebody types: an own number is there and is nobody else's, and
// who has nothing to do with any of it stays.
func TestNumberedWhateverTheListsSay(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	within(t, "random lists", func() {
		for range 20_000 {
			n := 1 + r.IntN(7)
			auto, own := make([]int, n), make([]int, n)
			for i := range auto {
				auto[i] = r.IntN(6)
			}
			for i, k := range r.Perm(8)[:n] {
				if r.IntN(2) == 0 {
					own[i] = k
				}
			}
			got := numbered(auto, own)
			for i := range got {
				if own[i] > 0 && got[i] != own[i] || own[i] == 0 && got[i] > 0 && slices.Contains(own, got[i]) ||
					own[i] == 0 && !slices.Contains(own, auto[i]) && got[i] != auto[i] || auto[i] > 0 && got[i] == 0 {
					t.Errorf("auto %v, own %v: %v", auto, own, got)
					return
				}
			}
		}
	})
}

// within ends a test that would hang.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatalf("%s: it never ends", what)
	}
}

// The provider has a number twice, and one of the two is given that very number: the house goes on, and
// so it does when it starts again.
func TestAProvidersNumberThatIsThereTwice(t *testing.T) {
	w := newWorld(t)
	w.e.Edit(func() {
		for i := range w.e.Live {
			w.e.Live[i].Num = 900 + i
		}
		w.e.Live[1].Num = 900
	})
	w.set.Numbers = NumbersProvider
	w.all()
	if a, b := w.channel(first).Number, w.channel(second).Number; a != 900 || b != 900 {
		t.Fatalf("the test needs one number twice: %d and %d", a, b)
	}
	if _, err := w.st.ChangeChannels(ctx, []store.ChannelChange{{Key: first, Number: ptr(900)}}); err != nil {
		t.Fatal(err)
	}
	look := func(when string) {
		t.Helper()
		if a, b := w.channel(first).Number, w.channel(second).Number; a != 900 || b != 960 {
			t.Errorf("%s: %d and %d", when, a, b)
		}
	}
	var err error
	within(t, "taking it in", func() { err = w.c.Edited(ctx) })
	if err != nil {
		t.Fatal(err)
	}
	look("changed")
	within(t, "the next start", w.open)
	look("started again")
}

func TestProvidersNumbers(t *testing.T) {
	w := newWorld(t)
	w.e.Edit(func() {
		for i := range w.e.Live {
			w.e.Live[i].Num = 900 + i
		}
	})
	w.set.Numbers = NumbersProvider
	w.all()
	if n := w.channel(second).Number; n != 901 {
		t.Errorf("number %d", n)
	}
	w.change(store.ChannelChange{Key: first, Number: ptr(901)})
	if a, b := w.channel(first).Number, w.channel(second).Number; a != 901 || b != 900 {
		t.Errorf("%d and %d", a, b)
	}
}

func TestTheHousesClockForAChannel(t *testing.T) {
	w := newWorld(t)
	w.all()
	on := func(at time.Time) string {
		if p := w.c.Current().Programs(first, at, at.Add(time.Minute)); len(p) == 1 {
			return p[0].Title
		}
		return ""
	}
	w.change(store.ChannelChange{Key: first, Shift: ptr(int64(7200))})
	if on(w.at) != "" || on(w.at.Add(2*time.Hour)) != "Evening Watch" {
		t.Error("its listings did not move by two hours")
	}
	w.change(store.ChannelChange{Key: first, Shift: ptr(int64(0))})
	if on(w.at) != "Evening Watch" {
		t.Error("and not back")
	}
}

func TestLogosOfTheHouse(t *testing.T) {
	plain := []model.Channel{{Key: "a", LogoRef: "http://a", LogoID: "1"}, {Key: "b", LogoRef: "http://b", LogoID: "2"}, {Key: "c", LogoRef: "http://c", LogoID: "3"}, {Key: "d", LogoID: "4"}}
	e := &Edits{}
	got := e.over(plain, map[int]*store.ChannelEdit{0: {Logo: "b"}, 1: {Logo: store.NoLogo}, 2: {Logo: store.OwnLogo + "mine"}, 3: {Logo: "gone"}}, []int{0, 0, 0, 0})
	var ids []string
	for _, c := range got {
		ids = append(ids, c.LogoID)
	}
	if !slices.Equal(ids, []string{"2", "", "mine", "4"}) { // b's own, not what b has now; and the provider's where the other channel is away
		t.Errorf("%q", ids)
	}
	if plain[0].LogoID != "1" {
		t.Error("the original changed")
	}
}

func TestGroupsAndLocksOfTheHouse(t *testing.T) {
	w := newWorld(t)
	w.e.Channel("UK | NEWS", "UK - TIDE NEWS HD", 0)
	w.e.Channel("XXX | LATE", "XXX - Late One", 0)
	w.all()
	id, err := w.st.SaveHouseGroup(ctx, 0, store.HouseGroupChange{Name: ptr("Mornings"), Set: []store.Item{{Key: third}, {Key: "c:us:nobody"}, {Key: first}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.st.SetSetting(ctx, GroupsSetting, GroupRules{Clean: true}); err != nil {
		t.Fatal(err)
	}
	if err := w.st.EditGroup(ctx, "news", ptr("Headlines"), nil); err != nil {
		t.Fatal(err)
	}
	if err := w.st.EditGroup(ctx, "house:1", nil, ptr(true)); err != nil {
		t.Fatal(err)
	}
	w.edited()
	s := w.c.Current()
	scope := func(id string) Scope {
		t.Helper()
		i, ok := s.Live.scope[id]
		if !ok {
			t.Fatalf("no scope %s", id)
		}
		return s.Live.Scopes[i]
	}
	if g := scope("house:1"); id != 1 || g.Name != "Mornings" || !g.Locked || len(g.Channels) != 2 || s.Live.Channels[g.Channels[0]].Key != third {
		t.Errorf("the house's group: %+v", g)
	}
	if a, b := scope("group:USA | NEWS"), scope("group:UK | NEWS"); a.Name != "News (USA)" || b.Name != "News (UK)" || a.Was != "USA | NEWS" || a.Adult {
		t.Errorf("clean names: %+v %+v", a, b)
	}
	if !scope("group:XXX | LATE").Adult {
		t.Error("the group for adults says nothing about it")
	}
	if n := scope("news"); n.Name != "Headlines" || n.Was != "News" || !n.Named {
		t.Errorf("a renamed kind: %+v", n)
	}
	for key, want := range map[string]bool{first: true, second: false, third: true} {
		if got := s.Shut(key, ""); got != want {
			t.Errorf("%s shut %v", key, got)
		}
	}
	if s.Shut(first, first) || !s.Shut(first, third) {
		t.Error("a PIN for one channel opens that one")
	}
	if by := s.Live.LockedBy(place(w, first)); !slices.Equal(by, []string{"Mornings"}) {
		t.Errorf("locked by %v", by)
	}
}

// A child's reach goes by the name in the lists: nobody makes a late night block a children's
// channel by calling it something else.
func TestAnotherNameIsNoWayIn(t *testing.T) {
	w := newWorld(t)
	w.e.Channel("USA | KIDS", "US - Adult Swim HD", 0)
	w.e.Channel("USA | KIDS", "US - Tide Toons HD", 0)
	w.all()
	const late, toons = "c:us:adult-swim", "c:us:tide-toons"
	w.change(store.ChannelChange{Key: late, Name: ptr("Cartoons")}, store.ChannelChange{Key: toons, Name: ptr("Toonami")})
	s := w.c.Current()
	if s.Allows(Kids, late) || !s.Allows(Kids, toons) {
		t.Errorf("allowed: late %v, toons %v", s.Allows(Kids, late), s.Allows(Kids, toons))
	}
}

func TestTheSearchFollowsAChange(t *testing.T) {
	w := newWorld(t)
	w.all()
	find := func(words string) []string {
		var out []string
		for _, g := range w.c.Current().Index().Query(words, search.Options{Now: w.at, Limit: 5}).Groups {
			for _, h := range g.Hits {
				if h.Kind == search.Channel {
					out = append(out, h.Key)
				}
			}
		}
		return out
	}
	w.change(store.ChannelChange{Key: first, Name: ptr("Zebra Crossing")})
	if got := find("harbor news 100"); !slices.Contains(got, first) { // the index of the moment before answers
		t.Errorf("at once: %v", got)
	}
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); w.c.reindex(ctx) }()
	for end := time.Now().Add(5 * time.Second); !w.c.Current().finder.Load().own; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no new index")
		}
	}
	stop()
	<-done
	if got := find("zebra"); !slices.Contains(got, first) {
		t.Errorf("by its new name: %v", got)
	}
	if got := find("harbor news 100"); !slices.Contains(got, first) {
		t.Errorf("by its old name: %v", got)
	}
}

// A reading of the lists that was being put together while somebody changed a channel must not
// bring the old name back.
func TestAChangeDuringAReadingCounts(t *testing.T) {
	w := newWorld(t)
	w.all()
	once := false
	w.c.cfg.Prepare = func(*Snapshot) {
		if !once {
			once = true
			w.change(store.ChannelChange{Key: first, Name: ptr("In between")})
		}
	}
	w.e.Edit(func() { w.e.Live[5].Name += " NEW" })
	w.read(liveList)
	if n := w.channel(first).Name; !once || n != "In between" {
		t.Errorf("it is called %q", n)
	}
}

// shuts is which of these is closed on a screen that asks for the PIN.
func (w *world) shuts(keys ...string) (out []string) {
	for _, k := range keys {
		if w.c.Current().Shut(k, "") {
			out = append(out, k)
		}
	}
	return out
}

// The provider drops a row for a day. Its recordings and its history are still there, and they are as locked as
// the channel was, however it was locked; so is the way to take the lock off.
func TestALockOutlivesItsChannel(t *testing.T) {
	for name, lock := range map[string]func(w *world){
		"by itself": func(w *world) { w.change(store.ChannelChange{Key: first, Locked: ptr(true)}) },
		"with a group of the house": func(w *world) {
			_, err := w.st.SaveHouseGroup(ctx, 0, store.HouseGroupChange{Name: ptr("Mine"), Set: []store.Item{{Key: first}}})
			w.ok(err)
			w.ok(w.st.EditGroup(ctx, "house:1", nil, ptr(true)))
		},
		"with a group of the provider": func(w *world) { w.ok(w.st.EditGroup(ctx, "group:USA | NIGHT", nil, ptr(true))) },
		"with a kind of channel":       func(w *world) { w.ok(w.st.EditGroup(ctx, "country:us", nil, ptr(true))) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.e.Channel("USA | NIGHT", "x", 0)
			night := w.e.Live[len(w.e.Live)-1].CategoryIDs
			w.e.Live = w.e.Live[:len(w.e.Live)-1]
			w.e.Live[0].CategoryIDs = night
			w.all()
			lock(w)
			w.edited()
			if n := w.shuts(first); len(n) != 1 || !w.c.Current().Live.Locks() {
				t.Fatal("the lock does nothing")
			}
			row := w.e.Live[0]
			w.e.Edit(func() { w.e.Live = slices.Clone(w.e.Live[1:]) })
			for _, again := range []bool{false, true} { // and after the next start
				if again {
					w.open()
					w.c.Connect(w.e)
				}
				w.read(liveList)
				if _, ok := w.c.Current().Channel(first); ok {
					t.Fatal("the test took nothing away")
				}
				if n := w.shuts(first); len(n) != 1 || !w.c.Current().Live.Locks() {
					t.Errorf("while it is away (started again: %v) it is open", again)
				}
				if w.c.Current().Shut(first, first) {
					t.Error("the PIN for it does not open it")
				}
			}
			w.e.Edit(func() { w.e.Live = append(slices.Clone(w.e.Live), row) })
			w.read(liveList)
			if n := w.shuts(first); len(n) != 1 {
				t.Error("it is back, and open")
			}
		})
	}
}

func (w *world) ok(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) scope(id string) Scope {
	w.t.Helper()
	if x := w.c.Current().ScopeOf(id); x != nil {
		return *x
	}
	w.t.Fatalf("no scope %s", id)
	return Scope{}
}

// A provider's group goes by another name one day. What the house calls it and its lock go along; where nobody can say
// which one it is now, everything that was locked with it stays locked, and the house is told of a group that is away.
func TestALockFollowsAProvidersGroup(t *testing.T) {
	const old, now = "group:USA | NIGHT", "group:US | NIGHT"
	locked := []string{"c:us:pier-1", "c:us:pier-2", "c:us:pier-3", "c:us:pier-4", "c:us:pier-5"}
	start := func(t *testing.T) *world {
		w := newWorld(t)
		for i := range 5 {
			w.e.Channel("USA | NIGHT", fmt.Sprintf("US - PIER %d HD", i+1), 0)
		}
		w.all()
		w.ok(w.st.EditGroup(ctx, old, ptr("Late"), ptr(true)))
		w.edited()
		if n := w.shuts(append(locked, first)...); !slices.Equal(n, locked) {
			t.Fatalf("locked: %v", n)
		}
		return w
	}
	category := func(w *world, name string) string {
		all := slices.Clone(w.e.Categories["live"])
		id := fmt.Sprint("new-", len(all))
		w.e.Categories["live"] = append(all, model.RawCategory{ID: id, Name: name})
		return id
	}
	move := func(w *world, id string, rows ...int) {
		w.e.Live = slices.Clone(w.e.Live)
		for _, k := range rows {
			w.e.Live[60+k].CategoryIDs = []string{id}
		}
	}
	for name, rename := range map[string]func(w *world){
		"the same list by another name": func(w *world) {
			all := slices.Clone(w.e.Categories["live"])
			i := slices.IndexFunc(all, func(c model.RawCategory) bool { return c.Name == "USA | NIGHT" })
			all[i].Name = "US | NIGHT"
			w.e.Categories["live"] = all
		},
		"a new list, and a row in it that is new": func(w *world) {
			move(w, category(w, "US | NIGHT"), 0, 1, 2, 3, 4)
			w.e.Channel("US | NIGHT", "US - PIER 6 HD", 0)
		},
		"a new list, and one row gone": func(w *world) {
			move(w, category(w, "US | NIGHT"), 0, 1, 2, 3, 4)
			w.e.Live = w.e.Live[:64]
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := start(t)
			w.e.Edit(func() { rename(w) })
			w.read(liveList)
			look := func(when string) {
				t.Helper()
				if g := w.scope(now); !g.Locked || g.Name != "Late" || !g.Named {
					t.Errorf("%s: %+v", when, g)
				}
				if n := w.shuts(append(locked, first)...); !slices.Equal(n, locked) {
					t.Errorf("%s, locked: %v", when, n)
				}
				if len(w.c.Current().Live.Lost()) != 0 {
					t.Errorf("%s: a group is away", when)
				}
			}
			look("renamed")
			all, err := w.st.GroupEdits(ctx)
			w.ok(err)
			if len(all) != 1 || all[0].Key != now || all[0].Name != "Late" || !all[0].Locked {
				t.Errorf("kept: %+v", all)
			}
			w.open()
			look("started again")
			// The lock can be taken off where it is now, and stays off.
			w.ok(w.st.EditGroup(ctx, now, nil, ptr(false)))
			w.edited()
			w.c.Connect(w.e)
			w.read(liveList)
			if n := w.shuts(locked[:4]...); len(n) != 0 || w.scope(now).Locked {
				t.Errorf("it is locked again: %v", n)
			}
		})
	}
	// Its channels are in another list as well, which was there before. That is no new name for it: on the day it is back it has
	// its lock, and until then so has each of its channels.
	t.Run("it is away for a day, and another list has all of its channels", func(t *testing.T) {
		w := newWorld(t)
		for i := range 5 {
			w.e.Channel("USA | NIGHT", fmt.Sprintf("US - PIER %d HD", i+1), 0)
			w.e.Channel("USA | NIGHT HD", fmt.Sprintf("US - PIER %d FHD", i+1), 0)
		}
		w.all()
		w.ok(w.st.EditGroup(ctx, old, nil, ptr(true)))
		w.edited()
		whole := w.e.Live
		w.e.Edit(func() {
			w.e.Live = slices.DeleteFunc(slices.Clone(whole), func(r model.RawLive) bool {
				return strings.HasPrefix(r.Name, "US - PIER") && strings.HasSuffix(r.Name, " HD")
			})
		})
		for _, when := range []string{"away", "started again"} {
			w.read(liveList)
			if n := w.shuts(append(locked, first)...); !slices.Equal(n, locked) || w.scope("group:USA | NIGHT HD").Locked || len(w.c.Current().Live.Lost()) != 1 {
				t.Errorf("%s: locked %v, lost %+v", when, n, w.c.Current().Live.Lost())
			}
			w.open()
			w.c.Connect(w.e)
		}
		w.e.Edit(func() { w.e.Live = whole })
		w.read(liveList)
		if !w.scope(old).Locked || w.scope("group:USA | NIGHT HD").Locked || len(w.c.Current().Live.Lost()) != 0 {
			t.Errorf("back: %+v", w.scope(old))
		}
	})
	for name, harm := range map[string]func(w *world){
		"it is split":                     func(w *world) { move(w, category(w, "US | EAST"), 0, 1, 2); move(w, category(w, "US | WEST"), 3, 4) },
		"one goes to another new group":   func(w *world) { move(w, category(w, "US | EAST"), 0, 1, 2, 3); move(w, category(w, "US | WEST"), 4) },
		"it is put into a larger one":     func(w *world) { move(w, w.e.Live[0].CategoryIDs[0], 0, 1, 2, 3, 4) },
		"it is gone with all that it had": func(w *world) { w.e.Live = slices.Clone(w.e.Live[:60]) },
	} {
		t.Run(name, func(t *testing.T) {
			w := start(t)
			w.e.Edit(func() { harm(w) })
			w.read(liveList)
			w.open()
			if n := w.shuts(append(locked, first, second)...); !slices.Equal(n, locked) {
				t.Errorf("locked: %v", n)
			}
			lost := w.c.Current().Live.Lost()
			if len(lost) != 1 || lost[0].Key != old || lost[0].Name != "Late" || !lost[0].Locked {
				t.Fatalf("what is away: %+v", lost)
			}
			if i, ok := w.c.Current().ChannelAt(locked[0]); ok && !slices.Equal(w.c.Current().Live.LockedBy(i), []string{"Late"}) {
				t.Errorf("why it is locked: %v", w.c.Current().Live.LockedBy(i))
			}
			w.ok(w.st.EditGroup(ctx, old, ptr(""), ptr(false)))
			w.edited()
			if n := w.shuts(locked...); len(n) != 0 || w.c.Current().Live.Locks() {
				t.Errorf("taken off, and still locked: %v", n)
			}
		})
	}
}

// The provider gives just one quality its own name. The old key still exists, but a lock and
// membership in a group of the house belong to both parts, starting with the first answer.
func TestOneVariantLeavesALockedChannel(t *testing.T) {
	w := newWorld(t)
	w.e.Channel("USA | NEWS", "US - HARBOR NEWS 100 FHD", 0)
	w.all()
	snap := store.Snap{Title: w.channel(first).Name}
	for _, v := range w.channel(first).Variants {
		snap.Sources = append(snap.Sources, v.Source)
	}
	if len(snap.Sources) != 2 {
		t.Fatalf("want two variants, got %v", snap.Sources)
	}
	id, err := w.st.SaveHouseGroup(ctx, 0, store.HouseGroupChange{Name: ptr("Kitchen"), Set: []store.Item{{Key: first, Snap: snap}}})
	w.ok(err)
	w.change(store.ChannelChange{Key: first, Snap: snap, Locked: ptr(true), Name: ptr("Local")})
	// A favorite remembers both rows even after the split.
	w.ok(w.st.AddFavorite(ctx, "sam", first, snap))
	const other = "c:us:harbor-news-200"
	check := func() {
		t.Helper()
		if !w.c.Current().Shut(first, "") || !w.c.Current().Shut(other, "") || len(w.scope("house:1").Channels) != 2 {
			t.Errorf("locked %v, in Kitchen %v", w.shuts(first, other), w.scope("house:1").Channels)
		}
	}
	w.c.cfg.Changed = func(ch Change) {
		if ch.Snapshot {
			check()
		}
	}
	w.e.Edit(func() {
		w.e.Live = slices.Clone(w.e.Live)
		w.e.Live[60].Name = "US - HARBOR NEWS 200 FHD"
	})
	w.read(liveList)
	w.open()
	check()
	if w.channel(first).Name != "Local" || w.channel(other).Name == "Local" {
		t.Fatal("the name should stay with the original key")
	}
	if x, ok := w.c.Current().Live.Edit(place(w, other)); !ok || !x.Locked {
		t.Fatal("the new channel did not get its own lock")
	}
	w.change(store.ChannelChange{Key: other, Locked: ptr(false)})
	_, err = w.st.SaveHouseGroup(ctx, id, store.HouseGroupChange{Drop: []string{other}})
	w.ok(err)
	w.edited()
	w.ok(w.c.build(ctx, nil, false, Change{Live: true}))
	if w.c.Current().Shut(other, "") || len(w.scope("house:1").Channels) != 1 {
		t.Fatal("the next reading undid the choice about the new channel")
	}
}

// Between a reading of the lists and the moment the store has followed it, nothing is open that was locked: two
// channels that are one now, and one that is two.
func TestALockHoldsWhileTheListsChange(t *testing.T) {
	out := &curate.Output{Channels: []model.Channel{{Key: "c:one"}, {Key: "c:east"}, {Key: "c:west"}, {Key: "c:other"}},
		Aliases: map[string]string{"c:late": "c:one"}, Rows: map[model.SourceID]string{"live:1": "c:one", "live:2": "c:east", "live:3": "c:west", "live:4": "c:other"}}
	from := func(ids ...model.SourceID) store.Snap { return store.Snap{Sources: ids} }
	w := &Catalog{now: time.Now}
	s := w.make(1, &source{out: out}, newTitles(out, time.Now()), Settings{Zone: time.UTC}, nil, nil, nil, &Edits{
		Channels: []store.ChannelEdit{{Key: "c:late", Locked: true, Number: 7}, {Key: "c:one", Name: "Night"}, {Key: "c:split", Locked: true, Name: "Split", Snap: from("live:2", "live:3")}},
		House:    []store.List{{ID: 1, Name: "Mine", Items: []store.Item{{Key: "c:halved", Snap: from("live:3", "live:4")}}}},
	})
	if c := s.Live.Channels[0]; c.Name != "Night" || c.Number != 7 {
		t.Errorf("one of two: %+v", c)
	}
	for key, want := range map[string]bool{"c:one": true, "c:east": true, "c:west": true, "c:other": false, "c:split": true, "c:late": true} {
		if s.Shut(key, "") != want {
			t.Errorf("%s is shut: %v", key, !want)
		}
	}
	if s.Live.Channels[1].Name == "Split" {
		t.Error("a part has the name of the whole")
	}
	if g := s.ScopeOf("house:1"); g == nil || len(g.Channels) != 2 {
		t.Errorf("a group of the house: %+v", g)
	}
}
