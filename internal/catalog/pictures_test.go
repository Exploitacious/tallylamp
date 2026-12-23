package catalog

import (
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// T4: a child who knows the id of a grown-up film's poster gets no picture for it.
func TestPicturesPastAReach(t *testing.T) {
	s := &Snapshot{
		Live: &Live{Channels: []model.Channel{{LogoID: "toons"}, {LogoID: "news"}, {LogoID: "both"}}, reach: []Reach{Kids, Family, Everyone}},
		Titles: &Titles{All: []model.Title{{PosterID: "cartoon", BackdropID: "both"}, {PosterID: "drama"}, {PosterID: "slasher", BackdropID: "slasher-wide"}},
			reach: []Reach{Kids, Family, Everyone}},
	}
	for r := range Everyone {
		s.hidden[r] = func() []uint64 { return s.hiddenPictures(r) }
	}
	for id, first := range map[string]Reach{"toons": Kids, "cartoon": Kids, "both": Kids, "news": Family, "drama": Family, "slasher": Everyone, "slasher-wide": Everyone, "of a page": Kids} {
		for r := Kids; r <= Everyone; r++ {
			if got := s.HidesPicture(r, id); got != (r < first) {
				t.Errorf("%s at reach %d: hidden %v", id, r, got)
			}
		}
	}
}
