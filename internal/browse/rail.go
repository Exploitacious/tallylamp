package browse

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// hidScope is what a list of the guide is hidden under: a provider's group by its name, as it was
// from the first day, everything else by its scope.
func hidScope(id string) string {
	if strings.HasPrefix(id, "group:") {
		return id
	}
	return "scope:" + id
}

func (p *person) hidesScope(id string) bool {
	if name, ok := strings.CutPrefix(id, "group:"); ok {
		return p.groups[name]
	}
	return p.hidden[hidScope(id)]
}

// Scopes is the guide's rail.
func (b *Browse) Scopes(ctx context.Context, who model.Viewer) ([]api.Scope, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	var out []api.Scope
	add := func(x api.Scope, empty bool) {
		if v.p.hidesScope(x.ID) {
			return
		}
		list, _ := v.scope(x.ID)
		if x.Count = len(list); x.Count > 0 || empty {
			x.Sort = v.p.sorts[x.ID]
			out = append(out, x)
		}
	}
	add(api.Scope{ID: "fav", Name: "Favorites", Kind: "personal"}, true)
	of := func(kinds ...string) {
		for _, x := range v.kinds(kinds...) {
			wire := api.Scope{ID: x.ID, Name: x.Name, Kind: x.Kind, Hue: x.Hue, Adult: x.Adult}
			if x.Kind == "group" {
				wire.Place = x.Place + 1
			}
			if x.Name != x.Was {
				wire.Was = x.Was
			}
			if x.Locked {
				if wire.Lock = api.LockOpen; who.Shut {
					wire.Lock = api.LockShut
				}
			}
			add(wire, x.Kind == "house" && v.p.reach == catalog.Everyone) // one that was just made is there to be filled
		}
	}
	of("lineup")
	add(api.Scope{ID: recentScope, Name: "Recently watched", Kind: "personal"}, false)
	for _, l := range v.p.lists {
		add(api.Scope{ID: "list:" + strconv.FormatInt(l.ID, 10), Name: l.Name, Kind: "personal", Stamp: l.Stamp(false)}, true)
	}
	of("house")
	of("genre", "country", "group")
	add(api.Scope{ID: otherLanguages, Name: "Other languages", Kind: "personal"}, false)
	if len(v.p.hidden)+len(v.p.groups) > 0 {
		add(api.Scope{ID: "hidden", Name: "Hidden", Kind: "personal"}, false)
	}
	r := v.s.Rules()
	if by, keys := cmp.Or(v.p.prefs.GroupsBy, r.By), v.p.prefs.Groups; by == catalog.GroupsHand {
		if v.p.prefs.GroupsBy == "" {
			keys = r.Keys
		}
		byHand(out, func(x api.Scope) string { return x.ID }, keys)
	}
	return out, nil
}

// kinds are the scopes of the catalog of these kinds, in the order this person, or else the house,
// has them, but for one made by hand.
func (v *view) kinds(kinds ...string) []*catalog.Scope {
	var out []*catalog.Scope
	by := cmp.Or(v.p.prefs.GroupsBy, v.s.Rules().By)
	for _, kind := range kinds {
		from := len(out)
		for i := range v.s.Live.Scopes {
			if x := &v.s.Live.Scopes[i]; x.Kind == kind {
				out = append(out, x)
			}
		}
		slices.SortStableFunc(out[from:], func(a, b *catalog.Scope) int {
			switch {
			case kind == "lineup":
				return 0
			case by == catalog.GroupsName:
				return strings.Compare(text.Fold(a.Name), text.Fold(b.Name))
			case kind == "group" && by == catalog.GroupsProvider:
				return cmp.Compare(a.Place, b.Place)
			case kind == "group":
				return strings.Compare(a.Name, b.Name)
			}
			return 0
		})
	}
	return out
}

// byHand puts what somebody named first, in that order; the rest follows as it was.
func byHand[T any](list []T, id func(T) string, keys []string) {
	at := make(map[string]int, len(keys))
	for i, k := range keys {
		if _, twice := at[k]; !twice {
			at[k] = i
		}
	}
	place := func(x T) int {
		if i, ok := at[id(x)]; ok {
			return i
		}
		return len(keys)
	}
	slices.SortStableFunc(list, func(a, b T) int { return cmp.Compare(place(a), place(b)) })
}

// Groups is every list of channels that is the house's and not one person's, for whoever changes them.
func (b *Browse) Groups(ctx context.Context, who model.Viewer) (*api.Groups, error) {
	v, err := b.view(ctx, who)
	if err != nil {
		return nil, err
	}
	own, err := b.st.HouseGroups(ctx) // also the channels that are in no list just now
	if err != nil {
		return nil, err
	}
	house := map[string]store.List{}
	for _, g := range own {
		house["house:"+strconv.FormatInt(g.ID, 10)] = g
	}
	r := v.s.Rules()
	out := &api.Groups{Groups: []api.Group{}, Rules: RulesOf(r)}
	v.p = &person{id: v.p.id, reach: v.p.reach, prefs: v.p.prefs, hidden: v.p.hidden, groups: v.p.groups}
	v.p.prefs.GroupsBy = r.By // in the order of the house, whatever the one who asks has
	for _, x := range v.kinds("lineup", "house", "genre", "country", "group") {
		g := api.Group{ID: x.ID, Name: x.Name, Named: x.Named, Kind: x.Kind, Count: len(x.Channels), Adult: x.Adult, Locked: x.Locked, Hidden: v.p.hidesScope(x.ID)}
		if x.Name != x.Was {
			g.Was = x.Was
		}
		if l, ok := house[x.ID]; ok {
			g.Keys, g.Stamp = []string{}, l.Stamp(x.Locked)
			for _, it := range l.Items {
				g.Keys = append(g.Keys, it.Key)
			}
		}
		out.Groups = append(out.Groups, g)
	}
	if r.By == catalog.GroupsHand {
		byHand(out.Groups, func(g api.Group) string { return g.ID }, r.Keys)
	}
	for _, x := range v.s.Live.Lost() { // their name and their lock can be taken off here, or nowhere
		out.Groups = append(out.Groups, api.Group{ID: x.Key, Name: x.Name, Named: x.Named, Kind: x.Kind, Count: len(x.Channels), Locked: x.Locked, Gone: true})
	}
	return out, nil
}

// RulesOf is how the house wants its groups, on the wire.
func RulesOf(r catalog.GroupRules) api.GroupRules {
	by := cmp.Or(r.By, catalog.GroupsOurs)
	return api.GroupRules{By: &by, Keys: r.Keys, Clean: &r.Clean, Strip: r.Strip}
}

// GroupNames is how the provider's groups would read with other rules.
func (b *Browse) GroupNames(r catalog.GroupRules) []api.GroupName {
	s := b.cat.Current()
	out := []api.GroupName{}
	names := s.GroupNames(r)
	for i := range s.Live.Scopes {
		if x := &s.Live.Scopes[i]; x.Kind == "group" {
			out = append(out, api.GroupName{ID: x.ID, Was: x.Was, Name: names[x.Was]})
		}
	}
	return out
}

// SortScope keeps how somebody wants a list of the guide.
func (b *Browse) SortScope(ctx context.Context, who model.Viewer, id string, c api.ScopeChoice) error {
	v, err := b.view(ctx, who)
	if err != nil {
		return err
	}
	name := ""
	if x := v.s.ScopeOf(id); x != nil {
		name = x.Name
	}
	if _, ok := v.scope(id); !ok {
		return gone("That list")
	}
	if id == "hidden" && c.Hidden != nil {
		return bad("The Hidden list appears only while something is hidden.")
	}
	sort, sorts := v.p.sorts[id], c.Sort != nil || c.Keys != nil
	if sorts {
		if c.Sort != nil {
			sort = *c.Sort
		}
		if ownOrder(id) {
			return bad("This list already keeps your order.")
		}
		if sort == sortNumber {
			sort = ""
		}
		if _, err := v.ordered(ctx, id, nil, sort); err != nil {
			return err
		}
	}
	return b.st.Together(ctx, func(ctx context.Context) error {
		if sorts {
			if err := b.st.SetSort(ctx, who.Profile, id, sort, c.Keys); err != nil {
				return err
			}
		}
		if c.Hidden == nil {
			return nil
		}
		return b.st.HideMany(ctx, who.Profile, []store.Item{{Key: hidScope(id), Snap: store.Snap{Title: name}}}, *c.Hidden)
	})
}
