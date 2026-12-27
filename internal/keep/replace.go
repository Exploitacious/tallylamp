package keep

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"
)

// This file is about somebody putting a file in place of everything people decided (POST /api/import). The recorder
// keeps the schedule in memory and writes a row with every change of it: none of what it holds of the household before
// may go over the file's.

// errReplaced is why a job ends when the list it works from is about to be another one. Nothing of it is written.
var errReplaced = errors.New("keep: the list is being replaced")

// Replacing holds the recorder still until the function it returns is called: nothing of the schedule begins, changes
// or is deleted meanwhile. It refuses while something is being recorded, which a file would cut off. Called with
// replaced, the function reads the schedule again; it has to be called either way.
func (k *Keeper) Replacing(ctx context.Context) (done func(ctx context.Context, replaced bool) error, err error) {
	k.world.Lock()
	defer func() {
		if done == nil {
			k.world.Unlock()
			k.nudge()
		}
	}()
	all := k.all()
	// A job has a source from the moment the channel comes in for it, which is a moment before the row says so.
	comingIn := func(r Rec) bool {
		k.mu.Lock()
		defer k.mu.Unlock()
		j := k.jobs[r.ID]
		return r.State == Recording || j != nil && j.src != ""
	}
	if i := slices.IndexFunc(all, comingIn); i >= 0 {
		return nil, problem(http.StatusConflict, "recording", all[i].Title+" is being recorded. Stop the recording, or bring the file in when it is over. Nothing was changed.")
	}
	// Which recording each number on the disk is, while there are rows that say it.
	rows, err := k.d.Store.Recordings(ctx)
	if err != nil {
		return nil, fmt.Errorf("keep: reading recordings: %w", err)
	}
	if err := k.belong(ctx, rows); err != nil {
		return nil, err
	}
	// What is left to stop waits for the line or fetches from the archive. It goes on afterwards, if it is still on the list.
	k.mu.Lock()
	jobs := slices.Collect(maps.Values(k.jobs))
	k.mu.Unlock()
	late := time.NewTimer(stopLimit)
	defer late.Stop()
	for _, j := range jobs {
		j.cancel(errReplaced)
		select {
		case <-j.done:
		case <-late.C:
			return nil, errStuck // it would write into the file's list
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	k.saving.Lock() // an answer that was still open about a recording waits, and finds that the list is another one
	return func(ctx context.Context, replaced bool) error {
		defer k.nudge()
		defer k.world.Unlock()
		defer k.saving.Unlock()
		if !replaced {
			return nil
		}
		// Forgotten before the file's is read: should that fail, nothing of the old list is left to be written.
		k.mu.Lock()
		k.epoch++
		clear(k.recs)
		clear(k.rules)
		clear(k.asked)
		clear(k.tried)
		clear(k.goes)
		clear(k.hunts)
		clear(k.begun)
		k.followed, k.tidied = time.Time{}, time.Time{}
		k.mu.Unlock()
		err := k.read(ctx)
		k.o.Changed()
		return err
	}, nil
}

// read takes the schedule from the store, and tells the reel which of it is which.
func (k *Keeper) read(ctx context.Context) error {
	recs, err := k.d.Store.Recordings(ctx)
	if err != nil {
		return fmt.Errorf("keep: reading recordings: %w", err)
	}
	rules, err := k.d.Store.Rules(ctx)
	if err != nil {
		return fmt.Errorf("keep: reading series: %w", err)
	}
	// Before anything can ask for one of them: a number may still hold what another household recorded.
	if err := k.belong(ctx, recs); err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, r := range recs {
		k.recs[r.ID] = r
	}
	for _, r := range rules {
		k.rules[r.ID] = r
	}
	return nil
}

func (k *Keeper) belong(ctx context.Context, recs []Rec) error {
	// A channel that was renamed goes by either of its keys.
	now := func(key string) string {
		if ch, ok := k.d.Guide.Channel(key); ok {
			return ch.Key
		}
		return key
	}
	if err := k.d.Reel.Belong(ctx, recs, func(a, b string) bool { return now(a) == now(b) }); err != nil {
		return fmt.Errorf("keep: matching the recordings with the disk: %w", err)
	}
	return nil
}

// replacements is how often the schedule was replaced.
func (k *Keeper) replacements() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.epoch
}
