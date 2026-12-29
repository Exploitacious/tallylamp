package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/browse"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/img"
	"github.com/Exploitacious/tallylamp/internal/listings"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// What a household changes about its channels and groups. The store keeps it, the catalog lays it
// over the lists (internal/catalog/edits.go), and here is what it means: who may, what else happens
// to a channel that nobody named, and which screens hear of it.

const (
	longestName  = 60
	highestOwn   = 99_999 // what a remote can type
	furthest     = 24 * 60
	manyChannels = 20_000
)

func (a *App) editRoutes() {
	a.srv.Handle("PUT /api/channels/{key}", a.editChannel)
	a.srv.Handle("DELETE /api/channels/{key}", a.restoreChannel)
	a.srv.Handle("POST /api/channels/edit", a.editChannels)
	a.srv.Handle("POST /api/channels/undo/{id}", a.undoChannels)
	a.srv.Handle("GET /api/channels/edits", func(w http.ResponseWriter, r *http.Request, who api.Who) error {
		return answered(w, r)(a.Catalog.Browse.Edits(r.Context(), who.Viewer()))
	})
	a.srv.Handle("GET /api/groups", a.getGroups)
	a.srv.Handle("PUT /api/groups", a.putGroupRules)
	a.srv.Handle("POST /api/groups/preview", a.previewGroups)
	a.srv.Handle("POST /api/groups", a.putGroup)
	a.srv.Handle("PUT /api/groups/{id...}", a.putGroup)
	a.srv.Handle("DELETE /api/groups/{id...}", a.deleteGroup)
	a.srv.Handle("PUT /api/scopes/{id...}", a.sortScope)
	a.srv.Handle("POST /api/bring/match", a.matchBrought)
	a.srv.Handle("PUT /api/bring", a.bring)
}

func answered(w http.ResponseWriter, r *http.Request) func(v any, err error) error {
	return func(v any, err error) error {
		if err != nil {
			return err
		}
		return api.WriteJSON(w, r, http.StatusOK, v)
	}
}

func isGone(what string) error {
	return &api.Fail{Status: http.StatusNotFound, Code: "not_found", Message: what + " no longer exists."}
}

// edited takes a change of the house in and tells every screen.
func (a *App) edited(ctx context.Context) error {
	if err := a.Catalog.Edited(ctx); err != nil {
		return err
	}
	a.hub.Broadcast("changed", api.Changed{What: "channels"})
	return nil
}

// theirs tells the other screens of a person that something of theirs has changed.
func (a *App) theirs(who api.Who, what string) {
	a.hub.ToProfile(who.Profile.ID, who.Screen.ID, "changed", api.Changed{What: what})
}

// locking refuses a lock nobody could open, and to open one without the PIN.
func (a *App) locking(ctx context.Context, who api.Who, on bool) error {
	if !on {
		return a.keeps(who)
	}
	has, err := a.cfg.Auth.HasPIN(ctx)
	if err == nil && !has {
		err = auth.ErrNoPIN
	}
	return err
}

func (a *App) keeps(who api.Who) error {
	if a.Catalog.Current().Live.Locks() && !who.Keeps() {
		return api.ErrDoor
	}
	return nil
}

// ownName is a name as somebody typed it, emoji and all.
func ownName(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > longestName || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return "", bad(fmt.Sprintf("Names can be up to %d characters.", longestName))
	}
	return s, nil
}

// ---- channels ----

func (a *App) editChannel(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.ChannelChange
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	return answered(w, r)(a.change(r.Context(), who, api.ChannelsChange{Keys: []string{r.PathValue("key")}, Set: in}, true, undoable(r)))
}

func (a *App) restoreChannel(w http.ResponseWriter, r *http.Request, who api.Who) error {
	return answered(w, r)(a.change(r.Context(), who, api.ChannelsChange{Keys: []string{r.PathValue("key")}, Reset: true}, true, undoable(r)))
}

func (a *App) editChannels(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.ChannelsChange
	if err := api.ReadMany(w, r, &in); err != nil {
		return err
	}
	return answered(w, r)(a.change(r.Context(), who, in, false, undoable(r)))
}

// undoable: a client that can name the change later asks for its id (?undo=1), as for a person's own presses.
func undoable(r *http.Request) bool { return r.URL.Query().Get("undo") == "1" }

// undoChannels gives back to each channel what one change wrote over.
func (a *App) undoChannels(w http.ResponseWriter, r *http.Request, who api.Who) error {
	ctx, before := r.Context(), a.Catalog.Current()
	keys, tables, err := a.cfg.Store.UndoChannels(ctx, who.Profile.ID, r.PathValue("id"), func(locks bool, groups []int64) error {
		for _, g := range groups {
			x := before.ScopeOf("house:" + strconv.FormatInt(g, 10))
			locks = locks || x != nil && x.Locked
		}
		if !locks {
			return nil
		}
		// As the change itself: nothing is locked that nobody could open, and nothing opened without the PIN.
		if err := a.locking(ctx, who, true); err != nil {
			return err
		}
		return a.keeps(who)
	})
	if err != nil {
		return api.NotUndone(err)
	}
	if slices.Contains(tables, "guide_choices") {
		a.guides.Rematch()
	}
	for table, what := range map[string]string{"hidden": "hidden", "favorites": "favorites", "list_items": "lists"} {
		if slices.Contains(tables, table) {
			a.theirs(who, what)
		}
	}
	if err := a.edited(ctx); err != nil {
		return err
	}
	moved := renumbered(before, a.Catalog.Current(), keys, nil)
	return api.WriteJSON(w, r, http.StatusOK, api.ChannelsChanged{Count: len(keys), Say: sayMoved(moved), Moved: moved})
}

// named are the channels a change is about, each once, and how many of the list were excepted.
func (a *App) named(ctx context.Context, who api.Who, in api.ChannelsChange) ([]string, int, error) {
	keys := in.Keys
	if len(in.Except) > 0 && in.Where == nil {
		return nil, 0, bad("Channels can only be left out of a list.")
	}
	if f := in.Where; f != nil {
		if len(keys) > 0 {
			return nil, 0, bad("Choose channels by their keys or by a list.")
		}
		// By names, never by what is on: that is another list by the time somebody has read this one and pressed.
		q := browse.GuideAsk{Scope: f.Scope, Words: f.Q, Names: true, All: f.All, Bare: f.Bare}
		if f.Fav {
			q.Favs = "only"
		}
		var err error
		if keys, err = a.Catalog.Browse.Listed(ctx, who.Viewer(), q); err != nil {
			return nil, 0, err
		}
	}
	seen, out := make(map[string]bool, len(keys)), make([]string, 0, len(keys))
	at := a.Catalog.Playable()
	not := make(map[string]bool, len(in.Except))
	for _, k := range in.Except {
		not[at.resolve(k)] = true
	}
	excepted := 0
	for _, k := range keys {
		if k = at.resolve(k); !seen[k] {
			seen[k] = true
			if not[k] {
				excepted++
			} else {
				out = append(out, k)
			}
		}
	}
	if len(keys) == 0 && in.Where == nil || len(out) > manyChannels {
		return nil, 0, bad("Choose up to 20,000 channels.")
	}
	return out, excepted, nil
}

// change does what somebody wants with some channels. Everything that can be refused is looked at
// before anything is done. back: what it writes over is kept, and the answer names it.
func (a *App) change(ctx context.Context, who api.Who, in api.ChannelsChange, one, back bool) (*api.ChannelsChanged, error) {
	keys, excepted, err := a.named(ctx, who, in)
	if err != nil {
		return nil, err
	}
	if in.Try {
		return &api.ChannelsChanged{Count: len(keys), Excepted: excepted}, nil
	}
	set := in.Set
	if set.Name != nil && !one {
		return nil, bad("Two channels can't share a name. Rename them one at a time.")
	}
	st := a.cfg.Store
	house, err := st.ChannelEdits(ctx)
	if err != nil {
		return nil, err
	}
	had := make(map[string]store.ChannelEdit, len(house))
	for _, x := range house {
		had[x.Key] = x
	}
	before := a.Catalog.Current()
	list := make([]store.ChannelChange, 0, len(keys))
	opens := set.Locked != nil && !*set.Locked
	for _, key := range keys {
		c := store.ChannelChange{Key: key}
		if i, ok := before.ChannelAt(key); ok {
			plain := &before.Live.Plain[i]
			c.Snap = store.Snap{Kind: "channel", Title: plain.Name, Hue: plain.Hue}
			for _, v := range plain.Variants {
				c.Snap.Sources = append(c.Snap.Sources, v.Source)
			}
		} else if _, away := had[key]; !away {
			return nil, isGone("That channel")
		}
		if in.Reset {
			c.Name, c.Number, c.Logo, c.Shift, c.Locked = new(""), new(0), new(""), new(int64(0)), new(false)
			opens = opens || had[key].Locked
		}
		list = append(list, c)
	}
	if opens {
		if err := a.keeps(who); err != nil {
			return nil, err
		}
	}
	picture, err := a.lay(ctx, who, set, list)
	if err != nil {
		return nil, err
	}
	into, err := a.lists(ctx, who, slices.Concat(in.Into, in.OutOf))
	if err != nil {
		return nil, err
	}
	follow, err := a.guideFor(set.Guide)
	if err != nil {
		return nil, err
	}
	for _, id := range in.OutOf {
		if x := before.ScopeOf(id); x != nil && x.Locked { // it would be open then
			if err := a.keeps(who); err != nil {
				return nil, err
			}
		}
	}

	var lost []store.ChannelEdit
	rematch := false
	items := make([]store.Item, len(list))
	for i, c := range list {
		items[i] = store.Item{Key: c.Key, Snap: c.Snap}
	}
	// All of it or nothing: half a change would be there at the next start, and nobody was told.
	write := func(ctx context.Context) (err error) {
		if picture != nil {
			lost, err = st.KeepPicture(ctx, picture.id, picture.body, list)
		} else if in.Reset || set.Name != nil || set.Number != nil || set.Logo != nil || set.Shift != nil || set.Locked != nil {
			lost, err = st.ChangeChannels(ctx, list)
		}
		if err != nil {
			return err
		}
		if rematch, err = a.guidesFor(ctx, follow, in.Reset || set.Guide != nil, list); err != nil {
			return err
		}
		if set.Hidden != nil {
			if err := st.HideMany(ctx, who.Profile.ID, items, *set.Hidden); err != nil {
				return err
			}
		}
		for _, id := range in.Into {
			if err := a.put(ctx, who, id, into[id], items, nil); err != nil {
				return err
			}
		}
		for _, id := range in.OutOf {
			if err := a.put(ctx, who, id, into[id], nil, keys); err != nil {
				return err
			}
		}
		return nil
	}
	press := ""
	if back {
		var groups, own []int64
		for _, id := range slices.Concat(in.Into, in.OutOf) {
			switch {
			case strings.HasPrefix(id, "house:"):
				groups = append(groups, into[id])
			case strings.HasPrefix(id, "list:"):
				own = append(own, into[id])
			}
		}
		press, err = st.UndoableChannels(ctx, who.Profile.ID, groups, own, write)
	} else {
		err = st.Together(ctx, write)
	}
	if err != nil {
		return nil, err
	}
	if rematch {
		a.guides.Rematch()
	}
	if set.Hidden != nil {
		a.theirs(who, "hidden")
	}
	for _, id := range slices.Concat(in.Into, in.OutOf) {
		switch {
		case id == "fav":
			a.theirs(who, "favorites")
		case strings.HasPrefix(id, "list:"):
			a.theirs(who, "lists")
		}
	}
	if err := a.edited(ctx); err != nil {
		return nil, err
	}
	out := &api.ChannelsChanged{Count: len(keys), Undo: press}
	out.Moved = renumbered(before, a.Catalog.Current(), keys, lost)
	out.Say = sayMoved(out.Moved)
	return out, nil
}

type picture struct {
	id   string
	body []byte
}

// lay checks what is to be different about channels and writes it into their changes.
func (a *App) lay(ctx context.Context, who api.Who, set api.ChannelChange, list []store.ChannelChange) (*picture, error) {
	if set.Name != nil {
		name, err := ownName(*set.Name)
		if err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].Name = &name; name == list[i].Snap.Title {
				list[i].Name = new("") // that is what the lists call it
			}
		}
	}
	if set.Number != nil {
		if n := *set.Number; n < 0 || n > 0 && n+len(list)-1 > highestOwn {
			return nil, bad("Choose a channel number from 1 to 99999.")
		}
		for i := range list {
			n := *set.Number
			if n > 0 {
				n += i
			}
			list[i].Number = &n
		}
	}
	if set.Shift != nil {
		if m := *set.Shift; m < -furthest || m > furthest {
			return nil, bad("Listings can be moved by up to 24 hours.")
		}
		for i := range list {
			list[i].Shift = new(int64(*set.Shift) * 60)
		}
	}
	if set.Locked != nil {
		if err := a.locking(ctx, who, *set.Locked); err != nil {
			return nil, err
		}
		for i := range list {
			list[i].Locked = set.Locked
		}
	}
	if set.Logo == nil {
		return nil, nil
	}
	logo := strings.TrimSpace(*set.Logo)
	if strings.HasPrefix(logo, "c:") {
		logo = a.Catalog.Playable().resolve(logo)
		now := a.Catalog.Current() // one look: a new reading of the lists may come between two
		if i, ok := now.ChannelAt(logo); !ok || now.Live.Plain[i].LogoID == "" {
			return nil, bad("That channel has no logo.")
		}
	} else if logo != "" && logo != store.NoLogo {
		im := a.Catalog.images.Load()
		if im == nil {
			return nil, bad("This server can't store logos.")
		}
		id, body, err := im.Take(ctx, logo)
		switch {
		case errors.Is(err, img.ErrAddress):
			return nil, bad("Enter an image URL that starts with https:// or http://.")
		case errors.Is(err, img.ErrPicture):
			return nil, bad("No image found at that URL. Use a PNG, JPEG, GIF or WebP file.")
		case err != nil:
			return nil, bad("Can't reach that URL.")
		}
		return &picture{id, body}, nil
	}
	for i := range list {
		if list[i].Logo = &logo; logo == list[i].Key {
			list[i].Logo = new("")
		}
	}
	return nil, nil
}

// guideFor is what channels are to take their listings from, nil when nobody says.
func (a *App) guideFor(c *api.GuideChoice) (*store.GuideChoice, error) {
	if c == nil || c.Auto {
		return nil, nil
	}
	out, err := a.guides.Can(listings.Choice{Guide: c.Guide, ID: c.ID})
	if err != nil {
		return nil, refused(err)
	}
	return &out, nil
}

// guidesFor keeps where the listings of channels come from; without a choice it is found out for each again. It says whether
// that is anything new.
func (a *App) guidesFor(ctx context.Context, c *store.GuideChoice, asked bool, list []store.ChannelChange) (moved bool, err error) {
	if !asked {
		return false, nil
	}
	chosen, err := a.cfg.Store.GuideChoices(ctx)
	if err != nil {
		return false, err
	}
	for _, x := range list {
		_, had := chosen[x.Key]
		switch {
		case c != nil:
			err = a.cfg.Store.ChooseGuide(ctx, x.Key, *c, x.Snap)
		case had:
			err = a.cfg.Store.ForgetGuide(ctx, x.Key)
		default:
			continue
		}
		if err != nil {
			return false, err
		}
		moved = true
	}
	return moved, nil
}

// lists checks that somebody may put channels into these lists: the house's groups, their own
// lists and favorites.
func (a *App) lists(ctx context.Context, who api.Who, ids []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	groups, err := a.cfg.Store.HouseGroups(ctx)
	if err != nil {
		return nil, err
	}
	own, err := a.cfg.Store.Lists(ctx, who.Profile.ID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		out["house:"+strconv.FormatInt(g.ID, 10)] = g.ID
	}
	for _, l := range own {
		out["list:"+strconv.FormatInt(l.ID, 10)] = l.ID
	}
	out["fav"] = 0
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			return nil, isGone("That group")
		}
	}
	return out, nil
}

func (a *App) put(ctx context.Context, who api.Who, scope string, id int64, add []store.Item, drop []string) error {
	st, me := a.cfg.Store, who.Profile.ID
	switch {
	case scope == "fav":
		for _, k := range drop {
			if err := st.RemoveFavorite(ctx, me, k); err != nil {
				return err
			}
		}
		return st.Bring(ctx, me, store.Brought{Favorites: add})
	case strings.HasPrefix(scope, "list:"):
		return st.AddToList(ctx, me, id, add, drop)
	default:
		_, err := st.SaveHouseGroup(ctx, id, store.HouseGroupChange{Add: add, Drop: drop})
		return err
	}
}

// renumbered are the channels nobody named that have another number after a change.
func renumbered(before, after *catalog.Snapshot, keys []string, lost []store.ChannelEdit) []api.Renumbered {
	named := make(map[string]bool, len(keys))
	for _, k := range keys {
		named[k] = true
	}
	var out []api.Renumbered
	for i := range before.Live.Channels {
		c := &before.Live.Channels[i]
		if k, ok := after.ChannelAt(c.Key); ok && !named[c.Key] && after.Live.Channels[k].Number != c.Number {
			out = append(out, api.Renumbered{Key: c.Key, Name: c.Name, From: c.Number, To: after.Live.Channels[k].Number})
		}
	}
	for _, x := range lost {
		if _, here := after.ChannelAt(x.Key); !here && !named[x.Key] {
			out = append(out, api.Renumbered{Key: x.Key, Name: cmp.Or(x.Name, x.Snap.Title, x.Key), From: x.Number})
		}
	}
	slices.SortStableFunc(out, func(a, b api.Renumbered) int { return cmp.Compare(a.From, b.From) })
	return out
}

func sayMoved(moved []api.Renumbered) string {
	switch n := len(moved); {
	case n == 0:
		return ""
	case n > 1:
		return fmt.Sprintf("%d other channels have new numbers. For example, %s moved from %d to %d.", n, moved[0].Name, moved[0].From, moved[0].To)
	}
	if m := moved[0]; m.To == 0 {
		return fmt.Sprintf("%s was number %d. It's not in any list now and gets a new number when it returns.", m.Name, m.From)
	}
	return fmt.Sprintf("%s was number %d. It is now %d.", moved[0].Name, moved[0].From, moved[0].To)
}

// ---- groups ----

func (a *App) getGroups(w http.ResponseWriter, r *http.Request, who api.Who) error {
	return answered(w, r)(a.Catalog.Browse.Groups(r.Context(), who.Viewer()))
}

// rules reads the rules of a request over those there are.
func (a *App) rules(w http.ResponseWriter, r *http.Request) (catalog.GroupRules, error) {
	now := a.Catalog.Current().Rules()
	var in api.GroupRules
	if err := api.ReadMany(w, r, &in); err != nil {
		return now, err
	}
	if in.By != nil {
		if !slices.Contains([]string{catalog.GroupsOurs, catalog.GroupsName, catalog.GroupsProvider, catalog.GroupsHand}, *in.By) {
			return now, bad("Choose default, alphabetical, provider or custom channel group order.")
		}
		now.By = *in.By
	}
	if in.Keys != nil {
		now.Keys = in.Keys
	}
	if in.Clean != nil {
		now.Clean = *in.Clean
	}
	if in.Strip != nil {
		now.Strip = slices.DeleteFunc(slices.Clone(in.Strip), func(s string) bool { return strings.TrimSpace(s) == "" })
	}
	if len(now.Keys) > manyChannels || len(now.Strip) > 50 || slices.ContainsFunc(now.Strip, func(s string) bool { return len(s) > 100 }) {
		return now, bad("That is too many group naming rules.")
	}
	return now, nil
}

func (a *App) putGroupRules(w http.ResponseWriter, r *http.Request, who api.Who) error {
	a.saving.Lock()
	defer a.saving.Unlock()
	rules, err := a.rules(w, r)
	if err != nil {
		return err
	}
	if err := a.cfg.Store.SetSetting(r.Context(), catalog.GroupsSetting, rules); err != nil {
		return err
	}
	if err := a.edited(r.Context()); err != nil {
		return err
	}
	return a.getGroups(w, r, who)
}

func (a *App) previewGroups(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	rules, err := a.rules(w, r)
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, a.Catalog.Browse.GroupNames(rules))
}

// items are channels as they are kept with a group.
func (a *App) items(keys []string) []store.Item {
	if keys == nil {
		return nil
	}
	now, out := a.Catalog.Current(), make([]store.Item, 0, len(keys))
	for _, k := range keys {
		it := store.Item{Key: a.Catalog.Playable().resolve(k)}
		if i, ok := now.ChannelAt(it.Key); ok {
			it.Snap = store.Snap{Kind: "channel", Title: now.Live.Plain[i].Name}
			for _, v := range now.Live.Plain[i].Variants {
				it.Snap.Sources = append(it.Snap.Sources, v.Source)
			}
		}
		out = append(out, it)
	}
	return out
}

func (a *App) putGroup(w http.ResponseWriter, r *http.Request, who api.Who) error {
	ctx, id := r.Context(), r.PathValue("id")
	var in api.GroupChange
	if err := api.ReadMany(w, r, &in); err != nil {
		return err
	}
	if in.Name != nil {
		name, err := ownName(*in.Name)
		if err != nil {
			return err
		}
		in.Name = &name
	}
	for _, k := range slices.Concat(in.Keys, in.Add, in.Remove) {
		if !strings.HasPrefix(k, "c:") || len(k) > 300 {
			return bad("A group can only contain channels.")
		}
	}
	house, own := store.IsHouseGroup(id)
	scope, away := a.Catalog.Current().ScopeOf(id), a.away(id)
	switch {
	case (id == "" || own) && (in.Name != nil && *in.Name == "" || id == "" && in.Name == nil):
		return bad("Enter a group name.")
	case len(in.Keys)+len(in.Add)+len(in.Remove) > manyChannels:
		return bad("That is too many channels for one group.")
	case id != "" && scope == nil && away == nil:
		return isGone("That group")
	case id != "" && !own && in.Keys != nil, id != "" && !own && len(in.Add)+len(in.Remove) > 0:
		return bad("This is a provider or built-in group. Copy its channels to one of your groups.")
	case in.Locked != nil && *in.Locked && (id == "mine" || id == "all"):
		return bad("You can't lock every channel. Lock a group or individual channels.")
	}
	if in.Locked != nil {
		if err := a.locking(ctx, who, *in.Locked); err != nil {
			return err
		}
	}
	if scope != nil && scope.Locked && (in.Keys != nil || len(in.Remove) > 0) { // what leaves it is open
		if err := a.keeps(who); err != nil {
			return err
		}
	}
	st := a.cfg.Store
	if in.Name != nil && scope != nil && *in.Name == scope.Was && !own {
		in.Name = new("")
	}
	if err := st.Together(ctx, func(ctx context.Context) error { // a group that is to be locked is never there without
		if id == "" || own {
			var err error
			if house, err = st.SaveHouseGroup(ctx, house, store.HouseGroupChange{Name: in.Name, Set: a.items(in.Keys), Add: a.items(in.Add), Drop: in.Remove}); err != nil {
				return err
			}
			id, in.Name = "house:"+strconv.FormatInt(house, 10), nil
		}
		if in.Name == nil && in.Locked == nil {
			return nil
		}
		return st.EditGroup(ctx, id, in.Name, in.Locked)
	}); err != nil {
		return err
	}
	if err := a.edited(ctx); err != nil {
		return err
	}
	all, err := a.Catalog.Browse.Groups(ctx, who.Viewer())
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(all.Groups, func(g api.Group) bool { return g.ID == id }); i >= 0 {
		return api.WriteJSON(w, r, http.StatusOK, all.Groups[i])
	}
	if away != nil { // it was there for as long as something was different about it
		return api.WriteJSON(w, r, http.StatusOK, api.Group{ID: id, Name: away.Name, Kind: away.Kind, Gone: true})
	}
	return isGone("That group")
}

// away is a group the house changed that is in the lists no more, nil when it is none.
func (a *App) away(id string) *catalog.LostGroup {
	lost := a.Catalog.Current().Live.Lost()
	if i := slices.IndexFunc(lost, func(g catalog.LostGroup) bool { return g.Key == id }); i >= 0 {
		return &lost[i]
	}
	return nil
}

// deleteGroup takes a group of the house away, or gives another its own name back and takes its
// lock off.
func (a *App) deleteGroup(w http.ResponseWriter, r *http.Request, who api.Who) error {
	ctx, id := r.Context(), r.PathValue("id")
	x, away := a.Catalog.Current().ScopeOf(id), a.away(id)
	if x != nil && x.Locked || away != nil && away.Locked {
		if err := a.keeps(who); err != nil {
			return err
		}
	}
	var (
		err  error
		name string
	)
	if n, own := store.IsHouseGroup(id); own {
		name, err = a.cfg.Store.DeleteHouseGroup(ctx, n, r.URL.Query().Get("stamp"))
	} else {
		err = a.cfg.Store.EditGroup(ctx, id, new(""), new(false))
	}
	if errors.Is(err, store.ErrStale) {
		return api.NotDeleted(name)
	}
	if errors.Is(err, store.ErrNotFound) {
		return isGone("That group")
	}
	if err != nil {
		return err
	}
	if err := a.edited(ctx); err != nil {
		return err
	}
	api.NoContent(w)
	return nil
}

func (a *App) sortScope(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.ScopeChoice
	if err := api.ReadMany(w, r, &in); err != nil {
		return err
	}
	if len(in.Keys) > manyChannels {
		return bad("Choose fewer channels.")
	}
	if err := a.Catalog.Browse.SortScope(r.Context(), who.Viewer(), r.PathValue("id"), in); err != nil {
		return err
	}
	a.theirs(who, "channels")
	api.NoContent(w)
	return nil
}
