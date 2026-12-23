package curate

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// happening is one slot's reading of what it shows.
type happening struct {
	row       *parsedLive
	title     string // when there are no two sides
	sides     [2]string
	teams     [2]*team
	versus    bool // written with VS: the first side is at home
	league    string
	sport     string
	comp      []string // competition, round, place
	qualifier string   // "Weigh-in": a different broadcast from the game itself
	games     string   // the matches of a slot that shows several at once
	note      string   // about this feed: "Sabres broadcast", "Mat 3", "Spanish"
	start     time.Time
	undated   *moment // a time without a day
	id        string
	odd       bool // looks like it says more than was understood
}

var (
	versusRE  = regexp.MustCompile(`(?i)\s+(@|vs?\.?)\s+`)
	atRE      = regexp.MustCompile(`(?i)\s+at\s+`)
	partRE    = regexp.MustCompile(`\s+[-–—|_]+\s+|\s*:\s+|\s+:|\s*[|]\s*`)
	rankRE    = regexp.MustCompile(`#\d{1,3}\s+`)
	joinedRE  = regexp.MustCompile(`(\w)_(\w)`)
	parenRE   = regexp.MustCompile(`\s*[(\[]([^)\]]*)[)\]]\s*`)
	weekRE    = regexp.MustCompile(`(?i)^(?:20\d\d\s+)?(WEEK \d+)\s+`)
	seasonRE  = regexp.MustCompile(`^(?:20\d\d(?:/\d\d)?|\d{1,3}(?:ST|ND|RD|TH))\s+`)
	oddTimeRE = regexp.MustCompile(`(?i)\d{1,2}:\d\d|\b\d{1,2}\s?[ap]m\b|\b(?:ET|EST|GMT|CET)\b`)
)

// findTeam names a team by any of its spellings, in one league when it is known.
// Two possible teams are no answer.
func (r *ruleset) findTeam(name, league, sport string) *team {
	var hit *team
	for _, t := range r.teamNames[text.Fold(name)] {
		if league != "" && t.league != league && !(t.league == "" && t.sport == sport) || league == "" && sport != "" && t.sport != sport {
			continue
		}
		if hit != nil {
			return nil
		}
		hit = t
	}
	return hit
}

// strong reports whether a name says which team, not just which city.
func strong(name string, t *team) bool {
	f := text.Fold(name)
	return strings.HasSuffix(f, text.Fold(t.short)) || t.sport == "soccer" || f == text.Fold(t.abbr)
}

// readEvent parses the free text of one slot. nil means nothing is on.
func (r *ruleset) readEvent(p *parsedLive, c clock) *happening {
	if p.empty || p.event == "" {
		return nil
	}
	s, ms := moments(p.event)
	h := &happening{row: p, league: p.rule.league, sport: p.rule.sport}
	if t, ok := c.start(ms); ok {
		h.start = t
	} else if len(ms) > 0 {
		h.undated = &ms[0]
	}
	h.odd = oddTimeRE.MatchString(s)
	s = joinedRE.ReplaceAllString(s, "$1-$2")
	s = strings.ReplaceAll(s, "_ ", ": ")
	s = r.mend(strings.Trim(s, " -–—/|,"))

	var named string // league or sport written in the name beats the slot's
	var spare string // a part that was all league or sport; the title when nothing else is left
	parts := partRE.Split(s, -1)
	var rest []string
	match := ""
	for _, part := range parts {
		part = strings.Trim(part, " -–—,.")
		if part == "" || bareDateRE.MatchString(part) {
			continue
		}
		if lang := spokenIn(r.spoken, text.Fold(part)); lang != "" {
			h.note = join(h.note, lang)
			continue
		}
		part = r.takeParens(h, part, &named)
		part = r.takeLead(h, part, &named)
		if w := weekRE.FindStringSubmatch(part); w != nil {
			h.comp = append(h.comp, r.proper(w[1]))
			part = part[len(w[0]):]
		}
		f := text.Fold(part)
		switch {
		case f == "":
			continue
		case match == "" && r.isMatch(part, p):
			match = part
			continue
		case match != "" && versusRE.MatchString(part):
			continue // "JAKE PAUL @ DOUMBE: WEIGH-IN - PAUL @ DOUMBE" says it twice
		}
		if slices.Contains(r.feedWords, f) {
			h.note = join(h.note, r.proper(part))
			continue
		}
		if r.isArea(f) {
			h.note = join(h.note, r.proper(strings.ToUpper(part)))
			continue
		}
		if code := r.leagueIn(f); code != "" {
			exact := r.isLeague(f)
			if exact || named == "" {
				named = code
				h.league, h.sport = code, r.leagues[code].sport
			}
			if exact || slices.Contains(r.noise, f) {
				spare = cmp.Or(spare, part)
				continue
			}
		} else if sp := r.sportNamed(f); sp != "" {
			h.sport = sp
			if h.league != "" && r.leagues[h.league].sport != sp {
				h.league = ""
			}
			// "BASKETBALL – " only says the sport; "Weigh-in" and a promoter's name say more.
			if !slices.Contains(r.qualifiers, f) && (strings.HasSuffix(sp, f) || strings.HasSuffix(f, sp) || strings.IndexByte(f, ' ') < 0) {
				spare = cmp.Or(spare, part)
				continue
			}
		}
		if slices.Contains(r.noise, f) {
			continue
		}
		rest = append(rest, part)
	}
	for i := 0; i < len(rest); i++ {
		f := text.Fold(rest[i])
		for _, q := range r.qualifiers {
			if f == q || match != "" && strings.HasPrefix(f, q) {
				h.qualifier = join(h.qualifier, r.proper(strings.ReplaceAll(rest[i], "_", "-")))
				rest = slices.Delete(rest, i, i+1)
				i--
				break
			}
		}
	}
	if match != "" {
		r.takeSides(h, match)
	}
	for _, x := range rest {
		if x = r.proper(x); !slices.Contains(h.comp, x) { // "WORLD CHAMPIONSHIPS | DAY 13: WORLD CHAMPIONSHIPS"
			h.comp = append(h.comp, x)
		}
	}
	if h.sides[0] == "" {
		switch {
		case match != "":
			h.title = r.multi(h, match)
		case len(h.comp) > 0:
			h.title = h.comp[0]
			if len(h.comp) > 1 {
				h.title += ": " + strings.Join(h.comp[1:], ", ")
			}
			h.comp = nil
		case h.qualifier != "":
			h.title, h.qualifier = h.qualifier, ""
		case spare != "":
			h.title = r.proper(spare)
		}
		if h.title != "" && h.league == "" {
			if code := r.leagueIn(text.Fold(h.title)); code != "" && (h.sport == "" || r.leagues[code].sport == h.sport) {
				h.league, h.sport = code, r.leagues[code].sport
			} else if h.sport == "" {
				h.sport = r.sportIn(text.Fold(h.title))
			}
		}
	} else if h.sport == "" {
		for _, x := range h.comp {
			if sp := r.sportIn(text.Fold(x)); sp != "" {
				h.sport = sp
				break
			}
		}
	}
	if h.title == "" && h.sides[0] == "" {
		return nil
	}
	return h
}

func join(a, b string) string {
	switch {
	case a == "" || a == b:
		return b
	case b == "":
		return a
	}
	return a + ", " + b
}

func spokenIn(words []phrase, f string) string {
	for _, l := range words {
		if f == l.words || f == "in "+l.words {
			return l.value
		}
	}
	return ""
}

// isArea reports whether folded words name one of several places of the same
// meet: "mat 3", "girls mat 5", "hall a", "5th place mat".
func (r *ruleset) isArea(f string) bool {
	w := strings.Fields(f)
	if len(w) == 0 || len(w) > 4 {
		return false
	}
	for i, x := range w {
		if r.areas[x] && (i == len(w)-1 && len(w) > 1 || i == len(w)-2 && len(w[i+1]) <= 3 || i == 0 && len(w) <= 3 && len(w[1]) <= 2) {
			return true
		}
		if y := strings.TrimRight(x, "0123456789"); y != x && r.areas[y] && i == len(w)-1 {
			return true
		}
	}
	return false
}

func (r *ruleset) isLeague(f string) bool {
	f = text.Fold(seasonRE.ReplaceAllString(strings.ToUpper(f), ""))
	for _, l := range r.leagueWords {
		if f == l.words {
			return true
		}
	}
	return false
}

func (r *ruleset) leagueIn(f string) string {
	for _, l := range r.leagueWords {
		if hasPhrase(f, l.words) {
			return l.value
		}
	}
	return ""
}

func (r *ruleset) sportNamed(f string) string {
	for _, s := range r.sportWords {
		if f == s.words {
			return s.value
		}
	}
	return ""
}

func (r *ruleset) sportIn(f string) string {
	for _, s := range r.sportWords {
		if hasPhrase(f, s.words) {
			return s.value
		}
	}
	return ""
}

// takeParens reads what stands in brackets: a language, a team's own broadcast,
// a mat. What it does not know stays in the name: Miami (OH) is not Miami.
func (r *ruleset) takeParens(h *happening, part string, named *string) string {
	return strings.TrimSpace(parenRE.ReplaceAllStringFunc(part, func(all string) string {
		in := strings.Trim(strings.TrimSpace(all), "()[] ")
		f := text.Fold(in)
		switch {
		case f == "" || f == "home" || f == "away" || f == "live" || f == "hd":
			return " "
		case f == "m" || f == "w":
			lead := text.Fold(part[:strings.Index(part, all)] + " " + f)
			if code := r.leagueIn(lead); code != "" {
				*named = code
				h.league, h.sport = code, r.leagues[code].sport
			}
			return " "
		case spokenIn(r.spoken, f) != "":
			h.note = join(h.note, spokenIn(r.spoken, f))
			return " "
		case r.isArea(f) || slices.ContainsFunc(r.feedWords, func(w string) bool { return hasPhrase(f, w) }):
			h.note = join(h.note, r.proper(in))
			return " "
		case r.leagueIn(f) != "":
			h.league = r.leagueIn(f)
			h.sport, *named = r.leagues[h.league].sport, h.league
			return " "
		}
		for w := range strings.SplitSeq(f, " ") {
			if r.areas[strings.TrimRight(w, "0123456789")] {
				h.note = join(h.note, r.proper(in))
				return " "
			}
		}
		return all
	}))
}

// takeLead drops words in front that say how or in what sport:
// "PERFORMANCE VIEW DET VS OKC", "BASKETBALL WASHINGTON @ NEBRASKA", and an area
// at the end: "SESSION 2 MAT 6".
func (r *ruleset) takeLead(h *happening, part string, named *string) string {
	words := strings.Fields(part)
	for n := min(3, len(words)-1); n > 0; n-- {
		f := text.Fold(strings.Join(words[:n], " "))
		if slices.Contains(r.feedWords, f) {
			h.note = join(h.note, r.proper(strings.Join(words[:n], " ")))
			return r.takeLead(h, strings.Join(words[n:], " "), named)
		}
		if !versusRE.MatchString(part) {
			continue
		}
		if sp := r.sportNamed(f); sp != "" {
			if h.sport != sp {
				h.sport = sp
				if *named == "" {
					h.league = ""
				}
			}
			return strings.Join(words[n:], " ")
		}
	}
	for n := min(4, len(words)-1); n > 0; n-- {
		tail := strings.Join(words[len(words)-n:], " ")
		if f := text.Fold(tail); slices.Contains(r.feedWords, f) || (n == 2 || n == 1 && len(words) > 3) && spokenIn(r.spoken, f) != "" {
			h.note = join(h.note, cmp.Or(spokenIn(r.spoken, f), r.proper(tail)))
			return r.takeLead(h, strings.Join(words[:len(words)-n], " "), named)
		}
		if n == 1 {
			break
		}
		if r.isArea(text.Fold(tail)) && r.areas[strings.TrimRight(text.Fold(words[len(words)-n]), "0123456789")] || n == 3 && strings.HasSuffix(text.Fold(tail), "place mat") {
			h.note = join(h.note, r.proper(tail))
			return strings.Join(words[:len(words)-n], " ")
		}
	}
	return part
}

// isMatch reports whether a part of the name is two sides meeting. "AT" counts
// only between names that look like sides: a concert at a hall is not a game.
func (r *ruleset) isMatch(part string, p *parsedLive) bool {
	if versusRE.MatchString(part) {
		return true
	}
	x := atRE.FindStringIndex(part)
	if x == nil || atRE.FindStringIndex(part[x[1]:]) != nil {
		return false
	}
	a, b := part[:x[0]], part[x[1]:]
	fa, fb := text.Fold(a), text.Fold(b)
	if strings.HasPrefix(fb, "the ") || strings.Count(fa, " ") > 3 || strings.Count(fb, " ") > 3 {
		return false
	}
	if len(r.teamNames[fa]) > 0 && len(r.teamNames[fb]) > 0 {
		return true
	}
	if r.sides[fa] || r.sides[fb] {
		return true
	}
	return r.sports[p.rule.sport].teams || r.sports[r.leagues[r.leagueIn(fa+" "+fb)].sport].teams
}

// takeSides splits a match into its two sides and names the teams.
func (r *ruleset) takeSides(h *happening, match string) {
	x := versusRE.FindAllStringSubmatchIndex(match, -1)
	if len(x) == 0 {
		if at := atRE.FindStringIndex(match); at != nil {
			x = [][]int{{at[0], at[1], at[0], at[0]}}
		}
	}
	if len(x) != 1 || strings.Contains(match, " / ") {
		return // several games on one slot
	}
	h.versus = strings.HasPrefix(strings.ToLower(match[x[0][2]:x[0][3]]), "v")
	for i, s := range [2]string{match[:x[0][0]], match[x[0][1]:]} {
		s = rankRE.ReplaceAllString(s, "")
		h.sides[i] = r.proper(strings.Trim(s, " -–,."))
	}
	if h.sides[0] == "" || h.sides[1] == "" {
		h.sides = [2]string{}
		return
	}
	if code := r.leagueIn(text.Fold(match)); code != "" && h.league == "" {
		h.league, h.sport = code, r.leagues[code].sport // "LOVB MIAMI AT LOVB MINNESOTA"
	}
	r.nameTeams(h)
}

// nameTeams finds both teams, and the league when only one league has both. A
// city alone needs the league from somewhere else.
func (r *ruleset) nameTeams(h *happening) {
	if s, ok := r.sports[h.sport]; ok && !s.teams {
		return
	}
	if h.league != "" || h.sport != "" {
		for i, s := range h.sides {
			h.teams[i] = r.findTeam(s, h.league, h.sport)
		}
		if h.league != "" || h.teams[0] != nil && h.teams[1] != nil {
			r.leagueFromTeams(h)
			return
		}
		if h.sport != "american football" && h.sport != "hockey" && h.sport != "basketball" && h.sport != "baseball" {
			return
		}
	}
	var found [][2]*team
	for _, a := range r.teamNames[text.Fold(h.sides[0])] {
		for _, b := range r.teamNames[text.Fold(h.sides[1])] {
			if a != b && a.league == b.league && a.sport == b.sport && (h.sport == "" || a.sport == h.sport) && strong(h.sides[0], a) && strong(h.sides[1], b) {
				found = append(found, [2]*team{a, b})
			}
		}
	}
	if len(found) > 1 { // Bruins and Islanders without a word about the farm teams
		found = slices.DeleteFunc(found, func(p [2]*team) bool { return p[0].league == "ahl" })
	}
	if len(found) == 1 {
		h.teams = found[0]
		r.leagueFromTeams(h)
	}
}

func (r *ruleset) leagueFromTeams(h *happening) {
	a, b := h.teams[0], h.teams[1]
	if a == nil || b == nil || a.league != b.league {
		return
	}
	if h.league == "" {
		h.league = a.league
	}
	if h.sport == "" {
		h.sport = a.sport
	}
}

// multi reads a slot that shows several games at once, "BUF @ PIT / NJ @ NYR".
// Providers list every combination, so they become one event with a feed each.
func (r *ruleset) multi(h *happening, match string) string {
	var games []string
	for g := range strings.FieldsFuncSeq(match, func(c rune) bool { return c == '/' || c == '&' }) {
		w := versusRE.Split(strings.TrimSpace(g), -1)
		sep := " vs "
		if strings.Contains(g, "@") {
			sep = " at "
		}
		for i := range w {
			w[i] = strings.TrimSpace(w[i])
			if len(w[i]) > 4 {
				w[i] = r.proper(w[i])
			} // shorter ones are abbreviations: BUF, NYR
		}
		games = append(games, strings.Join(w, sep))
	}
	h.games = strings.Join(games, ", ")
	if h.league != "" {
		h.note = join(h.games, h.note)
		return r.leagues[h.league].name + " multiview"
	}
	return h.games
}

// sideID is a side's part of the event's identity.
func (h *happening) sideID(i int) string {
	if h.teams[i] != nil {
		return h.teams[i].key
	}
	return text.Fold(h.sides[i])
}

func (h *happening) identify() {
	q := ""
	if h.qualifier != "" {
		q = "|" + text.Fold(h.qualifier)
	}
	if h.sides[0] == "" {
		h.id = text.Fold(h.title) + q
		return
	}
	a, b := h.sideID(0), h.sideID(1)
	if b < a {
		a, b = b, a
	}
	h.id = a + "|" + b + q
}

// readEvents turns the slots into events, one per game however many slots carry
// it.
func (r *ruleset) readEvents(live []parsedLive, c clock, zone *time.Location) (events []*meeting, perFamily map[string]*Family) {
	perFamily = map[string]*Family{}
	// First pass: which way this provider writes 12/11, and which names are sides.
	order := 0
	sides := map[string]bool{}
	type peek struct {
		order int
		sides []string
	}
	peeks := make([]peek, len(live))
	parallel(len(live), func(from, to int) {
		for i := from; i < to; i++ {
			p := &live[i]
			if p.typ != model.SlotChan || p.empty {
				continue
			}
			s, ms := moments(p.event)
			peeks[i].order = c.slashOrder(ms)
			for _, part := range partRE.Split(s, -1) {
				if w := versusRE.Split(part, -1); len(w) == 2 {
					peeks[i].sides = append(peeks[i].sides, text.Fold(rankRE.ReplaceAllString(w[0], "")), text.Fold(rankRE.ReplaceAllString(w[1], "")))
				}
			}
		}
	})
	for i := range peeks {
		order += peeks[i].order
		for _, s := range peeks[i].sides {
			sides[s] = true
		}
	}
	c.dayFirst = order > 0
	r = r.withSides(sides)

	read := make([]*happening, len(live))
	parallel(len(live), func(from, to int) {
		for i := from; i < to; i++ {
			if live[i].typ == model.SlotChan {
				read[i] = r.readEvent(&live[i], c)
			}
		}
	})
	var all []*happening
	families := map[string][]*happening{}
	for i := range live {
		p := &live[i]
		if p.typ != model.SlotChan {
			continue
		}
		f := perFamily[p.family]
		if f == nil {
			f = &Family{Name: slotFamily(p.slot)}
			perFamily[p.family] = f
		}
		f.Slots++
		if p.empty {
			f.Empty++
			continue
		}
		if r.lookup(p.country, strings.TrimSuffix(p.event, " ALT")) != nil {
			f.Reserved++ // "NCAAF 01 : ESPN": kept for whatever ESPN shows
			continue
		}
		h := read[i]
		if h == nil || h.odd {
			f.Unread++
			if len(f.Samples) < 5 {
				f.Samples = append(f.Samples, p.raw.Name)
			}
		}
		if h == nil {
			continue
		}
		if h.start.IsZero() {
			f.Undated++
		} else {
			f.Dated++
		}
		all = append(all, h)
		k := p.country + " " + p.family
		families[k] = append(families[k], h)
	}
	r.settleSports(all)
	r.settleLeagues(all)
	for _, h := range all {
		h.identify()
	}
	r.datesFromTwins(all, c)
	for _, hs := range families {
		datesFromOrder(hs, c)
	}
	straighten(families)
	return r.meet(all, zone), perFamily
}

// withSides returns the rules with this run's known sides added.
func (r *ruleset) withSides(sides map[string]bool) *ruleset {
	c := *r
	c.sides = sides
	return &c
}

func slotFamily(slot string) string {
	return strings.TrimRight(slot, " 0123456789")
}

// settleLeagues names teams given only by city, "TORONTO @ DETROIT", from a slot
// that shows the same two at about the same time and says who they are.
func (r *ruleset) settleLeagues(all []*happening) {
	byPair := map[[2]*team][]time.Time{}
	pair := func(a, b *team) [2]*team {
		if b.key < a.key {
			a, b = b, a
		}
		return [2]*team{a, b}
	}
	for _, h := range all {
		if h.teams[0] != nil && h.teams[1] != nil {
			k := pair(h.teams[0], h.teams[1])
			byPair[k] = append(byPair[k], when(h))
		}
	}
	for _, h := range all {
		if h.sides[0] == "" || h.teams[0] != nil && h.teams[1] != nil {
			continue
		}
		var hit [2]*team
		hits := 0
		for _, a := range r.teamNames[text.Fold(h.sides[0])] {
			for _, b := range r.teamNames[text.Fold(h.sides[1])] {
				if a.league != b.league || a == b {
					continue
				}
				for _, t := range byPair[pair(a, b)] {
					if t.Sub(when(h)).Abs() <= 2*time.Hour {
						hit = [2]*team{a, b}
						hits++
						break
					}
				}
			}
		}
		if hits == 1 {
			h.teams = hit
			h.league, h.sport = "", ""
			r.leagueFromTeams(h)
			h.league = hit[0].league
		}
	}
}

// when is a start for comparing slots: an undated one is placed on day one of the
// calendar, where only other undated ones are near it.
func when(h *happening) time.Time {
	if h.undated == nil {
		return h.start
	}
	return time.Time{}.Add(time.Duration(h.undated.hour)*time.Hour + time.Duration(h.undated.min)*time.Minute)
}

// settleSports gives a match without a sport the one its sides are known for: from
// the same match on another slot, from the sides' other games when they all agree,
// from the rest of its slot family.
func (r *ruleset) settleSports(all []*happening) {
	type votes map[string]int
	bySide, byPair, byFamily := map[string]votes{}, map[string]votes{}, map[*group]votes{}
	vote := func(m map[string]votes, k, s string) {
		if m[k] == nil {
			m[k] = votes{}
		}
		m[k][s]++
	}
	pair := func(h *happening) string {
		a, b := text.Fold(h.sides[0]), text.Fold(h.sides[1])
		if b < a {
			a, b = b, a
		}
		return a + "|" + b
	}
	for _, h := range all {
		if h.sides[0] == "" || h.sport == "" {
			continue
		}
		vote(byPair, pair(h), h.sport)
		vote(bySide, text.Fold(h.sides[0]), h.sport)
		vote(bySide, text.Fold(h.sides[1]), h.sport)
		g := h.row.group
		if byFamily[g] == nil {
			byFamily[g] = votes{}
		}
		byFamily[g][h.sport]++
	}
	only := func(v votes) string {
		if len(v) == 1 {
			return most(v)
		}
		return ""
	}
	for _, h := range all {
		if h.sides[0] == "" || h.sport != "" {
			continue
		}
		h.sport = only(byPair[pair(h)])
		if h.sport == "" {
			a, b := only(bySide[text.Fold(h.sides[0])]), only(bySide[text.Fold(h.sides[1])])
			if a == b || b == "" {
				h.sport = a
			} else if a == "" {
				h.sport = b
			}
		}
		if h.sport == "" {
			v, total := byFamily[h.row.group], 0
			for _, n := range v {
				total += n
			}
			if top := most(v); total >= 8 && v[top]*5 >= total*4 {
				h.sport = top
			}
		}
		if h.sport != "" {
			r.nameTeams(h)
		}
	}
}

// datesFromTwins gives a time without a day the day of the same event elsewhere.
func (r *ruleset) datesFromTwins(all []*happening, c clock) {
	dated := map[string][]time.Time{}
	for _, h := range all {
		if !h.start.IsZero() {
			dated[h.id] = append(dated[h.id], h.start)
		}
	}
	for _, h := range all {
		if h.undated == nil {
			continue
		}
		for _, t := range dated[h.id] {
			on := c.onDay(*h.undated, t)
			if on.Sub(t).Abs() <= 90*time.Minute {
				h.start, h.undated = on, nil
				break
			}
		}
	}
}

// datesFromOrder dates the rest where the list leaves only one day. Families are
// listed in time order, so an undated slot stands between its dated neighbors; a
// clock that runs backwards means another day began. Where several days remain
// the event stays undated: a wrong day is worse than none.
func datesFromOrder(hs []*happening, c clock) {
	anyDated := false
	for _, h := range hs {
		anyDated = anyDated || !h.start.IsZero()
	}
	runs := 1
	var last time.Duration = -1
	for _, h := range hs {
		if h.undated == nil {
			continue
		}
		t := time.Duration(h.undated.hour)*time.Hour + time.Duration(h.undated.min)*time.Minute
		if t < last {
			runs++
		}
		last = t
	}
	if !anyDated {
		if runs == 1 { // one evening's list with no dates means today
			for _, h := range hs {
				if h.undated != nil {
					h.start, h.undated = c.onDay(*h.undated, c.now), nil
				}
			}
		}
		return
	}
	// earliest[i] is the first day slot i can be on, going down the list.
	earliest := make([]time.Time, len(hs))
	at := c.now.Add(-24 * time.Hour)
	for i, h := range hs {
		if h.undated == nil {
			if h.start.After(at) {
				at = h.start
			}
			continue
		}
		t := c.onDay(*h.undated, at)
		if t.Before(at.Add(-30 * time.Minute)) {
			t = c.onDay(*h.undated, at.Add(24*time.Hour))
		}
		earliest[i], at = t, t
	}
	var limit time.Time
	for i := len(hs) - 1; i >= 0; i-- {
		h := hs[i]
		if h.undated == nil {
			if !h.start.IsZero() && (limit.IsZero() || h.start.Before(limit)) {
				limit = h.start
			}
			continue
		}
		if limit.IsZero() {
			continue
		}
		t := c.onDay(*h.undated, limit)
		if t.After(limit.Add(30 * time.Minute)) {
			t = c.onDay(*h.undated, limit.Add(-24*time.Hour))
		}
		if t.Equal(earliest[i]) {
			h.start, h.undated = t, nil
		}
		limit = t
	}
}

// straighten finds slot families whose clock is off by whole hours: when most of
// the games they share with other families differ by the same amount, the whole
// family is moved.
func straighten(families map[string][]*happening) {
	type seen struct {
		family string
		t      time.Time
	}
	byID := map[string][]seen{}
	names := make([]string, 0, len(families))
	for name := range families {
		names = append(names, name)
	}
	// A league's own list is the best clock there is: the others are held to it.
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(btoi(families[a][0].row.rule.league != ""), btoi(families[b][0].row.rule.league != "")), strings.Compare(a, b))
	})
	for _, name := range names {
		for _, h := range families[name] {
			if h.sides[0] != "" && !h.start.IsZero() {
				byID[h.id] = append(byID[h.id], seen{name, h.start})
			}
		}
	}
	for _, name := range names {
		votes := map[time.Duration]int{}
		total := 0
		for _, h := range families[name] {
			if h.sides[0] == "" || h.start.IsZero() {
				continue
			}
			var near *seen
			for i, o := range byID[h.id] {
				if o.family != name && o.t.Sub(h.start).Abs() <= 14*time.Hour && (near == nil || o.t.Sub(h.start).Abs() < near.t.Sub(h.start).Abs()) {
					near = &byID[h.id][i]
				}
			}
			if near != nil {
				total++
				votes[near.t.Sub(h.start).Round(time.Hour)]++
			}
		}
		for off, n := range votes {
			if off != 0 && off.Abs() <= 12*time.Hour && n >= 5 && n*3 >= total*2 {
				for _, h := range families[name] {
					if h.start.IsZero() {
						continue
					}
					h.start = h.start.Add(off)
				}
				for _, at := range byID {
					for i := range at {
						if at[i].family == name {
							at[i].t = at[i].t.Add(off)
						}
					}
				}
				break // the clock is off by one amount
			}
		}
	}
}

// meeting is one event with every slot that carries it.
type meeting struct {
	model.Event
	feeds []*happening
}

// sameShow joins broadcasts of one league at one hour whose titles say the same in
// more or fewer words: "Dynamite - Holiday Bash 2026" and "AEW Dynamite: Holiday
// Bash". The fuller title names it.
func sameShow(all []*meeting) []*meeting {
	words := func(h *happening) []string {
		return slices.DeleteFunc(strings.Fields(text.Fold(h.title)), func(w string) bool {
			return text.Article(w) || w == h.league || len(w) == 4 && fourDigits(w) != 0
		})
	}
	var out []*meeting
	for _, m := range all {
		h := m.feeds[0]
		if h.sides[0] != "" || h.league == "" || h.start.IsZero() {
			out = append(out, m)
			continue
		}
		a := words(h)
		i := slices.IndexFunc(out, func(o *meeting) bool {
			x := o.feeds[0]
			if x.sides[0] != "" || x.league != h.league || x.qualifier != h.qualifier || x.start.Sub(h.start).Abs() > 30*time.Minute {
				return false
			}
			b := words(x)
			short, long := a, b
			if len(short) > len(long) {
				short, long = long, short
			}
			return len(short) > 1 && !slices.ContainsFunc(short, func(w string) bool { return !slices.Contains(long, w) })
		})
		switch {
		case i < 0:
			out = append(out, m)
		case len(words(out[i].feeds[0])) < len(a):
			out[i].feeds = append(slices.Clone(m.feeds), out[i].feeds...)
		default:
			out[i].feeds = append(slices.Clone(out[i].feeds), m.feeds...)
		}
	}
	return out
}

// meet groups the readings into events.
func (r *ruleset) meet(all []*happening, zone *time.Location) []*meeting {
	byID := map[string][]*happening{}
	var ids []string
	for _, h := range all {
		if byID[h.id] == nil {
			ids = append(ids, h.id)
		}
		byID[h.id] = append(byID[h.id], h)
	}
	var out []*meeting
	for _, id := range ids {
		hs := byID[id]
		slices.SortStableFunc(hs, func(a, b *happening) int { return a.start.Compare(b.start) })
		// The same two sides again hours later is another game; the same title is
		// another showing sooner.
		gap := 90 * time.Minute
		if hs[0].sides[0] != "" {
			gap = 150 * time.Minute
		}
		from := 0
		for i := 1; i <= len(hs); i++ {
			if i < len(hs) && (hs[i-1].start.IsZero() == hs[i].start.IsZero()) && hs[i].start.Sub(hs[i-1].start) <= gap {
				continue
			}
			out = append(out, &meeting{feeds: hs[from:i]})
			from = i
		}
	}
	out = sameShow(r.sameSideSameTime(out))
	for _, m := range out {
		r.describe(m)
	}
	return out
}

// sameSideSameTime merges meetings that share one side and the start, when the
// other side is the same name written shorter: "BETHUNE @ FLORIDA STATE".
// A team plays one game at a time.
func (r *ruleset) sameSideSameTime(in []*meeting) []*meeting {
	type slot struct {
		side string
		at   int64
	}
	seen := map[slot]*meeting{}
	out := in[:0]
	for _, m := range in {
		h := m.feeds[0]
		if h.sides[0] == "" || h.start.IsZero() {
			out = append(out, m)
			continue
		}
		merged := false
		for i := range h.sides {
			if old := seen[slot{h.sideID(i), h.start.Unix() / 1800}]; old != nil && old.feeds[0].qualifier == h.qualifier {
				o := old.feeds[0]
				a, b := h.sides[1-i], o.sides[0]
				if o.sideID(0) == h.sideID(i) {
					b = o.sides[1]
				}
				if shorter(text.Fold(a), text.Fold(b)) {
					old.feeds = append(old.feeds, m.feeds...)
					merged = true
					break
				}
			}
		}
		if merged {
			continue
		}
		for i := range h.sides {
			seen[slot{h.sideID(i), h.start.Unix() / 1800}] = m
		}
		out = append(out, m)
	}
	return out
}

// shorter reports whether one folded name opens or closes the other.
func shorter(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) >= 3 && (strings.HasPrefix(b, a) || strings.HasSuffix(b, " "+a))
}

// describe settles title, sides, league and time from all the feeds.
func (r *ruleset) describe(m *meeting) {
	best := m.feeds[0]
	leagues, sports := map[string]int{}, map[string]int{}
	home := map[string]int{} // side identity to votes for playing at home
	weight := map[time.Time]int{}
	for _, h := range m.feeds {
		w := 1
		if h.row.rule.league != "" {
			w = 3 // "NHL GAME 03" is the league's own list
		}
		if h.league != "" {
			leagues[h.league] += w
		}
		if h.sport != "" {
			sports[h.sport] += w
		}
		if !h.start.IsZero() {
			weight[h.start.Round(5*time.Minute)] += w
		}
		if h.sides[0] != "" && !h.versus {
			home[h.sideID(1)]++
		}
		if h.teams[0] != nil && best.teams[0] == nil || len(h.sides[0])+len(h.sides[1]) > len(best.sides[0])+len(best.sides[1]) && best.teams[0] == nil {
			best = h
		}
	}
	e := &m.Event
	code := most(leagues)
	e.League = r.leagues[code].name
	e.Sport = most(sports)
	if s := r.leagues[code].sport; s != "" {
		e.Sport = s
	}
	var notes []string
	for _, h := range m.feeds {
		for _, c := range h.comp {
			if !slices.Contains(notes, c) && len(notes) < 2 && !strings.EqualFold(c, e.League) {
				notes = append(notes, c)
			}
		}
	}
	e.Note = strings.Join(notes, ", ")
	for t, w := range weight {
		if e.Start.IsZero() || w > weight[e.Start] || w == weight[e.Start] && t.Before(e.Start) {
			e.Start = t
		}
	}
	sp := r.sports[e.Sport]
	length := sp.length
	if best.sides[0] != "" {
		away, homeSide := 0, 1
		if best.versus {
			away, homeSide = 1, 0
		}
		if a, b := home[best.sideID(away)], home[best.sideID(homeSide)]; a > b {
			away, homeSide = homeSide, away
		}
		e.Away, e.Home = r.side(best, away, sp), r.side(best, homeSide, sp)
		an, hn := r.shortSide(best, away), r.shortSide(best, homeSide)
		switch {
		case sp.versus || e.Sport == "" && best.versus && len(home) == 0:
			// Listed order: "Inter vs Lazio".
			e.Title = r.shortSide(best, 0) + " vs " + r.shortSide(best, 1)
			e.Home, e.Away = r.side(best, 0, sp), r.side(best, 1, sp)
		default:
			e.Title = an + " at " + hn
		}
	} else {
		e.Title = best.title
		if sp.teams || length == 0 {
			length = 2 * time.Hour // a studio show, not a game
		}
	}
	if best.qualifier != "" {
		e.Title += ": " + best.qualifier
		length = 90 * time.Minute
	}
	if length == 0 {
		length = 3 * time.Hour
	}
	if !e.Start.IsZero() {
		e.Stop = e.Start.Add(length)
	} else if u := best.undated; u != nil {
		// The day is unknown; the time is still worth telling.
		e.Note = join(e.Note, writtenTime(*u))
	}
	e.Hue = model.HueSport
	if g := best.row.group.hue; e.Sport == "" && g != "" {
		e.Hue = g
	}
}

func writtenTime(m moment) string {
	h, half := m.hour%12, "AM"
	if m.hour >= 12 {
		half = "PM"
	}
	return strings.TrimSpace(strconv.Itoa(cmp.Or(h, 12)) + ":" + strconv.Itoa(m.min/10) + strconv.Itoa(m.min%10) + " " + half + " " + m.zone)
}

func most(votes map[string]int) string {
	best := ""
	for k, n := range votes {
		if n > votes[best] || n == votes[best] && (best == "" || k < best) {
			best = k
		}
	}
	return best
}

func (r *ruleset) side(h *happening, i int, sp sport) *model.Side {
	if t := h.teams[i]; t != nil {
		return &model.Side{Name: t.name, Key: t.key}
	}
	s := &model.Side{Name: r.sideName(h, i)}
	if f := text.Fold(s.Name); (sp.name == "" || sp.teams) && !r.empty[f] {
		s.Key = "t:" + text.Slug(f)
	}
	return s
}

func (r *ruleset) shortSide(h *happening, i int) string {
	if t := h.teams[i]; t != nil && t.sport != "soccer" {
		return t.short
	}
	if t := h.teams[i]; t != nil {
		return t.name
	}
	return r.sideName(h, i)
}

// sideName keeps two abbreviations in capitals: "TOR vs BOS".
func (r *ruleset) sideName(h *happening, i int) string {
	if len(h.sides[0]) <= 3 && len(h.sides[1]) <= 3 {
		return strings.ToUpper(h.sides[i])
	}
	return h.sides[i]
}
