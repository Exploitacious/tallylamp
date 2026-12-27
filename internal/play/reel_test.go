package play

import (
	"slices"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func stop(at int64) func(*api.PlayRequest) { return func(r *api.PlayRequest) { r.Target.Stop = at } }

// What is on the disk may miss the first of a program: up to model.LateStart of it plays from where the disk
// begins, which is what the lists offer, and the session says where that is.
func TestAReelThatBeginsLate(t *testing.T) {
	const late = 40 * time.Second
	began := func(h *home) time.Time { return time.Now().Add(-time.Hour) }
	inHome(t, func(h *home) {
		start := began(h)
		h.under(func() {
			h.live.spans["c:us:cnn"] = []model.Stretch{{From: start.Add(late), To: start.Add(30 * time.Minute)}}
		})
		s := h.play(sam, "c:us:cnn", from(start.Unix()))
		at := start.Add(late).Unix()
		if s.Live.WindowStart != at || s.Start != float64(s.Live.Edge-at) || s.Duration != (30*time.Minute-late).Seconds() || h.opens("live:cnn0") != 0 {
			t.Errorf("window from %d and %v behind %d for %v, want from %d", s.Live.WindowStart, s.Start, s.Live.Edge, s.Duration, at)
		}
		// More than that is not the program any more.
		if _, _, err := h.press(sam, "c:us:cnn", from(start.Add(late-model.LateStart-time.Second).Unix())); err != errNotHere {
			t.Errorf("more than a minute short: %v", err)
		}
		// Nor is a stretch that begins after what was asked for has ended.
		if _, _, err := h.press(sam, "c:us:cnn", from(start.Unix()), stop(start.Add(late).Unix())); err != errNotHere {
			t.Errorf("all of it before the disk begins: %v", err)
		}
	})
	// The reel that is still running: that far behind live, and no further back than it goes.
	inHome(t, func(h *home) {
		live := h.play(mila, "c:us:espn")
		h.watch(mila, live, 0, 10*time.Minute)
		start := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
		h.under(func() { h.live.spans["c:us:espn"] = []model.Stretch{{From: start.Add(late), To: time.Now()}} })
		s := h.play(sam, "c:us:espn", from(start.Unix()))
		if !s.Joined || s.Start != float64(time.Now().Unix()-start.Add(late).Unix()) {
			t.Errorf("joined %v, %v behind", s.Joined, s.Start)
		}
	})
	// Where the archive has all of it, that is asked; while the line is somebody else's, what is here stands in.
	inHome(t, func(h *home) {
		start := time.Now().Add(-5 * time.Hour)
		h.under(func() {
			h.live.spans["c:us:abc"] = []model.Stretch{{From: start.Add(late), To: start.Add(2 * time.Hour)}}
		})
		s := h.play(sam, "c:us:abc", from(start.Unix()))
		if s.Kind != "catchup" {
			t.Fatalf("%+v", s)
		}
		h.p.Stop(sam, s.ID)
		h.play(mila, "c:us:cnn")
		s = h.play(sam, "c:us:abc", from(start.Unix()))
		if s.Live.WindowStart != start.Add(late).Unix() {
			t.Errorf("window from %d, want %d", s.Live.WindowStart, start.Add(late).Unix())
		}
	})
	// A child is not moved on into what is for grown-ups, on the disk or as what stands in for the archive.
	inHome(t, func(h *home) {
		start := time.Now().Add(-20 * time.Hour).Truncate(time.Hour)
		h.under(func() {
			h.cat.grownUps = map[string][]model.Stretch{}
			for _, ch := range []string{"c:us:cnn", "c:us:abc"} {
				h.cat.grownUps[ch] = []model.Stretch{{From: start.Add(10 * time.Second), To: start.Add(time.Hour)}}
				h.cat.programs[ch] = []model.Program{{Start: start.Unix(), Stop: start.Unix() + 10, Title: "Puppets"}, {Start: start.Unix() + 10, Stop: start.Add(time.Hour).Unix(), Title: "Late"}}
				h.live.spans[ch] = []model.Stretch{{From: start.Add(late), To: start.Add(time.Hour)}}
			}
		})
		if s, c, err := h.press(mila, "c:us:cnn", from(start.Unix())); err == nil {
			t.Errorf("a child got %+v %+v", s, c)
		}
		h.play(sam, "c:us:espn")
		if s, c, err := h.press(mila, "c:us:abc", from(start.Unix()), stop(start.Add(time.Hour).Unix())); s != nil || c == nil {
			t.Errorf("a child got %+v %+v %v", s, c, err)
		}
	})
}

// "From the start" is offered for what a press would then play.
func TestFromTheStartOfAReelThatBeginsLate(t *testing.T) {
	inHome(t, func(h *home) {
		began := time.Now().Truncate(time.Second)
		on := h.play(mila, "c:us:espn")
		pr := model.Program{Start: began.Add(-40 * time.Second).Unix(), Stop: began.Add(time.Hour).Unix(), Title: "Match"}
		h.under(func() { h.cat.programs["c:us:espn"] = []model.Program{pr} })
		h.watch(mila, on, 0, 2*time.Minute)
		h.under(func() { h.live.spans["c:us:espn"] = []model.Stretch{{From: began, To: time.Now()}} })
		s := h.play(sam, "c:us:espn")
		i := slices.IndexFunc(s.Actions, func(a api.Action) bool { return a.ID == "start-over" })
		if i < 0 {
			t.Fatalf("not offered: window from %d, the program from %d: %+v", s.Live.WindowStart, pr.Start, s.Actions)
		}
		if o := h.play(sam, "c:us:espn", from(s.Actions[i].Target.Start)); o.Start != float64(time.Now().Unix()-began.Unix()) {
			t.Errorf("%v behind", o.Start)
		}
	})
}
