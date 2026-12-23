package curate

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

var (
	episodeRE = regexp.MustCompile(`(?i)\bS\s?(\d{1,3})\s*[-. x]?\s*E(?:P)?\s?(\d{1,4})\b|\b(\d{1,2})x(\d{1,3})\b`)
	numberedE = regexp.MustCompile(`(?i)^(?:episode|épisode|episodio|episódio|folge|bölüm|odcinek|aflevering|avsnitt|ep\.?|الحلقة|حلقة)?\s*#?\d{1,4}(?:\s*(?:bölüm|\. bölüm))?$`)
)

// Episodes merges what each copy of a show lists, by season and number. Copies of
// an episode stand in the show's copy order, so the best language comes first.
// Specials (season 0) close the list.
func Episodes(t model.Title, info map[model.SourceID]model.RawSeriesInfo) []model.Episode {
	type slot struct{ season, number int }
	r := rules()
	at := map[slot]int{}
	var out []model.Episode
	names := append([]string{t.Name}, t.Aliases...)
	for _, c := range t.Copies {
		list, ok := info[c.Source]
		if !ok {
			continue
		}
		for _, e := range list.Episodes {
			k := slot{e.Season, e.Number}
			name, season, number := r.episodeName(e.Title, names)
			if k.number == 0 && number > 0 {
				k = slot{cmp.Or(season, k.season), number}
			}
			i, ok := at[k]
			if !ok {
				i = len(out)
				at[k] = i
				out = append(out, model.Episode{Key: t.Key + "/" + strconv.Itoa(k.season) + "/" + strconv.Itoa(k.number), Season: k.season, Number: k.number})
			}
			o := &out[i]
			o.Name = cmp.Or(o.Name, name)
			o.Plot = cmp.Or(o.Plot, strings.TrimSpace(e.Plot))
			o.StillRef = cmp.Or(o.StillRef, e.Still)
			o.RuntimeMin = cmp.Or(o.RuntimeMin, (e.RuntimeSec+30)/60)
			if len(e.Aired) >= 10 && o.Aired == "" && fourDigits(e.Aired[:4]) != 0 {
				o.Aired = e.Aired[:10]
			}
			if !e.Added.IsZero() && (o.Added.IsZero() || e.Added.Before(o.Added)) {
				o.Added = e.Added
			}
			o.Copies = append(o.Copies, model.Copy{
				Source: model.SourceID("episode:" + strconv.Itoa(e.ID)), RawName: e.Title, Lang: c.Lang, Tags: c.Tags, Ext: strings.ToLower(e.Ext), Rank: len(o.Copies), Of: c.Source, Facts: e.Facts,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b model.Episode) int {
		return cmp.Or(cmp.Compare(btoi(a.Season == 0), btoi(b.Season == 0)), cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number))
	})
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// episodeName takes "EN - Show - S02E04 - Woe's Hollow" down to "Woe's Hollow". A
// name that only counts ("Episode 4") is no name.
func (r *ruleset) episodeName(raw string, shows []string) (name string, season, number int) {
	s := tidy(raw)
	if _, rest, ok := r.titleCode(s, &shelf{}); ok {
		s = rest
	}
	var t titleName
	s = r.titleTags(&t, s)
	if x := episodeRE.FindStringSubmatchIndex(s); x != nil {
		g := func(i int) int {
			if x[2*i] < 0 {
				return 0
			}
			n, _ := strconv.Atoi(s[x[2*i]:x[2*i+1]])
			return n
		}
		season, number = cmp.Or(g(1), g(3)), cmp.Or(g(2), g(4))
		s = s[x[1]:]
	} else {
		for _, show := range shows {
			if len(s) > len(show) && strings.EqualFold(s[:len(show)], show) {
				if rest := strings.TrimLeft(s[len(show):], " "); rest != "" && strings.ContainsAny(rest[:1], "-:|–") {
					s = rest
					break
				}
			}
		}
	}
	s = strings.Trim(s, " -–—|:._")
	if numberedE.MatchString(s) {
		return "", season, number
	}
	for _, show := range shows {
		if strings.EqualFold(s, show) {
			return "", season, number
		}
	}
	return r.proper(s), season, number
}

// Enrich adds what the engine tells about one title when it is asked: plot, people,
// runtime, wide art. The key and name stay, so nothing a person saved moves.
func Enrich[I model.RawFilmInfo | model.RawSeriesInfo](t model.Title, info I) model.Title {
	r := rules()
	set := func(plot, genre, cast, director, released string, minutes int, poster string, backdrops []string) {
		t.Plot = cmp.Or(strings.TrimSpace(plot), t.Plot)
		t.Director = cmp.Or(strings.TrimSpace(director), t.Director)
		if c := people(cast); c != nil {
			t.Cast = c
		}
		if g := r.readGenres(genre, nil); g != nil {
			t.Genres = g[:min(len(g), 4)]
		}
		t.RuntimeMin = cmp.Or(minutes, t.RuntimeMin)
		if t.Year == 0 && len(released) >= 4 {
			t.Year = fourDigits(released[:4])
		}
		t.PosterRef = cmp.Or(t.PosterRef, poster)
		if len(backdrops) > 0 {
			t.BackdropRef = cmp.Or(backdrops[0], t.BackdropRef)
		}
	}
	switch x := any(info).(type) {
	case model.RawFilmInfo:
		set(x.Plot, x.Genre, x.Cast, x.Director, x.ReleaseDate, (x.RuntimeSec+30)/60, x.Poster, x.Backdrops)
	case model.RawSeriesInfo:
		s := x.Series
		set(s.Plot, s.Genre, s.Cast, s.Director, s.ReleaseDate, s.RuntimeMin, s.Cover, s.Backdrops)
	}
	return t
}

// Genres normalizes a genre field into the English names titles carry.
func Genres(s string) []string { return rules().readGenres(s, nil) }

// Clean is a film's or a show's listed name without what the provider wrote around it, for
// one that is in no list: "EN - The Lighthouse [MULTI-SUB] - 2019" is "The Lighthouse".
func Clean(listed string, show bool) string {
	return rules().readTitle(listed, 0, &shelf{}, show).name
}

// Proper puts a shouted provider name in ordinary case, for the guide's titles.
func Proper(s string) string { return rules().proper(s) }
