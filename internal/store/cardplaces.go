package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// placesKept holds the last answers of CardPlaces until something is written.
type placesKept struct {
	mu sync.Mutex
	at uint64 // Store.writes when they were read
	by map[string]map[string]Progress
}

const placesMost = 16 // pages of people

// CardPlaces reads where somebody is in many titles at once, for the cards of a page:
// only what a card shows, and only of what is not finished. A page of shelves asks for
// hundreds of keys, and reading their rows was half of the time of Home and of the
// shelves, so the answer is kept until the next write. The map is keyed by the keys as
// asked and is not to be changed.
func (s *Store) CardPlaces(ctx context.Context, profile string, keys []string) (map[string]Progress, error) {
	now := make(map[string][]string, len(keys))
	want := make([]string, 0, len(keys))
	for _, k := range keys {
		r := s.Resolve(k)
		if now[r] == nil {
			want = append(want, r)
		}
		now[r] = append(now[r], k)
	}
	b, err := json.Marshal(want)
	if err != nil {
		return nil, fmt.Errorf("store: places: %w", err)
	}
	page := profile + "\n" + string(b)
	writes := s.writes.Load() // before reading: a write in between makes the answer old at once
	kept := &s.places
	kept.mu.Lock()
	if kept.by == nil || kept.at != writes || len(kept.by) >= placesMost {
		kept.at, kept.by = writes, map[string]map[string]Progress{}
	}
	out, ok := kept.by[page]
	kept.mu.Unlock()
	if ok {
		return out, nil
	}
	out = map[string]Progress{}
	err = s.query(ctx, func(r *sql.Rows) error {
		var p Progress
		var at int64
		if err := r.Scan(&p.Key, &p.Pos, &p.Dur, &at, &p.Place); err != nil {
			return err
		}
		p.Updated = time.UnixMilli(at)
		for _, asked := range now[p.Key] {
			out[asked] = p
		}
		return nil
	}, `SELECT key, pos, dur, updated, place FROM progress
		WHERE profile = ? AND key IN (SELECT value FROM json_each(?)) AND finished = 0 AND pos >= ?`, profile, string(b), holdsFrom) // Progress.Holds
	if err != nil {
		return nil, err
	}
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if kept.at == writes {
		kept.by[page] = out
	}
	return out, nil
}
