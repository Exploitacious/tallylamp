package play

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// noListings is a catalog that has no guide for any channel.
type noListings struct{ Catalog }

func (noListings) Programs(string, time.Time, time.Time) []model.Program { return nil }

// The web app looks through the list of programs: null there throws, and the controls of the picture stop answering.
func TestAChannelWithoutListingsHasAnEmptyListOfPrograms(t *testing.T) {
	p := &Player{d: Deps{Catalog: noListings{}}}
	b, err := json.Marshal(p.liveInfo(nil, "c:us:quiet", 0, &item{}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"programs":[]`) {
		t.Errorf("the live part of a session is %s", b)
	}
}
