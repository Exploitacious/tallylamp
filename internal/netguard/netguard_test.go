package netguard

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestOnlyPublicAddresses(t *testing.T) {
	for _, a := range []string{
		"127.0.0.1", "::1", "0.0.0.0", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "100.101.102.103",
		"224.0.0.1", "255.255.255.255", "198.18.0.1", "fe80::1", "fc00::1", "fd7a:115c:a1e0::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"64:ff9b::a00:1", "2002:a00:1::", "::127.0.0.1", "fec0::1", "fe80::1%eth0",
	} {
		if Public(netip.MustParseAddr(a)) {
			t.Errorf("%s taken as public", a)
		}
	}
	for _, a := range []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2606:4700::1111", "::ffff:8.8.8.8"} {
		if !Public(netip.MustParseAddr(a)) {
			t.Errorf("%s refused", a)
		}
	}
}

// An outside address may not bounce into the trusted private one.
func TestOutsideCannotRedirectHome(t *testing.T) {
	home, err := url.Parse("http://nas.invalid:9191")
	if err != nil {
		t.Fatal(err)
	}
	check := New(Typed(home, nil)).CheckRedirect
	req := func(u string) *http.Request { return httptest.NewRequest(http.MethodGet, u, nil) }
	if check(req("http://NAS.invalid:9191/x"), []*http.Request{req("http://guide.invalid/a")}) == nil {
		t.Error("followed into the house")
	}
	if check(req("http://nas.invalid:9191/y"), []*http.Request{req("http://nas.invalid:9191/x")}) != nil {
		t.Error("the trusted address may redirect to itself")
	}
	if check(req("ftp://guide.invalid/a"), []*http.Request{req("http://guide.invalid/a")}) == nil {
		t.Error("followed to ftp")
	}
}

// A name that leads into the house is refused when it is dialed, whatever it was called.
func TestPrivateIsRefusedUnlessItIsHome(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	if resp, err := New(nil).Get(srv.URL); !errors.Is(err, ErrPrivate) {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a stranger's address on this machine: %v", err)
	}
	home, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := New(Typed(home, nil)).Get(srv.URL)
	if err != nil {
		t.Fatalf("the trusted address: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Error(err)
	}
}

// What a name said when it was typed is what counts: one that was public that day and leads
// into the house now is refused, until an adult types it again.
func TestANameIsAskedOnce(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	u, err := url.Parse(strings.Replace(srv.URL, "127.0.0.1", "LocalHost", 1))
	if err != nil {
		t.Fatal(err)
	}
	var found []bool
	home := Typed(u, func(inside bool) { found = append(found, inside) })
	get := func() error {
		client := New(home)
		defer client.CloseIdleConnections()
		resp, err := client.Get(u.String())
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}
	if err := errors.Join(get(), get()); err != nil || !slices.Equal(found, []bool{true}) {
		t.Errorf("typed today: %v, found %v", err, found)
	}
	if home.Trust(false); !errors.Is(get(), ErrPrivate) {
		t.Error("a name that was public is followed into the house")
	}
	if home.Again(); get() != nil || len(found) != 2 {
		t.Errorf("typed again: found %v", found)
	}
}

func TestTheSameAddress(t *testing.T) {
	at := func(s string) *url.URL {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	for _, c := range []struct {
		typed, to string
		is        bool
	}{
		{"http://nas.lan:9191", "http://NAS.lan:9191/movie/7?session_id=a", true},
		{"http://nas.lan:9191", "http://nas.lan:9192/", false},
		{"http://nas.lan:9191", "http://nas.lan/", false},
		{"http://nas.lan", "https://nas.lan/", true}, // where a proxy sends everybody
		{"https://nas.lan", "http://nas.lan/", false},
		{"http://192.168.1.2:80", "http://192.168.1.2/", true},
		{"http://192.168.1.2:80", "http://192.168.1.3/", false},
		{"http://[fd00::2]:9191", "http://[fd00::2]:9191/x", true},
	} {
		if got := Typed(at(c.typed), nil).Is(at(c.to)); got != c.is {
			t.Errorf("%s from %s: %v", c.to, c.typed, got)
		}
	}
	if (*Home)(nil).Is(at("http://nas.lan")) {
		t.Error("nothing was typed")
	}
}
