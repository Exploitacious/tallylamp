package app

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// ReadHouse is the household's settings over the usual ones, without what is only
// known at run time: the connection, the disk and what the lists hold.
func ReadHouse(ctx context.Context, st *store.Store) (api.House, error) {
	h := api.House{Languages: []string{"en"}, ReelHours: 4, ReelGB: 40, FilmGB: 100, AwayKbps: 5000,
		FetchWhen: "free", FetchFrom: 2, FetchTo: 6, PadStart: 1, PadStop: 5, Details: true}
	if _, err := st.Setting(ctx, api.HouseSetting, &h); err != nil {
		return h, fmt.Errorf("app: reading the household's settings: %w", err)
	}
	if h.Zone == "" {
		h.Zone = localZone()
	}
	if len(h.Countries) == 0 {
		h.Countries = homeCountries(h.Zone)
	}
	return h, nil
}

// localZone is this machine's time zone by its name. "Local" is not one: a browser
// could make nothing of it.
func localZone() string {
	if name := time.Local.String(); name != "Local" {
		return name // TZ is set
	}
	if to, err := os.Readlink("/etc/localtime"); err == nil {
		if _, name, ok := strings.Cut(to, "zoneinfo/"); ok {
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	return "UTC"
}

// zoneOf is a household's time zone.
func zoneOf(h *api.House) *time.Location {
	if z, err := time.LoadLocation(h.Zone); err == nil {
		return z
	}
	return time.Local // it was checked when it was saved; the clock of this machine is next best
}

// homeCountries guesses whose channels a household wants from where its clock says
// it lives, until somebody says otherwise.
func homeCountries(zone string) []string {
	switch {
	case zone == "Europe/London", zone == "Europe/Belfast", zone == "GB":
		return []string{"UK"}
	case zone == "Europe/Dublin":
		return []string{"IE", "UK"}
	case slices.Contains([]string{"America/Toronto", "America/Vancouver", "America/Edmonton", "America/Winnipeg", "America/Halifax", "America/Regina",
		"America/St_Johns", "America/Montreal", "America/Moncton"}, zone), strings.HasPrefix(zone, "Canada/"):
		return []string{"CA", "US"}
	case strings.HasPrefix(zone, "Australia/"):
		return []string{"AU"}
	}
	for z, c := range map[string]string{"Europe/Paris": "FR", "Europe/Berlin": "DE", "Europe/Rome": "IT", "Europe/Madrid": "ES", "Europe/Lisbon": "PT",
		"Europe/Amsterdam": "NL", "Europe/Warsaw": "PL", "Europe/Stockholm": "SE", "Europe/Athens": "GR", "Europe/Istanbul": "TR", "Pacific/Auckland": "NZ"} {
		if zone == z {
			return []string{c}
		}
	}
	return []string{"US"}
}

func catalogSettings(st *store.Store) func(context.Context) (catalog.Settings, error) {
	return func(ctx context.Context) (catalog.Settings, error) {
		h, err := ReadHouse(ctx, st)
		if err != nil {
			return catalog.Settings{}, err
		}
		return catalog.Settings{Languages: h.Languages, Countries: h.Countries, Market: h.Market, Zone: zoneOf(&h), Details: h.Details, Numbers: h.Numbers}, nil
	}
}

// readHouse is the settings page: what is set, and what there is to choose from.
func (a *App) readHouse(ctx context.Context) (api.House, error) {
	h, err := ReadHouse(ctx, a.cfg.Store)
	if err != nil {
		return h, err
	}
	names, err := a.cfg.Store.DeviceNames(ctx)
	if err != nil {
		return h, err
	}
	h.PasswordSetBy, h.Ear, h.Expires, h.Connections = "", "", 0, a.Playback.SubscriptionConnections()
	if ends := a.Playback.SubscriptionEnds(); !ends.IsZero() {
		h.Expires = ends.Unix()
	}
	if why := a.ear.Load(); why != nil {
		h.Ear = *why
	}
	if a.cfg.PasswordSet {
		h.PasswordSetBy = "TALLYLAMP_PASSWORD"
	}
	h.Names = []api.DeviceName{}
	for _, n := range names {
		h.Names = append(h.Names, api.DeviceName{Addr: n.Addr, Name: n.Name, Seen: n.Seen})
	}
	src, ok, err := a.cfg.Store.Source(ctx)
	if err != nil {
		return h, err
	}
	if ok {
		h.Source = api.SourceSettings{URL: src.URL, Username: src.Username, AdminURL: src.AdminURL, HasAdmin: src.AdminKey != "",
			TVUsername: src.TVUsername, HasTV: src.TVUsername != "" && src.TVPassword != ""}
		h.Source.TVProblem = a.Playback.tvProblem()
		h.Source.Files = a.Playback.filesFrom()
		for _, v := range a.cfg.Engine.Vars() {
			if v.Value != "" {
				h.Source.Env = append(h.Source.Env, v.Field)
			}
		}
	}
	now := a.Catalog.Current()
	for _, m := range now.Live.Markets {
		h.Markets = append(h.Markets, api.Facet{ID: m.Name, Name: m.Name, Count: m.Channels})
	}
	languages, countries := now.Found()
	for _, l := range languages {
		h.LanguagesFound = append(h.LanguagesFound, api.Facet{ID: l.ID, Name: l.Name, Count: l.N})
	}
	for _, l := range countries {
		h.CountriesFound = append(h.CountriesFound, api.Facet{ID: l.ID, Name: l.Name, Count: l.N})
	}
	h.Disk, err = a.Playback.disk()
	return h, err
}

func (a *App) getHouse(w http.ResponseWriter, r *http.Request, _ api.Who) error {
	h, err := a.readHouse(r.Context())
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, h)
}

// putHouse saves the settings page. Fields that are left out stay as they are, and so
// do secrets that are left empty.
func (a *App) putHouse(w http.ResponseWriter, r *http.Request, who api.Who) error {
	ctx, st := r.Context(), a.cfg.Store
	a.saving.Lock() // two halves of one page saved at once must not undo each other
	defer a.saving.Unlock()
	old, err := ReadHouse(ctx, st)
	if err != nil {
		return err
	}
	in := old // lists get their own memory below: decoding may write into old's
	in.Languages, in.Countries = slices.Clone(old.Languages), slices.Clone(old.Countries)
	if err := api.ReadJSON(w, r, &in); err != nil {
		return err
	}
	if err := checkHouse(&in); err != nil {
		return err
	}
	if !slices.Equal(old.Countries, in.Countries) { // which channels are in "News" goes by them, and so does its lock
		if err := a.keeps(who); err != nil {
			return err
		}
	}
	saved, had, err := st.Source(ctx)
	if err != nil {
		return err
	}
	src := saved
	if in.Source.URL != "" { // only a page that shows the source sends it
		if src, err = api.SourceOf(in.Source); err != nil {
			return err
		}
		if had {
			src = api.WithSaved(src, saved)
		}
		if src.Username == "" || src.Password == "" {
			return bad("Enter the provider username and password.")
		}
		if stays, _ := overlaid(src, a.cfg.Engine); stays != src {
			return bad("This is set on the server (" + strings.Join(differs(src, a.cfg.Engine), ", ") + "). Change it there and restart Tallylamp.")
		}
		a.homes.again(src.URL)
	}
	if in.Names != nil {
		if err := saveNames(ctx, st, in.Names); err != nil {
			return err
		}
	}
	// A new number of days counts from now, so that nothing goes the moment somebody chooses it.
	if in.RecordSince = old.RecordSince; in.RecordDays != old.RecordDays {
		in.RecordSince = time.Now().Unix()
	}
	keep := in
	keep.Source, keep.Disk, keep.PasswordSetBy, keep.Ear, keep.Expires, keep.Connections = api.SourceSettings{}, api.Disk{}, "", "", 0, 0
	keep.Names, keep.Markets, keep.LanguagesFound, keep.CountriesFound = nil, nil, nil, nil
	if err := st.SetSetting(ctx, api.HouseSetting, keep); err != nil {
		return err
	}
	if src != saved {
		if err := st.SetSource(ctx, src); err != nil {
			return err
		}
		if err := a.connect(ctx, src); err != nil {
			return err
		}
	} else if !slices.Equal(old.Languages, in.Languages) || !slices.Equal(old.Countries, in.Countries) || old.Market != in.Market || old.Zone != in.Zone || old.Details != in.Details || old.Numbers != in.Numbers {
		a.Catalog.Rebuild()
	}
	a.Playback.settings(ctx, keep)
	// A page left open elsewhere would otherwise go on from the old values, and put them back.
	a.hub.ToAdults("changed", api.Changed{What: "house"})
	now, err := a.readHouse(ctx)
	if err != nil {
		return err
	}
	return api.WriteJSON(w, r, http.StatusOK, now)
}

// differs names what somebody wants to change that the environment has set.
func differs(src store.Source, env config.Engine) []string {
	var out []string
	theirs := config.Engine(src).Vars()
	for i, v := range env.Vars() {
		if v.Value != "" && theirs[i].Value != v.Value {
			out = append(out, v.Name)
		}
	}
	return out
}

func (a *App) refresh(w http.ResponseWriter, _ *http.Request, _ api.Who) error {
	a.Catalog.Refresh()
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func bad(message string) error {
	return &api.Fail{Status: http.StatusBadRequest, Code: "bad_request", Message: message}
}

// checkHouse refuses settings that make no sense, and brings codes into one spelling.
func checkHouse(h *api.House) error {
	code := func(s string, least, most int) bool {
		return len(s) >= least && len(s) <= most && !strings.ContainsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') })
	}
	for i, l := range h.Languages {
		h.Languages[i] = strings.ToLower(l)
	}
	for i, l := range h.Countries {
		h.Countries[i] = strings.ToUpper(l)
	}
	switch {
	case len(h.Languages) == 0 || len(h.Languages) > 20 || slices.ContainsFunc(h.Languages, func(l string) bool { return !code(l, 2, 3) }):
		return bad("Choose at least one language.")
	case len(h.Countries) == 0 || len(h.Countries) > 100 || slices.ContainsFunc(h.Countries, func(l string) bool { return !code(l, 2, 4) }):
		return bad("Choose at least one country.")
	case h.Numbers != "" && h.Numbers != catalog.NumbersProvider:
		return bad("Choose Tallylamp or provider channel numbers.")
	case len(h.Market) > 100:
		return bad("Choose a city from the list.")
	case h.ReelHours < 1 || h.ReelHours > 48:
		return bad("Keep live TV for 1 to 48 hours.")
	case h.ReelGB < 2 || h.ReelGB > 20_000 || h.FilmGB < 5 || h.FilmGB > 100_000:
		return bad("Give live TV at least 2 GB and movies at least 5 GB.")
	case h.AwayKbps != 0 && (h.AwayKbps < 300 || h.AwayKbps > 100_000):
		return bad("Set the away-from-home limit to at least 300 kbps, or 0 for no limit.")
	case !slices.Contains([]string{"free", "hours", "never"}, h.FetchWhen):
		return bad("Save movies when nothing is streaming, during set hours or never.")
	case h.FetchFrom < 0 || h.FetchFrom > 23 || h.FetchTo < 0 || h.FetchTo > 23:
		return bad("Choose an hour from 0 to 23.")
	case h.RecordDays < 0 || h.RecordDays > 3650:
		return bad("Set how many days to keep recordings, or 0 to keep them until deleted.")
	case h.PadStart < 0 || h.PadStart > 60 || h.PadStop < 0 || h.PadStop > 180:
		return bad("Recordings can start up to 60 minutes early and end up to 180 minutes late.")
	case len(h.Names) > 200:
		return bad("Too many devices.")
	}
	if _, err := time.LoadLocation(h.Zone); err != nil || h.Zone == "" || h.Zone == "Local" {
		return bad("Unknown time zone. Use a name like America/New_York.")
	}
	for _, n := range h.Names {
		if _, err := netip.ParseAddr(n.Addr); err != nil {
			return bad("A device is named by its network address.")
		}
		if len(n.Name) > 60 {
			return bad("That device name is too long.")
		}
	}
	return nil
}

// saveNames makes the names of other apps' devices these. One without a name stays
// in the list to be named; one that is not in it any more is forgotten.
func saveNames(ctx context.Context, st *store.Store, names []api.DeviceName) error {
	old, err := st.DeviceNames(ctx)
	if err != nil {
		return err
	}
	was := map[string]store.DeviceName{}
	for _, o := range old {
		was[o.Addr] = o
	}
	for _, n := range names {
		o := was[n.Addr]
		delete(was, n.Addr)
		name := strings.TrimSpace(n.Name)
		if name == o.Name {
			continue
		}
		if err := st.SetDeviceName(ctx, n.Addr, name, 0); err != nil {
			return err
		}
		if name == "" {
			if err := st.SeeDevice(ctx, n.Addr, o.Seen); err != nil {
				return err
			}
		}
	}
	for addr := range was {
		if err := st.SetDeviceName(ctx, addr, "", 0); err != nil {
			return err
		}
	}
	return nil
}
