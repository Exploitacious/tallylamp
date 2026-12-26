package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

func code_(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func want(t *testing.T, err error, code string) {
	t.Helper()
	if got := code_(err); got != code {
		t.Fatalf("got %q, want %q", got, code)
	}
}

func ptr(s string) *string { return &s }

func newService(t *testing.T) (*Service, *clock, store.Profile) {
	t.Helper()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := &clock{time.Unix(1_800_000_000, 0)}
	s := New(st, Options{Now: c.now, Params: &Params{Time: 1, Memory: 64, Threads: 1}})
	sam, err := s.Setup(ctx, "house password", "Sam", store.Source{URL: "http://engine"})
	if err != nil {
		t.Fatal(err)
	}
	return s, c, sam
}

func screen(t *testing.T, s *Service, trust, profile string) store.Device {
	t.Helper()
	_, d, err := s.NewSession(ctx, "Screen", "tablet", trust, profile)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPasswordHashRoundTripAndBadHashes(t *testing.T) {
	s, _, _ := newService(t)
	h, err := s.Hash(ctx, "secret one")
	if err != nil {
		t.Fatal(err)
	}
	for pw, wantOK := range map[string]bool{"secret one": true, "secret two": false, "": false} {
		if ok, err := s.verify(ctx, h, pw); err != nil || ok != wantOK {
			t.Errorf("verify %q: %v %v", pw, ok, err)
		}
	}
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=99999999,t=1,p=1$YWFhYWFhYWE$YWFhYWFhYWFhYWFhYWFhYWFhYWE", strings.Replace(h, "t=1", "t=0", 1)} {
		if _, err := s.verify(ctx, bad, "x"); err == nil {
			t.Errorf("accepted hash %q", bad)
		}
	}
}

func TestSignInSlowsGuessingPerAddress(t *testing.T) {
	s, c, _ := newService(t)
	bad := func(a string) error {
		_, _, err := s.SignIn(ctx, addr(a), "nope nope", "x", "phone")
		return err
	}
	for range freeTries { // the fifth miss starts the wait
		want(t, bad("10.0.0.5"), "bad_password")
	}
	want(t, bad("10.0.0.5"), "slow_down")
	_, _, err := s.SignIn(ctx, addr("10.0.0.5"), "house password", "x", "phone")
	want(t, err, "slow_down") // even the right one waits
	want(t, bad("10.0.0.6"), "bad_password")

	c.advance(2 * time.Second)
	want(t, bad("10.0.0.5"), "bad_password")
	c.advance(time.Second)
	want(t, bad("10.0.0.5"), "slow_down") // the wait doubled
	c.advance(2 * time.Second)
	token, d, err := s.SignIn(ctx, addr("10.0.0.5"), "house password", "  Kitchen\tiPad ", "tablet")
	want(t, err, "")
	if d.Trust != store.TrustShared || d.Name != "KitcheniPad" || token == "" {
		t.Fatalf("screen %+v", d)
	}

	// Addresses in one IPv6 /64 share the count.
	for i := range freeTries {
		want(t, bad("2001:db8::"+string(rune('1'+i))), "bad_password")
	}
	want(t, bad("2001:db8::ffff"), "slow_down")
}

func TestAbandonedSignInDoesNotClearTheCount(t *testing.T) {
	s, _, _ := newService(t)
	from := addr("10.0.0.7")
	bad := func() error {
		_, _, err := s.SignIn(ctx, from, "nope nope", "x", "phone")
		return err
	}
	for range freeTries - 1 {
		want(t, bad(), "bad_password")
	}
	// Both hashing slots are taken and the caller gives up while waiting.
	s.hashing <- struct{}{}
	s.hashing <- struct{}{}
	gone, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, _, err := s.SignIn(gone, from, "nope nope", "x", "phone"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	<-s.hashing
	<-s.hashing
	want(t, bad(), "bad_password")
	want(t, bad(), "slow_down")
}

func TestSetupTokenAndSecondSetup(t *testing.T) {
	s, _, _ := newService(t)
	token := s.NewSetupToken()
	want(t, s.CheckSetupToken(addr("10.0.0.1"), "AAAA-AAAA-AAAA"), "bad_token")
	want(t, s.CheckSetupToken(addr("10.0.0.1"), strings.ToLower(strings.ReplaceAll(token, "-", " "))), "")
	_, err := s.Setup(ctx, "another password", "Eve", store.Source{URL: "http://other"})
	want(t, err, "already_set_up")
	_, err = s.Setup(ctx, "short", "Eve", store.Source{})
	want(t, err, "weak_password")
}

func TestSessionsSlideAndExpire(t *testing.T) {
	s, c, _ := newService(t)
	token, d := func() (string, store.Device) {
		tok, d, err := s.NewSession(ctx, "", "tv", store.TrustShared, "")
		if err != nil {
			t.Fatal(err)
		}
		return tok, d
	}()
	if d.Name != "TV" {
		t.Fatalf("default name %q", d.Name)
	}
	if _, renew, err := s.Session(ctx, token); err != nil || renew {
		t.Fatalf("fresh session: renew=%v err=%v", renew, err)
	}
	c.advance(300 * 24 * time.Hour)
	if _, renew, err := s.Session(ctx, token); err != nil || !renew {
		t.Fatalf("after 300 days: renew=%v err=%v", renew, err)
	}
	c.advance(300 * 24 * time.Hour) // still alive because it slid
	if _, _, err := s.Session(ctx, token); err != nil {
		t.Fatal(err)
	}
	c.advance(SessionLife + time.Hour)
	_, _, err := s.Session(ctx, token)
	want(t, err, "signin_needed")
	_, _, err = s.Session(ctx, "made up")
	want(t, err, "signin_needed")
}

func TestAdultsNeedPINsWhileAChildIsAround(t *testing.T) {
	s, _, sam := newService(t)
	_, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "adults_need_pins")
	_, err = s.EditScreen(ctx, screen(t, s, store.TrustShared, "").ID, "", store.TrustKid, nil)
	want(t, err, "adults_need_pins")

	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	mila, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "")
	if mila.Color == sam.Color {
		t.Errorf("two people got the color %s", mila.Color)
	}

	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("")})
	want(t, err, "adults_need_pins")
	_, err = s.SaveProfile(ctx, "", ProfileEdit{Name: "Sam", Kind: store.Adult})
	want(t, err, "adults_need_pins")
	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Kid})
	want(t, err, "last_adult")
	want(t, s.DeleteProfile(ctx, sam.ID), "last_adult")
	_, err = s.SaveProfile(ctx, "", ProfileEdit{Name: "P", Kind: store.Adult, PIN: ptr("12a4")})
	want(t, err, "bad_pin")
}

func TestWhichSwitchAsksForAPIN(t *testing.T) {
	s, _, sam := newService(t)
	// No child yet and no PIN: a shared screen switches freely.
	want(t, s.SelectProfile(ctx, screen(t, s, store.TrustShared, ""), sam.ID, ""), "")

	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	mila, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "")
	theo, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Theo", Kind: store.Kid})
	want(t, err, "")

	for _, c := range []struct {
		name, trust, from, to, pin, want string
	}{
		{"shared to adult", store.TrustShared, "", sam.ID, "", "pin_needed"},
		{"shared to adult with PIN", store.TrustShared, "", sam.ID, "1234", ""},
		{"shared to kid", store.TrustShared, "", mila.ID, "", ""},
		{"personal to adult", store.TrustPersonal, "", sam.ID, "", ""},
		{"personal leaving a kid", store.TrustPersonal, mila.ID, sam.ID, "", "pin_needed"},
		{"shared leaving a kid", store.TrustShared, mila.ID, sam.ID, "9999", "wrong_pin"},
		{"kid screen first pick of a kid", store.TrustKid, "", mila.ID, "", ""},
		{"kid screen to another kid", store.TrustKid, mila.ID, theo.ID, "", "pin_needed"},
		{"kid screen to another kid, adult PIN", store.TrustKid, mila.ID, theo.ID, "1234", ""},
		{"kid screen to adult", store.TrustKid, "", sam.ID, "", "pin_needed"},
		{"same profile", store.TrustKid, mila.ID, mila.ID, "", ""},
		{"a PIN that is sent is checked, also for who is here", store.TrustShared, sam.ID, sam.ID, "9999", "wrong_pin"},
		{"and the right one is right", store.TrustShared, sam.ID, sam.ID, "1234", ""},
		{"also where none is needed", store.TrustPersonal, "", sam.ID, "9999", "wrong_pin"},
		{"nobody", store.TrustShared, "", "nope", "", "no_such_profile"},
	} {
		d := screen(t, s, c.trust, c.from)
		if got := code_(s.SelectProfile(ctx, d, c.to, c.pin)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		after, err := s.st.Device(ctx, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if c.want != "" && after.Profile != c.from {
			t.Errorf("%s: a refused switch changed the profile", c.name)
		}
	}

	// A kid screen drops the adult it was on.
	d := screen(t, s, store.TrustShared, sam.ID)
	d, err = s.EditScreen(ctx, d.ID, "Kids' room", store.TrustKid, nil)
	want(t, err, "")
	if d.Profile != "" || d.Name != "Kids' room" {
		t.Fatalf("kid screen kept %+v", d)
	}
}

func TestPINLocksAfterFiveAndLonger(t *testing.T) {
	s, c, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	d := screen(t, s, store.TrustShared, "")
	try := func(pin string) string { return code_(s.SelectProfile(ctx, d, sam.ID, pin)) }

	for range pinTries - 1 {
		if got := try("0000"); got != "wrong_pin" {
			t.Fatalf("got %q", got)
		}
	}
	if got := try("0000"); got != "pin_locked" {
		t.Fatalf("fifth wrong try: %q", got)
	}
	if got := try("1234"); got != "pin_locked" {
		t.Fatalf("the right PIN while locked: %q", got)
	}
	c.advance(pinLockBase + time.Second)
	for range pinTries {
		try("0000")
	}
	c.advance(pinLockBase + time.Second) // the second lock is twice as long
	if got := try("1234"); got != "pin_locked" {
		t.Fatalf("second lock too short: %q", got)
	}
	// An adult setting a new PIN clears the lock.
	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("5678")})
	want(t, err, "")
	if got := try("5678"); got != "" {
		t.Fatalf("after a new PIN: %q", got)
	}
}

// A child who guesses on the tablet must not lock the grown-up out of the living room,
// not even over a restart of the server.
func TestWrongPINsLockOnlyTheirOwnScreen(t *testing.T) {
	s, c, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	mila, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "")
	tablet, tv := screen(t, s, store.TrustKid, mila.ID), screen(t, s, store.TrustShared, "")
	for range pinTries {
		_ = s.SelectProfile(ctx, tablet, sam.ID, "0000")
	}
	want(t, s.SelectProfile(ctx, tablet, sam.ID, "1234"), "pin_locked")
	// Nor is the lock a way around itself: Mila has no PIN of her own, so any adult's would do for her.
	theo, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Theo", Kind: store.Kid})
	want(t, err, "")
	want(t, s.SelectProfile(ctx, tablet, theo.ID, "1234"), "pin_locked")

	want(t, s.SelectProfile(ctx, tv, sam.ID, "0000"), "wrong_pin")
	want(t, s.SelectProfile(ctx, tv, sam.ID, "1234"), "")
	want(t, s.SelectProfile(ctx, tablet, sam.ID, "1234"), "pin_locked")
	c.advance(pinLockBase + time.Second)
	want(t, s.SelectProfile(ctx, tablet, sam.ID, "1234"), "")
}

// A grown-up says which screens always come first. A kid's never does, whichever way it is tried.
func TestWhichScreensComeFirst(t *testing.T) {
	s, _, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")}) // a kid's screen needs that
	want(t, err, "")
	yes, no := true, false
	pair := func(first bool) store.Device {
		shown, secret, _, err := s.PairStart(ctx, addr("10.0.0.9"), "Living room TV", "tv")
		want(t, err, "")
		want(t, s.PairApprove(shown, first), "")
		_, _, d, err := s.PairPoll(ctx, secret)
		want(t, err, "")
		return d
	}
	if d := pair(false); d.First {
		t.Error("comes first although nobody said so")
	}
	d := pair(true)
	if !d.First {
		t.Fatal("not as it was let in")
	}
	edit := func(trust string, first *bool) bool {
		t.Helper()
		if _, err := s.EditScreen(ctx, d.ID, "", trust, first); err != nil {
			t.Fatal(err)
		}
		kept, err := s.st.Device(ctx, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		return kept.First
	}
	if !edit(store.TrustPersonal, nil) {
		t.Error("lost to a change of something else")
	}
	if edit("", &no) || !edit("", &yes) {
		t.Error("not as it was set")
	}
	if edit(store.TrustKid, nil) {
		t.Error("a kid's screen comes first")
	}
	_, err = s.EditScreen(ctx, d.ID, "", "", &yes)
	want(t, err, "kids_screen")
	_, err = s.EditScreen(ctx, pair(false).ID, "", store.TrustKid, &yes)
	want(t, err, "kids_screen")
	if edit(store.TrustShared, nil) {
		t.Error("it comes first again without a word")
	}
	// What is refused changes nothing: the grown-up who is on it stays.
	if err := s.st.SetDeviceProfile(ctx, d.ID, sam.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.EditScreen(ctx, d.ID, "", store.TrustKid, &yes)
	want(t, err, "kids_screen")
	if now, err := s.st.Device(ctx, d.ID); err != nil || now.Profile != sam.ID || now.Trust != store.TrustShared {
		t.Errorf("%+v, %v", now, err)
	}
}

func TestPairingIsShortLivedAndSingleUse(t *testing.T) {
	s, c, _ := newService(t)
	shown, secret, _, err := s.PairStart(ctx, addr("10.0.0.9"), "Living room TV", "tv")
	want(t, err, "")
	if len(shown) != codeLength || strings.Trim(shown, letters) != "" {
		t.Fatalf("code %q", shown)
	}
	state, token, _, err := s.PairPoll(ctx, secret)
	if err != nil || state != PairWaiting || token != "" {
		t.Fatalf("before approval: %s %q %v", state, token, err)
	}
	want(t, s.PairApprove("ZZZZZZ"+"Z", false), "no_such_code")
	want(t, s.PairApprove(" "+strings.ToLower(shown[:3])+"-"+strings.ToLower(shown[3:]), false), "")
	want(t, s.PairApprove(shown, false), "no_such_code")
	state, token, d, err := s.PairPoll(ctx, secret)
	if err != nil || state != PairApproved || token == "" || d.Name != "Living room TV" || d.Trust != store.TrustShared {
		t.Fatalf("after approval: %s %+v %v", state, d, err)
	}
	if state, token, _, _ = s.PairPoll(ctx, secret); state != PairExpired || token != "" {
		t.Fatalf("second poll: %s", state)
	}

	shown, secret, _, err = s.PairStart(ctx, addr("10.0.0.9"), "", "tv")
	want(t, err, "")
	c.advance(PairLife)
	want(t, s.PairApprove(shown, false), "no_such_code")
	if state, _, _, _ = s.PairPoll(ctx, secret); state != PairExpired {
		t.Fatalf("after five minutes: %s", state)
	}
	for range pairsPerNet {
		_, _, _, err = s.PairStart(ctx, addr("10.0.0.9"), "", "tv")
		want(t, err, "")
	}
	_, _, _, err = s.PairStart(ctx, addr("10.0.0.9"), "", "tv")
	want(t, err, "too_many_codes")
}

func TestClientTrustsOnlyConfiguredProxies(t *testing.T) {
	s := New(nil, Options{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32"), netip.MustParsePrefix("10.0.0.3/32")}})
	req := func(remote, xff string) Client {
		r := &http.Request{RemoteAddr: remote, Host: "inner", Header: http.Header{}}
		r.Header.Set("X-Forwarded-For", xff)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Forwarded-Host", "tv.example")
		return s.Client(r)
	}
	// A stranger can't claim to be somebody else.
	if c := req("192.168.1.50:1", "203.0.113.9"); c.Addr != addr("192.168.1.50") || c.Secure || c.Host != "inner" {
		t.Errorf("untrusted peer: %+v", c)
	}
	// Through two of our proxies, the nearest untrusted hop wins over what the client typed.
	if c := req("10.0.0.2:1", "1.1.1.1, 100.101.1.2, 10.0.0.3"); c.Addr != addr("100.101.1.2") || !c.Secure || c.Host != "tv.example" {
		t.Errorf("trusted chain: %+v", c)
	}
	if c := req("[::ffff:10.0.0.2]:1", "garbage"); c.Addr != addr("10.0.0.2") {
		t.Errorf("unreadable header: %+v", c)
	}
}

func TestAway(t *testing.T) {
	plain := New(nil, Options{})
	for a, away := range map[string]bool{
		"192.168.1.4": false, "10.1.1.1": false, "127.0.0.1": false, "::1": false, "fd00::5": false, "fe80::1": false,
		"100.101.102.103": true, "fd7a:115c:a1e0::1": true, "203.0.113.4": true, "2001:db8::1": true,
	} {
		if plain.Away(addr(a)) != away {
			t.Errorf("%s: away=%v, want %v", a, !away, away)
		}
	}
	house := New(nil, Options{HouseNets: []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("100.64.0.0/10")}})
	for a, away := range map[string]bool{"192.168.1.4": false, "192.168.2.4": true, "100.101.1.1": false, "127.0.0.1": false} {
		if house.Away(addr(a)) != away {
			t.Errorf("configured %s: away=%v, want %v", a, !away, away)
		}
	}
}

func TestAProxyNobodyNamedIsNoticed(t *testing.T) {
	s, _, _ := newService(t)
	s.proxies = []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32")}
	var told []string
	s.UnknownProxy(func(a netip.Addr) { told = append(told, a.String()) })
	ask := func(from, forwarded string) {
		r, _ := http.NewRequest("GET", "/api/boot", nil)
		r.RemoteAddr = from + ":999"
		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		s.Client(r)
	}
	ask("10.0.0.9", "")            // a browser
	ask("10.0.0.1", "10.0.0.7")    // the proxy we know
	ask("203.0.113.5", "10.0.0.7") // somebody outside who makes it up
	if len(told) != 0 {
		t.Errorf("told about %v", told)
	}
	ask("172.18.0.2", "10.0.0.7")
	ask("172.18.0.2", "10.0.0.8")
	if len(told) != 1 || told[0] != "172.18.0.2" {
		t.Errorf("told about %v", told)
	}
}

// The house password makes a new screen as often as somebody likes, and each has its own
// count. What strangers got wrong is counted together, or the screens were the way around
// the lock.
func TestAPINIsNotGuessedThroughFreshScreens(t *testing.T) {
	s, c, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	robin, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Robin", Kind: store.Adult, PIN: ptr("4321")})
	want(t, err, "")
	_, err = s.SaveProfile(ctx, "", ProfileEdit{Name: "Mila", Kind: store.Kid})
	want(t, err, "")
	sofa := screen(t, s, store.TrustShared, "")
	want(t, s.SelectProfile(ctx, sofa, sam.ID, "1234"), "")
	want(t, s.st.SetDeviceProfile(ctx, sofa.ID, ""), "")

	guess := func(tries int) (last string) { // on a new screen, which is gone afterwards
		_, d, err := s.SignIn(ctx, addr("10.0.0.5"), "house password", "x", "phone")
		want(t, err, "")
		for range tries {
			last = code_(s.SelectProfile(ctx, d, sam.ID, "0000"))
		}
		want(t, s.SignOut(ctx, d.ID), "")
		return last
	}
	for _, step := range []struct {
		tries int
		want  string
	}{{4, "wrong_pin"}, {4, "wrong_pin"}, {2, "pin_locked"}, {1, "pin_locked"}} {
		if got := guess(step.tries); got != step.want {
			t.Fatalf("got %q, want %q", got, step.want)
		}
	}

	s = New(s.st, Options{Now: c.now, Params: &s.params}) // the server starts again
	phone := screen(t, s, store.TrustShared, "")
	err = s.SelectProfile(ctx, phone, sam.ID, "1234")
	want(t, err, "pin_locked") // nobody can tell Sam's new phone from the next guess
	var e *Error
	if errors.As(err, &e); e.RetryAfter > pinLockBase || !strings.Contains(e.Message, "for Sam. Try again in 15 min") {
		t.Errorf("%v: %s", e.RetryAfter, e.Message)
	}
	// Where Sam's PIN was right it goes on working, with a count of its own, and Robin is not concerned.
	want(t, s.SelectProfile(ctx, sofa, sam.ID, "0000"), "wrong_pin")
	want(t, s.SelectProfile(ctx, sofa, sam.ID, "1234"), "")
	want(t, s.SelectProfile(ctx, phone, robin.ID, "4321"), "")

	c.advance(pinLockBase + time.Second)
	if got := guess(4); got != "wrong_pin" {
		t.Fatalf("after the wait: %q", got)
	}
	guess(4)
	guess(2)
	c.advance(pinLockBase + time.Second)
	want(t, s.SelectProfile(ctx, screen(t, s, store.TrustShared, ""), sam.ID, "1234"), "pin_locked") // twice as long
	// Saving a PIN on a screen that is in ends it, and forgets who knew the last one.
	_, err = s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("5678")})
	want(t, err, "")
	want(t, s.SelectProfile(ctx, screen(t, s, store.TrustShared, ""), sam.ID, "5678"), "")
	for range 5 {
		guess(4)
	}
	want(t, s.st.SetDeviceProfile(ctx, sofa.ID, ""), "")
	want(t, s.SelectProfile(ctx, sofa, sam.ID, "5678"), "pin_locked")
}

// An evening of new screens with a few typos on each locks nobody, and what is left of a
// guest's tries is forgotten in time.
func TestHonestTyposOnNewScreensLockNobody(t *testing.T) {
	s, c, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	for range 6 {
		tv := screen(t, s, store.TrustShared, "")
		for range pinTries - 1 {
			want(t, s.SelectProfile(ctx, tv, sam.ID, "1243"), "wrong_pin")
		}
		want(t, s.SelectProfile(ctx, tv, sam.ID, "1234"), "")
	}
	for range 6 {
		guest := screen(t, s, store.TrustShared, "")
		for range pinTries - 1 {
			want(t, s.SelectProfile(ctx, guest, sam.ID, "0000"), "wrong_pin")
		}
		c.advance(8 * 24 * time.Hour)
	}
}

// Somebody without a PIN is opened with any grown-up's on a kid's screen, so a wrong one there
// is a wrong one for each of them.
func TestAKidsScreenGuessesAtEveryAdult(t *testing.T) {
	s, _, sam := newService(t)
	_, err := s.SaveProfile(ctx, sam.ID, ProfileEdit{Name: "Sam", Kind: store.Adult, PIN: ptr("1234")})
	want(t, err, "")
	robin, err := s.SaveProfile(ctx, "", ProfileEdit{Name: "Robin", Kind: store.Adult, PIN: ptr("4321")})
	want(t, err, "")
	kids := map[string]store.Profile{}
	for _, name := range []string{"Mila", "Theo", "Noa"} {
		kids[name], err = s.SaveProfile(ctx, "", ProfileEdit{Name: name, Kind: store.Kid})
		want(t, err, "")
	}
	tablet, den := screen(t, s, store.TrustKid, kids["Mila"].ID), screen(t, s, store.TrustKid, kids["Mila"].ID)
	want(t, s.SelectProfile(ctx, den, kids["Theo"].ID, "4321"), "") // Robin was here

	for range pinTries - 1 {
		want(t, s.SelectProfile(ctx, tablet, kids["Theo"].ID, "0000"), "wrong_pin")
	}
	want(t, s.SelectProfile(ctx, tablet, kids["Theo"].ID, "0000"), "pin_locked")
	for range pinTries - 1 {
		want(t, s.SelectProfile(ctx, tablet, kids["Noa"].ID, "0000"), "wrong_pin")
	}
	want(t, s.SelectProfile(ctx, tablet, kids["Noa"].ID, "0000"), "pin_locked")
	// Ten for each of them: new screens are closed to both.
	for id, pin := range map[string]string{sam.ID: "1234", robin.ID: "4321"} {
		want(t, s.SelectProfile(ctx, screen(t, s, store.TrustShared, ""), id, pin), "pin_locked")
	}
	want(t, s.SelectProfile(ctx, screen(t, s, store.TrustKid, kids["Mila"].ID), kids["Theo"].ID, "1234"), "pin_locked")
	// Where one of them was before, theirs is still looked at.
	want(t, s.SelectProfile(ctx, den, kids["Noa"].ID, "1234"), "wrong_pin")
	want(t, s.SelectProfile(ctx, den, kids["Noa"].ID, "4321"), "")
}

// A guest who takes every code can't keep the family's TV from getting one.
func TestOneGuestDoesNotHoldEveryPairingCode(t *testing.T) {
	s, c, _ := newService(t)
	start := func(from string) (string, error) {
		c.advance(time.Millisecond)
		_, secret, _, err := s.PairStart(ctx, addr(from), "x", "tv")
		return secret, err
	}
	state := func(secret string) string {
		got, _, _, err := s.PairPoll(ctx, secret)
		want(t, err, "")
		return got
	}
	var guest []string
	for i := range pairsMax {
		secret, err := start(fmt.Sprintf("10.0.1.%d", 1+i/pairsPerNet))
		want(t, err, "")
		guest = append(guest, secret)
	}
	tv, err := start("10.0.0.9")
	want(t, err, "")
	if state(guest[0]) != PairExpired || state(guest[1]) != PairWaiting {
		t.Error("the oldest code of the guest should have made room")
	}
	for i := range pairsMax { // and it is not the TV's that goes next
		_, _ = start(fmt.Sprintf("10.0.2.%d", 1+i))
	}
	if state(tv) != PairWaiting {
		t.Error("the TV lost its code to the guest")
	}
	_, err = start("10.0.3.1") // everybody has one: nobody is thrown out for the next
	want(t, err, "too_many_codes")
}
