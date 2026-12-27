package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

const showsFound = 8

// FindShows looks for a show in the guide by what somebody typed, and says when it is usually on.
func (p Playable) FindShows(me model.Viewer, q string) api.SeriesFind {
	name, who := keep.Presented(q)
	out := api.SeriesFind{Title: name, Shows: []api.SeriesShow{}}
	if who != "" {
		out.Names = []string{who}
	}
	bare := strings.TrimPrefix(text.Fold(name), "the ")
	if len(bare) < 2 {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), readsLimit)
	defer cancel()
	found, err := p.c.Browse.Airing(ctx, me, bare, showsFound, keep.SameShow)
	if err != nil {
		p.c.cfg.Log.Warn("catalog: looking for a show", "err", err)
		return out // it can be recorded without a suggestion
	}
	now, zone := time.Now().Unix(), p.c.Current().Settings.Zone
	for _, f := range found {
		title, _ := keep.Presented(keep.Unmarked(f.Title))
		s := api.SeriesShow{Title: title, Channel: f.Channel}
		if at, ok := keep.Habit(f.Programs, zone); ok {
			s.At = fmt.Sprintf("%02d:%02d", at/60, at%60)
		}
		for _, x := range f.Programs {
			if x.Start > now {
				s.Next = x.Start
				break
			}
		}
		out.Shows = append(out.Shows, s)
	}
	return out
}
