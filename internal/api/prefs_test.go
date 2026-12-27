package api

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// A page that is closed sends what still waits while the save before it is on its way. Each PUT names only what was chosen and is laid
// over what is kept, so two at once must not both be laid over what was there before either.
func TestTwoPreferencesSavedAtOnceBothStay(t *testing.T) {
	w := newWorld(t, false)
	tok, _ := w.screen(w.sam.ID)
	for round := range 40 {
		on := round%2 == 0
		var both sync.WaitGroup
		for _, body := range []string{fmt.Sprintf(`{"clock24":%t}`, on), fmt.Sprintf(`{"autoNext":%t}`, on)} {
			req := w.request("PUT", "/api/prefs", tok, body)
			both.Go(func() {
				if rec := w.send(req); rec.Code != 200 {
					t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
				}
			})
		}
		both.Wait()
		if p := decode[Prefs](t, w.do("GET", "/api/prefs", tok, nil)); p.Clock24 != on || p.AutoNext != on {
			t.Fatalf("round %d: kept clock24=%t autoNext=%t, both were sent as %t", round, p.Clock24, p.AutoNext, on)
		}
	}
}

// The save that waits is sent beside the one on its way when a page is left, and can get there first. For a preference that both
// name, the later press is the one that stays; what only the older one names is still kept.
func TestAPreferenceOvertakenByALaterPressStays(t *testing.T) {
	w := newWorld(t, false)
	now := time.Unix(1_800_000_000, 0)
	w.s.now = func() time.Time { return now }
	tok, _ := w.screen(w.sam.ID)
	other, _ := w.screen(w.sam.ID)
	put := func(token, body string) Prefs {
		t.Helper()
		rec := w.do("PUT", "/api/prefs", token, body)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
		return decode[Prefs](t, rec)
	}
	kept := func() Prefs { return decode[Prefs](t, w.do("GET", "/api/prefs", tok, nil)) }

	put(tok, `{"subtitleSize":150,"press":2}`)
	if said := put(tok, `{"subtitleSize":200,"clock24":true,"press":1}`); said.SubtitleSize != 150 || !said.Clock24 {
		t.Errorf("overtaken: answered size %d, clock24 %t; want 150 and true", said.SubtitleSize, said.Clock24)
	}
	if p := kept(); p.SubtitleSize != 150 || !p.Clock24 {
		t.Errorf("overtaken: kept size %d, clock24 %t; want 150 and true", p.SubtitleSize, p.Clock24)
	}
	// In the order they were pressed, the later one wins as well.
	put(tok, `{"skipBack":15,"press":3}`)
	put(tok, `{"skipBack":20,"press":4}`)
	if p := kept(); p.SkipBack != 20 {
		t.Errorf("in order: skipBack %d, want 20", p.SkipBack)
	}
	// Another device counts for itself, and an app that says no number is taken as it comes.
	if put(other, `{"subtitleSize":75,"press":1}`); kept().SubtitleSize != 75 {
		t.Errorf("another screen was held to this one's presses: %d", kept().SubtitleSize)
	}
	if put(tok, `{"subtitleSize":100}`); kept().SubtitleSize != 100 {
		t.Errorf("an app without numbers was held back: %d", kept().SubtitleSize)
	}

	// Minutes chosen last stay, although the hours that were chosen before them arrive after.
	put(tok, `{"stillMinutes":15,"press":6}`)
	put(tok, `{"stillHours":2,"stillMinutes":0,"press":5}`)
	if p := kept(); p.StillMinutes != 15 {
		t.Errorf("older hours took the minutes away: %d", p.StillMinutes)
	}

	// What was refused set nothing, so it holds nothing back.
	want(t, w.do("PUT", "/api/prefs", tok, `{"subtitleBack":"none","subtitleSize":999,"press":9}`), 400, "bad_request")
	if put(tok, `{"subtitleBack":"solid","press":8}`); kept().SubtitleBack != "solid" {
		t.Errorf("a refused save held back an older one: %s", kept().SubtitleBack)
	}

	// Overtaking is a matter of moments. Later, a lower number is a device whose clock was set back.
	now = now.Add(pressKept)
	if put(tok, `{"skipBack":30,"press":1}`); kept().SkipBack != 30 {
		t.Errorf("a number from long ago still holds: %d", kept().SkipBack)
	}
}
