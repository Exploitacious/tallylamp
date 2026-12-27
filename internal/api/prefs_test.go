package api

import (
	"fmt"
	"sync"
	"testing"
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
