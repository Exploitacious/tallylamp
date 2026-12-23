package curate

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Regroup is an adult's correction. It outranks every rule.
type Regroup struct {
	Source model.SourceID
	Key    string // the channel or title it belongs with; empty: it stands alone
}

// corrections are the household's regroups, by source.
type corrections map[model.SourceID]string

func readRegroups(list []Regroup) corrections {
	if len(list) == 0 {
		return nil
	}
	out := make(corrections, len(list))
	for _, g := range list {
		out[g.Source] = g.Key // the last word counts
	}
	return out
}

// loner gives a corrected row an identity no rule can match.
func loner(id string, n int) string { return id + "\x00" + strconv.Itoa(n) }

// standApart takes corrected live rows out of every group before gathering.
func (c corrections) standApart(live []parsedLive) {
	if c == nil {
		return
	}
	for i := range live {
		p := &live[i]
		if _, ok := c[p.src]; !ok {
			continue
		}
		p.alone = true
		p.id = loner(p.id, p.raw.ID)
		if p.known != nil && p.typ == model.Linear {
			p.name = rules().proper(p.body) // as the provider says it, not the name of the channel it was taken for
		}
	}
}

// joinChannels moves corrected live rows to the channel they belong with. A key
// that no longer exists leaves the row alone.
func (c corrections) joinChannels(chans []*building) []*building {
	if c == nil {
		return chans
	}
	byKey := make(map[string]*building, len(chans))
	for _, b := range chans {
		byKey[b.ch.Key] = b
	}
	gone := map[*building]bool{}
	for _, b := range chans {
		p := b.rows[0]
		if !p.alone {
			continue
		}
		to := byKey[c[p.src]]
		if to == nil || to == b || gone[to] {
			continue
		}
		// The row brings its picture, not its idea of what it shows.
		like := to.rows[0]
		p.typ, p.id, p.name, p.known, p.hue, p.cousin, p.region = like.typ, like.id, like.name, like.known, like.hue, like.cousin, ""
		p.network, p.number, p.call, p.city, p.market, p.country, p.team, p.rule = like.network, like.number, like.call, like.city, like.market, like.country, like.team, like.rule
		p.alone = false
		to.rows = append(to.rows, p)
		gone[b] = true
	}
	return slices.DeleteFunc(chans, func(b *building) bool { return gone[b] })
}

// apartTitles does the same for film and show rows, before grouping.
func (c corrections) apartTitles(kind model.TitleKind, rows []titleRow) {
	if c == nil {
		return
	}
	for i := range rows {
		x := &rows[i]
		if _, ok := c[source(kind, x.id)]; ok {
			x.alone = true
			x.glue = loner(x.glue, x.id)
		}
	}
}

// joinTitles puts corrected rows into the group of the title they belong with: the
// one whose rows had that key before, else the one that spells it.
func (c corrections) joinTitles(kind model.TitleKind, rows []titleRow, s *sets, of []int32, prev *Previous) {
	letter := keyLetter(kind)
	want := map[string]int32{} // key to group
	for _, key := range c {
		if strings.HasPrefix(key, letter) {
			want[key] = -1
		}
	}
	if len(want) == 0 {
		return
	}
	if prev != nil {
		for i := range rows {
			if rows[i].alone {
				continue
			}
			if key := prev.Rows[source(kind, rows[i].id)]; key != "" {
				if g, ok := want[key]; ok && g < 0 {
					want[key] = of[i]
				}
			}
		}
	}
	spelled := map[nameYear]string{}
	for key, g := range want {
		if g < 0 {
			spelled[readKey(key)] = key
		}
	}
	for i := range rows {
		if len(spelled) == 0 {
			break
		}
		x := &rows[i]
		if x.alone {
			continue
		}
		if key, ok := spelled[nameYear{x.glue, x.year}]; ok && want[key] < 0 {
			want[key] = of[i]
		}
	}
	for i := range rows {
		x := &rows[i]
		if !x.alone {
			continue
		}
		if g := want[c[source(kind, x.id)]]; c[source(kind, x.id)] != "" && g >= 0 {
			x.alone, x.guest = false, true
			s.parent[s.find(of[i])] = s.find(g)
		}
	}
}

// readKey takes "m:rocky-ii-1979" back to the name and year rows are grouped by.
func readKey(key string) nameYear {
	_, slug, _ := strings.Cut(key, ":")
	year := 0
	if i := strings.LastIndexByte(slug, '-'); i > 0 {
		if y := fourDigits(slug[i+1:]); y != 0 {
			year, slug = y, slug[:i]
		}
	}
	return nameYear{titleGlue(text.Fold(slug)), year}
}

func keyLetter(kind model.TitleKind) string {
	if kind == model.Show {
		return "s:"
	}
	return "m:"
}
