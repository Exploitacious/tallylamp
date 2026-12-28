package keep

// This file is about single recordings that go by themselves after a number of days: a choice of each
// recording, or one for the house. Nothing goes unless somebody chose it, and what a series governs
// goes by its series (shelf.go) and never by this.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The choice of one recording.
const (
	asTheHouse = 0
	neverGoes  = -1
	mostDays   = 3650
	// watchedRest is how long an episode that somebody has just finished stays, whatever its age.
	watchedRest = 24 * time.Hour
)

var (
	errDays     = problem(http.StatusBadRequest, "bad_days", "Choose a number of days, 0 for the shared setting or -1 to keep it.")
	errGoverned = problem(http.StatusConflict, "series_governs", "The series setting decides how long this is kept.")
)

// ages is the choice that holds for a recording: after how many days, and since when; no days for never.
func (k *Keeper) ages(r Rec) (days int, since time.Time) {
	if r.Series != 0 || r.Held || r.State != Done && r.State != Partial {
		return 0, time.Time{}
	}
	if r.GoDays != asTheHouse {
		return max(r.GoDays, 0), r.GoSince
	}
	if k.o.Age == nil {
		return 0, time.Time{}
	}
	days, since = k.o.Age()
	return days, latest(since, r.GoSince) // somebody may just have switched back to the house's choice
}

// single reports whether the age of a recording can take it away: one that is here, asked for by itself
// and not marked to keep.
func (k *Keeper) single(r Rec) bool {
	days, _ := k.ages(r)
	return days > 0
}

// aged works out which of the single recordings have had their time, and what will become of the others
// that have a time. The days count from the end of the recording, or from the choice when that was made
// later: nothing goes the moment somebody chooses, however old it is.
func (k *Keeper) aged(recs []Rec, seen []Viewing, now time.Time, on func(id int64) bool) (gone []int64, will map[int64]stay) {
	// A forward correction of the wall clock must not age the recordings. Bound it
	// by the time actually elapsed since this recorder started.
	now = earliest(now.Round(0), k.started.Add(time.Since(k.started)))
	will = map[int64]stay{}
	begun := map[int64]bool{}
	saw := map[int64]time.Time{}
	for _, v := range seen {
		if v.Begun {
			begun[v.ID] = true // in the middle of it: for as long as it is in Continue watching
		}
		if v.Seen {
			saw[v.ID] = latest(saw[v.ID], v.At)
		}
	}
	for _, r := range recs {
		days, since := k.ages(r)
		if days <= 0 {
			continue
		}
		at := latest(latest(r.Stop, r.Created), since).AddDate(0, 0, days)
		if t, ok := saw[r.ID]; ok {
			at = latest(at, t.Add(watchedRest))
		}
		s := stay{at: at}
		switch {
		case at.After(now):
		case begun[r.ID] || on(r.ID):
			s = stay{still: true}
		default:
			gone = append(gone, r.ID)
			continue
		}
		will[r.ID] = s
	}
	return gone, will
}

// GoAfter answers PUT /api/recordings/{id}/goes: how many days one recording stays.
func (k *Keeper) GoAfter(ctx context.Context, who model.Viewer, id int64, days int) (api.Recording, error) {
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
	if days < neverGoes || days > mostDays {
		return api.Recording{}, errDays
	}
	if r.Series != 0 && days > 0 {
		return api.Recording{}, errGoverned
	}
	if _, err := k.change(ctx, id, func(r *Rec) {
		if r.GoDays == days {
			return
		}
		r.GoDays, r.GoSince = days, time.Time{}
		if days >= asTheHouse {
			r.GoSince = time.Unix(time.Now().Unix(), 0)
		}
	}); err != nil && !errors.Is(err, ErrNotFound) {
		return api.Recording{}, err
	}
	k.tidy(ctx, time.Now())
	k.o.Changed()
	return k.one(who, id)
}

// Reconsider looks again at what goes when, after the house has chosen something else.
func (k *Keeper) Reconsider(ctx context.Context) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.tidy(ctx, time.Now())
	k.o.Changed()
}
