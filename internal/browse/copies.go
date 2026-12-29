package browse

import (
	"context"
	"net/http"
	"slices"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// wantedText is the language of the subtitles somebody looks for: what they set, else their first.
func (v *view) wantedText() string {
	if t := v.p.wish.Text; t != "" || len(v.p.prefs.Languages) == 0 {
		return t
	}
	return v.p.prefs.Languages[0]
}

// newIn is what a row of new things is called: in their first language, if they named one at all.
func (v *view) newIn() string {
	if len(v.p.prefs.Languages) == 0 {
		return "New"
	}
	return "New in " + catalog.LanguageName(v.p.prefs.Languages[0])
}

// formats is what is known about the copies on a wall, for this person.
func (v *view) formats(w *catalog.Wall) *catalog.Formats {
	if v.known[w] == nil {
		if v.known == nil {
			v.known = map[*catalog.Wall]*catalog.Formats{}
		}
		v.known[w] = v.b.cat.Formats(w, v.p.prefs.Languages, v.wantedText())
	}
	return v.known[w]
}

// rank puts copies in the order they would be played in on a screen, by the same function
// the player goes by. measure adds what is known besides about each, in the order of list.
func (v *view) rank(list []model.Copy, picked model.SourceID, ask copies.Ask, measure ...func([]copies.Copy)) []copies.Choice {
	in := make([]copies.Copy, len(list))
	chosen := model.SourceID("")
	for i := range list {
		x := &list[i]
		in[i] = copies.Copy{Source: x.Source, Lang: x.Lang, Tags: x.Tags, Ext: x.Ext, Rank: x.Rank, Facts: v.b.cat.EpisodeFacts(x), InHouse: v.b.house.Film(x.Source).Complete}
		if picked != "" && (x.Source == picked || x.Of == picked) {
			chosen = x.Source
		}
	}
	for _, m := range measure {
		m(in)
	}
	away, speed := v.b.house.Limits()
	ask.AwayKbps = away
	return copies.Order(in, v.p.wish, ask, chosen, speed)
}

// copyLines words the copies of a title, the one that plays first.
func (v *view) copyLines(list []model.Copy, order []copies.Choice, picked model.SourceID) []api.CopyLine {
	out := make([]api.CopyLine, 0, len(order))
	for i := range order {
		k := slices.IndexFunc(list, func(x model.Copy) bool { return x.Source == order[i].Source })
		line := api.CopyOf(&order[i], v.p.wish)
		line.RawName, line.Best, line.Picked = list[k].RawName, i == 0, picked != "" && list[k].Source == picked
		if i == 0 && order[i].Run.Fit == copies.Far && !order[i].Picked {
			line.Best, line.Why = false, "" // none plays by itself: it is asked first
		}
		out = append(out, line)
	}
	return out
}

// note offers a better picture that this screen cannot show as it is.
func note(order []copies.Choice) *api.CopyNote {
	name, src := copies.Better(order)
	if name == "" {
		return nil
	}
	return &api.CopyNote{Say: "A " + name + " version is also available. It would be converted for this device.", Source: src}
}

// say puts what the episodes hold on a season: once when they are alike, and on each
// that differs from most when they are not.
func (v *view) say(seasons []api.Season, picked model.SourceID, ask copies.Ask) string {
	var all []*model.Facts
	for i := range seasons {
		s := &seasons[i]
		facts := make([]*model.Facts, len(s.Episodes))
		tags := make([][]string, len(s.Episodes))
		for k := range s.Episodes {
			if o := v.rank(s.Episodes[k].Copies, picked, ask); len(o) > 0 {
				facts[k], tags[k] = o[0].Facts, o[0].Tags
			}
		}
		all = append(all, facts...)
		common, alike := copies.Common(facts)
		if common == nil {
			continue
		}
		line := func(f *model.Facts, tags []string) string {
			return copies.Line(f, tags, v.p.wish, catalog.LanguageName)
		}
		s.Line = line(common, tags[0])
		if alike {
			continue
		}
		for k, f := range facts {
			if own := line(f, tags[k]); f != nil && own != s.Line {
				s.Episodes[k].Line = own
			}
		}
	}
	common, alike := copies.Common(all)
	if common == nil {
		return ""
	}
	out := copies.Line(common, nil, v.p.wish, catalog.LanguageName)
	if !alike && out != "" {
		out += ", in most episodes"
	}
	return out
}

// theirPick is the copy somebody picked, as far as it plays for them: a child gets no other movie, whoever picked it
// and whatever was known of its length by then.
func (v *view) theirPick(t *model.Title, src model.SourceID) model.SourceID {
	if src == "" || v.who.Adult || t.Kind != model.Film {
		return src
	}
	i := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return x.Source == src })
	if i >= 0 && v.b.cat.Lengths(t).Copies[i].Fit == copies.Far {
		return ""
	}
	return src
}

// Pick remembers which copy of a film, or which row of a show, somebody wants; "" goes back
// to choosing by their preferences.
func (b *Browse) Pick(ctx context.Context, who model.Viewer, key string, src model.SourceID) error {
	v, err := b.view(ctx, who)
	if err != nil {
		return err
	}
	root, _ := catalog.Root(v.s.Resolve(b.st.Resolve(key)))
	t, ok := v.s.Title(root)
	if !ok || !v.may(root) {
		return gone("That title")
	}
	src = b.cat.Kept(src) // the page may be older than the lists
	if src != "" && !slices.ContainsFunc(t.Copies, func(x model.Copy) bool { return x.Source == src }) {
		return bad("This version belongs to another title. Choose a different version.")
	}
	if src != "" && v.theirPick(t, src) != src {
		return &api.Fail{Status: http.StatusUnprocessableEntity, Code: "may_be_another", Message: copies.SayAsksAdult}
	}
	return b.st.SavePicked(ctx, who.Profile, root, src)
}

func (b *Browse) putCopy(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.CopyChoice
	if r.Method != http.MethodDelete {
		if err := api.ReadJSON(w, r, &in); err != nil {
			return err
		}
	}
	if err := b.Pick(r.Context(), who.Viewer(), r.PathValue("key"), in.Source); err != nil {
		return err
	}
	api.NoContent(w)
	return nil
}
