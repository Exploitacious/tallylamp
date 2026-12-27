package catalog

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/listings"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// This file joins the provider's guide with the household's extra ones.

// shows is the guide of a snapshot and where each channel is in it.
type shows struct {
	own    *guide.Guide  // the provider's
	extra  *listings.Set // nil when there is none
	rows   []guide.Row   // what merged was made of
	merged *guide.Guide
	epg    []string // per channel, its id in merged; "" when it has no listings
}

// join gives every channel its listings: its extra guide where it follows one, filled up
// from the provider's. Slots have none: an engine files one filler guide under all of
// them. move is how far the house moved the listings of each channel, nil when it moved none. old
// is used again when nothing about it has changed, which is most of the time.
func join(chans []model.Channel, move []int64, own *guide.Guide, extra *listings.Set, old *shows) *shows {
	s := &shows{own: own, extra: extra, epg: make([]string, len(chans))}
	for i := range chans {
		c := &chans[i]
		if c.Type == model.SlotChan {
			continue
		}
		r := guide.Row{ID: c.Key, Own: own.Best(c.EPGIDs)}
		if extra != nil {
			if m, ok := extra.Matches[c.Key]; ok {
				r.Extra, r.Shift = m.Ref(), m.Shift
			}
		}
		if r.Own == "" && r.Extra == "" {
			continue
		}
		if move != nil {
			r.Move = move[i]
		}
		s.epg[i] = c.Key
		s.rows = append(s.rows, r)
	}
	if old != nil && old.own == own && old.extra == extra && slices.Equal(old.rows, s.rows) {
		s.merged = old.merged
	} else {
		var from *guide.Guide
		if extra != nil {
			from = extra.Guide
		}
		s.merged = guide.Merge(own, from, s.rows)
	}
	for i, id := range s.epg {
		if from, _ := s.merged.Span(id); from == 0 {
			s.epg[i] = ""
		}
	}
	return s
}

// broadcasts lists the games on the channels the household watches: its countries', its
// own city's stations and the teams' own. Two hundred stations of other cities show the
// same game, and nobody here gets them.
func broadcasts(chans []model.Channel, s *shows, set Settings, now time.Time) []curate.Broadcast {
	var out []curate.Broadcast
	daily := everyday(chans, set, foldMarket(set))
	from, to := now.Add(-6*time.Hour).Unix(), now.AddDate(0, 0, 7).Unix()
	for i := range chans {
		c := &chans[i]
		ours := slices.Contains(set.Countries, c.Country)
		if s.epg[i] == "" || c.Adult || !(daily(c) || ours && (c.Type == model.Linear || c.Type == model.TeamChan)) {
			continue
		}
		feed := model.Feed{Channel: c.Key, Source: c.Variants[0].Source, Label: c.Name}
		s.merged.Games(s.epg[i], from, to, func(p model.Program) {
			if p.Flags&model.FlagRepeat != 0 && p.Flags&model.FlagLive == 0 {
				return
			}
			out = append(out, curate.Broadcast{Feed: feed, Team: c.Type == model.TeamChan, Title: p.Title, Sub: p.Sub, Desc: p.Desc, Live: p.Flags&model.FlagLive != 0,
				Start: time.Unix(p.Start, 0), Stop: time.Unix(p.Stop, 0)})
		})
	}
	return out
}

// ---- taking a set of extra guides in ----

// TakeExtra hands over what the extra guides have for this catalog. Run puts it to use.
func (c *Catalog) TakeExtra(set *listings.Set) {
	c.mu.Lock()
	c.pending = set
	c.mu.Unlock()
	c.nudge()
}

// Extra is the set in use, nil when there is none.
func (c *Catalog) Extra() *listings.Set { return c.current.Load().shows.extra }

// Matchable is what the extra guides are matched with.
func (c *Catalog) Matchable() listings.Catalog {
	s := c.current.Load()
	out := listings.Catalog{Own: s.shows.own}
	for i := range s.Live.Plain { // by the names the guides may know, not by those of the house
		if x := &s.Live.Plain[i]; x.Type != model.SlotChan && x.Type != model.Loop && !x.Adult {
			out.Channels = append(out.Channels, matchable(x, s.shows.own))
		}
	}
	return out
}

func matchable(c *model.Channel, own *guide.Guide) listings.Channel {
	v := &c.Variants[0]
	out := listings.Channel{Key: c.Key, Name: c.Name, Aliases: c.Aliases, Type: c.Type, Country: c.Country, Network: c.Network, Call: c.Call, Raw: v.RawName,
		Own: own.Best(c.EPGIDs), Days: c.Catchup}
	if strings.HasPrefix(v.Label, "West") { // the household's own coast is listed first
		out.Coast = "West"
	}
	return out
}

// Match says which guide a channel follows, and whether it follows one at all.
func (s *Snapshot) Match(key string) (listings.Match, bool) {
	if s.shows.extra == nil {
		return listings.Match{}, false
	}
	m, ok := s.shows.extra.Matches[key]
	return m, ok
}

// Matchable is one channel as the extra guides are asked about it.
func (s *Snapshot) Matchable(key string) (listings.Channel, bool) {
	i, ok := s.Live.byKey[key]
	if !ok {
		return listings.Channel{}, false
	}
	return matchable(&s.Live.Plain[i], s.shows.own), true
}

// takePending puts a new set to use and saves it.
func (c *Catalog) takePending(ctx context.Context, set *listings.Set) {
	c.extra = set
	c.republish(Change{Guide: true})
	if err := c.save(ctx, partExtra, c.now()); err != nil {
		c.log.Error("catalog: saving the extra guides", "err", err)
	}
}

// savedExtra is a set in the store.
type savedExtra struct {
	Guide   []byte
	Matches map[string]listings.Match
	Named   map[string][]guide.Named
	Reach   map[string]int64
	Key     uint64
	Files   string
}

func packExtra(set *listings.Set) ([]byte, error) {
	if set == nil {
		return pack(savedExtra{})
	}
	g, err := set.Guide.MarshalBinary()
	if err != nil {
		return nil, err
	}
	return pack(savedExtra{Guide: g, Matches: set.Matches, Named: set.Named, Reach: set.Reach, Key: set.Key, Files: set.Files})
}

func unpackExtra(body []byte) (*listings.Set, error) {
	var in savedExtra
	if err := unpack(body, &in); err != nil {
		return nil, err
	}
	if len(in.Guide) == 0 {
		return nil, nil
	}
	set := &listings.Set{Guide: &guide.Guide{}, Matches: in.Matches, Named: in.Named, Reach: in.Reach, Key: in.Key, Files: in.Files}
	if err := set.Guide.UnmarshalBinary(in.Guide); err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	if set.Matches == nil {
		set.Matches = map[string]listings.Match{}
	}
	return set, nil
}

// ---- when to read the provider's guide again ----

// nearest is how soon a guide is read again at the least.
const nearest = 20 * time.Minute

// guidePause is how long the provider's guide is good for. Some reach only half a day
// ahead: they are read again when a third of what was left at the last reading is gone,
// so that the evening is there long before the morning's listings run out.
func guidePause(g *guide.Guide, read time.Time, every time.Duration) time.Duration {
	reach := g.Stats().Reach
	if reach == 0 {
		return every // nothing but filler: asking more often brings no more of it
	}
	return min(every, max(time.Unix(reach, 0).Sub(read)/3, nearest))
}

// ---- what may be watched at a moment ----

// limits is from what age on a program is not for a reach. Children's own are for all, or
// carry TV-PG or PG at most; "family" stops where a rating begins to say adults.
var limits = [...]int{Kids: 11, Family: 17, Everyone: 1 << 10}

// Suits reports whether somebody with this reach may watch a program, as far as anybody
// has said what it is. A cartoon for grown-ups is one whatever it is rated.
func Suits(r Reach, p *model.Program) bool {
	if r >= Everyone {
		return true
	}
	if p.Rating != "" && p.Age >= limits[r] {
		return false
	}
	return r > Kids || !lateToon(p.Title) && !lateBlock(p.Title) && !lateBlock(p.Sub)
}

// FromAge is from what age a program is, as Suits sees it: also one that only its name says is not for children. It is for what
// keeps an age and not the program, like a recording of an hour.
func FromAge(p *model.Program) int {
	if !Suits(Kids, p) {
		return max(p.Age, limits[Kids])
	}
	return p.Age
}

func lateBlock(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "adult swim") || strings.Contains(n, "toonami") || strings.HasPrefix(n, "[as]")
}

// shared are children's channels that turn into another one for grown-ups in the evening,
// and the hours it lasts, in New York.
var shared = map[string][2]int{"cartoon network": {17, 6}}

var newYork = func() *time.Location {
	if z, err := time.LoadLocation("America/New_York"); err == nil {
		return z
	}
	return time.FixedZone("EST", -5*3600) // no zone files at all: an hour off in summer
}()

// OpenAt reports whether somebody with this reach may watch a channel at a moment, and
// when that changes next; zero when nobody knows. It is about what is on: whether they may
// have the channel at all is Allows.
func (s *Snapshot) OpenAt(r Reach, i int, t int64) (ok bool, until int64) {
	if r >= Everyone {
		return true, 0
	}
	if s.epg[i] != "" {
		if p, on := s.Guide.Program(s.epg[i], t); on {
			ok, until = Suits(r, &p), p.Stop
			for until > 0 && !ok { // the next thing they may see
				next, on := s.Guide.Program(s.epg[i], until)
				if !on || until-t > 24*3600 {
					return ok, 0
				}
				if Suits(r, &next) {
					break
				}
				until = next.Stop
			}
			return ok, until
		}
	}
	// Nothing is known about what is on. That is fine on most children's channels.
	hours, late := shared[strings.ToLower(s.Live.Plain[i].Name)]
	if c := &s.Live.Plain[i]; r > Kids || !late || c.Country != "US" && c.Country != "CA" {
		return true, 0
	}
	at := time.Unix(t, 0).In(newYork)
	if at.Hour() < hours[0] && at.Hour() >= hours[1] {
		return true, 0
	}
	end := time.Date(at.Year(), at.Month(), at.Day(), hours[1], 0, 0, 0, newYork)
	if at.Hour() >= hours[0] {
		end = end.AddDate(0, 0, 1)
	}
	return false, end.Unix()
}
