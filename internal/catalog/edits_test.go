package catalog

import (
	"context"
	"slices"
	"testing"
	"time"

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
	} {
		if got := numbered(c.auto, c.own); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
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
