package app

import (
	"context"
	"time"
)

// sweepEvery is how often what people saved is looked at: a week of patience needs no finer clock.
const sweepEvery = time.Hour

// sweepSaved takes off people's lists what nothing has been able to play for a while.
func (a *App) sweepSaved(ctx context.Context) {
	wait := time.NewTimer(2 * time.Minute) // the lists and the recordings are read by then, or nothing is touched
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
		}
		if err := a.Catalog.Browse.SweepSaved(ctx); err != nil && ctx.Err() == nil {
			a.cfg.Log.Warn("app: looking after saved programs", "err", err)
		}
		wait.Reset(sweepEvery)
	}
}
