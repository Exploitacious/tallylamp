package catalog

import (
	"hash/fnv"
	"slices"
)

// The address of a picture is its id, and an id can be known: from a grown-up's screen, or
// from before somebody was a child here. HidesPicture reports a picture that nothing within a
// reach has, and something past it does. One that is in no list is not hidden: it belongs to
// a page, and pages are checked themselves.
func (s *Snapshot) HidesPicture(r Reach, id string) bool {
	if r >= Everyone || id == "" {
		return false
	}
	_, found := slices.BinarySearch(s.hidden[r](), pictureHash(id))
	return found
}

func pictureHash(id string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(id)) // never fails
	return h.Sum64()
}

func (s *Snapshot) hiddenPictures(r Reach) []uint64 {
	open, past := map[uint64]bool{}, []uint64{}
	add := func(at Reach, ids ...string) {
		for _, id := range ids {
			switch {
			case id == "":
			case at <= r:
				open[pictureHash(id)] = true
			default:
				past = append(past, pictureHash(id))
			}
		}
	}
	for i := range s.Live.Channels {
		add(s.Live.reach[i], s.Live.Channels[i].LogoID)
	}
	for i := range s.Live.Plain { // what it had before the house gave it another is for whoever changes it
		add(Everyone, s.Live.Plain[i].LogoID)
	}
	for i := range s.Titles.All {
		t := &s.Titles.All[i]
		add(s.Titles.reach[i], t.PosterID, t.BackdropID)
	}
	past = slices.DeleteFunc(past, func(h uint64) bool { return open[h] })
	slices.Sort(past)
	return slices.Clip(slices.Compact(past))
}
