package catalog

import (
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Reach is how far into the catalog a profile sees. Each reach holds the ones
// before it, so a thing is allowed when its own reach is not past the viewer's.
type Reach uint8

const (
	Kids     Reach = iota // kids' channels, family and children's titles: a list of what is allowed, so anything unknown stays out
	Family                // everything that is not for adults only
	Everyone              // an adult
)

// channelReach: a channel is for kids when its family of channels says so and
// nothing in its name or group says otherwise.
func channelReach(c *model.Channel) Reach {
	switch {
	case c.Adult:
		return Everyone
	case c.Hue == model.HueKids && c.Type != model.SlotChan && !lateNight(c):
		return Kids
	}
	return Family
}

// lateNight catches the blocks that share a children's channel's name.
func lateNight(c *model.Channel) bool {
	n := strings.ToLower(c.Name)
	return strings.Contains(n, "adult swim") || strings.Contains(n, "toonami")
}

// Genres that keep a title out of a kid's reach whatever else it is. Providers
// file "Family Guy" and slashers with a talking doll under animation and family.
var grown = []string{"Horror", "Thriller", "Crime", "War", "Reality", "Talk", "Politics", "Soap", "News"}

// lateToons are cartoons for adults that providers keep filing under children. The
// list is short because the genres catch most of them.
var lateToons = []string{"south park", "family guy", "rick and morty", "american dad", "big mouth", "bojack horseman", "archer", "invincible",
	"harley quinn", "beavis and butt head", "robot chicken", "sausage party", "hazbin hotel", "helluva boss", "castlevania", "futurama", "f is for family",
	"king of the hill", "the simpsons", "bobs burgers", "drawn together", "the boondocks", "final space", "disenchantment", "solar opposites", "paradise pd",
	"brickleberry", "smiling friends", "the venture bros", "aqua teen hunger force", "metalocalypse", "love death and robots", "blue eye samurai", "primal", "ted"}

func lateToon(name string) bool {
	f := text.Fold(name)
	return slices.ContainsFunc(lateToons, func(n string) bool { return f == n || strings.HasPrefix(f, n+" ") })
}

// titleReach: children's and family titles, and animation from a children's
// studio. Animation alone is not enough: much of it is made for adults.
func titleReach(t *model.Title) Reach {
	if t.Adult {
		return Everyone
	}
	has := func(g string) bool { return slices.Contains(t.Genres, g) }
	ours := has("Kids") || has("Family") ||
		has("Animation") && slices.ContainsFunc(t.Collections, func(c string) bool { return strings.HasPrefix(c, "Disney") })
	if has("Anime") && !has("Kids") {
		ours = false // most of it is drawn for teenagers and adults
	}
	if ours && !slices.ContainsFunc(grown, has) && !lateToon(t.Name) {
		return Kids
	}
	return Family
}

// reachLive is the reach of a channel or event. Games are not on the kids' list:
// their channels show whatever the provider puts there next.
func (s *Snapshot) reachLive(key string) Reach {
	if i, ok := s.Live.byKey[key]; ok {
		return s.Live.reach[i]
	}
	if i, ok := s.Live.event[key]; ok {
		return s.Live.games[i]
	}
	return Everyone
}

func (l *Live) eventReach(e *model.Event) Reach {
	r := Family
	for _, f := range e.Feeds {
		if c, ok := l.byKey[f.Channel]; ok {
			r = max(r, l.reach[c])
		}
	}
	return r
}

// EventReach is the reach of a game by its place.
func (l *Live) EventReach(i int) Reach { return l.games[i] }

// Allows reports whether somebody with this reach may see and play a key of the
// catalog. What it does not know is for adults: they may be looking for what a
// refresh just took away.
func (s *Snapshot) Allows(r Reach, key string) bool {
	if r == Everyone {
		return true
	}
	root, _ := Root(s.Resolve(key))
	switch {
	case strings.HasPrefix(root, "m:"), strings.HasPrefix(root, "s:"):
		i, ok := s.Titles.byKey[root]
		return ok && s.Titles.reach[i] <= r
	case strings.HasPrefix(root, "c:"), strings.HasPrefix(root, "e:"):
		return s.reachLive(root) <= r
	case strings.HasPrefix(root, "t:"):
		_, ok := s.Live.team[root]
		return ok && r >= Family
	}
	return false
}

// ChannelReach is the reach of a channel by its place.
func (l *Live) ChannelReach(i int) Reach { return l.reach[i] }
