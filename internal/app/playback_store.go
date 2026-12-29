package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// facts is the store as the player wants it. What was measured is kept in memory,
// because it is asked for every candidate at every press.
type facts struct {
	*store.Store
	cat PlaybackCatalog
	log *slog.Logger

	mu      sync.Mutex
	quality map[model.SourceID]model.Quality
	dirty   map[model.SourceID]bool
	told    map[string]sat // sittings, by id
}

// sat is how much of a sitting is in the history already.
type sat struct {
	secs float64
	at   time.Time
}

const sittingFor = 24 * time.Hour // a sitting is not updated any more after this

var _ play.Store = (*facts)(nil)

func newFacts(ctx context.Context, st *store.Store, cat PlaybackCatalog, log *slog.Logger) (*facts, error) {
	q, err := st.Qualities(ctx)
	if err != nil {
		return nil, fmt.Errorf("app: reading what was measured: %w", err)
	}
	return &facts{Store: st, cat: cat, log: log, quality: q, dirty: map[model.SourceID]bool{}, told: map[string]sat{}}, nil
}

func (f *facts) Prefs(ctx context.Context, profile string) (api.Prefs, error) {
	return api.ReadPrefs(ctx, f.Store, profile)
}

func (f *facts) Place(ctx context.Context, profile, key string) (play.Place, bool, error) {
	p, err := f.Progress(ctx, profile, key)
	if errors.Is(err, store.ErrNotFound) {
		return play.Place{}, false, nil
	}
	return play.Place{Key: p.Key, Pos: p.Pos, Dur: p.Dur, Done: p.Finished, Where: p.Place, Updated: p.Updated, Screen: p.Screen, Acted: p.Acted}, err == nil, err
}

func (f *facts) Before(ctx context.Context, profile, key string) (play.Spot, bool, error) {
	at, err := f.Store.Before(ctx, profile, key)
	if errors.Is(err, store.ErrNotFound) {
		return play.Spot{}, false, nil
	}
	return play.Spot{Pos: at.Pos, Dur: at.Dur, Where: at.Place, At: at.At}, err == nil, err
}

func (f *facts) KeptApart(ctx context.Context, profile, key string) ([]play.Spot, error) {
	got, err := f.Store.KeptApart(ctx, profile, key)
	var out []play.Spot
	for _, at := range got {
		out = append(out, play.Spot{Pos: at.Pos, Dur: at.Dur, Where: at.Place, At: at.At})
	}
	return out, err
}

func (f *facts) Leave(ctx context.Context, profile, key string, at play.Spot) error {
	return f.Store.Leave(ctx, profile, key, spot(at))
}

func spot(at play.Spot) store.Spot {
	return store.Spot{Pos: at.Pos, Dur: at.Dur, Place: at.Where, At: at.At}
}

func (f *facts) snap(key string) (store.Snap, model.SourceID) {
	item, ok := f.cat.Item(key, false)
	if !ok {
		return store.Snap{}, "" // the row keeps the one it had
	}
	s := api.SnapOf(item)
	if len(s.Sources) > 0 {
		return s, s.Sources[0]
	}
	return s, ""
}

func (f *facts) SavePlace(ctx context.Context, profile string, p play.Place) (later bool, err error) {
	out := store.Progress{Key: p.Key, Pos: p.Pos, Dur: p.Dur, Finished: p.Done, Updated: p.Updated, Place: p.Where, Screen: p.Screen, Acted: p.Acted,
		Fresh: p.Fresh, Meant: p.Meant}
	if p.Done && (strings.HasPrefix(p.Key, "c:") || strings.HasPrefix(p.Key, "e:")) {
		// A program seen to its end leaves no place on its channel, and a channel is
		// never finished.
		out.Pos, out.Finished, out.Meant = 0, false, true
	}
	if p.Left != nil {
		left := spot(*p.Left)
		out.Left = &left
	}
	out.Snap, out.Source = f.snap(p.Key)
	saved, err := f.SaveProgress(ctx, profile, out)
	return saved.Later, err
}

// SaveSitting adds what was watched since the last time to the history.
func (f *facts) SaveSitting(ctx context.Context, profile string, s play.Sitting) error {
	now := time.Now()
	f.mu.Lock()
	for id, t := range f.told {
		if now.Sub(t.at) > sittingFor {
			delete(f.told, id)
		}
	}
	more := s.Secs - f.told[s.ID].secs
	f.mu.Unlock()
	if more < 1 {
		return nil
	}
	snap, _ := f.snap(s.Key)
	if err := f.AddWatched(ctx, profile, store.Watched{Key: s.Key, At: now.Unix(), Secs: more, Place: s.Where, Screen: s.Screen, Snap: snap}); err != nil {
		return err
	}
	f.mu.Lock()
	f.told[s.ID] = sat{s.Secs, now}
	f.mu.Unlock()
	return nil
}

func (f *facts) Measured(src model.SourceID) (model.Quality, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.quality[src]
	return q, ok
}

// moved takes the measurements along to the new numbers of rows; the store has done so.
func (f *facts) moved(moves map[model.SourceID]model.SourceID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for from, to := range moves {
		if q, ok := f.quality[from]; ok {
			if _, known := f.quality[to]; !known {
				f.quality[to] = q
			}
			delete(f.quality, from)
		}
	}
}

func (f *facts) SaveMeasured(ctx context.Context, src model.SourceID, q model.Quality) error {
	if q.Kbps == 0 {
		if old, ok := f.Measured(src); ok && old.Kbps > 0 {
			q.Kbps = old.Kbps // the first picture does not say how much there is
		}
	}
	f.mu.Lock()
	f.quality[src] = q
	f.mu.Unlock()
	return f.SaveQuality(ctx, src, q)
}

// measured takes in what an ingest finds out while it runs. It must not block, so the
// store hears of it from another goroutine.
func (f *facts) measured(src model.SourceID, q model.Quality) {
	f.mu.Lock()
	defer f.mu.Unlock()
	busy := len(f.dirty) > 0
	f.quality[src], f.dirty[src] = q, true
	if busy {
		return
	}
	go func() {
		for {
			f.mu.Lock()
			var next model.SourceID
			for src := range f.dirty {
				next = src
			}
			if next == "" {
				f.mu.Unlock()
				return
			}
			q := f.quality[next]
			f.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := f.SaveQuality(ctx, next, q)
			cancel()
			if err != nil {
				f.log.Error("app: saving what a channel really is", "error", err)
			}
			f.mu.Lock()
			if f.quality[next] == q {
				delete(f.dirty, next)
			}
			f.mu.Unlock()
		}
	}()
}

func (f *facts) Tracks(ctx context.Context, profile, key string) (api.TracksChoice, error) {
	audio, text, err := f.Store.Tracks(ctx, profile, key)
	return api.TracksChoice{Audio: audio, Text: text}, err
}

func (f *facts) SaveTracks(ctx context.Context, profile, key string, c api.TracksChoice) error {
	if len(c.Audio) > 40 || len(c.Text) > 40 {
		return nil // no language is that long
	}
	return f.Store.SaveTracks(ctx, profile, key, c.Audio, c.Text)
}

// ---- recordings ----

// recordings is the store as the recorder wants it.
type recordings struct{ st *store.Store }

var _ keep.Store = recordings{}

// fromArchive in a row's file column marks a recording that waits for the provider's archive.
const fromArchive = "archive"

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

func (r recordings) Recordings(ctx context.Context) ([]keep.Rec, error) {
	rows, err := r.st.Recordings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]keep.Rec, len(rows))
	for i, v := range rows {
		out[i] = keep.Rec{
			ID: v.ID, Channel: v.Channel, Event: v.Event, Title: v.Title, Sub: v.Snap.Sub, Code: v.Code, Aired: v.Aired, About: v.About, Age: v.Snap.Age, OfProgram: v.Snap.Of,
			Start: time.Unix(v.Start, 0), Stop: time.Unix(v.Stop, 0), PadStart: minutes(v.PadStart), PadStop: minutes(v.PadStop), Must: v.Must,
			Series: v.Rule, Asked: v.Asked, Held: v.Held, Profile: v.Profile, State: keep.State(v.State), Note: v.Note, Archive: v.File == fromArchive,
			Bytes: v.Bytes, Created: time.Unix(v.Created, 0), GoDays: v.GoDays,
		}
		if v.GoSince != 0 {
			out[i].GoSince = time.Unix(v.GoSince, 0)
		}
	}
	return out, nil
}

func (r recordings) SaveRecording(ctx context.Context, v keep.Rec) (int64, error) {
	row := store.Recording{
		ID: v.ID, Profile: v.Profile, Channel: v.Channel, Event: v.Event, Title: v.Title, Code: v.Code, Aired: v.Aired, About: v.About,
		Start: v.Start.Unix(), Stop: v.Stop.Unix(), PadStart: int(v.PadStart / time.Minute), PadStop: int(v.PadStop / time.Minute),
		State: string(v.State), Note: v.Note, Bytes: v.Bytes, Rule: v.Series, Asked: v.Asked, Held: v.Held, Must: v.Must,
		GoDays: v.GoDays, Snap: store.Snap{Kind: "recording", Title: v.Title, Sub: v.Sub, Age: v.Age, Of: v.OfProgram},
	}
	if !v.GoSince.IsZero() {
		row.GoSince = v.GoSince.Unix()
	}
	if v.Archive {
		row.File = fromArchive
	}
	return r.st.SaveRecording(ctx, row)
}

func (r recordings) DeleteRecording(ctx context.Context, id int64) error {
	return notFound(r.st.DeleteRecording(ctx, id))
}

func (r recordings) Rules(ctx context.Context) ([]keep.Rule, error) {
	rows, err := r.st.SeriesRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]keep.Rule, len(rows))
	for i, v := range rows {
		x := keep.Rule{
			ID: v.ID, Channel: v.Channel, Title: v.Title, Nights: uint8(v.Nights), At: v.Hour, New: v.NewOnly, Names: v.Names, Either: v.Either,
			PadStart: minutes(v.PadStart), PadStop: minutes(v.PadStop), Must: v.Must, Profile: v.Profile, Created: time.Unix(v.Created, 0),
			Span: time.Duration(v.Span) * time.Second, Length: time.Duration(v.Length) * time.Second,
		}
		switch {
		case v.Keep > 0:
			x.Keep, x.KeepN = keep.KeepLast, v.Keep
		case v.KeepDays >= 0:
			x.Keep, x.KeepN = keep.KeepWatched, v.KeepDays
		}
		if err := json.Unmarshal(v.Showings, &x.Seen); err != nil {
			return nil, fmt.Errorf("app: what series %d remembers: %w", v.ID, err)
		}
		out[i] = x
	}
	return out, nil
}

func (r recordings) SaveRule(ctx context.Context, v keep.Rule) (int64, error) {
	seen, err := json.Marshal(v.Seen)
	if err != nil {
		return 0, fmt.Errorf("app: what a series remembers: %w", err)
	}
	row := store.SeriesRule{
		ID: v.ID, Profile: v.Profile, Channel: v.Channel, Title: v.Title, Nights: int(v.Nights), Hour: v.At, NewOnly: v.New, Names: v.Names, Either: v.Either,
		PadStart: int(v.PadStart / time.Minute), PadStop: int(v.PadStop / time.Minute), KeepDays: -1, Must: v.Must,
		Span: int64(v.Span / time.Second), Length: int64(v.Length / time.Second), Showings: seen, Snap: store.Snap{Kind: "show", Title: v.Title},
	}
	switch v.Keep {
	case keep.KeepLast:
		row.Keep = v.KeepN
	case keep.KeepWatched:
		row.KeepDays = v.KeepN
	}
	return r.st.SaveSeriesRule(ctx, row)
}

func (r recordings) Viewings(ctx context.Context) ([]keep.Viewing, error) {
	rows, err := r.st.Viewings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]keep.Viewing, len(rows))
	for i, v := range rows {
		out[i] = keep.Viewing{Profile: v.Profile, ID: v.Recording, Seen: v.Seen, Begun: v.Begun, At: v.At}
	}
	return out, nil
}

func (r recordings) DeleteRule(ctx context.Context, id int64) error {
	return notFound(r.st.DeleteSeriesRule(ctx, id))
}

func notFound(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return keep.ErrNotFound
	}
	return err
}
