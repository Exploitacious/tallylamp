package play

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

func front(r *api.PlayRequest) { r.Front = true }

// Somebody has made the small picture the large one: that is what the screen is on now. It gets what a picture that is alone
// gets, and what was large before is a second picture, which takes nothing from it.
func TestTheSmallPictureBecomesTheLargeOne(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		large := h.play(sam, "c:us:espn")
		small := h.play(sam, rec, with(large))
		h.alive(sam, 15*time.Second, large, small)
		if now := h.p.Playing("desk"); now == nil || now.Key != "c:us:espn" {
			t.Fatalf("the screen is on %+v", now)
		}
		h.beat(sam, small, api.Beat{Pos: 1, State: "playing", Front: true})
		if now := h.p.Playing("desk"); now == nil || now.Key != rec {
			t.Errorf("after they changed places the screen is on %+v", now)
		}
		// As the small one the recording could not have done this: the channel in the corner had the line.
		next := h.play(sam, "c:us:cnn", replace(small), front)
		h.alive(sam, 20*time.Second, large, next)
		if use := h.line.Status().Use; use.Channel != "c:us:cnn" {
			t.Errorf("the line is %+v", use)
		}
		// The other one plays what is here of its channel, and says why nothing more of it comes.
		if got := h.on("desk"); !slices.Equal(got, []string{"c:us:cnn", "c:us:espn"}) {
			t.Errorf("on: %v", got)
		}
	})
}

// Without the word a picture that takes the place of a second one is a second one, and takes the line from nobody.
func TestWhatTakesTheSmallPicturesPlaceStaysSmall(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		large := h.play(sam, "c:us:espn")
		small := h.play(sam, rec, with(large))
		h.refused(sam, "needs_line", "c:us:cnn", replace(small))
	})
}

// The large picture was taken away while another one stands beside it: it is asked for again as itself, with the sheet about the line,
// and the other one stays.
func TestTheLargePictureComesBackBesideTheOthers(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		large := h.play(sam, "c:us:espn")
		small := h.play(sam, rec, with(large))
		h.p.Stop(sam, large.ID)
		h.play(mila, "c:us:cnn")
		if _, sheet, err := h.press(sam, "c:us:espn", with(small), front); err != nil || sheet == nil {
			t.Fatalf("somebody has the line: want the sheet, got %+v %v", sheet, err)
		}
		if got := h.on("desk"); !slices.Equal(got, []string{rec}) {
			t.Fatalf("a question took a picture away: %v", got)
		}
		tv := sam
		tv.First = true
		h.play(tv, "c:us:espn", with(small), front)
		if got := h.on("desk"); !slices.Equal(got, []string{"c:us:espn", rec}) {
			t.Errorf("on: %v", got)
		}
		if now := h.p.Playing("desk"); now == nil || now.Key != "c:us:espn" {
			t.Errorf("the screen is on %+v", now)
		}
	})
}

// While nobody has the line, one channel may come in beside what is in the house.
func TestAChannelMayStillComeIn(t *testing.T) {
	inHome(t, func(h *home) {
		rec := h.recorded(1, "c:us:abc")
		h.line.Look(h.t.Context()) // until the engine has been asked, nobody knows that the line is free
		free := func(s *api.Session) bool {
			t.Helper()
			b, err := h.p.Beside(t.Context(), sam, s.ID)
			if err != nil {
				t.Fatal(err)
			}
			return b.Free
		}
		alone := h.play(sam, rec)
		if !free(alone) {
			t.Error("a recording needs no line, and nobody has it")
		}
		live := h.play(sam, "c:us:espn", with(alone))
		if free(alone) || free(live) {
			t.Error("one channel is coming in already")
		}
		theirs := h.play(sam, rec)
		h.play(mila, "c:us:cnn")
		if free(theirs) {
			t.Error("somebody else has the line")
		}
		if st := h.line.Status(); st.State == model.LineFree {
			t.Errorf("the line is %+v", st)
		}
	})
}

// Nothing of what is watched privately is kept, so nobody is told that its place was.
func TestAPrivatePictureIsNotSaidToBeSaved(t *testing.T) {
	inHome(t, func(h *home) {
		for _, how := range []struct {
			opt   func(*api.PlayRequest)
			saved bool
		}{{func(*api.PlayRequest) {}, true}, {private, false}} {
			s := h.play(sam, "c:us:espn", how.opt)
			h.alive(sam, 15*time.Second, s)
			if err := h.p.StopLine(t.Context(), ada, h.p.LineFor(ada).Holder); err != nil {
				t.Fatal(err)
			}
			why := h.p.whyStopped("desk", s.ID)
			if why == nil || why.Saved != how.saved || strings.Contains(why.Title, "saved") {
				t.Errorf("saved %v: %+v", how.saved, why)
			}
		}
	})
}
