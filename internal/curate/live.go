package curate

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// group is one provider category, read once.
type group struct {
	name    string // as listed
	topic   string // folded, without region and country words
	country string
	hue     model.Hue
	loop    bool
	adult   bool
	events  bool // its rows are nameless slots: "FR - NO MATCH"
}

// marks are the technical labels a name carries besides the channel's name.
type marks struct {
	label   string // "UHD+", "FHD"
	order   int    // best first
	hevc    bool
	fps     float64
	backup  bool
	second  int // the provider's "²"
	catchup bool
}

// parsedLive is one live row after reading its name.
type parsedLive struct {
	raw     *model.RawLive
	src     model.SourceID
	group   *group
	country string
	tongue  string // the language its code stands for
	body    string // the name without code and marks, misspellings mended
	marks   marks
	typ     model.ChannelType
	id      string // identity inside the country; two rows with one id are one channel
	name    string
	known   *known
	hue     model.Hue // borrowed from the same channel in another country
	cousin  int       // and its popularity here
	region  string    // "East", "West", "+1"
	network *network
	number  string // a station's channel number, "10" or "40/29"
	call    string
	city    string
	market  string
	slot    string // "ESPN+ 136"
	family  string // glued slot family
	rule    slotRule
	event   string // what the slot's name says is on
	empty   bool
	team    *team
	alone   bool // an adult said it belongs to nothing the rules know
}

var (
	dividerRE = regexp.MustCompile(`^\s*([#=*•▬━★●✦-])[#=*•▬━★●✦-]{2,}\s*(.*?)\s*[#=*•▬━★●✦-]*\s*$`)
	codeRE    = regexp.MustCompile(`^\s*[|\[(]?\s*([A-Za-z0-9][A-Za-z0-9 -]{0,9}?)\s*(?:[\])|]\s*[-:|]?|\s-\s|-\s|:\s|\s-|▎|•)\s*(\S.*)$`)
	slotRE    = regexp.MustCompile(`^(.{0,48}?(?:[^\d\s:/.]\s*|[^\s:/.]\s+))#?(\d{1,4})\s*(?:(?:UHD|FHD|HD|SD|4K)\s*)?:(?:\s+(.*)|([^\d\s].*))?$`)
	bareRE    = regexp.MustCompile(`^(.{2,48}?)\s*:\s*$`)
	countedRE = regexp.MustCompile(`^(.{1,48}?[^\d\s])\s*#?(\d{1,4})$`)
	labeledRE = regexp.MustCompile(`^(.{2,40}?)\s*(?:\s-\s|:\s)\s*(.+)$`)
	callRE    = regexp.MustCompile(`[(\[]\s*((?:[KW][A-Z]{2,3}|C[A-Z]{3})(?:[- ]?(?:TV|DT|LD|CD|LP|D)\d?)?(?:/[KW][A-Z]{2,3})?|SCETV|AZPM|GBH|CET)\s*(?:TV\s*)?[)\]]`)
	leadRE    = regexp.MustCompile(`^([KW][A-Z]{2,3})(\d{0,2})(?:\s+(\d{1,2}))?\s+(.+)$`)
	numberRE  = regexp.MustCompile(`^(\d{1,2}\+?(?:/\d{1,2})*)(?:\s+|$)`)
	labelRE   = regexp.MustCompile(`^\s*(\d{1,2} \p{L}+) - (\S.*)$`)
	leadTagRE = regexp.MustCompile(`^\((?:ITVX|PLUTO|PLEX|ROKU|STIRR|XUMO|TUBI)\)\s*`)
)

// readGroups reads every category name once.
func (r *ruleset) readGroups(cats []model.RawCategory) map[string]*group {
	out := make(map[string]*group, len(cats))
	for _, c := range cats {
		g := &group{name: c.Name}
		var topic []string
		for part := range strings.FieldsFuncSeq(c.Name, func(c rune) bool { return c == '|' || c == '-' || c == ':' || c == '▎' }) {
			f := text.Fold(part)
			switch f {
			case "":
				continue
			case "am", "eu", "vip", "live", "tv":
				continue
			case "ireland":
				g.country = "IE"
				continue
			case "canada":
				g.country = "CA"
				continue
			case "united kingdom":
				g.country = "UK"
				continue
			}
			if p, ok := r.prefixes[strings.ToUpper(f)]; ok && p.country != "" && g.country == "" {
				g.country = p.country
				continue
			}
			// "USA NEWS": the country without a bar.
			if code, rest, ok := strings.Cut(f, " "); ok && g.country == "" && len(topic) == 0 {
				if p := r.prefixes[strings.ToUpper(code)]; p.country != "" && len(code) <= 3 {
					g.country, f = p.country, rest
				}
			}
			topic = append(topic, f)
		}
		g.topic = strings.Join(topic, " ")
		for _, w := range r.groups {
			if hasPhrase(g.topic, w.words) {
				if g.hue == "" {
					g.hue = w.hue
				}
				g.loop = g.loop || w.loop
			}
		}
		g.adult = adultWords(g.topic)
		out[c.ID] = g
	}
	return out
}

// adultWords reports whether folded words mark adult content. Adult Swim is a
// cartoon block.
func adultWords(f string) bool {
	if hasPhrase(f, "xxx") || hasPhrase(f, "porn") || hasPhrase(f, "18 plus") || hasPhrase(f, "for adults") || hasPhrase(f, "erotic") || hasPhrase(f, "erotica") {
		return true
	}
	return (hasPhrase(f, "adult") || hasPhrase(f, "adults")) && !hasPhrase(f, "adult swim")
}

// cutCode takes the short code off the front of a name: "US - CNN" and "US: CNN"
// are CNN from the US. A name that merely starts with short words is left whole.
func (r *ruleset) cutCode(name string) (code string, p prefix, rest string) {
	m := codeRE.FindStringSubmatch(name)
	if m == nil {
		return "", prefix{}, name
	}
	code = strings.ToUpper(strings.TrimSpace(m[1]))
	p, ok := r.prefixes[code]
	if !ok {
		return "", prefix{}, name
	}
	return code, p, m[2]
}

// listLabel takes off the label of a numbered list that a name repeats from its
// group: "2 STAR - AURORA" in the group "VIP | 2 STAR RELAX" is Aurora. A name
// without one is returned as it is.
func listLabel(name, group string) (code, rest string) {
	m := labelRE.FindStringSubmatch(name)
	if m == nil || !strings.Contains(strings.ToUpper(group), strings.ToUpper(m[1])) {
		return "", name
	}
	return strings.ToUpper(m[1]), m[2]
}

// quality reads one word as a technical mark. order is 0 for the best picture a
// label can promise.
func quality(w string) (label string, order int, ok bool) {
	switch strings.ToUpper(w) {
	case "UHD+", "4K+", "8K":
		return "UHD+", 0, true
	case "UHD", "4K", "2160P":
		return "UHD", 1, true
	case "FHD", "1080P", "1080I", "1080":
		return "FHD", 2, true
	case "HD", "720P":
		return "HD", 3, true
	case "SD", "LQ", "480P", "576P", "360P":
		return "SD", 6, true
	}
	return "", 0, false
}

var plainMarks = strings.NewReplacer("ᴿᴬᵂ", " RAW ", "ᵁᴴᴰ", " UHD ", "ᶠᴴᴰ", " FHD ", "ᴴᴰ", " HD ", "ˢᴰ", " SD ", "⁴ᴷ", " 4K ", "⁸ᴷ", " 8K ",
	"ᴴᴱⱽᶜ", " HEVC ", "⁶⁰ᶠᵖˢ", " 60FPS ", "⁵⁰ᶠᵖˢ", " 50FPS ", "²", " ² ", "³", " ³ ", "◉", " ◉ ", "\u00a0", " ", "\u200b", "", "\u200e", "", "\ufeff", "")

// cutMarks takes the quality, codec, backup and catch-up marks off a name.
func cutMarks(name string) (string, marks) {
	m := marks{order: 4}
	words := strings.Fields(plainMarks.Replace(name))
	take := func(w string) bool {
		bare := strings.Trim(w, "[]()")
		switch u := strings.ToUpper(bare); u {
		case "◉":
			m.catchup = true
		case "²":
			m.second = 2
		case "³":
			m.second = 3
		case "HEVC", "H265", "H.265", "X265":
			m.hevc = true
		case "BK", "BACKUP":
			m.backup = true
		case "RAW", "|", "-":
		case "60FPS", "50FPS", "60FP", "50FP":
			m.fps, _ = strconv.ParseFloat(u[:2], 64)
		default:
			label, order, ok := quality(bare)
			if !ok {
				return false
			}
			if m.label == "" {
				m.label, m.order = label, order
			}
		}
		return true
	}
	end := len(words)
	for end > 0 && take(words[end-1]) {
		end--
	}
	if end == 0 { // the name is nothing but marks: "UK - 4K"
		return strings.TrimSpace(name), marks{order: 4}
	}
	words = words[:end]
	// A mark in the middle ("UNIVISION 14 HD [MIAMI]", "STAR 1 HD HINDI FHD").
	for i := len(words) - 1; i > 0; i-- {
		switch strings.ToUpper(strings.Trim(words[i], "[]")) {
		case "HD", "FHD", "SD", "HEVC", "◉", "²", "|":
			take(words[i])
			words = slices.Delete(words, i, i+1)
		}
	}
	if m.hevc && m.label == "" {
		m.order = 5
	}
	return strings.Join(words, " "), m
}

// variantLabel names a source among its channel's variants.
func (m marks) variantLabel(region string) string {
	parts := make([]string, 0, 4)
	if region != "" {
		parts = append(parts, region)
	}
	switch {
	case m.label != "":
		parts = append(parts, m.label)
	case m.hevc:
		parts = append(parts, "HEVC")
	}
	if m.fps != 0 {
		parts = append(parts, strconv.Itoa(int(m.fps))+" fps")
	}
	if m.backup {
		parts = append(parts, "Backup")
	}
	if len(parts) == 0 {
		return "Standard"
	}
	return strings.Join(parts, " ")
}

func (m marks) claimed(country string) model.Quality {
	q := model.Quality{FPS: m.fps}
	switch m.label {
	case "UHD+", "UHD":
		q.Width, q.Height = 3840, 2160
	case "FHD":
		q.Width, q.Height = 1920, 1080
	case "HD":
		q.Width, q.Height = 1280, 720
	case "SD":
		q.Width, q.Height = 720, 576
		if country == "US" || country == "CA" {
			q.Height = 480
		}
	}
	if m.hevc {
		q.Video = "hevc"
	}
	return q
}

// readLive reads every live row in list order.
func (r *ruleset) readLive(rows []model.RawLive, groups map[string]*group) (live []parsedLive, dividers []parsedLive) {
	all := make([]parsedLive, len(rows))
	none := &group{}
	parallel(len(rows), func(from, to int) {
		for i := from; i < to; i++ {
			r.readRow(&all[i], &rows[i], groups, none)
		}
	})
	live = make([]parsedLive, 0, len(rows))
	counts := map[*group][2]int{} // rows, nameless empty slots
	for i := range all {
		p := &all[i]
		if p.typ == model.Divider {
			dividers = append(dividers, *p)
			continue
		}
		n := counts[p.group]
		n[0]++
		if p.empty {
			n[1]++
		}
		counts[p.group] = n
		live = append(live, *p)
	}
	for g, n := range counts {
		g.events = n[1] >= 3 && n[1]*3 >= n[0]
	}
	return live, dividers
}

// readRow does what needs no other row: divider or not, code, bare name.
func (r *ruleset) readRow(p *parsedLive, raw *model.RawLive, groups map[string]*group, none *group) {
	*p = parsedLive{raw: raw, src: model.SourceID("live:" + strconv.Itoa(raw.ID)), group: none}
	if len(raw.CategoryIDs) > 0 {
		if g := groups[raw.CategoryIDs[0]]; g != nil {
			p.group = g
		}
	}
	if lead := strings.TrimLeft(raw.Name, " \t"); lead != "" && !wordAt(lead) {
		if m := dividerRE.FindStringSubmatch(raw.Name); m != nil {
			p.typ = model.Divider
			_, pre, rest := r.cutCode(m[2])
			p.country = cmp.Or(pre.country, p.group.country)
			p.name = r.proper(r.mend(rest))
			return
		}
	}
	code, pre, rest := r.cutCode(raw.Name)
	if code == "" {
		code, rest = listLabel(raw.Name, p.group.name)
	}
	p.country = cmp.Or(pre.country, p.group.country)
	p.family = strings.ToLower(code)
	p.tongue = dash(pre.title)
	p.body = rest
	p.empty = r.isEmpty(rest)
}

func (r *ruleset) isEmpty(s string) bool {
	f := text.Fold(s)
	return f == "" || r.empty[f]
}

// classify decides what each row is. Order matters: a slot looks like anything.
func (r *ruleset) classify(live []parsedLive) {
	nameless := make([]string, len(live)) // rows of slots without names, by their code
	parallel(len(live), func(from, to int) {
		for i := from; i < to; i++ {
			nameless[i] = r.classifyRow(&live[i])
		}
	})
	// "FR - NO MATCH": nothing but the place in the list tells these apart.
	ordinals := map[string]int{}
	for i := range live {
		if nameless[i] == "" {
			continue
		}
		p, code := &live[i], strings.TrimPrefix(nameless[i], "+")
		k := p.group.topic + " " + code
		ordinals[k]++
		p.typ = model.SlotChan
		p.slot = r.proper(strings.ToUpper(p.group.topic))
		if code != "vip" && code != "" {
			p.slot += " " + strings.ToUpper(code)
		}
		p.slot += " " + strconv.Itoa(ordinals[k])
		p.family = text.Glue(p.group.topic)
		p.rule = r.slotRule(p.group.topic, p.group.topic)
		p.rule.kind = "slot"
		p.event = p.body
		p.empty = r.isEmpty(p.body)
		p.name, p.id = p.slot, text.Glue(text.Fold(p.slot))
	}
	r.foldRegions(live)
	for i := range live {
		if p := &live[i]; p.typ == model.Linear && p.id == "" {
			r.asLinear(p)
		}
	}
}

// plainName drops what only the provider's list needs: a leading "(ITVX)", the
// square brackets around a city, the gap before a colon.
func plainName(s string) string {
	if m := leadTagRE.FindString(s); m != "" {
		s = s[len(m):]
	}
	s = strings.NewReplacer(" : ", ": ", " :", ":").Replace(s)
	return s
}

// classifyRow settles a row by its own name and group. A nameless slot needs its
// neighbors: its code comes back, marked with "+".
func (r *ruleset) classifyRow(p *parsedLive) (nameless string) {
	code := p.family
	p.family, p.empty = "", false
	if r.asSlot(p, code) || r.asTeam(p, code) {
		return ""
	}
	body, m := cutMarks(p.body)
	p.body, p.marks = r.mend(plainName(body)), m
	if p.group.events && r.lookup(p.country, p.body) == nil {
		return "+" + code
	}
	if r.asCounted(p, code) {
		return ""
	}
	if p.group.loop {
		r.asLoop(p)
		return ""
	}
	if !r.asLocal(p) {
		p.typ = model.Linear
	}
	return ""
}

// asSlot reads "ESPN+ 136 : DEVILS @ RANGERS DEC 22 – 7:00 PM ET".
func (r *ruleset) asSlot(p *parsedLive, code string) bool {
	label, number, rest := "", "", ""
	if m := slotRE.FindStringSubmatch(p.body); m != nil {
		label, number, rest = m[1], m[2], strings.TrimSpace(m[3]+m[4])
	} else if m := bareRE.FindStringSubmatch(p.body); m != nil {
		label = m[1] // "AMAZON UK EVENT :", the one that lost its number
	} else {
		return false
	}
	family := text.Fold(label)
	rule := r.slotRule(family, code)
	if rule.kind == "" && p.group.hue != model.HueSport && !r.isEmpty(rest) {
		if _, ms := moments(rest); len(ms) == 0 {
			return false // "CRIME 360: THE HUNT" is a name with a number in it
		}
	}
	p.typ = model.SlotChan
	p.rule = rule
	p.rule.kind = "slot"
	p.family = text.Glue(family)
	p.slot = r.slotName(label)
	if n, err := strconv.Atoi(number); err == nil {
		p.slot += " " + strconv.Itoa(n)
	}
	p.name = p.slot
	p.id = text.Glue(text.Fold(p.slot))
	p.event = rest
	p.empty = r.isEmpty(rest)
	_, p.marks = cutMarks(strings.TrimRight(strings.TrimSuffix(p.body, rest), " :"))
	return true
}

func (r *ruleset) slotName(s string) string {
	s, _ = cutMarks(strings.Join(strings.Fields(s), " "))
	return r.proper(s)
}

// slotRule finds what is known about a slot family, by its whole name or its
// longest known beginning.
func (r *ruleset) slotRule(family, code string) slotRule {
	words := strings.Fields(family)
	for n := len(words); n > 0; n-- {
		if s, ok := r.slots[strings.Join(words[:n], "")]; ok {
			return s
		}
	}
	for _, l := range r.leagueWords {
		if hasPhrase(family, l.words) {
			lg := r.leagues[l.value]
			return slotRule{league: lg.code, sport: lg.sport}
		}
	}
	if s, ok := r.slots[code]; ok {
		return s
	}
	return slotRule{}
}

// asTeam reads a team's own feed: "NHL TEAMS - BOSTON BRUINS", "EPL - ARSENAL".
func (r *ruleset) asTeam(p *parsedLive, code string) bool {
	var rule slotRule
	name := ""
	if m := labeledRE.FindStringSubmatch(p.body); m != nil {
		rule = r.slots[text.Glue(text.Fold(m[1]))]
		name = m[2]
	}
	if rule.kind != "team" {
		if code != "epl" && !strings.HasPrefix(code, "efl-") {
			return false
		}
		rule, name = slotRule{sport: "soccer"}, p.body
	}
	body, m := cutMarks(name)
	body = r.mend(body)
	if body == "" || body[0] >= '0' && body[0] <= '9' && r.findTeam(body, rule.league, rule.sport) == nil {
		return false
	}
	p.typ, p.rule, p.marks = model.TeamChan, rule, m
	p.team = r.findTeam(body, rule.league, rule.sport)
	p.name = r.proper(body)
	if p.team != nil {
		p.name = p.team.name
	}
	p.id = text.Glue(rule.league + text.Fold(p.name) + "team")
	p.family = "team"
	return true
}

// asCounted reads numbered streams whose name says nothing about what is on:
// "SLING PPV 3", "NBA REPLAY 2", "HBO MAX ON-DEMAND 7", and single feeds.
func (r *ruleset) asCounted(p *parsedLive, code string) bool {
	// The number may stand last, "SLING PPV 3", or inside, "SLING PPV 3 SPANISH".
	words := strings.Fields(p.body)
	n, at, numbers := 0, -1, 0
	for i, w := range words {
		if v, err := strconv.Atoi(strings.TrimPrefix(w, "#")); err == nil && i > 0 && len(w) <= 4 {
			n, at = v, i
			numbers++
		}
	}
	if numbers != 1 {
		n, at = 0, -1
	}
	label := p.body
	if at > 0 {
		label = strings.Join(slices.Delete(slices.Clone(words), at, at+1), " ")
	} else if m := countedRE.FindStringSubmatch(p.body); m != nil {
		label = m[1]
		n, _ = strconv.Atoi(m[2])
	}
	family := text.Fold(label)
	rule := r.slots[text.Glue(family)]
	if rule.kind == "" {
		// The rest of the family: "SLING PPV SPANISH", "NBA REPLAY INFO", "DRIVER - ALBON".
		fw := strings.Fields(family)
		for k := len(fw) - 1; k > 0 && rule.kind == ""; k-- {
			s := r.slots[strings.Join(fw[:k], "")]
			if s.kind == "feed" && fw[0] != "f1" || s.kind != "" && s.kind != "team" && k > 1 || s.kind == "video" && strings.HasSuffix(family, " info") {
				rule = s
			}
		}
		if code == "f1" && rule.kind == "" && r.lookup("UK", p.body) == nil {
			rule = r.slots["f1"]
		}
	}
	if rule.kind == "" || rule.kind == "team" || rule.kind == "slot" && n == 0 {
		return false
	}
	if k := r.lookup(p.country, p.body); k != nil {
		return false // HBO 2 is a channel, not the second of a set
	}
	p.rule = rule
	p.family = text.Glue(family)
	if at > 0 {
		words[at] = strconv.Itoa(n)
		p.name = r.proper(strings.Join(words, " "))
	} else {
		p.name = r.proper(label)
		if n > 0 {
			p.name += " " + strconv.Itoa(n)
		}
	}
	p.id = text.Glue(text.Fold(p.name))
	switch rule.kind {
	case "slot", "feed":
		p.typ = model.SlotChan
		p.slot = p.name
		p.empty = true
	default:
		p.typ = model.Loop
	}
	return true
}

// asLoop names a one-show or themed channel: "LOOP TV 24/7 | AL PACINO".
func (r *ruleset) asLoop(p *parsedLive) {
	if _, after, ok := strings.Cut(p.body, "24/7 "); ok && strings.TrimSpace(after) != "" {
		p.body = strings.TrimSpace(after)
	}
	p.typ = model.Loop
	if k := r.lookup(p.country, p.body); k != nil && p.group.hue != "" {
		p.typ, p.known, p.name, p.id = model.Linear, k, k.name, k.glue
		return
	}
	p.name = r.proper(strings.NewReplacer("[", "", "]", "").Replace(p.body))
	p.id = identity(text.Fold(p.name))
}

// lookup finds a channel in the registry of a country.
func (r *ruleset) lookup(country, name string) *known {
	return r.channels[country][identity(text.Fold(name))]
}

// asLocal reads a local station: network, number, city and call sign in any of
// the orders providers use.
func (r *ruleset) asLocal(p *parsedLive) bool {
	country := p.country
	if country == "LAT" && p.group.country == "US" {
		country = "US" // Telemundo and Univision stations are American
	}
	if country != "US" && country != "CA" && country != "UK" || r.lookup(country, p.body) != nil {
		return false
	}
	body := p.body
	call := ""
	if m := callRE.FindStringSubmatchIndex(body); m != nil {
		call = body[m[2]:m[3]]
		call, _, _ = strings.Cut(call, "/")
		call = strings.TrimSpace(call)
		if i := strings.IndexAny(call, "- "); i > 0 {
			call = call[:i]
		}
		body = strings.TrimSpace(body[:m[0]] + " " + body[m[1]:])
	}
	plain := strings.NewReplacer("[", " ", "]", " ", "(", " ", ")", " ", "|", " ").Replace(body)
	plain = strings.Join(strings.Fields(plain), " ")
	folded := text.Fold(plain)

	var net *network
	rest := folded
	for i := range r.networks {
		n := &r.networks[i]
		if n.country != country {
			continue
		}
		for _, w := range n.words {
			if tail, ok := strings.CutPrefix(folded, w); ok && (tail == "" || tail[0] == ' ' || tail[0] >= '0' && tail[0] <= '9') &&
				(net == nil || len(tail) < len(rest)) {
				net, rest = n, strings.TrimSpace(tail)
			}
		}
	}
	number := ""
	if net != nil && !net.news {
		// The number is read from the unfolded name, where "40/29" is still one word.
		if i := strings.IndexFunc(plain, func(c rune) bool { return c >= '0' && c <= '9' }); i > 0 && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			if m := numberRE.FindStringSubmatch(plain[i:]); m != nil {
				number = station(m[1])
				rest = text.Fold(plain[i+len(m[0]):])
			}
		}
	}
	if net == nil && call == "" && country != "UK" {
		// "KTLA 5 LOS ANGELES", "WSVN7 MIAMI"
		if m := leadRE.FindStringSubmatch(plain); m != nil {
			if mk, _ := r.closingMarket(text.Fold(m[4]), ""); mk != "" {
				call, number, rest = m[1], station(cmp.Or(m[2], m[3])), text.Fold(m[4])
			}
		}
	}
	if country == "CA" && call != "" && call[0] != 'C' {
		country = "US" // Buffalo and Seattle stations, listed for Canadian viewers
		for i := range r.networks {
			if n := &r.networks[i]; n.country == "US" && net == nil {
				for _, w := range n.words {
					if tail, ok := strings.CutPrefix(folded, w+" "); ok {
						net, rest = n, tail
						if m := numberRE.FindStringSubmatch(tail); m != nil {
							number, rest = station(m[1]), tail[len(m[0]):]
						}
						break
					}
				}
			}
		}
	}
	if net == nil && call == "" {
		return false
	}
	if net != nil && rest == "" && number == "" && call == "" {
		return false // the network itself
	}
	marketName, city := "", ""
	switch country {
	case "US":
		place := strings.TrimSuffix(rest, " news")
		if net == nil || call != "" || net.news {
			marketName, city = r.closingMarket(place, call)
		} else {
			marketName, city = r.findMarket(place, call)
		}
	default:
		if country == "CA" {
			rest = strings.TrimSuffix(rest, " news")
		}
		marketName = r.regions[country][strings.TrimSuffix(rest, " on")]
		city = marketName
		if i := strings.LastIndexByte(city, ' '); country == "CA" && i > 0 {
			city = city[:i]
		}
	}
	if call == "" && marketName == "" && !(net != nil && (number != "" && rest == "" || net.news || country == "UK")) {
		return false // "FOX NEWS LIVE": a name that starts like a network
	}
	p.typ = model.Local
	p.country, p.call, p.number, p.market, p.city, p.network = country, call, number, marketName, city, net
	switch {
	case net == nil:
		p.name = r.stationName(p, plain, rest)
	case net.news && city != "":
		p.name = net.name + " " + city
	case net.news || strings.HasSuffix(rest, " news"):
		p.name = r.proper(plain)
	default:
		p.name = strings.Join(strings.Fields(net.name+" "+number+" "+cmp.Or(city, r.proper(strings.ToUpper(rest)))), " ")
	}
	switch {
	case call != "":
		p.id = strings.ToLower(call)
	default:
		p.id = text.Glue(text.Fold(p.name))
	}
	return true
}

func (r *ruleset) stationName(p *parsedLive, plain, rest string) string {
	name := r.proper(plain)
	// The state goes, as it does for a known network: the city is enough, and its card names both.
	if i := strings.LastIndexByte(name, ' '); i > 0 && len(p.market) > 3 && strings.EqualFold(name[i:], p.market[len(p.market)-3:]) {
		name = name[:i]
	}
	if p.call != "" {
		// Call signs are capitals wherever they stand.
		name = strings.Replace(name, title(strings.ToLower(p.call)), p.call, 1)
	}
	return name
}

// station drops the leading zeros of a station number: "05/09" is 5/9.
func station(n string) string {
	parts := strings.Split(n, "/")
	for i, p := range parts {
		if t := strings.TrimLeft(p, "0"); t != "" {
			parts[i] = t
		}
	}
	return strings.Join(parts, "/")
}

// findMarket resolves a city, with or without its state, to a market. A city in
// several states is settled by the call sign: K stations stand west of the
// Mississippi, W stations east.
func (r *ruleset) findMarket(place, call string) (name, city string) {
	place = strings.TrimSpace(place)
	if m := r.calls[call]; call != "" && m != "" {
		return m, r.cityName(place, m)
	}
	found := r.markets[place]
	if i := len(place) - 3; len(found) == 0 && i > 0 && place[i] == ' ' && r.states[place[i+1:]] != "" {
		place = place[:i] // the state does not fit the city: "KIRKSVILLE MI"
		found = r.markets[place]
	}
	if len(found) == 0 {
		// "AZ TUCSON", "NC CHAPEL HILL", "WISCONSIN GREEN BAY"
		first, rest, _ := strings.Cut(place, " ")
		if len(first) == 2 && rest != "" {
			found = r.markets[rest+" "+first]
			if len(found) > 0 {
				place = rest
			}
		}
	}
	if len(found) == 0 {
		return "", ""
	}
	best := found[0]
	score := -1
	for _, m := range found {
		s := 0
		if m.main {
			s = 1
		}
		if call != "" && m.west == (call[0] == 'K') {
			s += 2
		}
		if s > score {
			best, score = m, s
		}
	}
	return best.name, r.cityName(place, best.name)
}

// closingMarket finds the market of a name that ends with a city, whatever stands
// before it: "THE SPOT 66 TAMPA", "XTRA PHOENIX".
func (r *ruleset) closingMarket(place, call string) (name, city string) {
	for rest := place; ; {
		if name, _ = r.findMarket(rest, ""); name != "" {
			return r.findMarket(rest, call)
		}
		_, tail, ok := strings.Cut(rest, " ")
		if !ok {
			return r.findMarket(place, call) // the call sign may still know
		}
		rest = tail
	}
}

// cityName keeps the city a station names, without its state: a Saint Paul
// station stays Saint Paul inside the Minneapolis market.
func (r *ruleset) cityName(place, marketName string) string {
	i := strings.LastIndexByte(marketName, ' ')
	if i < 0 {
		return marketName
	}
	st := strings.ToLower(marketName[i+1:])
	for state, code := range r.states {
		if strings.ToLower(code) == st {
			if t := strings.TrimSuffix(place, " "+state); t != "" && t != place && len(r.markets[t]) > 0 {
				place = t
			}
		}
	}
	if t := strings.TrimSuffix(place, " "+st); st != "dc" && t != "" && len(r.markets[t]) > 0 {
		place = t
	}
	if text.Fold(marketName[:i]) == place || len(r.markets[place]) == 0 || len(place) > 24 {
		return marketName[:i]
	}
	return r.proper(strings.ToUpper(place))
}

// foldRegions makes East, West and "+1" feeds variants of one channel, when the
// name without the region is a channel in its own right or has the other coast
// beside it. Sportsnet East and West are different channels.
func (r *ruleset) foldRegions(live []parsedLive) {
	cut := func(p *parsedLive) (string, string) {
		if p.country == "US" || p.country == "CA" {
			for _, s := range [...][2]string{{" EAST", "East"}, {" WEST", "West"}, {" PACIFIC", "West"}} {
				if n := len(p.body) - len(s[0]); n > 0 && strings.EqualFold(p.body[n:], s[0]) {
					return strings.TrimSpace(p.body[:n]), s[1]
				}
			}
		}
		if b, ok := strings.CutSuffix(p.body, "+1"); ok && len(b) > 1 {
			return strings.TrimSpace(b), "+1"
		}
		return "", ""
	}
	names := map[string]string{} // country and identity to the region seen, "*" for a plain name or both coasts
	for i := range live {
		p := &live[i]
		if p.typ != model.Linear || p.id != "" {
			continue
		}
		base, region := cut(p)
		if region == "" {
			names[p.country+identity(text.Fold(p.body))] = "*"
			continue
		}
		k := p.country + identity(text.Fold(base))
		if old := names[k]; old != "" && old != region {
			names[k] = "*"
		} else if old == "" {
			names[k] = region
		}
	}
	for i := range live {
		p := &live[i]
		if p.typ != model.Linear || p.id != "" || r.lookup(p.country, p.body) != nil {
			continue
		}
		base, region := cut(p)
		if region != "" && (r.lookup(p.country, base) != nil || names[p.country+identity(text.Fold(base))] == "*") {
			p.body, p.region = base, region
		}
	}
}

// asLinear names an ordinary channel.
func (r *ruleset) asLinear(p *parsedLive) {
	k := r.lookup(p.country, p.body)
	// Irish channels are listed under the UK as well; they are the same channels.
	if other := map[string]string{"UK": "IE", "IE": "UK"}[p.country]; k == nil && other != "" {
		if k = r.lookup(other, p.body); k != nil {
			p.country = other
		}
	}
	if k == nil && p.country == "" {
		// "VIP - WILLOW CRICKET" is the American channel again, when only one country has it.
		home := ""
		for c := range r.channels {
			if x := r.lookup(c, p.body); x != nil {
				if k != nil {
					k, home = nil, ""
					break
				}
				k, home = x, c
			}
		}
		p.country = home
	}
	if k != nil {
		p.known, p.name, p.id = k, k.name, k.glue
		return
	}
	// A channel another country is known for: its spelling and family still hold.
	for _, c := range [...]string{"US", "UK", "CA"} {
		if x := r.lookup(c, p.body); x != nil {
			p.name, p.id, p.hue, p.cousin = x.name, x.glue, x.hue, x.popular/3
			return
		}
	}
	p.name = r.proper(strings.NewReplacer("[", "", "]", "").Replace(p.body))
	p.id = identity(text.Fold(p.body))
	if p.id == "" { // nothing left to compare: a name of symbols
		p.id = strconv.Itoa(p.raw.ID)
	}
}
