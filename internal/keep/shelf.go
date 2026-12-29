package keep

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// This file is about recordings that are here: how long the episodes of a series stay, and which one
// comes after another.

const (
	tidyEvery = 5 * time.Minute
	// halfway is how long somebody who stopped in the middle of an episode finds it here.
	halfway = 14 * 24 * time.Hour
)

// stay is what will become of an episode.
type stay struct {
	at    time.Time // when it goes; zero for not by the calendar
	next  bool      // it goes when another one is recorded
	still bool      // it would be gone, but somebody is watching it
}

func (s stay) say(now time.Time, z *time.Location) string {
	switch {
	case s.still:
		return "Deletes after watching"
	case s.next:
		return "Deletes when the next one is saved"
	case s.at.IsZero():
		return ""
	case !s.at.After(now):
		return "Deletes today"
	}
	switch day := s.at.In(z); {
	case evening(day, z).Equal(evening(now, z)):
		return "Deletes today"
	case evening(day, z).Sub(evening(now, z)) == 24*time.Hour:
		return "Deletes tomorrow"
	default:
		return "Deletes on " + day.Format("January 2")
	}
}

// stays works out which episodes of a series have had their time, and what will become of the others. on
// tells what is on a screen now.
func (r *Rule) stays(recs []Rec, seen []Viewing, now time.Time, on func(id int64) bool) (gone []int64, will map[int64]stay) {
	will = map[int64]stay{}
	if r.Keep == KeepAll {
		return nil, will
	}
	var here []Rec
	for _, x := range recs {
		if x.Series == r.ID && !x.Held && (x.State == Done || x.State == Partial) {
			here = append(here, x)
		}
	}
	slices.SortFunc(here, func(a, b Rec) int { return cmp.Or(b.Start.Compare(a.Start), cmp.Compare(b.ID, a.ID)) })
	mine := map[int64]bool{}
	for _, x := range recs {
		mine[x.ID] = x.Series == r.ID
	}
	// Whoever has begun one episode follows the series, and is waited for.
	follow := map[string]bool{}
	busy := map[int64]bool{}
	saw := map[int64]map[string]time.Time{}
	for _, v := range seen {
		if !mine[v.ID] || !v.Seen && !v.Begun {
			continue
		}
		follow[v.Profile] = true
		if v.Begun && now.Sub(v.At) < halfway {
			busy[v.ID] = true
		}
		if v.Seen {
			if saw[v.ID] == nil {
				saw[v.ID] = map[string]time.Time{}
			}
			saw[v.ID][v.Profile] = v.At
		}
	}
	for i, x := range here {
		var s stay
		over := false
		switch r.Keep {
		case KeepLast:
			over, s.next = i >= r.KeepN, i == r.KeepN-1
		case KeepWatched:
			if len(follow) == 0 || len(saw[x.ID]) < len(follow) {
				continue
			}
			for _, at := range saw[x.ID] {
				s.at = latest(s.at, at.AddDate(0, 0, r.KeepN))
			}
			over = !s.at.After(now)
		}
		if over && (busy[x.ID] || on(x.ID)) {
			s = stay{still: true}
		} else if over {
			gone = append(gone, x.ID)
			continue
		}
		if s != (stay{}) {
			will[x.ID] = s
		}
	}
	return gone, will
}

// tidy deletes the episodes that have had their time, and notes what goes next. When it cannot be told
// who has seen what, everything stays.
func (k *Keeper) tidy(ctx context.Context, now time.Time) {
	k.mu.Lock()
	k.tidied = now
	k.mu.Unlock()
	rules := slices.DeleteFunc(k.Rules(), func(r Rule) bool { return r.Keep == KeepAll })
	goes := map[int64]stay{}
	singles := slices.ContainsFunc(k.all(), k.single)
	if len(rules) > 0 || singles {
		seen, err := k.d.Store.Viewings(ctx)
		if err != nil {
			k.log.Error("keep: who has seen what could not be read, so nothing is deleted", "error", err)
			return
		}
		watching := func(id int64) bool { return k.d.People.Watches(keyOf(id)) }
		if singles {
			gone, will := k.aged(k.all(), seen, now, watching)
			for id, s := range will {
				goes[id] = s
			}
			for _, id := range gone {
				// Hold and GoAfter may have saved a new choice while the list was being
				// checked. Recheck it under the same lock and keep it through removal.
				k.saving.Lock()
				r, err := k.find(id)
				if err == nil {
					if due, _ := k.aged([]Rec{r}, seen, now, watching); len(due) == 0 || k.busy(id) {
						k.saving.Unlock()
						continue
					}
					err = k.remove(ctx, r)
				}
				k.saving.Unlock()
				if err != nil {
					k.log.Error("keep: an old recording could not be deleted", "id", id, "error", err)
					continue
				}
				k.log.Info("keep: a recording had its days", "id", id)
			}
		}
		for _, r := range rules {
			gone, will := r.stays(k.all(), seen, now, watching)
			for id, s := range will {
				goes[id] = s
			}
			for _, id := range gone {
				r, err := k.find(id)
				if err == nil {
					err = k.remove(ctx, r)
				}
				if err != nil {
					k.log.Error("keep: an old episode could not be deleted", "id", id, "error", err)
					continue
				}
				k.log.Info("keep: an old episode had its time", "id", id, "series", r.ID)
			}
		}
	}
	k.mu.Lock()
	k.goes = goes
	k.mu.Unlock()
}

// Hold marks a recording to stay, whatever its series says, or takes the mark away.
func (k *Keeper) Hold(ctx context.Context, who model.Viewer, id int64, yes bool) (api.Recording, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.chosen.Lock()
	defer k.chosen.Unlock()
	r, err := k.find(id)
	if err != nil {
		return api.Recording{}, err
	}
	if err := k.mayTouch(who, r); err != nil {
		return api.Recording{}, err
	}
	if _, err := k.change(ctx, id, func(r *Rec) { r.Held = yes }); err != nil {
		return api.Recording{}, err
	}
	k.tidy(ctx, time.Now())
	return k.one(who, id)
}

// Beside implements play.Shelf: the recordings of the same show before and after one. Without a later
// one that this person has not seen, what follows is the newest they have missed.
func (k *Keeper) Beside(ctx context.Context, profile string, id int64) (prev, next string, err error) {
	seen, err := k.d.Store.Viewings(ctx)
	if err != nil {
		return "", "", err
	}
	watched := map[int64]bool{}
	for _, v := range seen {
		if v.Profile == profile && v.Seen {
			watched[v.ID] = true
		}
	}
	all := k.all()
	me := slices.IndexFunc(all, func(r Rec) bool { return r.ID == id })
	if me < 0 {
		return "", "", play.ErrNotFound
	}
	// One that goes by its channel is a show only with those of its hour, as its name says with the hour.
	hour := func(r Rec) string {
		if !k.byChannel(r, r.Title) {
			return ""
		}
		return r.Start.In(k.o.Zone()).Format("15:04")
	}
	same := func(r Rec) bool {
		return (r.State == Done || r.State == Partial) && r.ID != id &&
			(all[me].Series != 0 && r.Series == all[me].Series ||
				r.Channel == all[me].Channel && sameTitle(r.Title, all[me].Title) && hour(r) == hour(all[me]))
	}
	var before, after, missed int64
	for i, r := range all { // by start
		switch {
		case !same(r):
		case i < me:
			before = r.ID
			if !watched[r.ID] {
				missed = r.ID
			}
		case after == 0 && !watched[r.ID]:
			after = r.ID
		}
	}
	if before != 0 {
		prev = keyOf(before)
	}
	if after = cmp.Or(after, missed); after != 0 {
		next = keyOf(after)
	}
	return prev, next, nil
}
