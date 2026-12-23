package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// shelf picks things to play from the catalog the server made.
type shelf struct{ c *Catalog }

func (s shelf) Programs(channel string, from, to time.Time) []model.Program {
	return s.c.Playable().Programs(channel, from, to)
}

// plain are ordinary channels with a picture any browser plays, n of them.
func (s shelf) plain(t testing.TB, n int, want func(model.Channel) bool) []model.Channel {
	t.Helper()
	var out []model.Channel
	for _, c := range s.c.Current().Live.Channels {
		if len(out) < n && c.Type == model.Linear && !c.Adult && !slices.ContainsFunc([]string{"ORBIT", "SILVERLINE", "HARBOR RACING"}, func(odd string) bool {
			return strings.Contains(strings.ToUpper(c.Name), odd)
		}) && (want == nil || want(c)) {
			out = append(out, c)
		}
	}
	if len(out) < n {
		t.Fatalf("the panel has only %d of the %d channels wanted", len(out), n)
	}
	return out
}

func (s shelf) films(t testing.TB, n int, ext string) []model.Title {
	t.Helper()
	var out []model.Title
	for _, x := range s.c.Current().Titles.Films.Titles {
		if len(out) < n && !x.UHD && !x.Adult && len(x.Copies) > 0 &&
			!slices.ContainsFunc(x.Copies, func(c model.Copy) bool { return c.Ext != ext }) {
			out = append(out, x)
		}
	}
	if len(out) < n {
		t.Fatalf("the panel has only %d %s films", len(out), ext)
	}
	return out
}

func (s shelf) shows(t testing.TB, n int) []model.Title {
	t.Helper()
	list := s.c.Current().Titles.Shows.Titles
	if len(list) < n {
		t.Fatalf("the panel has only %d shows", len(list))
	}
	return slices.Clone(list[:n])
}
