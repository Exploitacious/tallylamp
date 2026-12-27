package trakt

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

// What goes where, by rule:
//   - Out: a film or an episode a grown-up finished, by the rule that ticks it here, and what plays
//     now where they asked for that. Never a channel, a game, a title for adults, or anything of a
//     child's profile. Only what has a TMDB number.
//   - In: what they watched elsewhere, as ticks that never take one away or write over a place here,
//     and their watchlist if they want it.
//
// What waits to be told is kept in the store, so it survives a restart and Trakt being away, and is
// held against what Trakt already has before it is sent: Trakt takes every double.

// Title is one of the house's films or shows. Snap is its card, made only for one that is named.
type Title struct {
	Key   string
	Adult bool
	Snap  func() store.Snap
}

// Index is the house's films and shows by their TMDB numbers.
type Index struct {
	Films, Shows map[int]Title
}

// Library is what the sync needs to know of the house.
type Library interface {
	// Item is what a film or an episode here is to Trakt; false when it can't be named surely.
	// adult marks a title for adults, which is never told.
	Item(ctx context.Context, key string) (it Item, adult, known bool)
	Titles(ctx context.Context) Index
	// Person says whether a profile is still there, and a grown-up's.
	Person(ctx context.Context, profile string) (there, adult bool, err error)
	// Changed tells a person's screens that what is watched or saved changed.
	Changed(profile string)
}

// SignIn is a sign-in that waits for somebody to type its code.
type SignIn struct {
	User    string
	URL     string
	Expires time.Time
}

// State is one person's connection, without its tokens.
type State struct {
	Connected bool
	Name      string
	Playing   bool
	Watchlist bool
	Waiting   int // watched here and not yet told
	Unknown   int // films and episodes Trakt said it does not know
	Synced    time.Time
	Problem   string
	SignIn    *SignIn
}

// Sentences for the person, in State.Problem.
const (
	sayRevoked = "Trakt no longer knows this sign-in. Disconnect and connect again."
	sayKey     = "Trakt refuses the house's app. A grown-up can check its client ID under Settings, Online services."
	sayFull    = "This Trakt account has no room for more. Trakt's own limits say what it takes."
	sayLocked  = "Trakt has locked this account. Trakt's support can unlock it."
	sayAway    = "Trakt can't be reached. What you watch waits here and goes later."
	sayDenied  = "The sign-in was refused at Trakt."
	sayExpired = "The code ran out before it was typed. Try again."
)

var (
	// ErrNoApp means the house has not entered a Trakt app.
	ErrNoApp = errors.New("trakt: no app is set up")
	// ErrNotConnected means this person has no account connected.
	ErrNotConnected = errors.New("trakt: not connected")
)

const (
	readEvery  = 6 * time.Hour
	fullEvery  = 24 * time.Hour // the lists are read anew, also when Trakt says nothing changed
	sameWatch  = 12 * time.Hour // a play there this close before ours is ours
	nameless   = 72 * time.Hour // how long a title without a number is waited for
	askAgain   = 24 * time.Hour // when what Trakt did not know is told once more
	retries    = 7              // and how often, so for seven days
	longestOff = time.Hour
	batch      = 100
)

type signing struct {
	code   Code
	said   string // why it ended
	cancel context.CancelFunc
}

type playing struct {
	profile, key, state string
	percent             float64
	at                  time.Time
}

// Service keeps the accounts in step. Make it with NewService and call Run.
type Service struct {
	st     *store.Store
	client *Client
	lib    Library
	app    func(context.Context) (App, bool, error)
	log    *slog.Logger
	now    func() time.Time

	// working is held while something is said to Trakt for an account, so that a disconnect and a
	// refresh of the same tokens never cross.
	working sync.Mutex

	mu     sync.Mutex
	signs  map[string]*signing
	rest   map[string]time.Time // nothing for this person before then
	misses map[string]int
	full   map[string]time.Time // when the lists were last read through
	told   map[string]string    // what was last said to be playing, by person
	forced map[string]bool

	wake  chan struct{}
	plays chan playing
	// life ends every wait for a code when the server stops.
	life context.Context
	end  context.CancelFunc
	wg   sync.WaitGroup
}

// NewService makes one. app reads what the house entered.
func NewService(st *store.Store, c *Client, lib Library, app func(context.Context) (App, bool, error), log *slog.Logger) *Service {
	s := &Service{st: st, client: c, lib: lib, app: app, log: log, now: time.Now, signs: map[string]*signing{}, rest: map[string]time.Time{},
		misses: map[string]int{}, full: map[string]time.Time{}, told: map[string]string{}, forced: map[string]bool{},
		wake: make(chan struct{}, 1), plays: make(chan playing, 64)}
	s.life, s.end = context.WithCancel(context.Background())
	return s
}

// Run tells and asks until ctx ends.
func (s *Service) Run(ctx context.Context) {
	defer s.wg.Wait()
	defer s.end()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	s.round(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case p := <-s.plays:
			s.nowPlaying(ctx, p)
		case <-s.wake:
			s.round(ctx)
		case <-tick.C:
			s.round(ctx)
		}
	}
}

func (s *Service) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Watched notes that a grown-up finished a film or an episode. It is told when Trakt can be.
func (s *Service) Watched(ctx context.Context, profile, key string, at time.Time) error {
	if _, adult, err := s.lib.Person(ctx, profile); err != nil || !adult {
		return err // nothing of a child's profile
	}
	queued, err := s.st.QueueTrakt(ctx, profile, key, at)
	if queued {
		s.poke()
	}
	return err
}

// Playing notes that a film or an episode plays, is paused or has stopped, percent of the way in. It
// is told at once or not at all: nobody wants to read tomorrow what played last night.
func (s *Service) Playing(profile, key, state string, percent float64) {
	select {
	case s.plays <- playing{profile, key, state, percent, s.now()}:
	default: // Trakt is slow; the next change says it
	}
}

// State is one person's connection.
func (s *Service) State(ctx context.Context, profile string) (State, error) {
	var out State
	a, ok, err := s.st.TraktAccount(ctx, profile)
	if err != nil {
		return out, err
	}
	if ok {
		out = State{Connected: true, Name: a.Name, Playing: a.Playing, Watchlist: a.Watchlist, Synced: a.Synced, Problem: a.Problem}
		if out.Waiting, err = s.st.TraktWaiting(ctx, profile); err != nil {
			return out, err
		}
		if out.Unknown, err = s.st.TraktUnknown(ctx, profile); err != nil {
			return out, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if g := s.signs[profile]; g != nil {
		switch {
		case g.said != "":
			out.Problem = g.said
		case s.now().Before(g.code.Expires):
			out.SignIn = &SignIn{User: g.code.User, URL: g.code.URL, Expires: g.code.Expires}
		}
	}
	return out, nil
}

// Connect begins a sign-in for a person and waits for it in the background.
func (s *Service) Connect(ctx context.Context, profile string) (SignIn, error) {
	app, ok, err := s.app(ctx)
	if err != nil {
		return SignIn{}, err
	}
	if !ok {
		return SignIn{}, ErrNoApp
	}
	code, err := s.client.DeviceCode(ctx, app)
	if err != nil {
		return SignIn{}, err
	}
	wait, cancel := context.WithDeadline(s.life, code.Expires)
	g := &signing{code: code, cancel: cancel}
	s.mu.Lock()
	if old := s.signs[profile]; old != nil {
		old.cancel()
	}
	s.signs[profile] = g
	s.mu.Unlock()
	s.wg.Go(func() { s.await(wait, profile, app, g) })
	return SignIn{User: code.User, URL: code.URL, Expires: code.Expires}, nil
}

// Cancel stops waiting for a code.
func (s *Service) Cancel(profile string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g := s.signs[profile]; g != nil {
		g.cancel()
		delete(s.signs, profile)
	}
}

func (s *Service) await(ctx context.Context, profile string, app App, g *signing) {
	defer g.cancel()
	every := max(g.code.Interval, time.Second)
	if g.code.Interval == 0 {
		every = 200 * time.Millisecond // a stand-in
	}
	end := func(why string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.signs[profile] == g {
			g.said = why
		}
	}
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				end(sayExpired)
			}
			return
		case <-time.After(every):
		}
		t, err := s.client.DeviceToken(ctx, app, g.code.Device)
		switch {
		case errors.Is(err, ErrPending), errors.Is(err, ErrAway), errors.Is(err, ErrSlow):
			continue
		case errors.Is(err, ErrHurry):
			every += time.Second
			continue
		case errors.Is(err, ErrDenied):
			end(sayDenied)
			return
		case errors.Is(err, ErrExpired):
			end(sayExpired)
			return
		case errors.Is(err, ErrKey):
			end(sayKey)
			return
		case err != nil:
			if ctx.Err() == nil {
				s.log.Warn("trakt: waiting for a sign-in", "err", err)
				end(sayAway)
			}
			return
		}
		if err := s.signedIn(ctx, profile, app, g, t); err != nil {
			s.log.Error("trakt: keeping a new sign-in", "err", err)
			end("The sign-in could not be kept. Try again.")
		}
		return
	}
}

func (s *Service) signedIn(ctx context.Context, profile string, app App, g *signing, t Tokens) error {
	name, err := s.client.Name(ctx, app, t.Access)
	if err != nil {
		s.log.Warn("trakt: asking who signed in", "err", err) // it works without a name
		name = ""
	}
	s.working.Lock()
	defer s.working.Unlock()
	s.mu.Lock()
	current := s.signs[profile] == g
	if current {
		delete(s.signs, profile)
	}
	delete(s.rest, profile)
	delete(s.full, profile)
	s.mu.Unlock()
	if !current { // somebody stopped it while the answer was on its way
		return s.client.Revoke(context.WithoutCancel(ctx), app, t.Access)
	}
	a, connected, err := s.st.TraktAccount(ctx, profile)
	if err != nil {
		return err
	}
	// What waits, what was brought in and what they chose belong to one account at Trakt. Unless this
	// is surely that one, it is disconnected first.
	if connected && (name == "" || !strings.EqualFold(name, a.Name)) {
		if _, err := s.drop(ctx, profile); err != nil {
			return err
		}
		a = store.TraktAccount{}
		s.mu.Lock()
		delete(s.told, profile)
		delete(s.misses, profile)
		delete(s.forced, profile)
		s.mu.Unlock()
	}
	a.Profile, a.Access, a.Refresh, a.Expires, a.Name = profile, t.Access, t.Refresh, t.Expires, name
	a.Problem, a.Marks, a.Synced = "", "", time.Time{}
	if err := s.st.SaveTraktAccount(ctx, a); err != nil {
		return err
	}
	s.poke()
	return nil
}

// Set changes what a person wants told and brought in; nil leaves one as it is.
func (s *Service) Set(ctx context.Context, profile string, playing, watchlist *bool) error {
	found, err := s.st.UpdateTraktAccount(ctx, profile, func(a *store.TraktAccount) {
		if playing != nil {
			a.Playing = *playing
		}
		if watchlist != nil {
			if *watchlist && !a.Watchlist {
				a.Marks, a.Synced = "", time.Time{} // bring it in now
			}
			a.Watchlist = *watchlist
		}
	})
	if err != nil {
		return err
	}
	if !found {
		return ErrNotConnected
	}
	s.poke()
	return nil
}

// SyncNow tells and asks at once, also after trouble. With no account there is nothing to do, and that is said.
func (s *Service) SyncNow(ctx context.Context, profile string) error {
	if _, found, err := s.st.TraktAccount(ctx, profile); err != nil {
		return err
	} else if !found {
		return ErrNotConnected
	}
	s.mu.Lock()
	delete(s.rest, profile)
	delete(s.full, profile)
	s.forced[profile] = true
	s.mu.Unlock()
	s.poke()
	return nil
}

// Disconnect takes a person's sign-in back from Trakt and forgets it with what waited. What is
// watched here and there stays as it is. revoked is false when Trakt could not be told; the person
// can remove the app on their account there.
func (s *Service) Disconnect(ctx context.Context, profile string) (revoked bool, err error) {
	s.Cancel(profile)
	s.working.Lock()
	defer s.working.Unlock()
	return s.drop(ctx, profile)
}

// drop needs working.
func (s *Service) drop(ctx context.Context, profile string) (revoked bool, err error) {
	a, ok, err := s.st.TraktAccount(ctx, profile)
	if err != nil || !ok {
		return true, err
	}
	app, has, err := s.app(ctx)
	if err != nil {
		return false, err
	}
	revoked = a.Access == ""
	if has && a.Access != "" {
		if err := s.client.Revoke(ctx, app, a.Access); err != nil {
			s.log.Warn("trakt: a sign-in was not taken back at Trakt", "err", err)
		} else {
			revoked = true
		}
	}
	return revoked, s.st.DropTrakt(ctx, profile)
}

// DisconnectAll does so for everybody: the house removes its app.
func (s *Service) DisconnectAll(ctx context.Context) error {
	s.mu.Lock()
	for p, g := range s.signs {
		g.cancel()
		delete(s.signs, p)
	}
	s.mu.Unlock()
	s.working.Lock()
	defer s.working.Unlock()
	all, err := s.st.TraktAccounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range all {
		if _, err := s.drop(ctx, a.Profile); err != nil {
			return err
		}
	}
	return nil
}

// round goes through the accounts and does what is due.
func (s *Service) round(ctx context.Context) {
	all, err := s.st.TraktAccounts(ctx)
	if err != nil {
		s.log.Error("trakt: reading the accounts", "err", err)
		return
	}
	for _, a := range all {
		if ctx.Err() != nil {
			return
		}
		s.account(ctx, a.Profile)
	}
}

// ready is an account that may be spoken for now, with tokens that are good.
func (s *Service) ready(ctx context.Context, profile string) (App, store.TraktAccount, bool, error) {
	var none store.TraktAccount
	there, adult, err := s.lib.Person(ctx, profile)
	if err != nil {
		return App{}, none, false, err
	}
	if !there { // the person is gone: so is their sign-in
		_, err := s.drop(ctx, profile)
		return App{}, none, false, err
	}
	app, ok, err := s.app(ctx)
	if err != nil || !ok || !adult { // nothing of a child's profile is told or asked
		return App{}, none, false, err
	}
	a, ok, err := s.st.TraktAccount(ctx, profile)
	if err != nil || !ok || a.Access == "" {
		return App{}, none, false, err
	}
	s.mu.Lock()
	rests := s.now().Before(s.rest[profile])
	s.mu.Unlock()
	if rests {
		return App{}, none, false, nil
	}
	if a.Expires.Sub(s.now()) > 24*time.Hour {
		return app, a, true, nil
	}
	t, err := s.client.Refresh(ctx, app, a.Refresh)
	if err != nil {
		return App{}, a, false, err
	}
	// The old refresh token is spent: the new pair is kept before anything else is done.
	found, err := s.st.UpdateTraktAccount(context.WithoutCancel(ctx), profile, func(x *store.TraktAccount) {
		x.Access, x.Refresh, x.Expires = t.Access, t.Refresh, t.Expires
		a = *x
	})
	return app, a, found, err
}

func (s *Service) account(ctx context.Context, profile string) {
	s.working.Lock()
	defer s.working.Unlock()
	app, a, ok, err := s.ready(ctx, profile)
	if err == nil && ok {
		err = s.push(ctx, app, a)
		if err == nil {
			s.mu.Lock()
			forced := s.forced[profile]
			delete(s.forced, profile)
			s.mu.Unlock()
			if forced || s.now().Sub(a.Synced) >= readEvery {
				err = s.pull(ctx, app, a)
			}
		}
	}
	s.settle(ctx, profile, ok, err)
}

// settle notes how it went: nothing to say, or what is wrong and when to try again.
func (s *Service) settle(ctx context.Context, profile string, spoke bool, err error) {
	if ctx.Err() != nil {
		return
	}
	say, gone := "", false
	if err != nil {
		s.mu.Lock()
		s.misses[profile]++
		wait := min(time.Minute<<min(s.misses[profile], 10), longestOff)
		var slow SlowFor
		switch {
		case errors.As(err, &slow):
			wait = max(slow.Wait, time.Minute)
		case errors.Is(err, ErrRevoked):
			say, gone = sayRevoked, true
		case errors.Is(err, ErrKey):
			say, wait = sayKey, longestOff
		case errors.Is(err, ErrFull):
			say, wait = sayFull, fullEvery
		case errors.Is(err, ErrLocked):
			say, wait = sayLocked, fullEvery
		default:
			say = sayAway
		}
		s.rest[profile] = s.now().Add(wait)
		s.mu.Unlock()
		s.log.Warn("trakt: not in step", "err", err)
	} else if spoke {
		s.mu.Lock()
		delete(s.misses, profile)
		s.mu.Unlock()
	} else {
		return
	}
	if _, serr := s.st.UpdateTraktAccount(ctx, profile, func(a *store.TraktAccount) {
		if a.Problem != sayRevoked || gone {
			a.Problem = say
		}
		if gone { // there is nothing left to use, and nothing to try
			a.Access, a.Refresh = "", ""
		}
	}); serr != nil {
		s.log.Error("trakt: noting how it went", "err", serr)
	}
}

// push tells what waits, without doubling what Trakt has.
func (s *Service) push(ctx context.Context, app App, a store.TraktAccount) error {
	for range 20 {
		items, err := s.st.TraktQueue(ctx, a.Profile, s.now(), batch)
		if err != nil || len(items) == 0 {
			return err
		}
		var done, refused []int64
		var plays []Play
		var told []store.TraktItem // the queue's entry of each of plays
		movies, episodes := false, false
		for _, q := range items {
			it, adult, known := s.lib.Item(ctx, q.Key)
			switch {
			case adult, !known && s.now().Sub(q.At) > nameless:
				done = append(done, q.ID)
			case !known: // its number may still be learned
			default:
				plays, told = append(plays, Play{it, q.At}), append(told, q)
				movies, episodes = movies || !it.Episode, episodes || it.Episode
			}
		}
		have := map[Item]time.Time{}
		for _, read := range []struct {
			want bool
			get  func(context.Context, App, string) ([]Play, error)
		}{{movies, s.client.WatchedMovies}, {episodes, s.client.WatchedEpisodes}} {
			if !read.want {
				continue
			}
			list, err := read.get(ctx, app, a.Access)
			if err != nil {
				return err
			}
			for _, p := range list {
				have[p.Item] = p.At
			}
		}
		var send []Play
		var sent []store.TraktItem // the queue's entry of each of send
		for i, p := range plays {
			if at, ok := have[p.Item]; !ok || at.Before(p.At.Add(-sameWatch)) {
				send, sent = append(send, p), append(sent, told[i])
				have[p.Item] = p.At
			} else {
				done = append(done, told[i].ID) // Trakt has this watching, or is told it in this batch
			}
		}
		var unknown []Item
		if len(send) > 0 {
			// What needs no telling leaves first: an answer that fails every time must not hold it here too. That is
			// also how what Trakt took from such an answer is found and let go.
			if err := s.st.TraktDone(context.WithoutCancel(ctx), done); err != nil {
				return err
			}
			if unknown, err = s.client.AddHistory(ctx, app, a.Access, send); err != nil {
				return err
			}
		}
		var dropped []Item
		for i, p := range send {
			switch {
			case !slices.Contains(unknown, p.Item):
				done = append(done, sent[i].ID)
			case sent[i].Refused < retries:
				refused = append(refused, sent[i].ID)
			default:
				done, dropped = append(done, sent[i].ID), append(dropped, p.Item)
			}
		}
		if len(done)+len(refused) == 0 {
			return nil // what is left waits for its number
		}
		if err := s.st.TraktRefused(context.WithoutCancel(ctx), refused, s.now().Add(askAgain)); err != nil {
			return err
		}
		if err := s.st.TraktDone(context.WithoutCancel(ctx), done); err != nil {
			return err
		}
		for _, it := range dropped { // numbers only: nothing here says whose it was
			s.log.Info("trakt: given up on what Trakt does not know", "tmdb", it.TMDB, "season", it.Season, "episode", it.Number)
		}
		if len(items) < batch {
			return nil
		}
	}
	return nil
}

// pull brings in what was watched and saved elsewhere.
func (s *Service) pull(ctx context.Context, app App, a store.TraktAccount) error {
	marks, err := s.client.Changes(ctx, app, a.Access)
	if err != nil {
		return err
	}
	s.mu.Lock()
	read := s.full[a.Profile]
	s.mu.Unlock()
	added := 0
	if marks != a.Marks || s.now().Sub(read) >= fullEvery {
		movies, err := s.client.WatchedMovies(ctx, app, a.Access)
		if err != nil {
			return err
		}
		episodes, err := s.client.WatchedEpisodes(ctx, app, a.Access)
		if err != nil {
			return err
		}
		index := s.lib.Titles(ctx)
		var ticks []store.TraktTick
		for _, p := range movies {
			if t, ok := index.Films[p.TMDB]; ok && !t.Adult {
				ticks = append(ticks, store.TraktTick{Key: t.Key, Item: "m:" + strconv.Itoa(p.TMDB), At: p.At, Snap: t.Snap()})
			}
		}
		for _, p := range episodes {
			if t, ok := index.Shows[p.TMDB]; ok && !t.Adult {
				ticks = append(ticks, store.TraktTick{Key: fmt.Sprintf("%s/%d/%d", t.Key, p.Season, p.Number),
					Item: fmt.Sprintf("e:%d:%d:%d", p.TMDB, p.Season, p.Number), At: p.At, Snap: t.Snap()})
			}
		}
		if added, err = s.st.TickFromTrakt(ctx, a.Profile, ticks); err != nil {
			return err
		}
		if a.Watchlist {
			for _, kind := range []struct {
				shows  bool
				titles map[int]Title
				item   string
			}{{false, index.Films, "wm:"}, {true, index.Shows, "ws:"}} {
				wanted, err := s.client.Watchlist(ctx, app, a.Access, kind.shows)
				if err != nil {
					return err
				}
				// Trakt has the newest first; added oldest first, they stand so here too.
				for i := len(wanted) - 1; i >= 0; i-- {
					t, ok := kind.titles[wanted[i]]
					if !ok || t.Adult {
						continue
					}
					put, err := s.st.WatchFromTrakt(ctx, a.Profile, kind.item+strconv.Itoa(wanted[i]), t.Key, t.Snap())
					if err != nil {
						return err
					}
					if put {
						added++
					}
				}
			}
		}
		s.mu.Lock()
		s.full[a.Profile] = s.now()
		s.mu.Unlock()
	}
	stale := false
	if _, err := s.st.UpdateTraktAccount(context.WithoutCancel(ctx), a.Profile, func(x *store.TraktAccount) {
		// The watchlist was turned on or off while this read: what it read does not count as read.
		if stale = x.Watchlist != a.Watchlist; stale {
			x.Marks, x.Synced = "", time.Time{}
			return
		}
		x.Marks, x.Synced = marks, s.now()
	}); err != nil {
		return err
	}
	if stale {
		s.poke()
	}
	if added > 0 {
		s.lib.Changed(a.Profile)
	}
	return nil
}

// nowPlaying says what plays, for somebody who asked for that.
func (s *Service) nowPlaying(ctx context.Context, p playing) {
	if s.now().Sub(p.at) > 2*time.Minute {
		return
	}
	action := "start"
	if p.state != "playing" {
		action = "pause"
	}
	s.mu.Lock()
	said := s.told[p.profile]
	s.mu.Unlock()
	// Switching to private viewing takes back a start even in the first seconds.
	if said == action+" "+p.key || action == "pause" && said != "start "+p.key {
		return // said already, or nothing was said to be playing
	}
	s.working.Lock()
	defer s.working.Unlock()
	a, ok, err := s.st.TraktAccount(ctx, p.profile)
	if err != nil || !ok || !a.Playing {
		if err != nil {
			s.log.Error("trakt: reading an account", "err", err)
		}
		return
	}
	it, adult, known := s.lib.Item(ctx, p.key)
	if adult || !known {
		return
	}
	app, a, ok, err := s.ready(ctx, p.profile)
	if err == nil && ok {
		// Below 80, or a stop would count as watched there.
		err = s.client.Scrobble(ctx, app, a.Access, it, action, min(max(p.percent, 0), 79))
	}
	if err != nil {
		s.settle(ctx, p.profile, true, err)
		return
	}
	if ok {
		s.mu.Lock()
		s.told[p.profile] = action + " " + p.key
		s.mu.Unlock()
	}
}
