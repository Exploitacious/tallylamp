package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
	"github.com/Exploitacious/tallylamp/internal/push"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

const storeWait = 5 * time.Second

// hub delivers what the player says to the screens.
type hub struct {
	*api.Hub
	st  *store.Store
	log *slog.Logger
	out *push.Service // nil: nobody outside is told
}

var (
	_ play.Hub    = hub{}
	_ play.Caller = hub{}
)

// Send implements play.Hub. What describes this moment (the lamp, a step of a tune, an
// open question, remote control) is not kept for a screen that comes back: it gets the state of
// things as it connects, and an older one after that would be wrong.
func (h hub) Send(screen, event string, data any) {
	switch event {
	case "line", "stage", "prompt", "unprompt", "command":
		h.Now(screen, event, data)
	default:
		h.ToScreen(screen, event, data)
	}
	// "We'll tell you when it's free" is a promise, also to somebody who has closed the app.
	n, ok := data.(api.Notice)
	if !ok || h.out == nil || n.Action == nil || n.Action.Target == nil || h.Hub.Online(screen) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeWait)
	defer cancel()
	title, body, _ := strings.Cut(n.Say, ". ")
	h.out.ToScreen(ctx, screen, push.Note{Title: title, Body: body, Path: "watch/" + n.Action.Target.Key, Tag: "promise", Until: time.Now().Add(time.Hour)})
}

// CallAdults implements play.Caller.
func (h hub) CallAdults(ctx context.Context, say func(profile string) (title, body string), until time.Time) int {
	if h.out == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, storeWait)
	defer cancel()
	people, err := h.st.Profiles(ctx)
	if err != nil {
		h.log.Error("app: reading who is a grown-up", "error", err)
		return 0
	}
	n := 0
	for _, p := range people {
		if p.Kind == store.Adult {
			title, body := say(p.ID) // each as they read a clock
			n += h.out.ToProfile(ctx, p.ID, push.Note{Title: title, Body: body, Tag: "question", Until: until})
		}
	}
	return n
}

// Online implements play.Hub.
func (h hub) Online() []model.Viewer {
	ctx, cancel := context.WithTimeout(context.Background(), storeWait)
	defer cancel()
	var out []model.Viewer
	for _, l := range h.Listening() {
		if l.Profile == "" {
			continue
		}
		d, err := h.st.Device(ctx, l.Screen)
		if err != nil {
			h.missing(err)
			continue
		}
		p, err := h.st.Profile(ctx, l.Profile)
		if err != nil {
			h.missing(err)
			continue
		}
		out = append(out, h.viewer(d, p, l.Adult))
	}
	return out
}

// viewer is somebody on a screen as the player names people.
func (h hub) viewer(d store.Device, p store.Profile, adult bool) model.Viewer {
	v := model.Viewer{Profile: p.ID, Name: p.Name, Screen: d.ID, Where: d.Name, Adult: adult, First: d.First, Private: d.Private && adult}
	v.Shut, v.Opened = auth.Shut(d, adult, time.Now())
	return v
}

// missing: somebody who signed out a moment ago is no trouble.
func (h hub) missing(err error) {
	if !errors.Is(err, store.ErrNotFound) {
		h.log.Error("app: reading who is on a screen", "error", err)
	}
}

// ---- the house log, and what other apps' devices are called ----

// logLine keeps every change of hands: who had the line, with what, and why it ended.
func (p *Playback) logLine(ctx context.Context) {
	var last string // what it was on
	var id int64
	var on watchers
	seen := map[string]time.Time{}
	save := func(what string, fn func(context.Context) error) {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeWait)
		defer cancel()
		if err := fn(c); err != nil && !errors.Is(err, store.ErrNotFound) {
			p.log.Error("app: the house log", "doing", what, "error", err)
		}
	}
	end := func(why, after string) {
		if id != 0 {
			save("ending an entry", func(c context.Context) error { return p.c.Store.EndLine(c, id, time.Now().Unix(), why, after) })
			id = 0
		}
	}
	for ctx.Err() == nil {
		changed := p.line.Changed()
		st := p.line.Status()
		p.seeDevices(ctx, st, seen, save)
		now := holding(st)
		switch {
		case st.Use.Glance: // hundreds of them a night, a few seconds each: nobody asks who had the line then
			now = ""
		case st.Grant != "" && len(st.Use.Viewers) == 0 && st.Use.Use != model.UseRecording && st.Use.Use != model.UseFetch:
			// Ours with nobody on it is being let go: the end of the stretch before, and none of its own. A recording that
			// was stopped leaves the line so for a moment, and why it ended is said when the line is free.
			now = last
		}
		switch {
		case now != last:
			end(whyEnded(st), cameAfter(st))
			if last = now; now != "" {
				on = watchers{}
				on.add(st.Use)
				e := entry(st.Use, on)
				save("beginning an entry", func(c context.Context) (err error) { id, err = p.c.Store.LogLine(c, e); return err })
			}
			p.c.Hub.Broadcast("changed", api.Changed{What: "screens"}) // what they play has changed too
		case id != 0 && on.add(st.Use):
			e := entry(st.Use, on)
			save("adding to an entry", func(c context.Context) error { return p.c.Store.JoinLine(c, id, e.Who, e.Where) })
		}
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
	end("Tallylamp was stopped", "")
}

// holding tells one stretch of the line from the next. People who join or leave do not end
// one, a channel that is opened again is the same one, and so is what the TV and a screen
// here share, whoever of them began it and whoever stays.
func holding(st model.LineStatus) string {
	use := st.Use
	kind, app := string(use.Use), ""
	switch {
	case use.Use == "":
		return ""
	case use.Source == "" && use.External != nil:
		app = use.External.Client // nothing tells what it is, only whose
	case use.Use == model.UseExternal || use.Use == model.UseLive || use.Use == model.UseFilm:
		kind = "watching"
	}
	if use.Private {
		kind += " privately" // an entry of its own, which does not say what
	}
	return strings.Join([]string{app, kind, string(use.Source), use.Title}, "\n")
}

// watchers is everybody who was there during one stretch.
type watchers struct{ people, apps, where []string }

// add says whether somebody is new.
func (w *watchers) add(use model.LineUse) (more bool) {
	to := func(list *[]string, name string) {
		if name != "" && !slices.Contains(*list, name) {
			*list, more = append(*list, name), true
		}
	}
	for _, v := range use.Viewers {
		switch {
		case v.Private && !use.Private:
			continue // watching privately beside others: what they are on is not theirs to be named with
		case v.External:
			to(&w.apps, v.Name)
			continue
		case v.Adult: // "Theo's tablet" would be a name too
			to(&w.where, v.Where)
		}
		to(&w.people, inLog(v))
	}
	return more
}

// names is everybody in one breath: "Sam, Kids and the living room TV".
func (w watchers) names() string {
	all := slices.Clone(w.people)
	for _, a := range w.apps {
		if len(all) > 0 {
			a = text.InSentence(a)
		}
		all = append(all, a)
	}
	if n := len(all); n > 1 {
		return strings.Join(all[:n-1], ", ") + " and " + all[n-1]
	}
	return strings.Join(all, "")
}

// kids is what every child goes by in the house log. It settles arguments between grown-ups;
// it is no record of what a child does.
const kids = "Children"

func inLog(v model.Viewer) string {
	if v.Adult || v.External {
		return v.Name
	}
	return kids
}

func entry(use model.LineUse, on watchers) store.LineEntry {
	e := store.LineEntry{
		At: use.Since.Unix(), Who: on.names(), Where: strings.Join(on.where, ", "), What: use.Title, Key: use.Key, Channel: use.Channel,
		// What cannot be looked up cannot be checked for a child either.
		Adult: use.Key == "",
	}
	if use.Private {
		e.What, e.Key, e.Channel, e.Adult = "Something private", "", "", true
	}
	switch use.Use {
	case model.UseFetch:
		e.Who = "Tallylamp"
		e.Why = "Saved for later"
	case model.UseRecording:
		e.Who = "Recording"
	}
	return e
}

// cameAfter is the key of what whyEnded names, a game by the channel it is on: its own is good for a day.
func cameAfter(st model.LineStatus) string {
	if len(st.Ended) == 0 {
		return ""
	}
	c := st.Ended[len(st.Ended)-1].For
	if c.Who.Private {
		return ""
	}
	return cmp.Or(c.Channel, c.Key)
}

func whyEnded(st model.LineStatus) string {
	if len(st.Ended) == 0 {
		return ""
	}
	e := st.Ended[len(st.Ended)-1]
	switch {
	case time.Since(e.At) > 10*time.Second:
		return "" // it was let go, not taken
	case e.To != nil:
		return e.To.Client + " started streaming"
	case e.For.Priority == model.PriPerson && e.For.Who.Private:
		return inLog(e.By) + " switched to something private"
	case e.For.Priority == model.PriPerson && e.For.Title != "":
		return inLog(e.By) + " switched to " + e.For.Title
	case e.For.Priority == model.PriRecording && e.For.Title != "":
		return "A recording started"
	}
	why, _, _ := strings.Cut(e.Reason, ". ") // the rest is about somebody's place
	return why
}

// seeDevices notes the addresses other apps come from, so that an adult can say in the
// settings which one is the living room TV.
func (p *Playback) seeDevices(ctx context.Context, st model.LineStatus, seen map[string]time.Time, save func(string, func(context.Context) error)) {
	now := time.Now()
	for _, u := range st.Others {
		if u.Addr == "" || now.Sub(seen[u.Addr]) < time.Hour {
			continue
		}
		seen[u.Addr] = now
		p.othersSeen.Store(true)
		save("noting a device", func(c context.Context) error { return p.c.Store.SeeDevice(c, u.Addr, now.Unix()) })
	}
}

// unnamed: a device nobody has named, and nobody was asked about.
func (p *Playback) unnamed(addr string) bool {
	s := p.settled.Load()
	return s != nil && addr != "" && !(*s)[addr]
}

// nameDevices tells the engine adapter what the household calls the other devices.
func (p *Playback) nameDevices(ctx context.Context) {
	c := p.room.now.Load()
	if c == nil || c.engine == nil {
		return
	}
	names, err := p.c.Store.DeviceNames(ctx)
	if err != nil {
		p.log.Error("app: reading device names", "error", err)
		return
	}
	if len(names) > 0 {
		p.othersSeen.Store(true)
	}
	byAddr, settled := map[string]string{}, map[string]bool{}
	for _, n := range names {
		if n.Name != "" {
			byAddr[n.Addr] = n.Name
		}
		settled[n.Addr] = n.Name != "" || n.Asked
	}
	p.settled.Store(&settled)
	c.engine.SetNames(byAddr)
}
