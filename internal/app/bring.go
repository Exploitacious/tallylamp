package app

import (
	"cmp"
	"encoding/json"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/search"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Favorites and hidden groups from another app: a grown-up puts in what it can give, a list of
// names or numbers, an M3U playlist, or JSON, and gets back what that is here. What several channels
// could be is for them to choose, and nothing is saved before they have seen it. The text may hold
// the provider's login, in the addresses of a playlist: it is read, and neither kept nor logged.

const (
	mostBrought = 5000
	likely      = 5 // channels to choose from
)

// theirRow is one channel as another app has it.
type theirRow struct {
	name, group string
	id          int    // the provider's number of the row, 0 when it did not say
	number      int    // or a number and nothing else, which may be that, the one in the provider's list or the one here
	epg         string // its id in the guide
}

func (s theirRow) words() string {
	if n := cmp.Or(s.id, s.number); s.name == "" && n > 0 {
		return strconv.Itoa(n)
	}
	return s.name
}

// toldList is a list of them.
type toldList struct {
	name, use string // "favorites", "hidden", "list"
	rows      []theirRow
}

type told struct {
	format string
	lists  []toldList
	groups []string // that were hidden there
}

func (t *told) add(name, use string, x theirRow) {
	if x.name = strings.TrimSpace(x.name); x.name == "" && x.id == 0 && x.number == 0 {
		return
	}
	i := slices.IndexFunc(t.lists, func(l toldList) bool { return l.name == name && l.use == use })
	if i < 0 {
		i, t.lists = len(t.lists), append(t.lists, toldList{name: name, use: use})
	}
	t.lists[i].rows = append(t.lists[i].rows, x)
}

// readBrought finds out what somebody put in.
func readBrought(body string) told {
	body = strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))
	switch {
	case strings.HasPrefix(body, "{"), strings.HasPrefix(body, "["):
		var v any
		d := json.NewDecoder(strings.NewReader(body))
		d.UseNumber()
		if d.Decode(&v) == nil {
			t := told{format: "json"}
			t.json(v, "", "favorites")
			return t
		}
	case strings.Contains(body, "#EXTINF"):
		return readM3U(body)
	}
	t := told{format: "names"}
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		x := theirRow{name: line}
		if n, err := strconv.Atoi(line); err == nil && n > 0 {
			x = theirRow{number: n}
		}
		t.add("", "favorites", x)
	}
	return t
}

var m3uAttr = regexp.MustCompile(`([a-zA-Z-]+)="([^"]*)"`)

// readM3U reads a playlist. Every group in it becomes a list of its own: an app that writes its
// favorites as a playlist names them there.
func readM3U(body string) told {
	t := told{format: "m3u"}
	var x *theirRow
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#EXTINF"):
			x = &theirRow{}
			head := line
			if i := strings.LastIndexByte(line, '"'); i >= 0 { // a name may hold commas, and so may what stands in quotes
				head = line[:i+1]
				_, x.name, _ = strings.Cut(line[i+1:], ",")
			} else {
				_, x.name, _ = strings.Cut(line, ",")
			}
			for _, m := range m3uAttr.FindAllStringSubmatch(head, -1) {
				switch strings.ToLower(m[1]) {
				case "tvg-id":
					x.epg = m[2]
				case "tvg-name":
					if strings.TrimSpace(x.name) == "" {
						x.name = m[2]
					}
				case "group-title":
					x.group = m[2]
				}
			}
		case strings.HasPrefix(line, "#EXTGRP:") && x != nil && x.group == "":
			x.group = strings.TrimSpace(strings.TrimPrefix(line, "#EXTGRP:"))
		case line != "" && !strings.HasPrefix(line, "#") && x != nil:
			last := path.Base(strings.SplitN(line, "?", 2)[0])
			if n, err := strconv.Atoi(strings.TrimSuffix(last, path.Ext(last))); err == nil && n > 0 {
				x.id = n
			}
			use := "list"
			if g := text.Fold(x.group); g == "" || isFavorites(g) {
				use = "favorites"
			}
			t.add(x.group, use, *x)
			x = nil
		}
	}
	return t
}

func isFavorites(word string) bool {
	return strings.Contains(word, "favorite") || strings.Contains(word, "favourite") || word == "fav" || word == "favs"
}

// json walks through whatever shape it has: names, numbers, and things that have one, in lists
// whose keys say what they are.
func (t *told) json(v any, name, use string) {
	switch v := v.(type) {
	case string:
		t.add(name, use, theirRow{name: v})
	case json.Number:
		if n, err := v.Int64(); err == nil && n > 0 {
			t.add(name, use, theirRow{number: int(n)})
		}
	case []any:
		for _, x := range v {
			t.json(x, name, use)
		}
	case map[string]any:
		word := func(keys ...string) string {
			for _, k := range keys {
				switch x := v[k].(type) {
				case string:
					return x
				case json.Number:
					return x.String()
				}
			}
			return ""
		}
		title := word("name", "title", "channel", "channelName", "channel_name", "tvg_name", "tvg-name")
		var lists []any
		for _, k := range []string{"channels", "items", "keys", "list"} {
			if l, ok := v[k].([]any); ok {
				lists = append(lists, l)
			}
		}
		if len(lists) > 0 { // a named list
			for _, l := range lists {
				if use = "list"; title == "" || isFavorites(text.Fold(title)) {
					use = "favorites"
				}
				t.json(l, title, use)
			}
			return
		}
		id, _ := strconv.Atoi(word("stream_id", "streamId"))
		number, err := strconv.Atoi(word("id", "channel_id")) // the app's own, or the provider's: a name says more
		if title != "" || id > 0 || err == nil && len(v) <= 3 {
			if yes, _ := v["hidden"].(bool); yes {
				use, name = "hidden", ""
			}
			t.add(name, use, theirRow{name: title, id: max(id, 0), number: max(number, 0), epg: word("tvg_id", "tvg-id", "epg_channel_id"), group: word("group", "category", "group_title")})
			return
		}
		for _, k := range slices.Sorted(mapKeys(v)) {
			switch f := text.Glue(text.Fold(k)); {
			case strings.Contains(f, "hidden") && strings.Contains(f, "group"), strings.Contains(f, "hidden") && strings.Contains(f, "categor"):
				var g told
				g.json(v[k], "", "hidden")
				for _, l := range g.lists {
					for _, x := range l.rows {
						t.groups = append(t.groups, x.words())
					}
				}
			case strings.Contains(f, "hidden"):
				t.json(v[k], "", "hidden")
			case isFavorites(f):
				t.json(v[k], "", "favorites")
			case isList(v[k]):
				t.json(v[k], k, "list")
			case isMap(v[k]):
				t.json(v[k], name, use)
			}
		}
	}
}

func isList(v any) bool { _, ok := v.([]any); return ok }
func isMap(v any) bool  { _, ok := v.(map[string]any); return ok }

func mapKeys(m map[string]any) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// matcher finds channels by what another app calls them.
type matcher struct {
	s      *catalog.Snapshot
	raw    map[string][]int // by the name of a row, letters and digits only
	name   map[string][]int // by the clean name
	epg    map[string][]int
	parsed map[string]string // a name, and the key the curator would give it
	listed map[int][]int     // by the number a row has in the provider's list
	card   func(i int) api.Card
	now    time.Time
	// strange: the rows are numbered some other way than here, as an app has them that goes to the provider past
	// Dispatcharr. Then a number says nothing.
	strange bool
}

func (a *App) newMatcher(t told, card func(i int) api.Card) *matcher {
	s := a.Catalog.Current()
	m := &matcher{s: s, raw: map[string][]int{}, name: map[string][]int{}, epg: map[string][]int{}, parsed: map[string]string{}, listed: s.ListNumbers(), card: card, now: time.Now()}
	put := func(to map[string][]int, k string, i int) {
		if k != "" && !slices.Contains(to[k], i) {
			to[k] = append(to[k], i)
		}
	}
	for i := range s.Live.Plain {
		c := &s.Live.Plain[i]
		put(m.name, text.Glue(text.Fold(c.Name)), i)
		put(m.name, text.Glue(text.Fold(s.Live.Channels[i].Name)), i)
		put(m.name, text.Glue(text.Fold(c.Call)), i)
		for _, x := range c.Aliases {
			put(m.name, text.Glue(text.Fold(x)), i)
		}
		for _, v := range c.Variants {
			put(m.raw, text.Glue(text.Fold(v.RawName)), i)
			put(m.epg, v.EPGID, i)
		}
	}
	// What the curator makes of a provider's name it makes of the same name from elsewhere too.
	var rows []model.RawLive
	cats, at := []model.RawCategory{}, map[string]string{}
	for _, l := range t.lists {
		for _, x := range l.rows {
			if at[x.group] == "" {
				at[x.group] = strconv.Itoa(len(cats) + 1)
				cats = append(cats, model.RawCategory{ID: at[x.group], Name: x.group})
			}
			if x.name != "" {
				rows = append(rows, model.RawLive{ID: len(rows) + 1, Name: x.name, CategoryIDs: []string{at[x.group]}})
			}
		}
	}
	out := curate.Run(curate.Input{Live: rows, LiveCategories: cats, Now: m.now, Zone: s.Settings.Zone,
		Settings: curate.Settings{Languages: s.Settings.Languages, Countries: s.Settings.Countries, Market: s.Settings.Market}})
	for i, r := range rows {
		m.parsed[r.Name+"\n"+cats[atoi(r.CategoryIDs[0])-1].Name] = out.Rows[model.SourceID("live:"+strconv.Itoa(i+1))]
	}
	same, other := 0, 0
	for _, l := range t.lists {
		for _, x := range l.rows {
			row, numbered := m.row(x.id)
			if named, ok := m.named(x); ok && numbered {
				if named == row {
					same++
				} else {
					other++
				}
			}
		}
	}
	m.strange = other >= fewOdd && other >= 4*same
	return m
}

// fewOdd is how many rows have to be somebody else's by their number before that is taken for the rule. Fewer are the
// provider's own doing, or a mistake, and somebody looks at each.
const fewOdd = 5

// row is the channel with a provider's number of a row.
func (m *matcher) row(id int) (int, bool) {
	if key, ok := m.s.KeyOf(model.SourceID("live:" + strconv.Itoa(id))); ok && id > 0 && !m.strange {
		return m.s.ChannelAt(key)
	}
	return 0, false
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// named is the channel that a row of another app is by its name, when that leaves no doubt: it is the name of one row here, or of one
// channel in the household's countries. One and the same name twice is told apart by the number.
func (m *matcher) named(x theirRow) (int, bool) {
	if x.name == "" {
		return 0, false
	}
	rows := m.raw[text.Glue(text.Fold(x.name))]
	if len(rows) == 1 {
		return rows[0], true
	}
	if i, ok := m.row(x.id); ok && slices.Contains(rows, i) {
		return i, true
	}
	key := m.parsed[x.name+"\n"+x.group]
	if i, ok := m.s.ChannelAt(key); ok && !strings.HasPrefix(key, "c:int:") {
		return i, true
	}
	if home := m.home(m.like(x)); len(home) == 1 && (!strings.HasPrefix(key, "c:") || strings.HasPrefix(key, "c:int:")) {
		return home[0], true
	}
	return 0, false
}

// like are the channels that go by a name that says no country: several, or one.
func (m *matcher) like(x theirRow) []int {
	names := slices.Clone(m.name[text.Glue(text.Fold(x.name))])
	key := m.parsed[x.name+"\n"+x.group]
	if _, slug, ok := strings.Cut(strings.TrimPrefix(key, "c:"), ":"); ok {
		for _, c := range m.s.Settings.Countries {
			if i, ok := m.s.ChannelAt("c:" + strings.ToLower(c) + ":" + slug); ok && !slices.Contains(names, i) {
				names = append(names, i)
			}
		}
		if i, ok := m.s.ChannelAt(key); ok && !slices.Contains(names, i) {
			names = append(names, i)
		}
	}
	return names
}

func (m *matcher) home(names []int) []int {
	return slices.DeleteFunc(slices.Clone(names), func(i int) bool { return !slices.Contains(m.s.Settings.Countries, m.s.Live.Channels[i].Country) })
}

// find says what a channel of another app is here. It is sure when its name says so and its number says nothing
// else. What could be several things is for somebody to choose, likeliest first.
func (m *matcher) find(x theirRow) api.BroughtRow {
	out := api.BroughtRow{Said: x.words(), How: "none"}
	sure := func(i int) api.BroughtRow {
		out.How, out.Key, out.Cards = "sure", m.s.Live.Channels[i].Key, []api.Card{m.card(i)}
		return out
	}
	of := func(guess ...int) api.BroughtRow {
		seen := map[int]bool{}
		for _, i := range guess {
			if !seen[i] && len(out.Cards) < likely {
				seen[i] = true
				out.Cards = append(out.Cards, m.card(i))
			}
		}
		if len(out.Cards) > 0 {
			out.How = "unsure"
		}
		return out
	}
	row, numbered := m.row(x.id)
	if x.name == "" && x.id > 0 {
		if numbered {
			return sure(row) // the row itself, as a playlist or a list of rows names it
		}
		return out
	}
	if x.name == "" {
		return m.number(x.number, sure, of)
	}
	named, ok := m.named(x)
	switch {
	case ok && (!numbered || row == named):
		return sure(named)
	case ok:
		return of(named, row)
	}
	like := m.like(x)
	guess := slices.Concat(m.home(like), like, m.raw[text.Glue(text.Fold(x.name))])
	if numbered {
		guess = append(guess, row)
	}
	guess = append(guess, m.epg[x.epg]...)
	if len(guess) < likely {
		for _, g := range m.s.Index().Query(x.name, search.Options{Now: m.now, Limit: likely, All: true}).Groups {
			for _, h := range g.Hits {
				if i, ok := m.s.ChannelAt(h.Key); ok && h.Kind == search.Channel {
					guess = append(guess, i)
				}
			}
		}
	}
	return of(guess...)
}

// number reads a number with nothing beside it: what somebody typed is most likely the one a channel has here, or had in the
// app they come from, which is the one in the provider's list. A file may also mean the row. Where these are different channels only
// the one who typed it knows; and where nothing here has the number, one reading alone is no more than a guess.
func (m *matcher) number(n int, sure func(int) api.BroughtRow, of func(...int) api.BroughtRow) api.BroughtRow {
	var all []int
	here, ok := m.s.Numbered(n)
	if ok {
		all = append(all, here)
	}
	theirs := m.listed[n]
	all = append(all, theirs...)
	row, numbered := m.row(n)
	if numbered {
		all = append(all, row)
	}
	if len(all) > 0 && (ok || len(theirs) > 0 && numbered) && !slices.ContainsFunc(all, func(i int) bool { return i != all[0] }) {
		return sure(all[0])
	}
	return of(all...)
}

// group finds one of the provider's groups by its name.
func (m *matcher) group(name string) api.BroughtRow {
	out := api.BroughtRow{Said: name, How: "none"}
	want := text.Glue(text.Fold(name))
	var same, near []api.Card
	for i := range m.s.Live.Scopes {
		x := &m.s.Live.Scopes[i]
		if x.Kind != "group" || want == "" {
			continue
		}
		card := api.Card{Key: x.ID, Kind: "group", Title: x.Was}
		switch was, now := text.Glue(text.Fold(x.Was)), text.Glue(text.Fold(x.Name)); {
		case was == want:
			same = append(same, card)
		case now == want, strings.Contains(was, want), len(was) > 3 && strings.Contains(want, was):
			near = append(near, card)
		}
	}
	switch {
	case len(same) == 1:
		out.How, out.Key, out.Cards = "sure", same[0].Key, same
	case len(same)+len(near) > 0:
		all := slices.Concat(same, near)
		out.How, out.Cards = "unsure", all[:min(len(all), likely)]
	}
	return out
}

func (a *App) matchBrought(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	var in api.BringRequest
	if err := api.ReadMany(w, r, &in); err != nil {
		return err
	}
	t := readBrought(in.Text)
	n := len(t.groups)
	for _, l := range t.lists {
		n += len(l.rows)
	}
	switch {
	case n == 0:
		return bad("There is no channel in that. Paste names or numbers, one a line, an M3U playlist, or JSON.")
	case n > mostBrought:
		return bad("That is more than 5,000 channels. Bring only what you want to keep.")
	}
	s := a.Catalog.Current()
	m := a.newMatcher(t, func(i int) api.Card {
		c := &s.Live.Channels[i]
		card := api.Card{Key: c.Key, Kind: "channel", Title: c.Name, Number: c.Number, Logo: c.LogoID, Hue: c.Hue, Sub: cmp.Or(c.Market, catalog.CountryName(c.Country))}
		return card
	})
	out := api.BringMatch{Format: t.format, Lists: []api.BroughtSet{}, Groups: []api.BroughtRow{}}
	for _, l := range t.lists {
		set := api.BroughtSet{Name: l.name, For: l.use, Rows: []api.BroughtRow{}}
		had := map[string]bool{}
		for _, x := range l.rows {
			row := m.find(x)
			if row.Key != "" && had[row.Key] {
				continue // two of their rows are versions of one channel here
			}
			had[row.Key] = true
			set.Rows = append(set.Rows, row)
		}
		out.Lists = append(out.Lists, set)
	}
	for _, g := range t.groups {
		out.Groups = append(out.Groups, m.group(g))
	}
	return api.WriteJSON(w, r, http.StatusOK, out)
}

func (a *App) bring(w http.ResponseWriter, r *http.Request, who api.Who) error {
	var in api.Brought
	if err := api.ReadMany(w, r, &in); err != nil {
		return err
	}
	in.Profile = cmp.Or(in.Profile, who.Profile.ID)
	if _, err := a.cfg.Store.Profile(r.Context(), in.Profile); err != nil {
		return isGone("That person")
	}
	n := len(in.Favorites) + len(in.Hidden)
	b := store.Brought{Favorites: a.items(in.Favorites), Hidden: a.items(in.Hidden)}
	for _, l := range in.Lists {
		name, err := ownName(l.Name)
		if err != nil {
			return err
		}
		if name == "" {
			return bad("Give the list a name.")
		}
		n += len(l.Keys)
		b.Lists = append(b.Lists, store.List{Name: name, Items: a.items(l.Keys)})
		in.Favorites = append(in.Favorites, l.Keys...)
	}
	if n == 0 || n > mostBrought {
		return bad("Choose what to bring, 5,000 channels at most.")
	}
	for _, k := range slices.Concat(in.Favorites, in.Hidden) {
		if !strings.HasPrefix(k, "c:") && !(strings.HasPrefix(k, "group:") && slices.Contains(in.Hidden, k)) || len(k) > 300 {
			return bad("Only channels and groups can be brought along.")
		}
	}
	if err := a.cfg.Store.Bring(r.Context(), in.Profile, b); err != nil {
		return err
	}
	for _, what := range []string{"favorites", "hidden", "lists"} {
		a.hub.ToProfile(in.Profile, who.Screen.ID, "changed", api.Changed{What: what})
	}
	api.NoContent(w)
	return nil
}
