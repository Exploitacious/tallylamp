package curate_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
)

// checkWhole asserts what must hold for any catalog: every row leads to something
// that exists, keys are unique, and a second run over the same rows moves nothing.
func checkWhole(t *testing.T, in curate.Input) curate.Output {
	t.Helper()
	out := curate.Run(in)
	keys := map[string]bool{}
	add := func(k string) {
		if keys[k] {
			t.Errorf("key %q twice", k)
		}
		if strings.ContainsAny(k, " /?#%") || strings.HasSuffix(k, ":") {
			t.Errorf("key %q does not fit a URL", k)
		}
		keys[k] = true
	}
	sources := 0
	for _, c := range out.Channels {
		add(c.Key)
		sources += len(c.Variants)
		if c.Name == "" || len(c.Variants) == 0 {
			t.Errorf("empty channel %+v", c)
		}
	}
	for _, c := range out.Dividers {
		add(c.Key)
		sources++
	}
	for _, x := range out.Titles {
		add(x.Key)
		sources += len(x.Copies)
		if x.Name == "" {
			t.Errorf("title without a name: %+v", x)
		}
	}
	for _, e := range out.Events {
		add(e.Key)
		if len(e.Feeds) == 0 || e.Title == "" || !e.Start.IsZero() && !e.Stop.After(e.Start) {
			t.Errorf("event %+v", e)
		}
		for _, f := range e.Feeds {
			if !keys[f.Channel] {
				t.Errorf("event %s: feed on unknown channel %q", e.Key, f.Channel)
			}
		}
	}
	rows := len(in.Live) + len(in.Films) + len(in.Series)
	if sources != rows || len(out.Rows) != rows {
		t.Errorf("%d rows in, %d sources out, %d in the lookup", rows, sources, len(out.Rows))
	}
	for src, k := range out.Rows {
		if !keys[k] {
			t.Errorf("%s leads to %q, which does not exist", src, k)
		}
	}
	in.Previous = &out.Next
	again := curate.Run(in)
	if len(again.Aliases) != 0 || again.Health.LostKeys != 0 || len(again.Health.Warnings) != 0 {
		t.Errorf("the same rows again: aliases %v, %d lost, %v", again.Aliases, again.Health.LostKeys, again.Health.Warnings)
	}
	for i := range out.Channels {
		if again.Channels[i].Key != out.Channels[i].Key || again.Channels[i].Number != out.Channels[i].Number {
			t.Errorf("channel %d moved from %s to %s", i, out.Channels[i].Key, again.Channels[i].Key)
			break
		}
	}
	return out
}

func TestSyntheticCatalog(t *testing.T) {
	out := checkWhole(t, curatetest.Synthetic(3, 3000, 8000, 3000, benchNow))
	if h := out.Health; h.DatedEvents == 0 || h.UnreadEvents > h.Slots/100 {
		t.Errorf("health %+v", h)
	}
}

// TestRealCatalog reads the player_api answers a maintainer saved in the directory
// TALLYLAMP_CATALOG and reports how well the rules fit them. Run it with -v after
// a provider changed its habits:
//
//	TALLYLAMP_CATALOG=dir go test ./internal/curate -run RealCatalog -v
func TestRealCatalog(t *testing.T) {
	dir := os.Getenv("TALLYLAMP_CATALOG")
	if dir == "" {
		t.Skip("TALLYLAMP_CATALOG is not set")
	}
	in, err := curatetest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	in.Now = time.Now()
	if len(in.Live) > 0 && !in.Live[0].Added.IsZero() {
		in.Now = in.Live[0].Added // the listing's own time
	}
	in.Zone, _ = time.LoadLocation("America/New_York")
	in.Settings = curate.Settings{Languages: []string{"en"}, Countries: []string{"US", "CA", "UK", "IE"}}
	start := time.Now()
	curate.Run(in)
	took := time.Since(start)
	out := checkWhole(t, in)
	h := out.Health
	families := h.Families
	h.Families = nil
	t.Logf("curated in %v: %+v", took.Round(time.Millisecond), h)
	for _, f := range families {
		if f.Dated+f.Undated+f.Unread > 0 {
			t.Logf("%-24s %4d slots, %4d empty, %4d dated, %3d undated, %3d unread %q", f.Name, f.Slots, f.Empty, f.Dated, f.Undated, f.Unread, f.Samples)
		}
	}
}
