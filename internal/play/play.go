// Package play is what happens between pressing play and a picture, and until the
// screen is put down again: it finds the source, asks for the line, writes the
// sheet when somebody else has it, and remembers where everybody was.
// The rules and the words are docs/LINE.md.
package play

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

const (
	tuneLimit   = 25 * time.Second        // press to picture, or a sentence; how it is shared out is in pace.go
	comesFor    = 18 * time.Second        // more, for something that has begun to come in: it is not hung up on
	handover    = 4 * time.Second         // the longest the line takes from one holder to the next
	againAfter  = 2 * time.Second         // before asking everybody once more, when all said no quickly
	againUntil  = 12 * time.Second        // and only this soon after the press
	settleFor   = 1500 * time.Millisecond // POST waits this long for a quick refusal
	claimFor    = 10 * time.Second
	failedFor   = 10 * time.Minute // how long a source that gave no picture is tried last
	saveLimit   = 5 * time.Second
	idleAfter   = 30 * time.Second // without a beat or a request for media
	awayAfter   = 12 * time.Second // the same, before a film stops coming in for that screen; a screen beats every 5 s
	lampAge     = 6 * time.Second  // how old the answer to a bare question may be; with a screen open it is looked at every 5 s
	lampWait    = 2 * time.Second  // and how long the question waits for a new one
	yieldPaused = 3 * time.Minute  // paused this long, others may have the line, unless the rest would be lost
	enoughAhead = 300.0            // seconds of film in the house at which its fetch can wait
	askPaused   = 30 * time.Minute // paused live alone this long
	stillFor    = time.Minute      // to answer "Still there?"
	touchFor    = 2 * time.Minute  // to answer "Still watching?"
	goneFor     = 3 * time.Second  // a channel may be missing this long before its session ends
	lastAfter   = 10 * time.Second // watched this long, a channel is its screen's last one: more than zapped through
)

// Options are the settings that are not dependencies.
type Options struct {
	Base     string                // path the app is served under, "/" when empty
	AwayKbps func() int            // the most a screen outside the house may use; nil: no limit
	Zone     func() *time.Location // the house's zone, for times in sentences; local when nil
	Log      *slog.Logger
	// Unnamed says whether nobody has named the device at an address, or refused to.
	Unnamed func(addr string) bool
	// TestStillAfter is for the browser tests, which cannot sit out a quarter of an hour: when set, whoever would be
	// asked "Still watching?" at all is asked after this long instead. Never stays never.
	TestStillAfter time.Duration
}

// Player holds every session. There is one per server.
type Player struct {
	d    Deps
	o    Options
	log  *slog.Logger
	ctx  context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	describing sync.Mutex // keeps what the line is told in order

	mu       sync.Mutex
	sessions map[string]*session // by id
	tokens   map[string]*session // by media token
	prompts  map[string]*prompt
	waits    map[string]*waiter  // by screen
	shown    map[string][]string // by screen: what its last sheet said it would stop
	agreed   map[model.SourceID]time.Time
	nos      map[[2]string]no // by who asked and whose screen
	failures map[model.SourceID]time.Time
	fragile  map[[2]string]bool            // screens and the sources they could not decode as they come
	began    map[[2]string]begun           // by profile and film or show
	lamps    map[string]api.Line           // what each screen's lamp shows
	listing  map[string]string             // what each screen was last said to play (tellScreens)
	bytesSec int64                         // how fast films came in last
	timed    bool                          // and that was measured, not assumed
	views    map[string]View               // what each screen could do the last time it played something
	paces    map[string]pace               // replaced, never changed in place
	stopped  []wasStopped                  // the sessions somebody or something ended lately, oldest first
	hushed   map[string]time.Time          // sessions that were private, and when: a late beat of one writes nothing
	toldRoom map[string]bool               // screens that have read that the disk is nearly full
	stills   map[string]context.CancelFunc // the "Still watching?" that is open on a screen
	paceRead sync.Once
	// replacing: a file is being put in place of everything people decided (replace.go).
	replacing bool
	epoch     int          // how often a file has replaced the household
	writing   sync.RWMutex // held for reading around every write of what a session saw (mayWrite)
	kept      keeping
	closed    bool
}

// New makes a player. Run has to be running for it to notice anything by itself.
func New(d Deps, o Options) *Player {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.AwayKbps == nil {
		o.AwayKbps = func() int { return 0 }
	}
	if o.Zone == nil {
		o.Zone = func() *time.Location { return time.Local }
	}
	o.Base = "/" + strings.Trim(o.Base, "/")
	if o.Base != "/" {
		o.Base += "/"
	}
	p := &Player{
		d: d, o: o, log: o.Log,
		sessions: map[string]*session{}, tokens: map[string]*session{},
		prompts: map[string]*prompt{}, waits: map[string]*waiter{}, shown: map[string][]string{}, agreed: map[model.SourceID]time.Time{}, nos: map[[2]string]no{},
		failures: map[model.SourceID]time.Time{}, fragile: map[[2]string]bool{}, began: map[[2]string]begun{}, lamps: map[string]api.Line{}, views: map[string]View{}, bytesSec: 3_500_000,
		hushed: map[string]time.Time{}, toldRoom: map[string]bool{}, stills: map[string]context.CancelFunc{},
	}
	p.ctx, p.stop = context.WithCancel(context.Background())
	return p
}

// session is one screen playing one thing.
type session struct {
	id, token string
	ask       string // the name its request came with (api.PlayRequest.Ask)
	who       model.Viewer
	view      View
	began     time.Time
	ctx       context.Context
	cancel    context.CancelFunc
	got       chan struct{} // closed once a source is attached: the rest is waiting for media
	gotOnce   sync.Once
	opened    chan struct{} // closed when there is a picture, or never will be

	// Guarded by Player.mu.
	item     *item
	src      model.SourceID // what it needs from the line, "" when it plays from the disk
	grant    string         // the last grant it asked for and got; "" when somebody else's brings it in
	reader   model.LiveReader
	film     Film
	path     string
	quality  model.Quality
	joined   bool
	take     bool
	pressed  time.Time // when somebody asked for this; zero when the screen went on by itself
	anew     time.Time // when they asked for the rest of it, where the line was with somebody else
	there    bool      // somebody is in front of it: they pressed play, or something since
	gave     bool      // and let somebody else have the line, until they press something again
	wished   bool      // it comes first, and was turned away because a grown-up had taken the line from it
	same     bool      // its channel was on in another feed, and it has tried to join that
	back     bool      // a film on a screen that comes first took the line back for its rest: now it lets go when all of it is here
	open     bool
	replied  bool     // the browser knows about it
	leaving  *session // what its screen is opening instead
	ended    bool
	trouble  *api.Conflict
	err      error
	stage    int
	state    string
	pausedAt time.Time
	seenAt   time.Time // last sign of life
	touchAt  time.Time // last sign of a person
	beatAt   time.Time
	goneAt   time.Time // since when its channel is not coming in
	run      watching
	kept     float64 // the last place that was saved
	keptAt   time.Time
	placeAt  time.Time
	hadPlace bool   // a place to go on from existed, or has been saved
	counted  bool   // it was told as finished (house.go)
	noticed  string // what was last told of it: "playing", "paused", "stopped"

	// Whose place it is: see place.go.
	acted time.Time // when somebody last did something about the place here on purpose
	stamp time.Time // what its writes carry: that, or when it was watched to its end
	acts  int       // how often, since it was opened
	fresh bool      // the last of them is not saved yet
	meant bool      // they chose to be where they are, however near the start
	later bool      // somebody has done something about it elsewhere since
	alone float64   // seconds watched here when that was noticed
	here  float64   // seconds watched since the last jump
	stood *Spot     // the last place they really watched

	away    bool           // nobody has heard of the screen for awayAfter
	next    bool           // the next episode was sent for
	asked   bool           // "Still there?" is on its screen
	starved bool           // it was told that the rest of the film is waiting
	seq     int            // of the last beat
	noted   bool           // its channel is kept as the screen's last one
	still   time.Duration  // untouched this long it asks "Still watching?"; 0 never
	took    string         // the other app the try under way took the line from
	said    int            // how far the words of this step are
	lostTo  *model.LineUse // the TV that got the line: another app, or a screen here that comes first
	dropped bool           // the provider stopped sending what it shows

	guest    bool         // a second picture: it takes the line from nobody (beside.go)
	corner   bool         // it is not what the screen is on: a second picture, or the next stretch of one
	after    string       // the session whose next or previous stretch it is
	loose    bool         // what it lived off went to another picture of its screen: it plays what is here
	converts bool         // its picture is made anew
	private  bool         // nothing of it is written (private.go)
	external bool         // another app plays it, and sends no beats (external.go)
	fetched  time.Time    // when media last went out to the other app
	checked  time.Time    // when it was last looked whether whoever asked is still there
	offered  []api.Target // what it was told comes before and after (stretch.go)
	epoch    int          // of the household it was asked for in: once a file has replaced that, nothing of it is written
}

// playing needs Player.mu. It is the source the session settled on.
func (s *session) playing() try {
	for _, x := range s.item.tries {
		if s.src != "" && x.src == s.src {
			return x
		}
	}
	return s.item.tries[0]
}

// ErrSuperseded: the same screen asked for something else in the meantime.
var ErrSuperseded = errors.New("play: the screen asked for something else")

var errOver = errors.New("play: the session is over")

// Play answers POST /api/play: a session, the sheet for a conflict, or an error,
// which is a *Problem when it has words for the person. With the choice "ask" it
// waits for the other person, up to askFor.
func (p *Player) Play(ctx context.Context, who model.Viewer, away bool, req api.PlayRequest) (*api.Session, *api.Conflict, error) {
	return p.play(ctx, p.household(), who, away, req)
}

// play is Play for somebody of the household of epoch. It can wait a long time, for the engine or for another person,
// and a file may replace that household meanwhile (replace.go): then it starts, takes, stops and promises nothing.
func (p *Player) play(ctx context.Context, epoch int, who model.Viewer, away bool, req api.PlayRequest) (*api.Session, *api.Conflict, error) {
	now := time.Now()
	if req.Private && !who.Adult {
		return nil, nil, errKidPrivate
	}
	// A kid is never private, and a screen that loses its page goes on as privately as it was.
	who.Private = who.Adult && (who.Private || req.Private || req.Again && p.wasPrivate(who.Screen, req.Replace))
	if req.External {
		req.Beside = "" // the box hands over to the other app
	}
	second := req.Beside != "" && !req.Front
	if second {
		switch req.Choice {
		case "switch", "start-now", "ask", "after", "notify", "stop-recording":
			req.Choice = "" // nothing is taken for a second picture, and nobody is asked for one
		}
	}
	p.lastWord(ctx, who, req.Replace, req.Last)
	who = p.goesOn(who, req.Replace, req.Target.Key)
	who = p.goesOn(who, req.Beside, req.Target.Key)
	view := View{Caps: req.Caps, Quality: req.Quality, Away: away, Safe: req.Safe, Still: req.Still, StillMinutes: req.StillMinutes, External: req.External}
	if req.External {
		view.Caps, view.Quality, view.Safe = outside(req.Caps), "original", false
	}
	p.askLengths(ctx, who, req.Target)
	it, err := p.resolve(ctx, who, req.Target, view)
	if err != nil {
		return nil, nil, err
	}
	p.upTo(who, it)
	if req.Choice == chooseAnyway {
		p.pickedAnyway(ctx, who, it)
	}
	if second && len(it.tries) == 0 && len(it.far) > 0 {
		return nil, nil, errNotBeside
	}
	if second && !p.inHouseOnly(who.Screen, it) {
		return nil, nil, errNeedsLine
	}
	if err := p.opened(ctx, who, it, req, now); err != nil {
		return nil, nil, err
	}
	if p.household() != epoch {
		return nil, nil, ErrSuperseded
	}
	p.mu.Lock()
	p.views[who.Screen] = View{Caps: req.Caps}
	p.mu.Unlock()
	if !second {
		p.dropWait(who.Screen) // they are doing something else now
	}
	if len(it.tries) == 0 && len(it.far) > 0 {
		c, err := p.mayBeAnother(who, it) // nothing that may start by itself
		return nil, c, err
	}
	take := false
	switch req.Choice {
	case "notify":
		return nil, p.notify(who, it, req), nil
	case "after":
		c, err := p.after(ctx, who, it, req)
		return nil, c, err
	case "ask":
		if c, err := p.askHolder(ctx, epoch, who, it); c != nil || err != nil {
			return nil, c, err
		}
	case "switch", "start-now":
		take = p.confirmed(who.Screen)
	case "stop-recording":
		if !who.Adult {
			return nil, nil, errNotAllowed
		}
		if err := p.d.Recordings.StopRunning(ctx); err != nil {
			return nil, nil, err
		}
	}
	it.target = req.Target
	if it.here != nil {
		it.here.target = req.Target
	}
	if !req.Again {
		it.pressed = now
	}
	return p.start(ctx, epoch, who, it, view, take, req)
}

// Seek answers POST /api/play/{id}/seek: a live moment outside the window.
func (p *Player) Seek(ctx context.Context, who model.Viewer, id string, in api.SeekRequest) (*api.Session, *api.Conflict, error) {
	epoch := p.household()
	p.lastWord(ctx, who, id, in.Last)
	s := p.of(who, id)
	if s == nil {
		return nil, nil, errGone
	}
	p.mu.Lock()
	t, req := api.Target{Key: s.item.key, Start: in.Start}, api.PlayRequest{Replace: id, Ask: in.Ask, Caps: s.view.Caps, Quality: s.view.Quality, Safe: s.view.Safe, Still: s.view.Still,
		StillMinutes: s.view.StillMinutes, Private: s.private, External: s.external}
	if s.guest && len(p.pictures(who.Screen, s)) > 0 {
		req.Beside = id // it stays a second picture; the only one left is an ordinary one
	}
	away := s.view.Away
	p.mu.Unlock()
	req.Target = t
	return p.play(ctx, epoch, who, away, req)
}

// Stop answers DELETE /api/play/{id}. Stopping what has already ended is fine. The id can be the name
// the request for it came with, of a screen that never heard the answer.
func (p *Player) Stop(who model.Viewer, id string) {
	p.stopSuch(func(s *session) bool {
		return s.who.Screen == who.Screen && s.who.Profile == who.Profile && id != "" && (s.id == id || s.ask == id)
	})
}

func (p *Player) stopSuch(such func(*session) bool) {
	p.mu.Lock()
	var its []*session
	for _, s := range p.sessions {
		if such(s) {
			its = append(its, s)
		}
	}
	p.mu.Unlock()
	for _, s := range its {
		p.finish(s, "")
	}
}

// StopScreen ends whatever a screen is playing: it signed out or was removed. Its
// media addresses die with the sessions, or a screen that is no longer let in
// could go on fetching them and hold the line. The place is kept.
func (p *Player) StopScreen(screen string) {
	p.dropWait(screen)
	p.stopSuch(func(s *session) bool { return s.who.Screen == screen })
}

// StopLine answers POST /api/line/stop. The caller checks that who is an adult.
// holder is who they were shown to have the line; somebody else is not stopped in
// their place.
func (p *Player) StopLine(ctx context.Context, who model.Viewer, holder string) error {
	if !who.Adult {
		return errNotAllowed
	}
	if holder != "" && holder != holderID(p.d.Line.Status()) {
		return errChanged
	}
	if _, on := p.d.Recordings.Running(); on {
		if err := p.d.Recordings.StopRunning(ctx); err != nil {
			return err
		}
	}
	// The sessions first: a film asks for the line again as soon as it needs more of itself.
	st := p.d.Line.Status()
	why := who.Name + " turned it off. " + sayPlaceHeld
	p.mu.Lock()
	on := p.onUse(st.Use)
	p.mu.Unlock()
	if st.Grant != "" {
		for _, s := range on {
			p.finish(s, why)
		}
	}
	err := p.d.Line.Stop(ctx, who, why)
	if st.Use.Use == model.UseFetch { // it would be back in a moment; what has arrived stays
		err = errors.Join(err, p.d.Films.Unfetch(st.Use.Source))
	}
	return err
}

// wasStopped is what the screen of a session was told when it was ended.
type wasStopped struct {
	screen string
	at     time.Time
	say    api.Stopped
}

const stoppedFor = 5 * time.Minute // a screen that comes back later than this starts anew

// remember needs p.mu.
func (p *Player) remember(screen string, say api.Stopped) {
	now := time.Now()
	p.stopped = append(slices.DeleteFunc(p.stopped, func(x wasStopped) bool { return now.Sub(x.at) >= stoppedFor }), wasStopped{screen, now, say})
}

// whyStopped is what became of a session of this screen, nil when it just timed out or
// when the screen ended it itself.
func (p *Player) whyStopped(screen, id string) *api.Stopped {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range p.stopped {
		if x.screen == screen && x.say.Session == id {
			return &x.say
		}
	}
	return nil
}

// Playing is what a screen is playing, for the list of screens.
func (p *Player) Playing(screen string) *api.Card {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.listed()[screen]
	if s == nil {
		return nil
	}
	c := p.card(s.who.Profile, s.item)
	return &c
}

// listed needs p.mu. It is the session that each screen is listed with: the first picture, and nothing private.
func (p *Player) listed() map[string]*session {
	out := map[string]*session{}
	for _, s := range p.sessions {
		if first := out[s.who.Screen]; !s.ended && s.replied && !s.private && (first == nil || first.guest && !s.guest || first.guest == s.guest && s.began.Before(first.began)) {
			out[s.who.Screen] = s
		}
	}
	return out
}

// tellScreens says to every screen that the list of screens is another one: somebody joined what was on or left it,
// stopped, or went on to something else. The line says nothing of most of that. The word names nobody and nothing, so
// a child may hear it; what each may read is in the list they ask for (docs/API.md, "changed").
func (p *Player) tellScreens() {
	now := map[string]string{}
	p.mu.Lock()
	for screen, s := range p.listed() {
		now[screen] = s.item.key
	}
	same := maps.Equal(now, p.listing)
	p.listing = now
	p.mu.Unlock()
	if same {
		return
	}
	for _, v := range p.d.Hub.Online() {
		p.send(v.Screen, "changed", api.Changed{What: "screens"})
	}
}

// Watching says whether any screen here plays anything, from the line or from the house.
func (p *Player) Watching() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sessions) > 0
}

// of finds a session that belongs to this screen and profile.
func (p *Player) of(who model.Viewer, id string) *session {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.sessions[id]
	if s == nil || s.who.Screen != who.Screen || s.who.Profile != who.Profile {
		return nil
	}
	return s
}

// stillAfter is how long nobody may touch a session before it is asked about: the screen's
// choice when it has one, else the person's. Minutes, for less than an hour, count before hours.
func (p *Player) stillAfter(ctx context.Context, profile string, hours, minutes *int) (time.Duration, error) {
	switch {
	case minutes != nil && *minutes > 0:
		return time.Duration(*minutes) * time.Minute, nil
	case hours != nil:
		return time.Duration(*hours) * time.Hour, nil
	}
	prefs, err := p.d.Store.Prefs(ctx, profile)
	if err != nil {
		return 0, fmt.Errorf("play: reading preferences: %w", err)
	}
	if prefs.StillMinutes > 0 {
		return time.Duration(prefs.StillMinutes) * time.Minute, nil
	}
	return time.Duration(prefs.StillHours) * time.Hour, nil
}

// start opens it and answers as soon as the answer is known: at once for things in
// the house, after the grant and a moment for a quick refusal otherwise.
func (p *Player) start(ctx context.Context, epoch int, who model.Viewer, it *item, view View, take bool, req api.PlayRequest) (*api.Session, *api.Conflict, error) {
	still, err := p.stillAfter(ctx, who.Profile, view.Still, view.StillMinutes)
	if err != nil {
		return nil, nil, err
	}
	if still > 0 && p.o.TestStillAfter > 0 {
		still = p.o.TestStillAfter
	}
	now := time.Now()
	s := &session{
		id: random(9), token: random(24), ask: req.Ask, who: who, view: view, began: now, item: it, take: take,
		got: make(chan struct{}), opened: make(chan struct{}), pressed: it.pressed, there: !it.pressed.IsZero(),
		seenAt: now, touchAt: now, beatAt: now, state: "opening", still: still,
		run:   watching{live: it.way == wayLive || it.way == wayReel || it.way == wayCatchup, dur: it.dur, pos: it.at},
		guest: req.Beside != "" && !req.Front, private: who.Private, external: req.External, epoch: epoch,
	}
	s.begins(it)
	if !s.private {
		p.starts(who.Profile, it, now)
	}
	s.ctx, s.cancel = context.WithCancel(p.ctx)

	p.mu.Lock()
	// Looked at where the session goes in: one that goes in later than the file would not be ended with the others.
	if epoch != p.epoch {
		p.mu.Unlock()
		s.cancel()
		return nil, nil, ErrSuperseded
	}
	stays := p.stays(s, req.Beside, req.Replace)
	// What takes the small picture's place is the small one, whether or not it says what it stands beside.
	if o := p.sessions[req.Replace]; !req.Front && o != nil && o.who.Screen == who.Screen && o.guest && len(stays) > 0 {
		s.guest = true
	}
	s.corner = s.guest
	if o := p.follows(s, req.Beside, req.Target); o != nil {
		s.after, s.corner = o.id, o.corner
		// Following an offered stretch continues the same viewing, even without the screen switch.
		if o.private && who.Adult {
			s.private, s.who.Private = true, true
		}
	}
	if s.private {
		s.id = privateMark + s.id
	}
	room := mostPictures
	if s.after != "" {
		room++ // the next stretch stands beside the one it takes the place of, until that one is dropped
	}
	if (s.guest || req.Front) && len(stays) >= room {
		p.mu.Unlock()
		s.cancel()
		return nil, nil, errFull
	}
	// What this screen shows now and this takes the place of stays until the new one is sure.
	var goes []*session
	var touched time.Time
	for _, o := range p.sessions {
		if o.who.Screen != who.Screen || slices.Contains(stays, o) {
			continue
		}
		if o.replied {
			goes, o.leaving = append(goes, o), s
			if o.touchAt.After(touched) {
				touched = o.touchAt
			}
		} else {
			o.err = ErrSuperseded
			o.cancel()
		}
	}
	// What starts by itself (the next episode, a reconnect) is nobody touching anything: the
	// time since somebody did goes on, or a row of episodes would never be asked about.
	if req.Again && !touched.IsZero() {
		s.touchAt = touched
	}
	p.sessions[s.id], p.tokens[s.token] = s, s
	p.mu.Unlock()

	p.stageTo(s, "line", sayOpening)
	p.spawn(func() { p.tune(s) })

	select {
	case <-s.opened:
	case <-ctx.Done():
	case <-s.got:
		t := time.NewTimer(settleFor)
		defer t.Stop()
		select {
		case <-s.opened:
		case <-t.C:
		case <-ctx.Done():
		}
	}

	p.mu.Lock()
	trouble, err := s.trouble, s.err
	if err == nil {
		err = ctx.Err()
	}
	if epoch != p.epoch {
		trouble, err = nil, ErrSuperseded // the file ended it while it was opening
	}
	s.replied = trouble == nil && err == nil
	if s.replied && req.Front {
		p.fronts(s)
	}
	for _, o := range goes {
		if !s.replied && o.leaving == s { // and not a newer one by now
			o.leaving = nil
		}
	}
	p.mu.Unlock()
	if !s.replied {
		p.finish(s, "")
		return nil, trouble, err
	}
	for _, o := range goes {
		// The screen named what it opened this in place of, and what follows on from it. Anything else it had on was
		// another page's, which has to be told, or it takes the session for lost and takes the line back.
		why := ""
		if o.id != req.Replace && o.id != s.after && !o.external && !req.External {
			why = sayOtherTab(it.title)
		}
		p.finish(o, why)
	}
	p.tellScreens()
	p.firstConverts(s)
	p.noteJoined(s)
	return p.about(s, p.answer(s)), nil, nil
}

// spawn runs fn beside everything else. Once the player has shut down its context
// is over, so fn cannot take long and runs right here.
func (p *Player) spawn(fn func()) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		fn()
		return
	}
	p.wg.Go(fn)
	p.mu.Unlock()
}

func (p *Player) failed(src model.SourceID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Since(p.failures[src]) < failedFor
}

func random(n int) string {
	b := make([]byte, n)
	rand.Read(b) // never fails; see crypto/rand
	return base64.RawURLEncoding.EncodeToString(b)
}

// Explain is the answer to a request that ended in an error from this package or
// from the recorder. What has no words for people is the server's own trouble: it
// is logged, and told as that.
func Explain(err error) (status int, body api.ErrorBody) {
	if p, ok := errors.AsType[*Problem](err); ok {
		body = api.ErrorBody{Code: p.Code, Message: p.Message}
		if l, ok := errors.AsType[*locked](err); ok {
			body.Key = l.key
		}
		return p.Status, body
	}
	if errors.Is(err, ErrSuperseded) || errors.Is(err, context.Canceled) {
		// Not 409: from POST /api/play that is a Conflict.
		return http.StatusGone, api.ErrorBody{Code: "superseded", Message: "This device asked for something else."}
	}
	return http.StatusInternalServerError, api.ErrorBody{Code: "internal", Message: "Something went wrong. Try again."}
}
