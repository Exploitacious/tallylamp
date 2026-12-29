package keep

import (
	"context"
	"flag"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/line"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

var evenings = flag.Uint64("evenings", 8, "random evenings in TestAWholeEvening")

// TestAWholeEvening puts the real line, player and recorder together and lets
// people do what they like: play, zap, pause, walk away, ask, take, answer or not,
// record, stop recordings, while a TV comes and goes. Nothing may ever open twice,
// hang, or stay behind when everybody has gone to bed.
func TestAWholeEvening(t *testing.T) {
	var played, sheets, recorded int
	for seed := range *evenings {
		synctest.Test(t, func(t *testing.T) {
			reel := newReel()
			guide := &fakeGuide{programs: map[string][]model.Program{}, channels: map[string]model.Channel{}}
			keys := []string{"c:abc", "c:espn", "c:arc", "c:cnn"}
			for i, key := range keys {
				guide.channels[key] = model.Channel{Key: key, Name: strings.ToUpper(key[2:]), Variants: []model.Variant{
					{Source: model.SourceID("live:" + key + "1")}, {Source: model.SourceID("live:" + key + "2")},
				}}
				guide.channels[key].Variants[0].Catchup = i / 2 // some have an archive
			}
			tv, store, hub := &fakeEngine{}, &fakeStore{recs: map[int64]Rec{}, rules: map[int64]Rule{}}, &quietHub{}
			l := line.New(tv, nil)
			care := l.Care()
			k, err := New(t.Context(), Deps{Line: l, Reel: reel, Guide: guide, Store: store}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			p := play.New(play.Deps{Line: l, Catalog: houseCatalog{guide}, Store: houseStore{}, Live: houseReel{reel}, Films: noFilms{}, Recordings: k, Hub: hub}, play.Options{})
			k.Meet(p)
			ctx, stop := context.WithCancel(t.Context())
			var servers, crowd sync.WaitGroup
			servers.Go(func() { p.Run(ctx) })
			servers.Go(func() { k.Run(ctx) })

			evening, over := context.WithTimeout(t.Context(), 3*time.Hour)
			var mu sync.Mutex
			for i, who := range []model.Viewer{sam, mila, {Profile: "p3", Name: "Ada", Screen: "sofa", Where: "Sofa", Adult: true}} {
				r := rand.New(rand.NewPCG(seed, uint64(i)))
				nap := func(most time.Duration) {
					select {
					case <-time.After(time.Duration(r.Int64N(int64(most)))):
					case <-evening.Done():
					}
				}
				crowd.Go(func() { // the prompts on this screen
					r := rand.New(rand.NewPCG(seed, uint64(i+10)))
					for evening.Err() == nil {
						for _, q := range p.Prompts(who.Screen) {
							if r.IntN(3) > 0 {
								_ = p.Answer(who, q.ID, q.Options[r.IntN(len(q.Options))].ID)
							}
						}
						time.Sleep(time.Duration(1+r.IntN(20)) * time.Second)
					}
				})
				crowd.Go(func() {
					var on *api.Session
					for evening.Err() == nil {
						switch r.IntN(10) {
						case 0:
							at := time.Now().Add(time.Duration(r.IntN(3600)-600) * time.Second)
							_, err := k.Add(evening, who, api.RecordRequest{
								Channel: keys[r.IntN(len(keys))], Title: "A show", Start: at.Unix(), Stop: at.Unix() + 300 + r.Int64N(1800), PadStart: new(r.IntN(3)), Must: r.IntN(3) == 0,
							})
							if err != nil && broken(err) {
								t.Error(err)
							}
						case 1:
							if on != nil {
								p.Stop(who, on.ID)
								on = nil
							}
						case 2:
							if who.Adult && r.IntN(4) == 0 {
								if err := p.StopLine(evening, who, ""); err != nil && evening.Err() == nil {
									t.Error(err)
								}
							}
						default:
							q := api.PlayRequest{Target: api.Target{Key: keys[r.IntN(len(keys))]}}
							q.Choice = []string{"", "", "", "ask", "switch", "notify", "after", "stop-recording"}[r.IntN(8)]
							began := time.Now()
							s, c, err := p.Play(evening, who, false, q)
							if d := time.Since(began); d > 45*time.Second {
								t.Errorf("an answer took %v", d)
							}
							mu.Lock()
							if s != nil {
								on = s
								played++
							} else if c != nil {
								sheets++
							} else if err != nil && broken(err) && evening.Err() == nil {
								t.Error(err)
							}
							mu.Unlock()
						}
						// Watching for a while, paused or not, or walking away without a word.
						state := []string{"playing", "playing", "paused"}[r.IntN(3)]
						for range r.IntN(60) {
							time.Sleep(5 * time.Second)
							if on != nil {
								if b, err := p.Beat(evening, who, on.ID, api.Beat{Pos: float64(time.Now().Unix()), State: state, Played: 5}); err != nil {
									t.Error(err)
								} else if !b.OK {
									on = nil
								}
							}
						}
						nap(time.Minute)
					}
				})
			}
			crowd.Go(func() { // the living room, which asks nobody but cannot break in either
				r := rand.New(rand.NewPCG(seed, 99))
				for evening.Err() == nil {
					time.Sleep(time.Duration(r.IntN(1200)) * time.Second)
					if l.Status().Grant == "" {
						key := keys[r.IntN(len(keys))]
						tv.set(model.ExternalUse{ID: "tv", Source: guide.channels[key].Variants[1].Source, Channel: key, Title: "tv", Client: "Living room TV", Sharable: true})
						time.Sleep(time.Duration(r.IntN(900)) * time.Second)
						tv.set()
					}
				}
			})
			crowd.Wait()
			over()
			time.Sleep(4 * time.Hour) // everything on the schedule is over, and every session has timed out
			synctest.Wait()

			if st := l.Status(); st.Grant != "" || st.Next != nil {
				t.Errorf("seed %d: the line is still in use: %+v", seed, st)
			}
			for _, r := range k.List(sam) {
				if r.State == "recording" || r.State == "scheduled" || (r.State == "waiting" && r.Note != play.NoteCatchup) {
					t.Errorf("seed %d: a recording was forgotten: %+v", seed, r)
				}
				if r.State == "done" || r.State == "partial" {
					recorded++
				}
			}
			for _, who := range []string{"desk", "ipad", "sofa"} {
				if p.Playing(who) != nil || len(p.Prompts(who)) != 0 {
					t.Errorf("seed %d: something is left on %s", seed, who)
				}
			}
			care()
			stop()
			servers.Wait()
			l.Close()
			reel.wg.Wait()
			if reel.second {
				t.Errorf("seed %d: two openings at once", seed)
			}
		})
		if t.Failed() {
			return
		}
	}
	t.Logf("%d sessions, %d sheets, %d recordings with something on them", played, sheets, recorded)
	if n := int(*evenings); played < 10*n || sheets < 10*n || recorded < 3*n {
		t.Error("a quiet evening proves nothing")
	}
}

func broken(err error) bool { status, _ := play.Explain(err); return status == 500 }

type houseReel struct{ *fakeReel }

func (houseReel) Replay(context.Context, string, time.Time, time.Time) (model.LiveReader, error) {
	return nil, ErrNotFound
}
func (houseReel) Convert(model.SourceID)                               {}
func (houseReel) Fit(r model.LiveReader, _ play.View) model.LiveReader { return r }

type houseCatalog struct{ *fakeGuide }

func (houseCatalog) Title(string) (model.Title, bool) { return model.Title{}, false }
func (houseCatalog) Facts(*model.Copy) *model.Facts   { return nil }
func (houseCatalog) Episodes(context.Context, string) ([]model.Episode, error) {
	return nil, play.ErrNotFound
}
func (houseCatalog) NextUp(context.Context, string, string, []model.Episode) (string, error) {
	return "", nil
}
func (houseCatalog) Around(string) (string, string)               { return "", "" }
func (houseCatalog) Card(_, key string) (api.Card, bool)          { return api.Card{Key: key}, true }
func (houseCatalog) InHouse(profile string, limit int) []api.Card { return nil }

type houseStore struct{}

func (houseStore) Picked(context.Context, string, string) (model.SourceID, error)   { return "", nil }
func (houseStore) SavePicked(context.Context, string, string, model.SourceID) error { return nil }
func (houseStore) Tracks(context.Context, string, string) (api.TracksChoice, error) {
	return api.TracksChoice{}, nil
}
func (houseStore) SaveTracks(context.Context, string, string, api.TracksChoice) error { return nil }
func (houseStore) Prefs(context.Context, string) (api.Prefs, error) {
	return api.Prefs{StillHours: api.DefaultStillHours}, nil // as a house that chose nothing
}
func (houseStore) SaveScreenChannel(context.Context, string, string, time.Time) error { return nil }
func (houseStore) Place(context.Context, string, string) (play.Place, bool, error) {
	return play.Place{}, false, nil
}
func (houseStore) SavePlace(context.Context, string, play.Place) (bool, error)    { return false, nil }
func (houseStore) KeptApart(context.Context, string, string) ([]play.Spot, error) { return nil, nil }
func (houseStore) Measure(context.Context, string, float64, func(float64) bool) ([]string, error) {
	return nil, nil
}
func (houseStore) Leave(context.Context, string, string, play.Spot) error { return nil }
func (houseStore) Before(context.Context, string, string) (play.Spot, bool, error) {
	return play.Spot{}, false, nil
}
func (houseStore) SaveSitting(context.Context, string, play.Sitting) error { return nil }
func (houseStore) Measured(model.SourceID) (model.Quality, bool)           { return model.Quality{}, false }
func (houseStore) Setting(context.Context, string, any) (bool, error)      { return false, nil }
func (houseStore) SetSetting(context.Context, string, any) error           { return nil }
func (houseStore) SaveMeasured(context.Context, model.SourceID, model.Quality) error {
	return nil
}

type noFilms struct{}

func (noFilms) Open(context.Context, play.FilmAsk) (play.Film, error) { return nil, model.ErrGone }
func (noFilms) Status(model.SourceID) model.FilmStatus                { return model.FilmStatus{} }
func (noFilms) Ahead(model.SourceID, float64) float64                 { return 0 }
func (noFilms) Fetch(context.Context, model.SourceID, string) error   { return nil }
func (noFilms) Unfetch(model.SourceID) error                          { return nil }

type quietHub struct {
	mu   sync.Mutex
	seen []string
}

func (h *quietHub) Send(_, event string, _ any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Contains(h.seen, event) {
		h.seen = append(h.seen, event)
	}
}
func (h *quietHub) Online() []model.Viewer { return []model.Viewer{sam, mila} }
