package origin_test

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The server goes by this table where nothing stands in for it, by every name a film has.
func TestTheServerAsksTheTable(t *testing.T) {
	var c catalog.Catalog
	film := model.Title{Kind: model.Film, Name: "Harbor Dogs of Nowhere", Aliases: []string{"The Godfather"}, Year: 1972}
	if least, most := c.Cuts(&film); least < 170 || most > 180 {
		t.Errorf("runs %d to %d", least, most)
	}
}
