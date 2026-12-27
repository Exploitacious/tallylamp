package keep

import (
	"cmp"
	"hash/fnv"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// This file decides which showings of a show a rule records. The guides are the difficulty: many
// say nothing about new or old, give a week of episodes the same description, or number nothing.
// So it goes by whatever a guide does tell, and where it tells nothing the first showing about
// the right hour is taken for the new one. A repeat that is recorded costs some disk, a new
// episode that is missed is gone: in doubt it is recorded. Whatever is left out says why, for a
// person to overrule.

// Showing is one time a show was on, with what the guide told to know the episode by.
type Showing struct {
	At    int64  `json:"at"`
	Code  string `json:"code,omitempty"`
	Aired string `json:"aired,omitempty"`
	Sub   string `json:"sub,omitempty"`   // folded
	About uint32 `json:"about,omitempty"` // of the folded description
	kept  bool   // it is here
	due   bool   // it is about to be recorded
}

func showing(at int64, code, aired, sub, about string) Showing {
	s := Showing{At: at, Code: code, Aired: aired, Sub: text.Fold(sub)}
	if about = text.Fold(about); about != "" {
		h := fnv.New32a()
		_, _ = h.Write([]byte(about)) // a hash never fails to write
		s.About = max(h.Sum32(), 1)
	}
	return s
}

func showingOf(p model.Program) Showing { return showing(p.Start, p.Code, p.Aired, p.Sub, p.Desc) }

func (r Rec) showing() Showing { return showing(r.Start.Unix(), r.Code, r.Aired, r.Sub, r.About) }

// ---- telling episodes apart ----

// memory is what is known about a show, and how far what its guide says can be believed.
type memory struct {
	zone *time.Location
	past []Showing
	// When each number, name, date and text was seen.
	codes, subs, dates map[string][]time.Time
	abouts             map[uint32][]time.Time
}

func (r *Rule) remember(recs []Rec, coming []model.Program, z *time.Location) *memory {
	m := &memory{zone: z, codes: map[string][]time.Time{}, subs: map[string][]time.Time{}, dates: map[string][]time.Time{}, abouts: map[uint32][]time.Time{}}
	for _, s := range r.Seen {
		m.past = append(m.past, s)
		m.note(s)
	}
	for _, x := range recs {
		if x.has() && r.about(x) {
			s := x.showing()
			s.kept = true
			m.past = append(m.past, s)
			m.note(s)
		}
	}
	for _, p := range coming {
		m.note(showingOf(p))
	}
	return m
}

// about: a recording of this show, whoever asked for it.
func (r *Rule) about(x Rec) bool {
	return r.ID != 0 && x.Series == r.ID || x.Channel == r.Channel && sameTitle(x.Title, r.Title)
}

func (m *memory) evening(at int64) time.Time { return evening(time.Unix(at, 0), m.zone) }

func (m *memory) note(s Showing) {
	at := time.Unix(s.At, 0)
	put(m.codes, s.Code, at)
	put(m.subs, s.Sub, at)
	put(m.dates, s.Aired, at)
	put(m.abouts, s.About, at)
}

func put[K comparable](in map[K][]time.Time, k K, at time.Time) {
	var none K
	if k != none && !slices.ContainsFunc(in[k], at.Equal) {
		in[k] = append(in[k], at)
	}
}

// vague reports whether something the guide says night after night is about the show and tells no
// episode from another: it was there on more evenings than an episode is shown on.
func (m *memory) vague(at []time.Time) bool {
	const most = 3 // its night, the next day, and once more in a week of repeats
	days := map[time.Time]bool{}
	for _, t := range at {
		days[evening(t, m.zone)] = true
	}
	return len(days) > most
}

// stuck is a sharper look at what guides repeat most, descriptions and dates: the same one at the
// same hour of two evenings close together is no episode either. A real repeat comes at another
// hour, or weeks later.
func (m *memory) stuck(at []time.Time) bool {
	for i, a := range at {
		for _, b := range at[:i] {
			apart := evening(a, m.zone).Sub(evening(b, m.zone)).Abs()
			if apart > 0 && apart < 72*time.Hour && abs(minute(a, m.zone)-minute(b, m.zone)) <= 45 {
				return true
			}
		}
	}
	return m.vague(at)
}

func abs(n int) int { return max(n, -n) }

// tells says whether the guide says which episode this is.
func (m *memory) tells(s Showing) bool {
	return s.Code != "" && !m.vague(m.codes[s.Code]) || s.Aired != "" && !m.stuck(m.dates[s.Aired]) ||
		s.Sub != "" && !m.vague(m.subs[s.Sub]) || s.About != 0 && !m.stuck(m.abouts[s.About])
}

// alike says whether two showings are of one episode, or surely of two. Neither means that the guide
// does not tell.
func (m *memory) alike(a, b Showing) (same, different bool) {
	if a.Code != "" && b.Code != "" && !m.vague(m.codes[a.Code]) && !m.vague(m.codes[b.Code]) {
		return a.Code == b.Code, a.Code != b.Code
	}
	if a.Aired != "" && b.Aired != "" && a.Aired != b.Aired && !m.stuck(m.dates[a.Aired]) && !m.stuck(m.dates[b.Aired]) {
		return false, true
	}
	if a.Sub != "" && b.Sub != "" && !m.vague(m.subs[a.Sub]) {
		return a.Sub == b.Sub, false // other words may be another way to write the same guests
	}
	if a.Aired != "" && a.Aired == b.Aired && !m.stuck(m.dates[a.Aired]) {
		return true, false
	}
	return a.About != 0 && a.About == b.About && !m.stuck(m.abouts[a.About]), false
}

// before looks an episode up among the evenings before the one of this showing: when it was first on,
// when it was recorded and when it is going to be. Zero for never.
func (m *memory) before(p model.Program) (first, kept, due time.Time) {
	me, day := showingOf(p), m.evening(p.Start)
	for _, s := range m.past {
		on := m.evening(s.At)
		if !on.Before(day) {
			continue
		}
		if same, _ := m.alike(me, s); !same {
			continue
		}
		if first.IsZero() || on.Before(first) {
			first = on
		}
		if s.kept {
			kept = on
		}
		if s.due {
			due = on
		}
	}
	return first, kept, due
}

// news is how much of a new episode a showing is.
type news int

const (
	unsure   news = iota // the guide does not say
	fresh                // never shown before this evening
	repeated             // it has been on
	recorded             // and it is here already
)

const marksNew = model.FlagNew | model.FlagPremiere | model.FlagLive

func (m *memory) news(p model.Program) (n news, first time.Time) {
	first, kept, _ := m.before(p)
	known, day := !first.IsZero(), m.evening(p.Start)
	aired, err := time.Parse(time.DateOnly, p.Aired)
	dated := err == nil && !m.stuck(m.dates[p.Aired])
	old := dated && day.Sub(aired) > 24*time.Hour // a guide may count its days in another zone
	if dated && (!known || aired.Before(first)) {
		first = aired
	}
	switch {
	case !kept.IsZero():
		return recorded, kept
	case p.Flags&marksNew != 0 && !old:
		return fresh, first
	case old || known || p.Flags&model.FlagRepeat != 0:
		if first.Equal(day) {
			first = time.Time{} // it says today, and that it is a repeat
		}
		return repeated, first
	case dated:
		return fresh, first
	}
	return unsure, first
}

// ---- choosing ----

// pick is what a rule makes of one program.
type pick struct {
	p       model.Program
	why     string // why it is left out; empty when it is to be recorded
	clock   bool   // the guide is silent about that hour, so it goes by the clock
	instead int64  // of a recording that came to nothing
}

// choose goes through the listings of the rule's channel, which are in order, and says what to record
// of what starts after from, and what is left out of what somebody might expect.
func (r *Rule) choose(ps []model.Program, recs []Rec, from, now time.Time, z *time.Location) []pick {
	if r.Span > 0 {
		return r.daily(recs, from, z)
	}
	title := showOf(r.Title)
	var all, mine []model.Program // of this show, and of those the ones about the right hour
	for _, p := range ps {
		if p.Title == r.Title || showOf(p.Title).is(title) {
			if all = append(all, p); r.hour(time.Unix(p.Start, 0), z) {
				mine = append(mine, p)
			}
		}
	}
	m := r.remember(recs, mine, z)
	marks := map[time.Time]bool{} // the evenings on which the guide marks something as new
	for _, p := range mine {
		if p.Flags&marksNew != 0 {
			marks[m.evening(p.Start)] = true
		}
	}
	var out []pick
	for len(mine) > 0 {
		day, n := m.evening(mine[0].Start), 1
		for n < len(mine) && m.evening(mine[n].Start).Equal(day) {
			n++
		}
		for _, p := range mine[:n] { // the evenings that follow know what was on
			m.past = append(m.past, showingOf(p))
		}
		for _, x := range r.tonight(mine[:n], day, m, marks, now) {
			if !time.Unix(x.p.Start, 0).After(from) {
				continue
			}
			if x = r.ruled(x, recs, m); x.why == "" {
				s := showingOf(x.p)
				s.due = true
				m.past = append(m.past, s)
			}
			out = append(out, x)
		}
		mine = mine[n:]
	}
	for _, x := range r.byClock(ps, out, from, z) {
		out = append(out, r.ruled(x, recs, m))
	}
	return r.makeUp(out, all, recs, m, from, now)
}

// daily is the coming week of a rule by the clock. What somebody took off the schedule stays off.
func (r *Rule) daily(recs []Rec, from time.Time, z *time.Location) []pick {
	m := r.remember(recs, nil, z)
	var out []pick
	for i := range 8 {
		night := evening(from, z).AddDate(0, 0, i)
		if start := moment(night, r.At, z); r.night(night) && start.After(from) {
			out = append(out, r.ruled(pick{p: model.Program{Start: start.Unix(), Stop: start.Add(r.Span).Unix(), Title: r.Title}}, recs, m))
		}
	}
	return out
}

// tonight sorts the showings of one evening.
func (r *Rule) tonight(ps []model.Program, day time.Time, m *memory, marks map[time.Time]bool, now time.Time) []pick {
	// Where the guide marks what is new, an evening without a mark has nothing new.
	others := len(marks)
	if marks[day] {
		others--
	}
	marked := marks[day] || others >= 2
	out := make([]pick, 0, len(ps))
	var good []int // of out: may be a new episode
	for _, p := range ps {
		yes, unnamed := r.asks(p, day)
		if !yes && !unnamed {
			continue
		}
		x := pick{p: p}
		switch n, first := m.news(p); {
		case n == recorded:
			x.why = sayRecorded(first, now)
		case !r.New:
			// An older episode is welcome, but not one that is recorded the day before.
			if _, _, due := m.before(p); !due.IsZero() {
				x.why = sayRepeat(due, now)
			}
		case n == repeated && first.IsZero():
			x.why = noteRepeat
		case n == repeated:
			x.why = sayRepeat(first, now)
		case n == unsure && marked:
			x.why = noteUnmarked
		}
		if x.why == "" && unnamed {
			x.why = sayUnnamed(r.Names)
		}
		if out = append(out, x); x.why == "" {
			good = append(good, len(out)-1)
		}
	}
	// The first one on time is the new one; when nothing is, the last one before.
	soonest := int64(0)
	if r.At != anytime {
		soonest = moment(day, r.At, m.zone).Add(-onTime).Unix()
	}
	slices.SortStableFunc(good, func(a, b int) int {
		s, t := out[a].p.Start, out[b].p.Start
		switch {
		case (s < soonest) != (t < soonest):
			return cmp.Compare(t, s)
		case s < soonest:
			return cmp.Compare(t, s)
		}
		return cmp.Compare(s, t)
	})
	var taken []model.Program
	for _, i := range good {
		p := out[i].p
		if slices.ContainsFunc(taken, func(t model.Program) bool { return !r.another(m, t, p) }) {
			out[i].why = noteSameNight
			continue
		}
		taken = append(taken, p)
	}
	return out
}

// another reports whether p is a second episode on the evening of t, not t again. Nothing said about it
// means that it is t again, unless repeats are wanted too.
func (r *Rule) another(m *memory, t, p model.Program) bool {
	same, different := m.alike(showingOf(t), showingOf(p))
	if same || different {
		return different
	}
	inARow := p.Start-t.Stop <= 300 && t.Start-p.Stop <= 300
	return p.Sub != "" && t.Sub != "" && (inARow || p.Flags&t.Flags&marksNew != 0) || !r.New && p.Sub == t.Sub
}

const sameStart = 15 * time.Minute // two starts this close are one program

// ruled puts what people decided about a showing over what the guide says.
func (r *Rule) ruled(x pick, recs []Rec, m *memory) pick {
	start := time.Unix(x.p.Start, 0)
	for _, o := range recs {
		if r.ID == 0 || o.Series != r.ID {
			continue
		}
		off := o.Start.Sub(start).Abs()
		switch {
		case o.State == Skipped:
			// Taken off once is taken off, also when the guide moves it a little.
			_, different := m.alike(showingOf(x.p), o.showing())
			if off <= sameStart || off <= 2*time.Hour && !different && evening(o.Start, m.zone).Equal(evening(start, m.zone)) {
				x.why = noteTakenOff
			}
		case off > sameStart:
		case o.Asked && o.State != Missed:
			x.why = ""
		case o.State == Missed && x.why == "":
			x.why = cmp.Or(o.Note, noteNothing) // it had its chance
		}
	}
	return x
}

const (
	clockAhead  = 3 * time.Hour // how long before its hour a rule stops waiting for a guide that says nothing
	usualLength = time.Hour
	makeUpFor   = 36 * time.Hour
)

// byClock is for evenings about which the guide is silent, because it did not come or because the channel
// has none. The person said when the show is on.
func (r *Rule) byClock(ps []model.Program, picks []pick, from time.Time, z *time.Location) []pick {
	if r.At == anytime || len(r.Names) > 0 && !(r.Either && r.Nights != 0) {
		return nil
	}
	length := cmp.Or(max(r.Length, 0), usualLength)
	var out []pick
	for i := range 2 {
		night := evening(from, z).AddDate(0, 0, i)
		start := moment(night, r.At, z)
		if !r.night(night) || !start.After(from) || start.After(from.Add(clockAhead)) ||
			slices.ContainsFunc(picks, func(x pick) bool { return evening(time.Unix(x.p.Start, 0), z).Equal(night) }) ||
			slices.ContainsFunc(ps, func(p model.Program) bool { return p.Start < start.Add(length/2).Unix() && p.Stop > start.Unix() }) {
			continue
		}
		out = append(out, pick{p: model.Program{Start: start.Unix(), Stop: start.Add(length).Unix(), Title: r.Title}, clock: true})
	}
	return out
}

// makeUp finds a repeat for an episode that was to be recorded a moment ago and came to nothing.
func (r *Rule) makeUp(picks []pick, all []model.Program, recs []Rec, m *memory, from, now time.Time) []pick {
	for _, o := range recs {
		if r.ID == 0 || o.Series != r.ID || o.State != Missed || o.Note == noteSkipped || now.Sub(o.Start) > makeUpFor {
			continue
		}
		again := func(s Showing) bool {
			same, different := m.alike(o.showing(), s)
			return same || !different && m.evening(s.At).Equal(m.evening(o.Start.Unix())) && r.hour(time.Unix(s.At, 0), m.zone)
		}
		if slices.ContainsFunc(recs, func(x Rec) bool { return x.has() && r.about(x) && again(x.showing()) }) {
			continue // it did
		}
		for _, p := range all {
			at := time.Unix(p.Start, 0)
			if !at.After(from) || !at.After(o.Start.Add(sameStart)) || at.Sub(o.Start) > makeUpFor || !again(showingOf(p)) {
				continue
			}
			x := r.ruled(pick{p: p, instead: o.ID}, recs, m)
			if i := slices.IndexFunc(picks, func(x pick) bool { return x.p.Start == p.Start }); i >= 0 {
				picks[i] = x
			} else {
				picks = append(picks, x)
			}
			if x.why == "" {
				break
			}
		}
	}
	return picks
}

// ---- words ----

const (
	noteRepeat    = "A repeat"
	noteUnmarked  = "The guide doesn't mark it as new"
	noteSameNight = "The same episode again"
	noteTakenOff  = "Removed from the schedule"
	noteByClock   = "The guide has nothing for that time, so it records by time."
	// oldByClock is how it read before: a recording that was scheduled then still has it.
	oldByClock = "The guide says nothing about that hour, so it goes by the clock."
)

func sayRepeat(first, now time.Time) string   { return "A repeat from " + dated(first, now) }
func sayRecorded(first, now time.Time) string { return "Already recorded on " + dated(first, now) }
func sayUnnamed(who []string) string          { return "The guide doesn't name " + listed(who, "or") }
