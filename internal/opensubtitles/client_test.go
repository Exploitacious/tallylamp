package opensubtitles

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/opensubtitles/ostest"
)

var ctx = context.Background()

func stand(t *testing.T) (*Client, *ostest.Fake, Account) {
	t.Helper()
	f := ostest.New()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c, err := New("Tallylamp v1.2.3", srv.URL+"/api/v1")
	if err != nil {
		t.Fatal(err)
	}
	return c, f, Account{Key: ostest.Key, Username: ostest.Username, Password: ostest.Password}
}

func TestSearchAsksAsTheServiceWantsIt(t *testing.T) {
	c, f, a := stand(t)
	got, err := c.Search(ctx, a, Query{Episode: true, TMDB: 1396, Season: 2, Number: 4, Languages: []string{"pt", "de", "en"}, Hash: "00000000000000ff"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].File != 101 || !got[0].HashMatch || !got[1].Hearing || got[2].Lang != "de" || got[0].FPS != 23.976 {
		t.Fatalf("%+v", got)
	}
	want := "GET /subtitles?episode_number=4&languages=de%2Cen%2Cpt-br%2Cpt-pt&machine_translated=include&moviehash=00000000000000ff&parent_tmdb_id=1396&season_number=2&type=episode"
	if asked := f.Asked(); len(asked) != 1 || asked[0] != want {
		t.Fatalf("%q", asked)
	}
	if f.Agents()[0] != "Tallylamp v1.2.3" {
		t.Fatalf("%q", f.Agents())
	}
	// Without a number the name is asked for, in lower case.
	if _, err := c.Search(ctx, a, Query{Text: "The Night Ferry", Year: 2020, Languages: []string{"en"}}); err != nil {
		t.Fatal(err)
	}
	if last := f.Asked()[1]; !strings.Contains(last, "query=the+night+ferry") || !strings.Contains(last, "year=2020") {
		t.Fatalf("%q", last)
	}
}

func TestDownloadSignsInOnceAndSaysWhatIsLeft(t *testing.T) {
	c, f, a := stand(t)
	body, err := c.Download(ctx, a, 101)
	if err != nil || !bytes.Contains(body, []byte("A line from the stand-in.")) {
		t.Fatalf("%q %v", body, err)
	}
	if q := c.Quota(); !q.Known || q.Left != 19 || q.Allowed != 20 || q.Reset.IsZero() {
		t.Fatalf("%+v", q)
	}
	if _, err := c.Download(ctx, a, 103); err != nil {
		t.Fatal(err)
	}
	if n := f.Count("POST /login"); n != 1 {
		t.Fatalf("signed in %d times", n)
	}
	// A token that ran out is got again, once.
	f.Forget()
	if _, err := c.Download(ctx, a, 101); err != nil {
		t.Fatal(err)
	}
	if n := f.Count("POST /login"); n != 2 {
		t.Fatalf("signed in %d times", n)
	}
	// The number used up: said, and not asked again today.
	f.Use(20)
	if _, err := c.Download(ctx, a, 101); !errors.Is(err, ErrQuota) {
		t.Fatal(err)
	}
	asked := len(f.Asked())
	if _, err := c.Download(ctx, a, 101); !errors.Is(err, ErrQuota) || len(f.Asked()) != asked {
		t.Fatalf("asked again: %v", err)
	}
	if q := c.Quota(); q.Left != 0 {
		t.Fatalf("%+v", q)
	}
}

func TestWhatGoesWrongHasItsName(t *testing.T) {
	c, f, a := stand(t)
	if _, err := c.Search(ctx, Account{Key: "wrong"}, Query{TMDB: 1}); !errors.Is(err, ErrKey) {
		t.Fatalf("key: %v", err)
	}
	bad := a
	bad.Password = "nope"
	if _, err := c.Download(ctx, bad, 101); !errors.Is(err, ErrLogin) {
		t.Fatalf("login: %v", err)
	}
	n := f.Count("POST /login")
	if _, err := c.Download(ctx, bad, 101); !errors.Is(err, ErrLogin) || f.Count("POST /login") != n {
		t.Fatalf("a refused sign-in is not sent again: %v", err)
	}
	f.Busy(1)
	if _, err := c.Search(ctx, a, Query{TMDB: 1}); err != nil {
		t.Fatalf("one busy answer is waited out: %v", err)
	}
	f.Busy(5)
	if _, err := c.Search(ctx, a, Query{TMDB: 1}); !errors.Is(err, ErrSlow) {
		t.Fatalf("busy: %v", err)
	}
	f.Busy(0)
	f.Away(true)
	if _, err := c.Search(ctx, a, Query{TMDB: 1}); !errors.Is(err, ErrAway) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("away: %v", err)
	}
	f.Away(false)
	if _, err := c.Download(ctx, a, 999); !errors.Is(err, ErrGone) {
		t.Fatalf("gone: %v", err)
	}
	// Without a sign-in the house's address has five a day.
	q, err := c.Check(ctx, Account{Key: ostest.Key})
	if err != nil || q.Known && !slices.Contains([]int{0, 5}, q.Left) {
		t.Fatalf("%+v %v", q, err)
	}
}

// The service's own description: size plus the sum of the little-endian words of the first and last 64 KB.
func TestHash(t *testing.T) {
	size := int64(300_000)
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i*7 + i/251)
	}
	want := uint64(size)
	for _, part := range [][]byte{data[:65536], data[size-65536:]} {
		for i := 0; i < len(part); i += 8 {
			var w uint64
			for k := 7; k >= 0; k-- {
				w = w<<8 | uint64(part[i+k])
			}
			want += w
		}
	}
	got, err := Hash(bytes.NewReader(data), size)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 16 || got != strings.ToLower(got) {
		t.Fatalf("%q", got)
	}
	n, err := parseHex(got)
	if err != nil || n != want {
		t.Fatalf("%s is not %016x", got, want)
	}
	if _, err := Hash(bytes.NewReader(data[:1000]), 1000); err == nil {
		t.Fatal("a small file has no hash")
	}
}

func parseHex(s string) (uint64, error) { return strconv.ParseUint(s, 16, 64) }
