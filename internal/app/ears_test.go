package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/ear"
	"github.com/Exploitacious/tallylamp/internal/film"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/recognize"
)

// hall is a house for the night job with a recognizer that is made up: films, the best known
// first, whose headers name no language, and what is spoken at each place of them.
type hall struct {
	t      *testing.T
	at     time.Time
	calm   func(time.Time) bool
	films  int
	fame   func(n int) float32
	read   map[model.SourceID]bool
	spoken func(n, place int) string // the language at a place of film n; "": nothing clear
	fail   func(n int) error         // of taking the places out
	cannot func(n int) error         // of the recognizer
	named  map[int]bool              // films whose header names a language after all

	ears    map[model.SourceID]model.Ear
	held    context.Context // the line, while a listen has it
	places  map[int][]float64
	listens []time.Time
	glances []model.SourceID
	order   []string
	saves   glanced
	deaf    []error
	g       *glances
}

func newHall(t *testing.T, films int) *hall {
	h := &hall{t: t, at: time.Date(2026, 12, 23, 22, 0, 0, 0, home), films: films,
		calm: func(time.Time) bool { return true }, fame: func(n int) float32 { return float32(1000 - n) },
		read: map[model.SourceID]bool{}, spoken: func(int, int) string { return "ko" },
		fail: func(int) error { return nil }, cannot: func(int) error { return nil }, named: map[int]bool{},
		ears: map[model.SourceID]model.Ear{}, places: map[int][]float64{}}
	h.restart()
	return h
}

func row(n int) model.SourceID { return model.SourceID(fmt.Sprint("movie:", n)) }

func filmNumber(src model.SourceID) (n int) {
	fmt.Sscanf(string(src), "movie:%d", &n)
	return n
}

// restart is the job as the server starts it: with what it saved.
func (h *hall) restart() {
	doubt := func(n int) catalog.Doubt {
		return catalog.Doubt{Row: row(n), Ext: "mkv", Made: "ko", Fame: h.fame(n)}
	}
	l := &listener{
		first: func(_ context.Context, d catalog.Doubt) (model.SourceID, string, error) { return d.Row, d.Ext, nil },
		places: func(ctx context.Context, src model.SourceID, _ string, at []float64) (model.FilmInfo, []model.Sample, error) {
			n := filmNumber(src)
			if !atNight(h.at) {
				h.t.Errorf("%s: the line at %s", src, h.at.Format(time.Kitchen))
			}
			if _, bounded := ctx.Deadline(); !bounded {
				h.t.Error("a listen without an end")
			}
			h.held = ctx
			h.places[n] = append(h.places[n], at...)
			if err := h.fail(n); err != nil {
				return model.FilmInfo{}, nil, err
			}
			lang := ""
			if h.named[n] {
				lang = "ko"
			}
			info := model.FilmInfo{Bytes: 1000 + int64(n), Seconds: 5400, Quality: model.Quality{Video: "h264"}, Tracks: []model.Track{{Kind: "audio", Codec: "aac", Lang: lang}}}
			var out []model.Sample
			for _, p := range at {
				k := slices.Index(ear.Places, p)
				out = append(out, model.Sample{Sound: fmt.Appendf(nil, "%d %d", n, k), Pictures: make([]model.Picture, 15)})
			}
			return info, out, nil
		},
		language: func(_ context.Context, sound []byte) (map[string]float64, error) {
			if h.held.Err() == nil {
				h.t.Error("the recognizer ran while the line was held")
			}
			var n, k int
			fmt.Sscan(string(sound), &n, &k)
			if err := h.cannot(n); err != nil {
				return nil, err
			}
			if lang := h.spoken(n, k); lang != "" {
				return map[string]float64{lang: .97}, nil
			}
			return map[string]float64{"nn": .6, "la": .2}, nil
		},
		words: func(_ context.Context, p []model.Picture) ([][]ear.Word, error) {
			return make([][]ear.Word, len(p)), nil
		},
		header: func(context.Context, catalog.Doubt, model.SourceID, model.Facts) {},
		found:  func(_ context.Context, _ catalog.Doubt, src model.SourceID, e model.Ear) { h.ears[src] = e },
		theirs: func() []string { return []string{"en"} },
	}
	next := func(known bool) func(func(model.SourceID) bool) (catalog.Doubt, bool) {
		return func(leave func(model.SourceID) bool) (catalog.Doubt, bool) {
			for n := range h.films {
				src := row(n)
				if e, heard := h.ears[src]; h.read[src] != known || leave(src) || heard && (e.Heard != "" || e.Shown == "en") {
					continue
				}
				return doubt(n), true
			}
			return catalog.Doubt{}, false
		}
	}
	at := h.saves
	h.g = &glances{now: func() time.Time { return h.at }, zone: func() *time.Location { return home }, on: func() bool { return true },
		calm: func() bool { return h.calm(h.at) }, next: next(false), nameless: next(true),
		glance: func(_ context.Context, d catalog.Doubt) error {
			h.read[d.Row] = true
			h.glances = append(h.glances, d.Row)
			h.order = append(h.order, "glance "+string(d.Row))
			return nil
		},
		listen: func(ctx context.Context, d catalog.Doubt, take func(context.Context) (context.Context, context.CancelFunc, bool)) error {
			if h.saves.Heard[d.Row] == 0 {
				h.t.Errorf("%s: not marked before it is listened to", d.Row)
			}
			h.listens = append(h.listens, h.at)
			h.order = append(h.order, "listen "+string(d.Row))
			return l.listen(ctx, d, take)
		},
		deaf:  func(err error) { h.deaf = append(h.deaf, err) },
		saved: func(at glanced) { h.saves = at }, log: slog.New(slog.DiscardHandler), at: at}
}

// night plays 24 hours of it.
func (h *hall) night() {
	for end := h.at.Add(24 * time.Hour); h.at.Before(end); {
		h.at = h.at.Add(max(h.g.step(h.t.Context()), time.Second))
	}
}

// A night listens to 80 films at most, not faster than one in two minutes, gives the line back
// before the recognizer runs, and keeps what it heard.
func TestListeningAtNight(t *testing.T) {
	h := newHall(t, 1000)
	h.night()
	if len(h.listens) != listenMost || len(h.glances) < 300 {
		t.Fatalf("%d listens and %d glances", len(h.listens), len(h.glances))
	}
	for i, at := range h.listens {
		if !atNight(at) || i > 0 && at.Sub(h.listens[i-1]) < listenPace {
			t.Fatalf("listen %d at %s", i, at.Format(time.TimeOnly))
		}
	}
	if e := h.ears[row(0)]; e.Heard != "ko" || !e.Sure || e.Bytes != 1000 {
		t.Errorf("heard %+v", e)
	}
	if got := h.places[0]; !slices.Equal(got, ear.Places) {
		t.Errorf("places %v: a film is not given up before all of them were heard", got)
	}
	// The next night goes on with those that were not heard.
	h.night()
	if len(h.listens) != 2*listenMost || len(h.places[0]) != 4 {
		t.Errorf("%d listens after two nights", len(h.listens))
	}
}

// Of two titles as well known the glance comes first; a better known one that waits to be
// listened to comes before a lesser known one that was never opened.
func TestGlancesBeforeListeningForEqualFame(t *testing.T) {
	h := newHall(t, 4)
	h.fame = func(int) float32 { return 5 }
	h.night()
	if want := "glance movie:0 glance movie:1 glance movie:2 glance movie:3 listen movie:0"; !strings.HasPrefix(strings.Join(h.order, " "), want) {
		t.Errorf("equal fame: %v", h.order)
	}
	h = newHall(t, 3)
	h.night()
	if want := "glance movie:0 listen movie:0 glance movie:1"; !strings.HasPrefix(strings.Join(h.order, " "), want) {
		t.Errorf("by fame: %v", h.order)
	}
}

// Unclear after two places: two more, and four at most. Then it stays unknown for a long time,
// over restarts too.
func TestFourPlacesAtMost(t *testing.T) {
	h := newHall(t, 3)
	h.spoken = func(n, k int) string {
		switch {
		case n == 1 && k >= 1: // clear at all places but the first
			return "ko"
		case n == 2 && k == 0: // one clear window of a foreign language is not enough to say
			return "ko"
		}
		return ""
	}
	h.night()
	for n, want := range map[int]model.Ear{0: {}, 1: {Heard: "ko", Sure: true}, 2: {Heard: "ko"}} {
		want.Bytes = 1000 + int64(n)
		if got := h.ears[row(n)]; got != want || !slices.Equal(h.places[n], ear.Places) {
			t.Errorf("film %d: %+v from %v", n, got, h.places[n])
		}
	}
	for range 3 {
		h.restart()
		h.night()
	}
	if len(h.listens) != 3 {
		t.Errorf("%d listens: what could not be told is left alone", len(h.listens))
	}
	h.at = h.at.Add(listenAgain)
	h.night()
	if len(h.listens) != 4 {
		t.Errorf("%d listens: and tried again after half a year", len(h.listens))
	}
}

func TestAHeaderThatNamesALanguage(t *testing.T) {
	h := newHall(t, 1)
	h.named[0] = true
	h.cannot = func(int) error { t.Error("the recognizer was asked"); return nil }
	h.night()
	if len(h.listens) != 1 || len(h.ears) != 0 {
		t.Errorf("%d listens, %v", len(h.listens), h.ears)
	}
}

// The recognizer failing again and again turns listening off until the next start, and not the
// glances. A processor that cannot run it does so at once.
func TestARecognizerThatFails(t *testing.T) {
	for name, c := range map[string]struct {
		err     error
		listens int
	}{
		"fails":   {fmt.Errorf("%w: it crashed", recognize.ErrFailed), listenTired},
		"cannot":  {recognize.ErrCannot, 1},
		"missing": {recognize.ErrMissing, 1},
	} {
		h := newHall(t, 30)
		h.cannot = func(int) error { return c.err }
		h.night()
		h.night()
		if len(h.listens) != c.listens || len(h.deaf) != 1 || !errors.Is(h.deaf[0], c.err) || len(h.glances) != 30 {
			t.Errorf("%s: %d listens, %d glances, deaf %v", name, len(h.listens), len(h.glances), h.deaf)
		}
		h.cannot = func(int) error { return nil }
		h.restart()
		h.at = h.at.Add(glanceSoon)
		h.night()
		if len(h.ears) != 30 {
			t.Errorf("%s: after a restart %d are heard", name, len(h.ears))
		}
	}
	// One that fails now and then does not.
	h := newHall(t, 60)
	h.cannot = func(n int) error {
		if n%3 == 0 {
			return recognize.ErrFailed
		}
		return nil
	}
	h.night()
	if len(h.deaf) != 0 || len(h.listens) != 60 {
		t.Errorf("%d listens, deaf %v", len(h.listens), h.deaf)
	}
}

// What cannot be listened to is remembered: the provider's trouble and what somebody watches for a
// few days, what is wrong with the file for long.
func TestListeningRemembersFailures(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		left time.Duration
	}{
		"gone":        {model.ErrGone, glanceLate},
		"not a film":  {film.ErrNotMedia, glanceLate},
		"no way in":   {film.ErrNoSeek, glanceLate},
		"unavailable": {model.ErrUnavailable, glanceSoon},
		"slow":        {context.DeadlineExceeded, glanceSoon},
		"in use":      {film.ErrInUse, glanceSoon},
	} {
		h := newHall(t, 1)
		h.read[row(0)] = true
		h.fail = func(int) error { return c.err }
		h.night()
		first := h.listens[0]
		if left := time.Unix(h.saves.Heard[row(0)], 0).Sub(first); len(h.listens) != 1 || left < c.left-time.Minute || left > c.left+time.Minute {
			t.Errorf("%s: %d listens, left for %v", name, len(h.listens), left)
		}
	}
	// Five of the provider's in a row end the night, for glances too.
	h := newHall(t, 30)
	for n := range 30 {
		h.read[row(n)] = true
	}
	h.fail = func(int) error { return model.ErrUnavailable }
	h.night()
	if len(h.listens) != glanceTired {
		t.Errorf("%d listens", len(h.listens))
	}
}

// While somebody watches nothing is listened to; who begins to watch in the middle gets no
// second round, and the film is taken up again later. At seven it stops.
func TestListeningGivesWay(t *testing.T) {
	h := newHall(t, 30)
	h.calm = func(time.Time) bool { return false }
	h.night()
	if len(h.listens)+len(h.glances) != 0 {
		t.Errorf("%d listens while somebody watched", len(h.listens))
	}

	h = newHall(t, 1)
	h.read[row(0)] = true
	h.spoken = func(int, int) string { return "" }
	watching := false
	h.calm = func(time.Time) bool { return !watching }
	h.cannot = func(int) error { watching = true; return nil } // as the recognizer runs, somebody sits down
	h.night()
	if len(h.places[0]) != 2 || len(h.ears) != 0 || h.saves.Heard[row(0)] != 0 {
		t.Errorf("%v %v %v", h.places, h.ears, h.saves.Heard)
	}

	// Taken at the claim: no harm, no mark.
	h = newHall(t, 1)
	h.read[row(0)] = true
	h.fail = func(int) error { return &model.Busy{} }
	h.night()
	if h.saves.Heard[row(0)] != 0 || len(h.listens) < 2 || h.g.fails != 0 {
		t.Errorf("%v after %d listens", h.saves.Heard, len(h.listens))
	}

	// The second round is not asked for after seven.
	h = newHall(t, 1)
	h.read[row(0)] = true
	h.spoken = func(int, int) string { return "" }
	h.at = time.Date(2026, 12, 24, 6, 40, 0, 0, home)
	h.cannot = func(int) error { h.at = time.Date(2026, 12, 24, 7, 0, 0, 0, home); return nil }
	h.g.since = h.at.Add(-time.Hour)
	h.g.at.Night = "2026-12-24"
	h.g.step(t.Context())
	if len(h.places[0]) != 2 || h.saves.Heard[row(0)] != 0 {
		t.Errorf("%v %v", h.places, h.saves.Heard)
	}
}

// The line is never kept past seven.
func TestAListenEndsWithTheNight(t *testing.T) {
	h := newHall(t, 1)
	for _, c := range []struct {
		at   string
		most time.Duration
	}{{"03:00", listenLine}, {"06:59", time.Minute}} {
		at, err := time.ParseInLocation("15:04", c.at, home)
		if err != nil {
			t.Fatal(err)
		}
		h.at = time.Date(2026, 12, 24, at.Hour(), at.Minute(), 0, 0, home)
		ctx, done, ok := h.g.take(t.Context())
		if !ok {
			t.Fatal("not taken at", c.at)
		}
		end, _ := ctx.Deadline()
		done()
		if left := time.Until(end); left > c.most+time.Second || left < c.most-time.Second {
			t.Errorf("at %s it may keep it %v", c.at, left)
		}
	}
	h.at = time.Date(2026, 12, 24, 7, 0, 0, 0, home)
	if _, _, ok := h.g.take(t.Context()); ok {
		t.Error("taken at seven")
	}
}

// The provider answering that every connection is in use says nothing about a file: the line is
// somebody's. Nothing is left for long, nothing counts against the provider, and the job waits for
// calm before it tries again, another title first.
func TestAProviderThatIsInUse(t *testing.T) {
	// As the film store gives it.
	err := &film.WaitError{For: "line", Err: fmt.Errorf("film: opening: %w", model.ErrLineBusy)}
	for _, glanced := range []bool{false, true} {
		h := newHall(t, 20)
		at, tried := []time.Time(nil), map[model.SourceID]bool{}
		for n := range 20 {
			h.read[row(n)] = !glanced
		}
		h.fail = func(int) error { return err }
		if glanced {
			h.g.glance = func(_ context.Context, d catalog.Doubt) error {
				at, tried[d.Row] = append(at, h.at), true
				return err
			}
		}
		h.night()
		marks := h.saves.Heard
		if glanced {
			marks = h.saves.Leave
		} else {
			at = h.listens
			for n := range h.places {
				tried[row(n)] = true
			}
		}
		if len(at) <= glanceTired || len(tried) < 5 || h.g.fails != 0 || h.g.at.Done != 0 {
			t.Errorf("glanced %v: %d tries of %d titles, %d failures, %d done", glanced, len(at), len(tried), h.g.fails, h.g.at.Done)
		}
		for i := 1; i < len(at); i++ {
			if at[i].Sub(at[i-1]) < glanceCalm {
				t.Fatalf("glanced %v: tried again after %v", glanced, at[i].Sub(at[i-1]))
			}
		}
		for src, until := range marks {
			if left := time.Unix(until, 0).Sub(at[len(at)-1]); left > busyAgain {
				t.Errorf("glanced %v: %s is left for %v", glanced, src, left)
			}
		}
	}
}
