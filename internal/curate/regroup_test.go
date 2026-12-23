package curate

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// An adult's correction outranks the rules, and nobody else's key moves (T5).
func TestRegroupTitles(t *testing.T) {
	in := films("en > EN - The Lantern - 1978 > aa", "fr > FR - La Lanterne - 1978 > aa", "de > DE - Die Laterne - 1978 > aa", "en > EN - Harbor Dogs - 2004", "en > EN - The Lantern - 1978 [MULTI-SUB] > aa")
	first := Run(in)
	if len(first.Titles) != 2 {
		t.Fatalf("before: %s", showTitles(first.Titles))
	}
	for name, c := range map[string]struct {
		fix  []Regroup
		prev *Previous
		want string
	}{
		"apart": {[]Regroup{{Source: "movie:2"}}, &first.Next,
			"m:harbor-dogs-2004 = Harbor Dogs | en \nm:la-lanterne-1978 = La Lanterne | fr \nm:the-lantern-1978 = The Lantern | en Multi-sub | en  | de  aka Die Laterne\n"},
		"apart under the same name leaves the old key where it was": {[]Regroup{{Source: "movie:1"}, {Source: "movie:4", Key: "m:the-lantern-1978"}}, &first.Next,
			"m:the-lantern-1978 = The Lantern | en Multi-sub | en  | fr  | de  aka Harbor Dogs, La Lanterne, Die Laterne\nm:the-lantern-1978-2 = The Lantern | en \n"},
		"joined by an earlier run's key": {[]Regroup{{Source: "movie:4", Key: "m:the-lantern-1978"}}, &first.Next,
			"m:the-lantern-1978 = The Lantern | en Multi-sub | en  | en  | fr  | de  aka Harbor Dogs, La Lanterne, Die Laterne\n"},
		"joined by its spelling on a first run": {[]Regroup{{Source: "movie:4", Key: "m:the-lantern-1978"}}, nil,
			"m:the-lantern-1978 = The Lantern | en Multi-sub | en  | en  | fr  | de  aka Harbor Dogs, La Lanterne, Die Laterne\n"},
		"joined to nothing": {[]Regroup{{Source: "movie:2", Key: "m:gone-1999"}}, &first.Next,
			"m:harbor-dogs-2004 = Harbor Dogs | en \nm:la-lanterne-1978 = La Lanterne | fr \nm:the-lantern-1978 = The Lantern | en Multi-sub | en  | de  aka Die Laterne\n"},
	} {
		t.Run(name, func(t *testing.T) {
			in.Regroups, in.Previous = c.fix, c.prev
			out := Run(in)
			if got := showTitles(out.Titles); got != c.want {
				t.Errorf("got\n%swant\n%s", got, c.want)
			}
			if len(out.Rows) != 5 {
				t.Errorf("rows lost: %v", out.Rows)
			}
		})
	}
}

func TestRegroupChannels(t *testing.T) {
	in := liveInput("USA | NEWS > US - CNN UHD", "USA | NEWS > US - CNN HD", "USA | NEWS > US - NEWSROOM 9 FHD")
	first := Run(in)
	names := func(out Output) string {
		var b strings.Builder
		for _, c := range out.Channels {
			b.WriteString(c.Key + " " + c.Name + " " + string(rune('0'+len(c.Variants))) + "\n")
		}
		return b.String()
	}
	if got := names(first); got != "c:us:cnn CNN 2\nc:us:newsroom-9 Newsroom 9 1\n" {
		t.Fatalf("before: %s", got)
	}
	in.Previous = &first.Next
	in.Regroups = []Regroup{{Source: first.Channels[0].Variants[0].Source}}
	if got := names(Run(in)); got != "c:us:cnn CNN 1\nc:us:cnn-linear CNN (UHD) 1\nc:us:newsroom-9 Newsroom 9 1\n" {
		t.Errorf("apart: %s", got)
	}
	in.Regroups = []Regroup{{Source: first.Channels[1].Variants[0].Source, Key: "c:us:cnn"}}
	if got := names(Run(in)); got != "c:us:cnn CNN 3\n" {
		t.Errorf("join: %s", got)
	}
}

// A refresh of the live rows alone gives what a whole run would have given.
func TestTitlesAreTakenOver(t *testing.T) {
	in := liveInput("USA | NEWS > US - CNN UHD", "USA | ENTERTAINMENT > US - HARBOR DOGS FHD")
	f := films("en > EN - The Lantern - 1978 > aa", "fr > FR - La Lanterne - 1978 > aa")
	in.Films, in.FilmCategories, in.SeriesCategories, in.Settings = f.Films, f.FilmCategories, f.SeriesCategories, f.Settings
	in.Series = []model.RawSeries{{ID: 7, Name: "EN - Harbor Dogs", CategoryIDs: []string{"en"}}}
	whole := Run(in)
	in.Titles, in.Films, in.Series = &whole, nil, nil
	if again := Run(in); !reflect.DeepEqual(whole, again) {
		t.Errorf("got\n%+v\nwant\n%+v", again, whole)
	}
}
