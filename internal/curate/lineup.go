package curate

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// building is a channel while its rows are gathered.
type building struct {
	ch   model.Channel
	rows []*parsedLive
	id   string
}

// countryKey is the middle part of a channel key.
func countryKey(country string) string {
	if country == "" {
		return "int"
	}
	return strings.ToLower(country)
}

func (r *ruleset) runLive(in *Input, out *Output, fix corrections) {
	groups := r.readGroups(in.LiveCategories)
	live, dividers := r.readLive(in.Live, groups)
	r.classify(live)
	soleShows(live, out.Titles)
	h := &out.Health
	h.LiveRows, h.Dividers = len(in.Live), len(dividers)

	fix.standApart(live)
	chans := r.gather(live)
	r.keys(chans)
	chans = fix.joinChannels(chans)
	house := newHouse(in)
	for _, b := range chans {
		r.finish(b, house)
	}
	r.tellApart(chans)
	byKey := make(map[string]*building, len(chans))
	for _, b := range chans {
		byKey[b.ch.Key] = b
		for _, p := range b.rows {
			out.Rows[p.src] = b.ch.Key
		}
		h.Channels++
		switch b.ch.Type {
		case model.Linear:
			h.Linear++
		case model.Local:
			h.Local++
		case model.Loop:
			h.Loops++
		case model.TeamChan:
			h.Teams++
		}
	}
	house.sort(chans)
	numbers(chans, in.Previous)
	out.Channels = make([]model.Channel, len(chans))
	for i, b := range chans {
		out.Channels[i] = b.ch
	}
	r.addDividers(dividers, out)

	c := clock{zones: r.zones, now: in.Now, home: in.Zone}
	meetings, families := r.readEvents(live, c, in.Zone)
	r.addEvents(meetings, in, out)
	for _, f := range families {
		h.Families = append(h.Families, *f)
		h.Slots += f.Slots
		h.EmptySlots += f.Empty
		h.ReservedSlots += f.Reserved
		h.UnreadEvents += f.Unread
	}
	slices.SortFunc(h.Families, func(a, b Family) int { return strings.Compare(a.Name, b.Name) })
	out.Markets = markets(out.Channels)
	out.Teams = r.teamList(live, out)
	h.UnknownCodes = r.unknownCodes(in.Live)
}

// soleShows finds channels that play one show around the clock, "DOG THE BOUNTY
// HUNTER" among the entertainment channels: no list knows the channel, but the
// library knows the show.
func soleShows(live []parsedLive, titles []model.Title) {
	var shows map[string]bool
	for i := range live {
		p := &live[i]
		if p.typ != model.Linear || p.known != nil || p.cousin > 0 || p.group.hue == model.HueSport || p.group.hue == model.HueNews || strings.IndexByte(p.name, ' ') < 0 {
			continue
		}
		if shows == nil {
			shows = map[string]bool{}
			for j := range titles {
				if t := &titles[j]; t.Kind == model.Show && slices.Contains(t.Langs, "en") {
					shows[titleGlue(text.Fold(t.Name))] = true
				}
			}
		}
		if shows[titleGlue(text.Fold(p.name))] {
			p.typ = model.Loop
		}
	}
}

// gather puts rows of one channel together, in list order.
func (r *ruleset) gather(live []parsedLive) []*building {
	// "NBA GAME 01" in two groups is two slots with different games.
	slotGroups := map[string]map[*group]bool{}
	for i := range live {
		if p := &live[i]; p.typ == model.SlotChan {
			k := p.country + "|" + p.id
			if slotGroups[k] == nil {
				slotGroups[k] = map[*group]bool{}
			}
			slotGroups[k][p.group] = true
		}
	}
	// "WSVN 7 MIAMI" is the Fox station; stations of two networks on one call
	// sign are two channels.
	callNets := map[string]map[string]bool{}
	for i := range live {
		if p := &live[i]; p.call != "" && p.network != nil && !p.network.news {
			if callNets[p.id] == nil {
				callNets[p.id] = map[string]bool{}
			}
			callNets[p.id][p.network.name] = true
		}
	}
	byID := map[string]*building{}
	var out []*building
	for i := range live {
		p := &live[i]
		k := p.country + "|" + p.id
		switch {
		case p.typ == model.SlotChan && len(slotGroups[k]) > 1:
			p.id = text.Glue(p.group.topic) + "-" + p.id
			p.name += " (" + r.proper(strings.ToUpper(p.group.topic)) + ")"
			k = p.country + "|" + p.id
		case p.call != "" && len(callNets[p.id]) > 1 && p.network != nil:
			p.id += "-" + text.Glue(text.Fold(p.network.name))
			k = p.country + "|" + p.id
		}
		b := byID[k]
		if b == nil {
			b = &building{id: k}
			byID[k] = b
			out = append(out, b)
		}
		b.rows = append(b.rows, p)
	}
	return out
}

// keys derives every channel's key from its name.
func (r *ruleset) keys(chans []*building) {
	taken := map[string]*building{}
	// Rows an adult set apart come last: the channel they were taken for keeps its key.
	order := slices.Clone(chans)
	slices.SortStableFunc(order, func(a, b *building) int { return btoi(a.rows[0].alone) - btoi(b.rows[0].alone) })
	for _, b := range order {
		p := b.rows[0]
		slug := ""
		switch {
		case p.call != "":
			slug, _, _ = strings.Cut(p.id, "\x00")
		case p.typ == model.SlotChan && strings.Contains(p.name, " ("):
			slug = text.Slug(p.group.topic + " " + text.Fold(p.slot))
		case p.typ == model.TeamChan:
			slug = text.Slug(strings.TrimSpace(p.rule.league + " " + text.Fold(p.name)))
		default:
			for _, q := range b.rows { // the registry's spelling, else the shortest
				s := text.Slug(text.Fold(q.name))
				if slug == "" || len(s) < len(slug) || len(s) == len(slug) && s < slug {
					slug = s
				}
			}
		}
		if slug == "" {
			slug = "source-" + strconv.Itoa(p.raw.ID)
		}
		key := "c:" + countryKey(p.country) + ":" + slug
		// Two identities can still spell one slug ("The Matrix", "Matrix" as a team);
		// the kind of channel tells them apart.
		if taken[key] != nil {
			key += "-" + string(p.typ)
		}
		for n := 2; taken[key] != nil; n++ {
			key = "c:" + countryKey(p.country) + ":" + slug + "-" + strconv.Itoa(n)
		}
		taken[key] = b
		b.ch.Key = key
	}
}

// finish fills in the channel from its rows.
func (r *ruleset) finish(b *building, home *house) {
	order := func(p *parsedLive) int {
		n := p.marks.order*8 + p.marks.second*2
		if p.marks.backup {
			n += 100
		}
		if p.raw.CategoryIDs != nil && p.group.country == "" {
			n += 200 // the "VIP 4K" copy of an ordinary channel is often a test picture
		}
		if !p.raw.Archive {
			n++ // of two alike, the one with an archive
		}
		return n + 1000*home.region(p.region)
	}
	slices.SortStableFunc(b.rows, func(x, y *parsedLive) int { return cmp.Compare(order(x), order(y)) })
	p := b.rows[0]
	c := &b.ch
	c.Name, c.Type, c.Country, c.SlotLabel = p.name, p.typ, p.country, p.slot
	if strings.TrimSpace(c.Name) == "" { // a row without a name still has to be told from the others
		c.Name = "Channel " + strconv.Itoa(p.raw.ID)
	}
	labels := map[string]int{}
	mainRegion := home.region(p.region)
	for i, q := range b.rows {
		if q.network != nil && c.Network == "" {
			c.Network, c.Name, c.Number = q.network.name, q.name, 0
		}
		c.Call = cmp.Or(c.Call, q.call)
		c.Market = cmp.Or(c.Market, q.market)
		label := q.marks.variantLabel(q.region)
		if labels[label]++; labels[label] > 1 {
			label += " " + strconv.Itoa(labels[label])
		}
		days := 0
		if q.raw.Archive || q.marks.catchup {
			days = max(q.raw.ArchiveDays, 0)
			if q.raw.Archive {
				days = max(days, 1)
			}
		}
		c.Variants = append(c.Variants, model.Variant{
			Source: q.src, RawName: q.raw.Name, Label: label, Claimed: q.marks.claimed(q.country),
			Catchup: days, EPGID: q.raw.EPGID, Rank: i,
		})
		c.Catchup = max(c.Catchup, days)
		// The other coast runs hours apart; its listings are not this channel's.
		if q.raw.EPGID != "" && home.region(q.region) == mainRegion && !slices.Contains(c.EPGIDs, q.raw.EPGID) {
			c.EPGIDs = append(c.EPGIDs, q.raw.EPGID)
		}
		if c.LogoRef == "" {
			c.LogoRef = q.raw.Icon
		}
		if q.group.name != "" && !slices.Contains(c.Groups, q.group.name) {
			c.Groups = append(c.Groups, q.group.name)
		}
		c.Adult = c.Adult || q.raw.Adult || q.group.adult || adultWords(text.Fold(q.raw.Name))
	}
	if p.known != nil {
		c.Aliases = p.known.aliases
	}
	c.Hue, c.Lang = r.hue(p), r.spokenOn(p, c.Name)
	c.Popular = home.popular(p, c)
}

func (r *ruleset) hue(p *parsedLive) model.Hue {
	if p.known != nil {
		return p.known.hue
	}
	if p.hue != "" {
		return p.hue
	}
	if p.typ == model.TeamChan || p.typ == model.SlotChan {
		return model.HueSport
	}
	if p.network != nil {
		if p.network.news {
			return model.HueNews
		}
		return model.HueGeneral
	}
	f := text.Fold(p.name)
	for _, h := range r.hues {
		if hasPhrase(f, h.words) {
			return model.Hue(h.value)
		}
	}
	if p.group.hue != "" {
		return p.group.hue
	}
	return model.HueGeneral
}

// tellApart names the call sign of stations that would read the same: two public
// stations in one city.
func (r *ruleset) tellApart(chans []*building) {
	names := map[string][]*building{}
	for _, b := range chans {
		k := b.ch.Country + "|" + text.Fold(b.ch.Name)
		names[k] = append(names[k], b)
	}
	for _, same := range names {
		if len(same) < 2 {
			continue
		}
		for _, b := range same {
			switch {
			case b.rows[0].alone:
				b.ch.Name += " (" + b.rows[0].marks.variantLabel(b.rows[0].region) + ")"
			case b.ch.Call != "":
				b.ch.Name += " " + b.ch.Call
			case b.ch.Type == model.TeamChan && b.rows[0].rule.league != "":
				b.ch.Name += " (" + r.leagues[b.rows[0].rule.league].name + ")"
			}
		}
	}
}

// house ranks things by what the household told us.
type house struct {
	countries map[string]int
	market    string
	west      bool // lives on Pacific or Mountain time
}

func newHouse(in *Input) *house {
	h := &house{countries: map[string]int{}, market: text.Fold(in.Settings.Market)}
	for i, c := range in.Settings.Countries {
		h.countries[c] = i + 1
	}
	_, off := in.Now.In(in.Zone).Zone()
	h.west = off <= -7*3600 && off >= -10*3600
	return h
}

// region orders the coasts: the household's own first, a plain name with it.
func (h *house) region(region string) int {
	switch region {
	case "":
		return 0
	case "East":
		if h.west {
			return 1
		}
		return 0
	case "West":
		if h.west {
			return -1
		}
		return 1
	}
	return 2
}

func (h *house) popular(p *parsedLive, c *model.Channel) int {
	n := 0
	switch {
	case p.known != nil:
		n = p.known.popular
	case p.cousin > 0:
		n = max(p.cousin, 22)
	case p.typ == model.Local && p.network != nil && h.market != "" && text.Fold(c.Market) == h.market:
		n = p.network.popular
	case p.typ == model.Local && h.market != "" && text.Fold(c.Market) == h.market:
		n = 55
	case p.typ == model.Local:
		n = 18
	case p.typ == model.TeamChan:
		n = 25
	case p.typ == model.Loop:
		n = 15
	case p.typ == model.SlotChan:
		return 0
	default:
		n = 22
	}
	// Providers keep an archive of what people ask for, and list it in more qualities.
	if c.Catchup > 0 && p.known == nil {
		n += 8
	}
	if len(c.Variants) > 2 && p.known == nil {
		n += 4
	}
	return n
}

var hueOrder = map[model.Hue]int{model.HueGeneral: 0, model.HueNews: 1, model.HueSport: 2, model.HueFilm: 3, model.HueKids: 4, model.HueDocs: 5, model.HueMusic: 6}

// sort puts channels in lineup order: the household's countries, its own
// stations, then family by family with the best known first.
func (h *house) sort(chans []*building) {
	country := func(c *model.Channel) int {
		if n := h.countries[c.Country]; n > 0 {
			return n
		}
		return 1000
	}
	section := func(c *model.Channel) int {
		if c.Adult {
			return 31 // behind everything: a low number is one slip of a finger away
		}
		switch c.Type {
		case model.Local:
			if h.market != "" && text.Fold(c.Market) == h.market {
				return 0
			}
			return 20
		case model.Loop:
			return 21
		case model.TeamChan:
			return 22
		case model.SlotChan:
			return 30
		}
		if c.Popular >= 34 {
			return 1 + hueOrder[c.Hue]
		}
		return 10 + hueOrder[c.Hue] // the long tail follows everything people know
	}
	slices.SortStableFunc(chans, func(x, y *building) int {
		a, b := &x.ch, &y.ch
		sa, sb := section(a), section(b)
		if c := cmp.Compare(sa/30, sb/30); c != 0 {
			return c // slots after everything
		}
		if c := cmp.Or(cmp.Compare(country(a), country(b)), cmp.Compare(a.Country, b.Country), cmp.Compare(sa, sb)); c != 0 {
			return c
		}
		if a.Type == model.SlotChan {
			return 0 // list order
		}
		return cmp.Or(cmp.Compare(b.Popular, a.Popular), strings.Compare(a.Name, b.Name), strings.Compare(a.Key, b.Key))
	})
}

// numbers gives channels their numbers. A channel keeps the number it had; new
// ones take the next free number after the channel they are listed behind, so a
// remembered number never moves. Slots have none.
func numbers(chans []*building, prev *Previous) {
	used := map[int]bool{}
	if prev != nil {
		for _, b := range chans {
			if n := prev.Numbers[b.ch.Key]; n > 0 && b.ch.Type != model.SlotChan && !used[n] {
				b.ch.Number = n
				used[n] = true
			}
		}
	}
	next := 1
	if prev != nil {
		for _, n := range prev.Numbers { // newcomers go behind everything known, also what is away just now
			next = max(next, n+1)
		}
	}
	for _, b := range chans {
		if b.ch.Type == model.SlotChan || b.ch.Number != 0 {
			continue
		}
		b.ch.Number = next
		next++
	}
}

func (r *ruleset) addDividers(rows []parsedLive, out *Output) {
	taken := map[string]int{}
	for i := range rows {
		p := &rows[i]
		key := "c:" + countryKey(p.country) + ":divider-" + text.Slug(cmp.Or(text.Fold(p.name), "blank"))
		if taken[key]++; taken[key] > 1 {
			key += "-" + strconv.Itoa(taken[key])
		}
		out.Rows[p.src] = key
		out.Dividers = append(out.Dividers, model.Channel{
			Key: key, Name: p.name, Type: model.Divider, Country: p.country, Hue: model.HueGeneral, Groups: []string{p.group.name},
			Variants: []model.Variant{{Source: p.src, RawName: p.raw.Name, Label: "Standard"}},
		})
	}
}

// leftover is how long after its end an event still counts as recent.
const leftover = 6 * time.Hour

func (r *ruleset) addEvents(ms []*meeting, in *Input, out *Output) {
	h := &out.Health
	home := newHouse(in)
	events := map[model.SourceID]string{}
	slices.SortStableFunc(ms, func(a, b *meeting) int {
		if a.Start.IsZero() != b.Start.IsZero() {
			if a.Start.IsZero() {
				return 1
			}
			return -1
		}
		return cmp.Or(a.Start.Compare(b.Start), strings.Compare(a.Title, b.Title))
	})
	taken := map[string]int{}
	for _, m := range ms {
		e := m.Event
		day := "undated"
		if !e.Start.IsZero() {
			day = e.Start.In(in.Zone).Format("20060102")
		}
		slug := text.Slug(text.Fold(e.Title))
		if best := m.feeds[0]; best.sides[0] != "" {
			a, b := text.Slug(text.Fold(r.shortSide(best, 0))), text.Slug(text.Fold(r.shortSide(best, 1)))
			if b < a {
				a, b = b, a
			}
			slug = a + "-" + b
			if best.qualifier != "" {
				slug += "-" + text.Slug(text.Fold(best.qualifier))
			}
		}
		e.Key = "e:" + day + ":" + cmp.Or(slug, "event")
		if taken[e.Key]++; taken[e.Key] > 1 {
			e.Key += "-" + strconv.Itoa(taken[e.Key])
		}
		slices.SortStableFunc(m.feeds, func(a, b *happening) int {
			rank := func(h *happening) int {
				n := home.countries[h.row.country]
				if n == 0 {
					n = 1000
				}
				if n *= 4; h.note != "" {
					n += 2 // the plain picture before a team's own or another language
				}
				if h.row.rule.league == "" {
					n++
				}
				return n
			}
			return cmp.Compare(rank(a), rank(b))
		})
		n := map[string]int{}
		for _, f := range m.feeds {
			n[f.row.slot]++
		}
		for _, f := range m.feeds {
			label := f.row.slot
			if n[label] > 1 && f.row.country != "" { // the same slot name in two countries' lists
				label += " (" + f.row.country + ")"
			}
			if f.note != "" {
				label += ", " + f.note
			}
			e.Feeds = append(e.Feeds, model.Feed{Channel: out.Rows[f.row.src], Source: f.row.src, Label: label})
			events[f.row.src] = e.Key
		}
		e.Stale = !e.Stop.IsZero() && e.Stop.Before(in.Now.Add(-leftover))
		h.Events++
		if !e.Start.IsZero() {
			h.DatedEvents++
		}
		if e.Stale {
			h.StaleEvents++
		}
		out.Events = append(out.Events, e)
	}
	out.Next.Events = events
}

func markets(chans []model.Channel) []Market {
	n := map[string]int{}
	for i := range chans {
		if c := &chans[i]; c.Type == model.Local && c.Market != "" {
			n[c.Market]++
		}
	}
	out := make([]Market, 0, len(n))
	for name, count := range n {
		out = append(out, Market{name, count})
	}
	slices.SortFunc(out, func(a, b Market) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (r *ruleset) teamList(live []parsedLive, out *Output) []Team {
	byKey := map[string]*Team{}
	var keys []string
	add := func(key, name, leagueName, sport string) *Team {
		t := byKey[key]
		if t == nil {
			t = &Team{Key: key, Name: name, League: leagueName, Sport: sport}
			byKey[key] = t
			keys = append(keys, key)
		}
		return t
	}
	for _, t := range r.teams {
		add(t.key, t.name, r.leagues[t.league].name, t.sport)
	}
	for i := range live {
		p := &live[i]
		if p.typ != model.TeamChan {
			continue
		}
		var t *Team
		if p.team != nil {
			t = byKey[p.team.key]
		} else {
			t = add("t:"+text.Slug(text.Fold(p.name)), p.name, r.leagues[p.rule.league].name, p.rule.sport)
		}
		if key := out.Rows[p.src]; !slices.Contains(t.Channels, key) {
			t.Channels = append(t.Channels, key)
		}
	}
	for i := range out.Events {
		e := &out.Events[i]
		for _, s := range [...]*model.Side{e.Home, e.Away} {
			if s != nil && s.Key != "" {
				add(s.Key, s.Name, e.League, e.Sport)
			}
		}
	}
	out2 := make([]Team, len(keys))
	for i, k := range keys {
		out2[i] = *byKey[k]
	}
	slices.SortFunc(out2, func(a, b Team) int { return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Key, b.Key)) })
	return out2
}

// unknownCodes counts short codes no rule knows, the first sign of a new country
// or a new habit.
func (r *ruleset) unknownCodes(rows []model.RawLive) map[string]int {
	out := map[string]int{}
	for i := range rows {
		code, _, ok := strings.Cut(rows[i].Name, " - ")
		code = strings.TrimSpace(code)
		if !ok || len(code) < 2 || len(code) > 5 || strings.ToUpper(code) != code || strings.Contains(code, "#") {
			continue
		}
		if _, known := r.prefixes[code]; !known {
			out[code]++
		}
	}
	return out
}
