// Package listings brings in program guides beside the provider's own: public XMLTV files
// that reach days ahead, with episodes, categories and ratings. It fetches them politely,
// finds out which of a guide's channels is which of ours, and hands over the programs of
// those. Names prove little, so wherever the provider's guide covers the same hours, the
// two are held against each other, and a person can overrule any of it.
package listings

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	mrand "math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/netguard"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// Config is what New needs.
type Config struct {
	Store *store.Store
	Log   *slog.Logger
	Dir   string // where the files are kept
	Agent string // how requests introduce themselves
	// Catalog is asked what there is to match with.
	Catalog func() Catalog
	// Ready gets every new set. It must not block.
	Ready func(*Set)
	// Changed is called when Guides would answer something else. It must not block.
	Changed func()
	Now     func() time.Time // nil: the clock
}

// Catalog is the household's channels and what the provider says is on them.
type Catalog struct {
	Channels []Channel
	Own      *guide.Guide
}

const (
	every    = 24 * time.Hour
	retry    = 15 * time.Minute // after a first failure, then four times as long each time
	soonest  = 10 * time.Minute // between two questions somebody asks for
	calm     = 30 * time.Minute // between two builds only because the channels moved
	nearEnd  = 24 * time.Hour   // listings running out: ask more often
	mostName = 60
	mostHave = 20 // guides
)

// Service keeps the guides. All methods are safe for concurrent use.
type Service struct {
	cfg  Config
	now  func() time.Time
	kick chan struct{}

	mu    sync.Mutex
	last  *Set
	busy  string // id of the guide that is being fetched
	built time.Time
	force bool // somebody changed something: build now
}

// New returns a service. last is the set that was saved, nil when there is none.
func New(cfg Config, last *Set) (*Service, error) {
	if cfg.Store == nil || cfg.Log == nil || cfg.Dir == "" || cfg.Catalog == nil || cfg.Ready == nil {
		return nil, errors.New("listings: a store, a log, a directory and a catalog are required")
	}
	if cfg.Changed == nil {
		cfg.Changed = func() {}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Agent == "" {
		cfg.Agent = "Tallylamp"
	}
	return &Service{cfg: cfg, now: cfg.Now, kick: make(chan struct{}, 1), last: last}, nil
}

// Wake has the service look at the catalog again, which has new channels or listings.
func (s *Service) Wake() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Run fetches and matches until ctx ends, one guide at a time.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := s.step(ctx)
		if err != nil && ctx.Err() == nil {
			s.cfg.Log.Error("listings: keeping the guides", "err", err)
			wait = time.Minute
		}
		if wait <= 0 {
			continue
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-s.kick:
		case <-t.C:
		}
		t.Stop()
	}
}

// step does the next thing that is due and says how long nothing is.
func (s *Service) step(ctx context.Context) (time.Duration, error) {
	all, err := s.cfg.Store.Guides(ctx)
	if err != nil {
		return 0, err
	}
	now := s.now()
	next := now.Add(every)
	for i := range all {
		g := &all[i]
		if !g.On {
			continue
		}
		due := time.Unix(g.Due, 0)
		if !due.After(now) {
			return 0, s.read(ctx, g)
		}
		if due.Before(next) {
			next = due
		}
	}
	ready, err := s.build(ctx, all)
	if err != nil {
		return 0, err
	}
	if ready.Before(next) {
		next = ready
	}
	return max(next.Sub(s.now()), time.Second), nil
}

func (s *Service) path(id string) string { return filepath.Join(s.cfg.Dir, id+".xml.gz") }

func address(g *store.Guide) (*url.URL, error) {
	if g.Preset != "" {
		p := presetByID(g.Preset)
		if p == nil {
			return nil, errNoFile
		}
		return url.Parse(p.url())
	}
	return parseAddress(g.URL)
}

// read asks a guide's server whether it has something new.
func (s *Service) read(ctx context.Context, g *store.Guide) error {
	s.setBusy(g.ID)
	defer s.setBusy("")
	u, err := address(g)
	var got answer
	if err == nil {
		etag, modified := g.ETag, g.Modified
		if _, serr := os.Stat(s.path(g.ID)); serr != nil {
			etag, modified = "", "" // the file is gone, so "nothing new" would be no help
		}
		got, err = fetch(ctx, u, g.Home, s.cfg.Agent, etag, modified, s.path(g.ID))
	}
	if ctx.Err() != nil {
		return nil // stopped; not the guide's fault
	}
	now := s.now()
	if err != nil {
		g.Fails, g.Problem = g.Fails+1, say(err)
		wait := min(every/2, retry<<min(2*(g.Fails-1), 10))
		g.Due = now.Add(wait*9/10 + mrand.N(wait/5+1)).Unix()
		// Neither the address nor the name: both are somebody's.
		s.cfg.Log.Warn("listings: a guide was not read", "guide", g.ID, "err", err, "next", wait)
	} else {
		g.ETag, g.Modified, g.Fetched, g.Fails, g.Problem = got.etag, got.modified, now.Unix(), 0, ""
		wait := every
		s.mu.Lock()
		if s.last != nil && got.same && time.Unix(s.last.Reach[g.ID], 0).Before(now.Add(nearEnd)) {
			wait = every / 4
		}
		s.mu.Unlock()
		// Not everybody at the same minute of the day.
		g.Due = now.Add(wait*5/6 + mrand.N(wait/4)).Unix()
	}
	return s.cfg.Store.GuideRead(context.WithoutCancel(ctx), *g)
}

func (s *Service) setBusy(id string) {
	s.mu.Lock()
	s.busy = id
	s.mu.Unlock()
	s.cfg.Changed()
}

// build matches again when something has changed that matters to it, and says when it wants
// to be asked again.
func (s *Service) build(ctx context.Context, all []store.Guide) (time.Time, error) {
	later := s.now().Add(every)
	choices, err := s.cfg.Store.GuideChoices(ctx)
	if err != nil {
		return later, err
	}
	c := s.cfg.Catalog()
	if len(c.Channels) == 0 {
		return later, nil // nothing to match with yet; the catalog wakes us
	}
	var sources []source
	for i := range all {
		g := &all[i]
		if _, err := os.Stat(s.path(g.ID)); g.On && err == nil {
			sources = append(sources, source{id: g.ID, country: g.Country, open: func() (io.ReadCloser, error) { return open(s.path(g.ID)) }})
		}
	}
	key := keyOfBuild(all, len(sources), choices, &c)
	s.mu.Lock()
	last, force, built := s.last, s.force, s.built
	s.mu.Unlock()
	switch {
	case last != nil && last.Key == key, last == nil && len(sources) == 0:
		return later, nil
	case last != nil && !force && last.Files == filesOf(all) && s.now().Sub(built) < calm:
		return built.Add(calm), nil // only the channels moved, and they do that all day
	}
	began := s.now()
	chosen := make(map[string]Choice, len(choices))
	for k, x := range choices {
		chosen[k] = Choice{Guide: x.Guide, ID: x.Channel}
	}
	set, err := build(ctx, sources, c.Channels, c.Own, chosen, s.now())
	if err != nil {
		return later, err
	}
	debug.FreeOSMemory() // a guide of every station of a country went by
	for i := range all {
		g := &all[i]
		err := set.Broken[g.ID]
		if err == nil {
			continue
		}
		s.cfg.Log.Warn("listings: a guide's file is not usable", "guide", g.ID, "err", err)
		if err := os.Remove(s.path(g.ID)); err != nil {
			return later, fmt.Errorf("listings: removing a guide that is not one: %w", errors.Unwrap(err))
		}
		g.Problem, g.ETag, g.Modified, g.Fails, g.Due = say(err), "", "", g.Fails+1, s.now().Add(every/4).Unix()
		if err := s.cfg.Store.GuideRead(ctx, *g); err != nil {
			return later, err
		}
	}
	set.Key, set.Files = keyOfBuild(all, len(sources)-len(set.Broken), choices, &c), filesOf(all)
	s.mu.Lock()
	s.last, s.built, s.force = set, s.now(), false
	s.mu.Unlock()
	st := set.Guide.Stats()
	s.cfg.Log.Info("listings: matched the guides with the channels", "guides", len(sources), "channels", len(set.Matches), "programs", st.Programs, "took", s.now().Sub(began).Round(time.Millisecond))
	s.cfg.Ready(set)
	s.cfg.Changed()
	return later, nil
}

// filesOf changes when a guide comes, goes, or has a new file.
func filesOf(all []store.Guide) string {
	var b strings.Builder
	for i := range all {
		if g := &all[i]; g.On {
			fmt.Fprintf(&b, "%s %s %s;", g.ID, g.ETag, g.Modified)
			if g.ETag == "" && g.Modified == "" { // its server gives no marks: every reading counts
				fmt.Fprint(&b, g.Fetched)
			}
		}
	}
	return b.String()
}

// keyOfBuild tells two states of everything a build depends on apart.
func keyOfBuild(all []store.Guide, files int, choices map[string]store.GuideChoice, c *Catalog) uint64 {
	h := fnv.New64a()
	fmt.Fprintln(h, filesOf(all), files, c.Own.Stats().Programs > 0)
	for i := range c.Channels {
		x := &c.Channels[i]
		choice, made := choices[x.Key]
		fmt.Fprintln(h, x.Key, x.Name, x.Country, x.Network, x.Call, x.Raw, x.Coast, x.Days > 0, made, choice)
	}
	return h.Sum64()
}

// ---- what the settings page asks for ----

// State is a guide as the settings page shows it.
type State struct {
	store.Guide
	Host     string // of its address, to recognize it by
	Busy     bool   // being fetched
	Channels int    // that follow it
	Reach    int64  // where its listings are over
}

// Guides lists the guides.
func (s *Service) Guides(ctx context.Context) ([]State, error) {
	all, err := s.cfg.Store.Guides(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	set, busy := s.last, s.busy
	s.mu.Unlock()
	out := make([]State, len(all))
	for i, g := range all {
		st := State{Guide: g, Busy: busy == g.ID || g.On && g.Fetched == 0 && g.Fails == 0}
		if u, err := address(&g); err == nil {
			st.Host = u.Hostname()
		}
		if set != nil && g.On {
			reach, matched := set.Reach[g.ID]
			st.Reach = reach
			for _, m := range set.Matches {
				if m.Guide == g.ID {
					st.Channels++
				}
			}
			st.Busy = st.Busy || g.Fetched != 0 && !matched && g.Problem == "" // here, and not matched yet
		}
		out[i] = st
	}
	return out, nil
}

// Refusal is something a person asked for that cannot be done, in words for them.
type Refusal struct{ Say string }

func (r *Refusal) Error() string { return "listings: " + r.Say }

// Add takes a guide in: a preset by its id, or any other by its address.
func (s *Service) Add(ctx context.Context, preset, name, addr string) error {
	all, err := s.cfg.Store.Guides(ctx)
	if err != nil {
		return err
	}
	if len(all) >= mostHave {
		return &Refusal{"That is as many guides as there is room for. Remove one first."}
	}
	name = strings.TrimSpace(name)
	if len(name) > mostName {
		return &Refusal{"That name is too long."}
	}
	g := store.Guide{On: true, Added: s.now()}
	if n := len(all); n > 0 && !g.Added.After(all[n-1].Added) {
		g.Added = all[n-1].Added.Add(time.Second) // the order is the one they were added in
	}
	if preset != "" {
		p := presetByID(preset)
		if p == nil {
			return &Refusal{"That guide isn't offered anymore."}
		}
		g.ID, g.Preset, g.Country, g.Name = p.ID, p.ID, p.Country, cmp.Or(name, p.Name)
	} else {
		u, err := parseAddress(addr)
		if err != nil {
			return &Refusal{"Type the whole address of an XMLTV file, beginning with http:// or https://."}
		}
		if g.Home, err = inside(ctx, u); err != nil {
			return &Refusal{"There is no server by that name. Check the address."}
		}
		id := make([]byte, 6)
		_, _ = rand.Read(id) // never fails; see crypto/rand
		g.ID, g.URL, g.Name = "g"+hex.EncodeToString(id), u.String(), cmp.Or(name, u.Hostname())
	}
	for i := range all {
		if all[i].ID == g.ID || g.URL != "" && all[i].URL == g.URL {
			return &Refusal{"That guide is here already."}
		}
	}
	if err := s.cfg.Store.SaveGuide(ctx, g); err != nil {
		return err
	}
	s.changed()
	return nil
}

// Edit renames a guide or turns it on or off. Nil leaves things as they are.
func (s *Service) Edit(ctx context.Context, id string, name *string, on *bool) error {
	g, err := s.guide(ctx, id)
	if err != nil {
		return err
	}
	if name != nil {
		if g.Name = strings.TrimSpace(*name); g.Name == "" || len(g.Name) > mostName {
			return &Refusal{"Give the guide a short name."}
		}
	}
	if on != nil {
		g.On = *on
	}
	if err := s.cfg.Store.SaveGuide(ctx, g); err != nil {
		return err
	}
	s.changed()
	return nil
}

// Remove forgets a guide and its file.
func (s *Service) Remove(ctx context.Context, id string) error {
	if _, err := s.guide(ctx, id); err != nil {
		return err
	}
	if err := s.cfg.Store.RemoveGuide(ctx, id); err != nil {
		return err
	}
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.cfg.Log.Warn("listings: a guide's file was not deleted", "guide", id)
	}
	s.changed()
	return nil
}

// Check asks a guide's server now instead of at its time.
func (s *Service) Check(ctx context.Context, id string) error {
	g, err := s.guide(ctx, id)
	if err != nil {
		return err
	}
	if g.Problem == "" && s.now().Sub(time.Unix(g.Fetched, 0)) < soonest {
		return nil // it said so a moment ago
	}
	g.Due = 0
	if err := s.cfg.Store.GuideRead(ctx, g); err != nil {
		return err
	}
	s.Wake()
	return nil
}

func (s *Service) guide(ctx context.Context, id string) (store.Guide, error) {
	all, err := s.cfg.Store.Guides(ctx)
	if err != nil {
		return store.Guide{}, err
	}
	i := slices.IndexFunc(all, func(g store.Guide) bool { return g.ID == id })
	if i < 0 {
		return store.Guide{}, store.ErrNotFound
	}
	return all[i], nil
}

// Rematch has everything matched again at once, after what channels follow was changed in the store.
func (s *Service) Rematch() { s.changed() }

func (s *Service) changed() {
	s.mu.Lock()
	s.force = true
	s.mu.Unlock()
	s.Wake()
	s.cfg.Changed()
}

// ---- one channel ----

// Can is a choice as it is to be kept, or a Refusal when there is no such thing to choose.
func (s *Service) Can(c Choice) (store.GuideChoice, error) {
	if c.ID == "" {
		return store.GuideChoice{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil || !slices.ContainsFunc(s.last.Named[c.Guide], func(n guide.Named) bool { return n.ID == c.ID }) {
		return store.GuideChoice{}, &Refusal{"That guide doesn't have this channel anymore."}
	}
	return store.GuideChoice{Guide: c.Guide, Channel: c.ID}, nil
}

// Choose keeps what a person decided for a channel: one of a guide's channels, or none.
func (s *Service) Choose(ctx context.Context, channel string, c Choice, snap store.Snap) error {
	kept, err := s.Can(c)
	if err != nil {
		return err
	}
	if err := s.cfg.Store.ChooseGuide(ctx, channel, kept, snap); err != nil {
		return err
	}
	s.changed()
	return nil
}

// Forget goes back to matching a channel by itself.
func (s *Service) Forget(ctx context.Context, channel string) error {
	if err := s.cfg.Store.ForgetGuide(ctx, channel); err != nil {
		return err
	}
	s.changed()
	return nil
}

// Option is one of the guides' channels somebody can choose for a channel.
type Option struct {
	Choice
	Name   string
	Likely bool // its name fits
}

const mostOptions = 60

// Options lists what a channel could follow: what its name fits, or what has all the
// words that were typed.
func (s *Service) Options(c *Channel, words string) []Option {
	s.mu.Lock()
	set := s.last
	s.mu.Unlock()
	if set == nil {
		return nil
	}
	all, err := s.cfg.Store.Guides(context.Background())
	if err != nil {
		s.cfg.Log.Warn("listings: reading the guides", "err", err)
		return nil
	}
	want := strings.Fields(text.Fold(words))
	var out []Option
	for i := range all {
		g := &all[i]
		named := set.Named[g.ID]
		if !g.On || len(named) == 0 {
			continue
		}
		likely := map[string]int{}
		if len(want) == 0 {
			for _, x := range candidates(c, []*doc{newDoc(g.ID, g.Country, named)}) {
				likely[x.id] = x.sure
			}
		}
		for _, n := range named {
			name := n.ID
			if len(n.Names) > 0 {
				name = n.Names[0]
			}
			sure := likely[n.ID]
			if len(want) > 0 {
				f := " " + text.Fold(strings.Join(n.Names, " ")+" "+n.ID)
				if slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(f, " "+w) }) {
					continue
				}
			} else if sure == 0 {
				continue
			}
			out = append(out, Option{Choice{g.ID, n.ID}, name, sure == strong})
		}
	}
	slices.SortStableFunc(out, func(a, b Option) int {
		return cmp.Or(btoi(b.Likely)-btoi(a.Likely), btoi(len(want) > 0)*cmp.Compare(len(a.Name), len(b.Name)))
	})
	return out[:min(len(out), mostOptions)]
}

// say puts a failure in words for the people of the house.
func say(err error) string {
	switch {
	case errors.Is(err, errTyped):
		return "That isn't the address of a file."
	case errors.Is(err, errNoFile):
		return "There is no guide at that address anymore."
	case errors.Is(err, errRefused):
		return "Its server wants a login, or doesn't let us in."
	case errors.Is(err, model.ErrTooLarge): // on its way here, or unpacked in memory
		return "The file is larger than any guide should be, so it wasn't used."
	case errors.Is(err, errPacking):
		return "The file is packed in a way that can't be read. Use the .xml or .xml.gz one."
	case errors.Is(err, netguard.ErrPrivate), errors.Is(err, netguard.ErrRedirect):
		return "The address leads somewhere it shouldn't, so it wasn't followed. If the file is in your own network, add its own address."
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.ENOSPC):
		return "There is no room on the disk to keep it."
	case errors.Is(err, errEmpty), errors.Is(err, guide.ErrNotGuide):
		return "What came isn't an XMLTV guide."
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "The file broke off, so it wasn't used."
	}
	return "Its server isn't answering."
}
