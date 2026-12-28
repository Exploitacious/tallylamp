package auth

import (
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

func TestWhereLocksAsk(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, c := range []struct {
		trust string
		adult bool
		asks  bool
	}{
		{store.TrustPersonal, true, false}, {store.TrustPersonal, false, true},
		{store.TrustShared, true, true}, {store.TrustShared, false, true}, {store.TrustKid, false, true},
	} {
		if shut, _ := Shut(store.Device{Trust: c.trust}, c.adult, now); shut != c.asks {
			t.Errorf("%s, adult %v: shut %v", c.trust, c.adult, shut)
		}
	}
	for name, c := range map[string]struct {
		open   store.Opened
		shut   bool
		opened string
	}{
		"for a while":          {store.Opened{Until: 1001}, false, ""},
		"that is over":         {store.Opened{Until: 1000}, true, ""},
		"until the app starts": {store.Opened{Until: store.UntilStart}, false, ""},
		"one channel":          {store.Opened{Key: "c:us:cnn", KeyUntil: 1001}, true, "c:us:cnn"},
		"not any more":         {store.Opened{Key: "c:us:cnn", KeyUntil: 1000}, true, ""},
	} {
		if shut, opened := Shut(store.Device{Trust: store.TrustShared, Open: c.open}, true, now); shut != c.shut || opened != c.opened {
			t.Errorf("%s: %v %q", name, shut, opened)
		}
	}
}

func TestAPINOpensWhatItWasTypedFor(t *testing.T) {
	s, c, sam := newService(t)
	d := screen(t, s, store.TrustShared, sam.ID)
	_, err := s.Unlock(ctx, d.ID, OpenChannels, "", "1234")
	want(t, err, "no_pin")
	_, err = s.SetLocks(ctx, d.ID, d.ID, store.Locks{Start: true})
	want(t, err, "no_pin")
	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")

	shut := func() bool {
		t.Helper()
		var err error
		if d, err = s.st.Device(ctx, d.ID); err != nil {
			t.Fatal(err)
		}
		shut, _ := Shut(d, true, c.now())
		return shut
	}
	open := func(what, key, pin string) string {
		_, err := s.Unlock(ctx, d.ID, what, key, pin)
		return code_(err)
	}
	// Always ask: that one channel, for a moment.
	if got := open(OpenChannels, "c:us:cnn", "0000"); got != "wrong_pin" {
		t.Fatalf("a wrong one: %q", got)
	}
	if got := open(OpenChannels, "c:us:cnn", "1234"); got != "" || !shut() {
		t.Fatalf("%q", got)
	}
	if _, key := Shut(d, true, c.now()); key != "c:us:cnn" {
		t.Errorf("open for %q", key)
	}
	c.advance(oneChannelFor)
	if _, key := Shut(d, true, c.now()); key != "" {
		t.Errorf("still open for %q", key)
	}
	// And no longer than until the screen has gone on to something else.
	open(OpenChannels, "c:us:cnn", "1234")
	if closed, err := s.Left(ctx, d.ID, "c:us:abc"); closed || err != nil {
		t.Errorf("another one was left: %v %v", closed, err)
	}
	if closed, err := s.Left(ctx, d.ID, "c:us:cnn"); !closed || err != nil {
		t.Errorf("left: %v %v", closed, err)
	}
	if shut(); d.Open.Key != "" || d.Open.KeyUntil != 0 {
		t.Errorf("still open for %q", d.Open.Key)
	}
	// Half an hour.
	_, err = s.SetLocks(ctx, d.ID, d.ID, store.Locks{Minutes: 30, Settings: true})
	want(t, err, "")
	open(OpenChannels, "", "1234")
	if shut() || Door(d, c.now().Add(doorFor)) {
		t.Error("the PIN for a channel opened the settings too, or not the channels")
	}
	c.advance(31 * time.Minute)
	if !shut() {
		t.Error("open after 31 minutes")
	}
	if open(OpenSettings, "", "1234"); !shut() || !Door(d, c.now()) {
		t.Error("the PIN for the settings opened the channels too, or not the settings")
	}
	// Until the app starts again, and an app that asks as it starts.
	_, err = s.SetLocks(ctx, d.ID, d.ID, store.Locks{Minutes: store.UntilStart, Start: true})
	want(t, err, "")
	open(OpenChannels, "", "1234")
	if c.advance(100 * time.Hour); shut() {
		t.Error("it closed by itself")
	}
	d, err = s.Started(ctx, d)
	want(t, err, "")
	if !shut() || !d.Open.Closed {
		t.Error("a new start closes both")
	}
	if open(OpenApp, "", "1234"); !shut() || d.Open.Closed {
		t.Error("the PIN for the app opens the app and nothing else")
	}
	// Somebody else on the screen: they ask again.
	mila, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "")
	open(OpenChannels, "", "1234")
	want(t, s.SelectProfile(ctx, d, mila.ID, ""), "")
	if !shut() {
		t.Error("open for whoever came after")
	}
}

func TestWrongPINsForALockAreLimited(t *testing.T) {
	s, _, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	theo, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Theo", Kind: store.Kid})
	want(t, err, "")
	mila, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "")
	d := screen(t, s, store.TrustShared, theo.ID)
	for i := range pinTries - 1 {
		who := theo.ID // another child on the screen is no new row of tries
		if i%2 == 1 {
			who = mila.ID
		}
		want(t, s.SelectProfile(ctx, d, who, ""), "")
		if _, err := s.Unlock(ctx, d.ID, OpenChannels, "", "0000"); code_(err) != "wrong_pin" {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	if _, err := s.Unlock(ctx, d.ID, OpenChannels, "", "0000"); code_(err) != "pin_locked" {
		t.Errorf("the fifth: %v", err)
	}
	if _, err := s.Unlock(ctx, d.ID, OpenSettings, "", "1234"); code_(err) != "pin_locked" {
		t.Errorf("another door is no new row of tries: %v", err)
	}
}

func TestTheLastPINStaysWhileSomethingIsLocked(t *testing.T) {
	s, _, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	if _, err := s.st.ChangeChannels(ctx, []store.ChannelChange{{Key: "c:us:cnn", Locked: new(true)}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("")})
	want(t, err, "locks_need_pin")
	if _, err := s.st.ChangeChannels(ctx, []store.ChannelChange{{Key: "c:us:cnn", Locked: new(false)}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("")})
	want(t, err, "")
}
