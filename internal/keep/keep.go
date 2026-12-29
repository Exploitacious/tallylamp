// Package keep is the recorder. A recording is a stretch of the reel that somebody
// decided to keep: on a channel that is already on it costs nothing, otherwise it
// asks for the line like everybody else, below people and above background work.
// What happens when others want the line is docs/LINE.md.
package keep

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

const (
	askAhead  = 10 * time.Minute // before a recording, whoever is in the way is asked
	lookEvery = 30 * time.Second // the longest the recorder sleeps
	saveLimit = 5 * time.Second
	stopLimit = 6 * time.Second
	longest   = 12 * time.Hour
	// Every recording takes the line when it begins, so a kid gets the ones they are looking forward to.
	kidMost    = 3
	kidLongest = 4 * time.Hour
	mostPad    = 3 * time.Hour
	roomNeeded = 5 << 30 // bytes that have to stay free
	mostTitle  = 300
)

// Options are the settings that are not dependencies.
type Options struct {
	Zone    func() *time.Location // for times in notes and the nights of a series; local when nil
	Pads    func() (before, after time.Duration)
	Changed func() // the list changed: tell the screens
	Log     *slog.Logger

	ArchiveLag time.Duration // how long after its end a program is in the archive; 5 minutes when zero
	// Age is what the house chose for single recordings: after how many days they go, and since when
	// that holds. No days, or nil: never.
	Age func() (days int, since time.Time)
	// Clock24 says whether a profile reads a 24-hour clock. Nil: nobody does.
	Clock24 func(profile string) bool
}

// Keeper is the recorder. There is one per server.
type Keeper struct {
	d       Deps
	o       Options
	log     *slog.Logger
	wake    chan struct{}
	wg      sync.WaitGroup
	started time.Time // wall and monotonic time together, for age.go

	world     sync.RWMutex // held for reading by whatever changes the schedule, and alone while a file replaces it; taken first
	chosen    sync.Mutex   // held while a person changes or deletes what is there, so that a deletion is compared and done in one step; taken next
	saving    sync.Mutex   // held while a recording or a rule is changed and stored
	following sync.Mutex   // held while a series is laid over the guide; taken before saving

	mu    sync.Mutex
	recs  map[int64]Rec
	rules map[int64]Rule
	jobs  map[int64]*job
	asked map[int64]*question
	tried map[int64]bool      // a job ran for it since the server started
	goes  map[int64]stay      // what will become of the episodes that do not stay for good
	hunts map[int64]hunt      // how fetching from the archive is going
	begun map[int64]time.Time // since when a running recording has a picture
	epoch int                 // how often a file has replaced the schedule (replace.go)

	followed time.Time // when the series were last laid over the guide
	tidied   time.Time
}

var (
	_ play.Recordings = (*Keeper)(nil)
	_ People          = (*play.Player)(nil)
)

// job is a recording being made.
type job struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
	src    model.SourceID // while it is really recording
}

// question is what people were asked about a recording, and what they said.
type question struct {
	src     model.SourceID // what had the line when they were asked
	verdict play.Verdict
	by      []string // screens
	tv      bool     // it was about the TV: another app, or a screen that comes first
	once    bool     // the second of these, which can have the line back: then a yes is not good for ever
}

// missed: a screen that comes first has joined what plays since this was settled. Whoever said yes was not
// told about it and has not said it for it.
func (q *question) missed(use model.LineUse) bool {
	return q.verdict == play.Record && !q.tv && slices.ContainsFunc(use.Viewers, func(v model.Viewer) bool {
		return v.First && !slices.Contains(q.by, v.Screen)
	})
}

// errStopped is why a job ends early when a person ends it.
var errStopped = errors.New("keep: stopped by a person")

// New makes a recorder and reads its schedule. Nothing happens until Run.
func New(ctx context.Context, d Deps, o Options) (*Keeper, error) {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Zone == nil {
		o.Zone = func() *time.Location { return time.Local }
	}
	if o.ArchiveLag == 0 {
		o.ArchiveLag = archiveLag
	}
	if o.Pads == nil {
		o.Pads = func() (time.Duration, time.Duration) { return 0, 0 }
	}
	if o.Changed == nil {
		o.Changed = func() {}
	}
	k := &Keeper{
		d: d, o: o, log: o.Log, wake: make(chan struct{}, 1), started: time.Now(),
		recs: map[int64]Rec{}, rules: map[int64]Rule{}, jobs: map[int64]*job{}, asked: map[int64]*question{}, tried: map[int64]bool{}, begun: map[int64]time.Time{},
		goes: map[int64]stay{}, hunts: map[int64]hunt{},
	}
	if err := k.read(ctx); err != nil {
		return nil, err
	}
	return k, nil
}

// Meet introduces the player, which needs the recorder first. Call it before Run.
func (k *Keeper) Meet(p People) { k.d.People = p }

// Run records until ctx ends. A recording it was in the middle of goes on where
// it can when Run is called again after a restart.
func (k *Keeper) Run(ctx context.Context) {
	defer k.wg.Wait()
	k.wg.Go(func() { k.measureAll(ctx) })
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		changed := k.d.Line.Changed()
		timer.Reset(k.tend(ctx, time.Now()))
		select {
		case <-timer.C:
		case <-changed:
		case <-k.wake:
		case <-ctx.Done():
			return
		}
		sleep(ctx, 20*time.Millisecond) // changes come in bursts
	}
}

func (k *Keeper) nudge() {
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// tend starts what is due and returns how long until the next thing is.
func (k *Keeper) tend(ctx context.Context, now time.Time) time.Duration {
	k.world.RLock()
	defer k.world.RUnlock()
	k.mu.Lock()
	follow, tidy := now.Sub(k.followed) >= followEvery, now.Sub(k.tidied) >= tidyEvery
	k.mu.Unlock()
	if follow {
		k.guideChanged(ctx)
	}
	if tidy {
		k.tidy(ctx, now)
	}
	all := k.all()
	slots := plan(all, k.fromArchive(all))
	next := now.Add(lookEvery)
	due := func(t time.Time) {
		if t.After(now) {
			next = earliest(next, t)
		}
	}
	for _, r := range all {
		s, ok := slots[r.ID]
		if k.busy(r.ID) && !r.Archive && !k.hasBegun(ctx, r) {
			due(now.Add(time.Second)) // people are waiting to see that it works
		}
		switch {
		case r.State == Waiting && r.Archive:
			k.archive(ctx, r, now)
		case !ok || k.busy(r.ID):
		case !now.Before(s.to):
			why := noteOff
			if k.wasTried(r.ID) {
				why = ""
			}
			k.finish(ctx, r, why)
		case s.later && !now.Before(s.from):
			k.mark(ctx, r.ID, func(r *Rec) { r.State, r.Archive, r.Note = Waiting, true, play.NoteCatchup })
		case !now.Before(s.from):
			k.begin(ctx, r, s)
			due(now.Add(time.Second))
		default:
			due(s.from)
			due(s.from.Add(-askAhead))
			if !now.Before(s.from.Add(-askAhead)) {
				k.askAbout(ctx, r, s)
			}
		}
	}
	return next.Sub(now)
}

func (k *Keeper) busy(id int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.jobs[id] != nil
}

// hasBegun reports whether anything of a running recording is here, and tells the
// screens when the first of it is.
func (k *Keeper) hasBegun(ctx context.Context, r Rec) bool {
	k.mu.Lock()
	begun := !k.begun[r.ID].IsZero()
	k.mu.Unlock()
	if begun {
		return true
	}
	kept, err := k.d.Reel.Kept(ctx, r.ID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			k.log.Error("keep: looking at a recording", "id", r.ID, "error", err)
		}
		return false
	}
	since, have := held(r, kept)
	if have <= 0 {
		return false
	}
	k.mu.Lock()
	k.begun[r.ID] = since
	k.mu.Unlock()
	k.o.Changed()
	return true
}

func (k *Keeper) wasTried(id int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.tried[id]
}

// put stores a new recording and says so.
func (k *Keeper) put(ctx context.Context, r Rec) (Rec, error) {
	k.saving.Lock()
	defer k.saving.Unlock()
	return k.store(ctx, r)
}

// store needs k.saving.
func (k *Keeper) store(ctx context.Context, r Rec) (Rec, error) {
	k.learn(&r) // before anybody can ask for it: the next guide may be a while, and it is playable now
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveLimit)
	defer cancel()
	id, err := k.d.Store.SaveRecording(ctx, r)
	if err != nil {
		return r, fmt.Errorf("keep: saving a recording: %w", err)
	}
	r.ID = id
	k.mu.Lock()
	k.recs[id] = r
	k.mu.Unlock()
	k.o.Changed()
	return r, nil
}

// change edits a recording as it is now, whoever else is editing it.
func (k *Keeper) change(ctx context.Context, id int64, fn func(*Rec)) (Rec, error) {
	k.saving.Lock()
	defer k.saving.Unlock()
	k.mu.Lock()
	r, ok := k.recs[id]
	k.mu.Unlock()
	if !ok {
		return r, ErrNotFound
	}
	was := r
	if fn(&r); r == was {
		return r, nil
	}
	r, err := k.store(ctx, r)
	if err == nil {
		model.Wrote(ctx, thing("recording", id), was.stamp(), r.stamp())
	}
	return r, err
}

// thing is what a recording or a series rule goes by where a write is remembered for a deletion (model.Wrote).
func thing(kind string, id int64) string { return kind + "/" + strconv.FormatInt(id, 10) }

// mark is change for the recorder itself, which goes on whatever the store says.
func (k *Keeper) mark(ctx context.Context, id int64, fn func(*Rec)) {
	if _, err := k.change(ctx, id, fn); err != nil && !errors.Is(err, ErrNotFound) {
		k.log.Error("keep: a recording changed but could not be saved", "id", id, "error", err)
	}
}

// close ends a recording and says how it went.
func (k *Keeper) close(ctx context.Context, r Rec, why string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveLimit)
	defer cancel()
	kept, err := k.d.Reel.Kept(ctx, r.ID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		// Not knowing is not the same as having nothing. It is looked at again.
		k.log.Error("keep: looking at a recording", "id", r.ID, "error", err)
		return
	}
	state, note := judge(r, kept, why)
	k.mark(ctx, r.ID, func(r *Rec) {
		if r.open() { // not closed by its own job a moment ago, with a better reason
			r.State, r.Note, r.Bytes, r.Archive = state, note, kept.Bytes, false
		}
	})
	if state == Missed {
		err = k.d.Reel.Unpin(ctx, r.ID)
	} else {
		err = k.d.Reel.Finish(ctx, r.ID) // it stays held on the reel until this works
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		k.log.Error("keep: putting a recording away", "id", r.ID, "state", state, "error", err)
	}
	if secs := length(r, kept); secs > 0 {
		k.d.People.Measured(ctx, r.ID, secs)
	}
	k.mu.Lock()
	delete(k.asked, r.ID)
	delete(k.hunts, r.ID)
	k.tidied = time.Time{} // one more may be one too many
	delete(k.begun, r.ID)
	k.mu.Unlock()
}

// length is how long a recording that is over is to a player, in seconds: what there is of it from its first picture, the
// part in front of the program included, up to where the program ends. What is missing in between is no time in it.
func length(r Rec, k Kept) float64 {
	spans := slices.Clone(k.Stretches)
	slices.SortFunc(spans, func(a, b model.Stretch) int { return a.From.Compare(b.From) })
	var sum time.Duration
	var last time.Time
	for _, s := range spans {
		if from, to := latest(s.From, last), earliest(s.To, r.Stop); from.Before(to) {
			sum, last = sum+to.Sub(from), to
		}
	}
	return sum.Seconds()
}

// Length is length for one that is over, by its number. It is play.Recordings.
func (k *Keeper) Length(ctx context.Context, id int64) (float64, bool) {
	r, err := k.find(id)
	if err != nil || r.State != Done && r.State != Partial {
		return 0, false
	}
	kept, err := k.d.Reel.Kept(ctx, id)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			k.log.Error("keep: looking at a recording", "id", id, "error", err)
		}
		return 0, false
	}
	secs := length(r, kept)
	return secs, secs > 0
}

// measureAll tells the player how long each recording that is over is. Places that were kept in one before this was
// done, or while the server went down, are put right by it.
func (k *Keeper) measureAll(ctx context.Context) {
	for _, r := range k.all() {
		if ctx.Err() != nil {
			return
		}
		k.world.RLock()
		if secs, ok := k.Length(ctx, r.ID); ok {
			k.d.People.Measured(ctx, r.ID, secs)
		}
		k.world.RUnlock()
	}
}

// ---- what people do with recordings ----

func problem(status int, code, message string) error {
	return &play.Problem{Status: status, Code: code, Message: message}
}

var (
	errUnknown = problem(http.StatusNotFound, "gone", "This recording no longer exists.")
	errTimes   = problem(http.StatusBadRequest, "bad_times", "The end must be after the start, within 12 hours.")
	errChannel = problem(http.StatusNotFound, "no_channel", "This channel is no longer available.")
	errOver    = problem(http.StatusConflict, "over", "This has already been recorded.")
	errEnough  = problem(http.StatusConflict, "enough", "You already have 3 recordings scheduled. Ask an adult for more.")
	errKids    = problem(http.StatusForbidden, "not_allowed", "Ask an adult to record this.")
	errPast    = problem(http.StatusConflict, "part_gone", "This part of the video is no longer available.")
	errNotYet  = problem(http.StatusConflict, "not_yet", "This recording hasn't started.")
	errStuck   = problem(http.StatusServiceUnavailable, "not_stopped", "The recording didn't stop. Try again in a moment.")
)

const (
	// fromNow is how long something without an end in the guide is recorded, unless it is
	// stopped.
	fromNow = 2 * time.Hour
	// behind is how far a screen may be behind the clock while it shows what is on now.
	behind = 20 * time.Second
)

// fromHere is where a recording of what a screen shows now begins: with the program,
// as far as the reel has it, else with the picture of this moment.
func (k *Keeper) fromHere(channel string, now time.Time) time.Time {
	from := now.Add(-behind)
	for _, p := range k.d.Guide.Programs(channel, now, now.Add(time.Second)) {
		for _, s := range k.d.Reel.Span(channel) {
			if s.To.After(now.Add(-time.Minute)) && s.From.Before(from) {
				from = latest(s.From, time.Unix(p.Start, 0))
			}
		}
	}
	return from
}

// Add answers POST /api/recordings: something to come, something that is on, or,
// with FromReel or a start in the past, something that has already been on. Without a
// start it is what a screen shows at this moment.
func (k *Keeper) Add(ctx context.Context, who model.Viewer, q api.RecordRequest) (api.Recording, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	now := time.Now()
	before, after := k.o.Pads()
	r := Rec{
		Channel: q.Channel, Event: q.Event, Title: strings.TrimSpace(q.Title), Start: time.Unix(q.Start, 0), Stop: time.Unix(q.Stop, 0),
		PadStart: padded(q.PadStart, before, before), PadStop: padded(q.PadStop, after, after), Must: q.Must && who.Adult, Profile: who.Profile, State: Scheduled, Created: now,
	}
	if q.Event != "" {
		ev, ok := k.d.Guide.Event(q.Event)
		if !ok || len(ev.Feeds) == 0 {
			return api.Recording{}, errChannel
		}
		r.Channel, r.Event = k.feed(who, ev, r.Start, r.Stop, now), ev.Key
		if r.Title == "" {
			r.Title = ev.Title
		}
	}
	name := r.Title
	if ch, ok := k.d.Guide.Channel(r.Channel); ok {
		r.Channel, name = ch.Key, ch.Name
	} else if r.Event == "" {
		return api.Recording{}, errChannel
	}
	if !k.d.Guide.Allowed(who.Profile, r.Channel) || (r.Event != "" && !k.d.Guide.Allowed(who.Profile, r.Event)) {
		return api.Recording{}, errKids
	}
	if k.closed(who, r) {
		return api.Recording{}, play.Locked(cmp.Or(r.Event, r.Channel))
	}
	if q.Series && !who.Adult {
		return api.Recording{}, errKids
	}
	if q.Start == 0 {
		r.Start, r.PadStart = k.fromHere(r.Channel, now), 0
		if q.Stop == 0 {
			r.Stop, r.PadStop = now.Add(fromNow), 0
		}
	}
	if q.Start < 0 || !r.Start.Before(r.Stop) || r.Stop.Sub(r.Start) > longest {
		return api.Recording{}, errTimes
	}
	if !who.Adult && r.Stop.Sub(r.Start) > kidLongest {
		return api.Recording{}, errKids
	}
	for _, p := range k.d.Guide.Listings(r.Channel, r.Start, r.Start.Add(time.Second)) {
		if r.Title == "" || sameTitle(r.Title, p.Title) {
			r.Title = p.Title
			r.tell(p)
		}
	}
	if r.Title == "" {
		r.Title = name
	}
	// Asked for as a program: what a screen shows now, up to that program's end, or its own hours.
	r.OfProgram = slices.ContainsFunc(k.d.Guide.Listings(r.Channel, r.Start, r.Stop), func(p model.Program) bool {
		return sameTitle(r.Title, p.Title) && p.Stop == r.Stop.Unix() && (q.Start == 0 || p.Start == r.Start.Unix())
	})
	if t := []rune(r.Title); len(t) > mostTitle {
		r.Title = string(t[:mostTitle])
	}
	if q.Series {
		rule, err := k.addRule(ctx, k.ruleFrom(r, q.Start == 0, now))
		if err != nil {
			return api.Recording{}, err
		}
		if r.Series, r.Asked, r.PadStop = rule.ID, true, rule.PadStop; q.Start != 0 {
			r.PadStart = rule.PadStart
		}
	}
	// Asking twice is one recording.
	k.mu.Lock()
	theirs := 0
	for _, o := range k.recs {
		if o.open() && o.Profile == who.Profile {
			theirs++
		}
		// One that somebody has stopped is no answer to whoever wants the rest of it, and one that keeps only a stretch of
		// what is asked for is none either: both are recorded then, from one connection.
		same := o.Start.Equal(r.Start) && (o.Stop.After(now) || !r.Stop.After(now)) || q.Start == 0 && o.open() && o.Start.Before(now) && sameTitle(o.Title, r.Title)
		all := q.Stop == 0 && o.Stop.After(now) || model.Covers(o.Start.Unix(), o.Stop.Unix(), r.Start.Unix(), r.Stop.Unix(), false, false) >= model.CoversAll
		if o.Channel == r.Channel && same && all && o.State != Missed && o.State != Skipped {
			k.mu.Unlock()
			// The one that serves is the program's from now on, where the program is what was asked for.
			of := r.OfProgram && sameTitle(o.Title, r.Title)
			if of && !o.OfProgram || r.Series != 0 && o.Series != r.Series {
				k.mark(ctx, o.ID, func(o *Rec) { o.OfProgram, o.Series = o.OfProgram || of, cmp.Or(r.Series, o.Series) })
			}
			if q.Series {
				k.guideChanged(ctx)
			}
			return k.told(who, o.ID, true, q.Series)
		}
	}
	k.mu.Unlock()
	if !who.Adult && theirs >= kidMost {
		return api.Recording{}, errEnough
	}

	if !r.Stop.After(now) {
		return k.keepPast(ctx, who, r, q.Series)
	}
	r, err := k.put(ctx, r)
	if err != nil {
		return api.Recording{}, err
	}
	if !r.Start.Add(-r.PadStart).After(now) {
		// What the reel already has of it is held before anything can delete it.
		if err := k.pin(ctx, r); err != nil {
			return api.Recording{}, err
		}
	}
	if q.Series {
		k.guideChanged(ctx)
	}
	k.nudge()
	return k.told(who, r.ID, false, q.Series)
}

// feed is which of the channels a game is on records it: the first that is not locked, as when somebody plays it. One
// that has something booked at those hours comes before it, as one connection to one channel serves both and two
// channels cannot overlap; but not away from the one that is being watched this moment.
func (k *Keeper) feed(who model.Viewer, ev model.Event, from, to, now time.Time) string {
	may := func(f model.Feed) bool { return who.Opened == ev.Key || !k.shut(who, f.Channel) }
	first := ev.Feeds[max(slices.IndexFunc(ev.Feeds, may), 0)].Channel
	if use := k.d.Line.Status().Use; !from.After(now) && (use.Use == model.UseLive || use.Use == model.UseExternal) && use.Channel == first {
		return first
	}
	k.mu.Lock()
	var taken []string
	for _, o := range k.recs {
		if o.open() && !o.Archive && o.Start.Before(to) && from.Before(o.Stop) {
			taken = append(taken, o.Channel)
		}
	}
	k.mu.Unlock()
	for _, f := range ev.Feeds {
		if ch, ok := k.d.Guide.Channel(f.Channel); ok && slices.Contains(taken, ch.Key) && may(f) && k.d.Guide.Allowed(who.Profile, ch.Key) {
			return f.Channel
		}
	}
	return first
}

// keepPast is "keep this" after the fact: what the reel has, and the rest from
// the archive when the channel has one.
func (k *Keeper) keepPast(ctx context.Context, who model.Viewer, r Rec, series bool) (api.Recording, error) {
	var kept Kept
	for _, s := range k.d.Reel.Span(r.Channel) {
		if s.From.Before(r.Stop) && s.To.After(r.Start) {
			kept.Stretches = append(kept.Stretches, s)
		}
	}
	state, _ := judge(r, kept, "")
	archive := state != Done && k.archived(r, time.Now())
	if state == Missed && !archive {
		return api.Recording{}, errPast
	}
	r.State = Recording // until it is judged for real, or if we stop right here
	if archive {
		r.State, r.Archive, r.Note = Waiting, true, play.NoteCatchup
	}
	r, err := k.put(ctx, r)
	if err != nil {
		return api.Recording{}, err
	}
	if err := k.pin(ctx, r); err != nil {
		return api.Recording{}, err
	}
	if !archive {
		k.close(ctx, r, "")
	}
	k.nudge()
	return k.told(who, r.ID, false, series)
}

func (k *Keeper) pin(ctx context.Context, r Rec) error {
	if err := k.d.Reel.Pin(ctx, r.ID, r.Channel, r.Start.Add(-r.PadStart), r.Stop.Add(r.PadStop)); err != nil {
		return fmt.Errorf("keep: holding on to the reel: %w", err)
	}
	return nil
}

// Update answers PUT /api/recordings/{id}: other times, padding or weight. One
// that is running can end later or earlier.
func (k *Keeper) Update(ctx context.Context, who model.Viewer, id int64, q api.RecordRequest) (api.Recording, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.chosen.Lock()
	defer k.chosen.Unlock()
	r, err := k.find(id)
	if err != nil {
		return api.Recording{}, err
	}
	if err := k.mayTouch(who, r); err != nil {
		return api.Recording{}, err
	}
	var refused error
	before, after := k.o.Pads()
	r, err = k.change(ctx, id, func(r *Rec) {
		n := *r
		if n.State == Scheduled && q.Start > 0 && q.Start != n.Start.Unix() {
			n.Start, n.OfProgram = time.Unix(q.Start, 0), false // hours of somebody's own now
		}
		if q.Stop > 0 {
			n.Stop = time.Unix(q.Stop, 0)
		}
		n.PadStart, n.PadStop = padded(q.PadStart, n.PadStart, before), padded(q.PadStop, n.PadStop, after)
		if who.Adult {
			n.Must = q.Must
		}
		switch {
		case !n.open():
			refused = errOver
		case !n.Start.Before(n.Stop) || n.Stop.Sub(n.Start) > longest:
			refused = errTimes
		default:
			*r = n
		}
	})
	if err = errors.Join(refused, err); err != nil {
		return api.Recording{}, err
	}
	if k.busy(id) {
		if err := k.pin(ctx, r); err != nil {
			return api.Recording{}, err
		}
	}
	k.nudge()
	return k.told(who, id, false, false)
}

// Stop answers POST /api/recordings/{id}/stop: it ends now, which is this server's now,
// and what is here is kept. A recording nothing of which has come in leaves nothing
// behind; the answer says so with the state "missed" and Secs 0.
func (k *Keeper) Stop(ctx context.Context, who model.Viewer, id int64) (api.Recording, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.chosen.Lock()
	defer k.chosen.Unlock()
	r, err := k.find(id)
	if err != nil {
		return api.Recording{}, err
	}
	if err := k.mayTouch(who, r); err != nil {
		return api.Recording{}, err
	}
	now := time.Now()
	early := false
	r, err = k.change(ctx, id, func(r *Rec) {
		from := r.Start.Add(-r.PadStart)
		if early = !from.Before(now); early || !r.open() {
			return // not begun, or over by itself a moment ago
		}
		if !r.Start.Before(now) { // in what is recorded in front of a program
			r.Start, r.PadStart = from, 0
		}
		r.Stop, r.PadStop = now, 0
	})
	switch {
	case err != nil:
		return api.Recording{}, err
	case early:
		return api.Recording{}, errNotYet
	case r.open():
		if err := k.pin(ctx, r); err != nil {
			return api.Recording{}, err
		}
		k.end(ctx, id)
		if r, err = k.find(id); err == nil && r.open() { // it was between two attempts
			k.close(ctx, r, noteStopped(now.In(k.o.Zone())))
			r, err = k.find(id)
		}
		if err != nil {
			return api.Recording{}, err
		}
	}
	defer k.nudge()
	if r.open() {
		return api.Recording{}, errStuck // the disk did not answer; the recorder goes on trying
	}
	out := k.wire(who, r, slot{})
	kept, err := k.d.Reel.Kept(ctx, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return api.Recording{}, fmt.Errorf("keep: looking at a recording: %w", err)
	}
	_, have := held(r, kept)
	if out.Secs = int64(have.Seconds()); out.Secs == 0 && r.Stop.Equal(now) {
		out.State = string(Missed)
		return out, k.discard(ctx, r)
	}
	return out, nil
}

// Remove answers DELETE /api/recordings/{id}: it cancels what has not been
// recorded and deletes what has. With a stamp, only what a person has not changed since.
func (k *Keeper) Remove(ctx context.Context, who model.Viewer, id int64, stamp string) error {
	k.world.RLock()
	defer k.world.RUnlock()
	k.chosen.Lock()
	defer k.chosen.Unlock()
	r, err := k.find(id)
	if err != nil {
		return err
	}
	if err := k.mayTouch(who, r); err != nil {
		return err
	}
	if model.Changed(ctx, thing("recording", id), stamp, r.stamp()) {
		name := k.called(r, r.Title, k.clockOf(who))
		if k.unnamed(who, r.Channel) {
			name = "Something on " + k.channelName(r)
		}
		no := api.NotDeleted(name)
		return problem(no.Status, no.Code, no.Message)
	}
	return k.remove(ctx, r)
}

// stamp is what a person can change of a recording, the series it was made part of among it. Its state, size and channel
// are not: time and the guide move those.
func (r *Rec) stamp() string {
	return model.Stamp(r.Start.Unix(), r.Stop.Unix(), int(r.PadStart/time.Minute), int(r.PadStop/time.Minute), r.Must, r.Held, r.GoDays, r.Series)
}

func (k *Keeper) remove(ctx context.Context, r Rec) error {
	id := r.ID
	k.end(ctx, id)
	defer k.nudge()
	if r.State != Scheduled {
		r.Series = 0 // it has been on: no guide brings it back
	}
	return k.discard(ctx, r)
}

// discard takes a recording and everything of it away.
func (k *Keeper) discard(ctx context.Context, r Rec) error {
	id := r.ID
	if r.Series != 0 {
		// Remembered, so that the next guide does not bring it back.
		k.mark(ctx, id, func(r *Rec) { r.State = Skipped })
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveLimit)
	defer cancel()
	// The row goes last: with a row a failed delete can be tried again.
	if err := k.d.Reel.Unpin(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("keep: deleting a recording: %w", err)
	}
	if err := k.d.Store.DeleteRecording(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("keep: deleting a recording: %w", err)
	}
	k.mu.Lock()
	delete(k.recs, id)
	delete(k.asked, id)
	delete(k.begun, id)
	k.mu.Unlock()
	k.o.Changed()
	return nil
}

// end stops a job and waits for it to be over.
func (k *Keeper) end(ctx context.Context, id int64) {
	k.mu.Lock()
	j := k.jobs[id]
	k.mu.Unlock()
	if j == nil {
		return
	}
	j.cancel(errStopped)
	t := time.NewTimer(stopLimit)
	defer t.Stop()
	select {
	case <-j.done:
	case <-t.C:
	case <-ctx.Done():
	}
}

// StopRunning ends what is being recorded now and keeps what there is.
func (k *Keeper) StopRunning(ctx context.Context) error {
	k.mu.Lock()
	var ids []int64
	for id, j := range k.jobs {
		if j.src != "" {
			ids = append(ids, id)
		}
	}
	k.mu.Unlock()
	for _, id := range ids {
		k.end(ctx, id)
	}
	return ctx.Err()
}

func (k *Keeper) find(id int64) (Rec, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	r, ok := k.recs[id]
	if !ok || r.State == Skipped {
		return Rec{}, errUnknown
	}
	return r, nil
}

func pad(minutes int) time.Duration {
	return min(max(0, time.Duration(minutes)*time.Minute), mostPad)
}

// padded is the extra minutes somebody asked for: nothing said leaves them as they were, api.HouseholdPad takes the
// household's, and 0 is none.
func padded(asked *int, was, house time.Duration) time.Duration {
	switch {
	case asked == nil:
		return was
	case *asked == api.HouseholdPad:
		return house
	}
	return pad(*asked)
}

// ---- lists, for the API and the player ----

// List is every recording this person may see, running and coming ones first, then
// the newest.
func (k *Keeper) List(who model.Viewer) []api.Recording {
	k.mu.Lock()
	all := make([]Rec, 0, len(k.recs))
	for _, r := range k.recs {
		if r.State != Skipped {
			all = append(all, r)
		}
	}
	k.mu.Unlock()
	slots := plan(all, k.fromArchive(all))
	all = slices.DeleteFunc(all, func(r Rec) bool { return !k.sees(who, r) })
	slices.SortFunc(all, func(a, b Rec) int {
		if ca, cb := a.open(), b.open(); ca != cb {
			return either(ca)
		} else if ca {
			return a.Start.Compare(b.Start)
		}
		return b.Start.Compare(a.Start)
	})
	out := make([]api.Recording, 0, len(all))
	for _, r := range all {
		x := k.wire(who, r, slots[r.ID])
		if k.closed(who, r) {
			x = veiled(x)
		} else if k.shut(model.Viewer{Shut: true}, r.Channel) {
			x.Card.Lock = api.LockOpen // told here all the same: a screen takes it away when the PIN's time is over
		}
		out = append(out, x)
	}
	return out
}

// shut reports whether the house locked a channel and it is closed on this viewer's screen.
func (k *Keeper) shut(who model.Viewer, channel string) bool {
	w, ok := k.d.Guide.(play.Warden)
	return ok && who.Shut && w.Shut(who, channel)
}

// unnamed: what is on this channel is not to be put on that screen in words, also where a PIN has just let one press
// through.
func (k *Keeper) unnamed(who model.Viewer, channel string) bool {
	return k.shut(model.Viewer{Shut: who.Shut}, channel)
}

// closed reports whether a recording is of a locked channel, and closed on this viewer's screen. On one that asks every
// time a PIN opens what somebody pressed: the channel, but also the recording itself, or the game it is of.
func (k *Keeper) closed(who model.Viewer, r Rec) bool {
	return who.Opened != keyOf(r.ID) && (r.Event == "" || who.Opened != r.Event) && k.shut(who, r.Channel)
}

// May is sees for whoever asks by a number: what is in no list of theirs is not played to them either. It is
// play.Recordings.
func (k *Keeper) May(who model.Viewer, id int64) bool {
	r, err := k.find(id)
	return err == nil && k.sees(who, r)
}

// sees reports whether a recording is one that this viewer may know of.
func (k *Keeper) sees(who model.Viewer, r Rec) bool {
	p := model.Program{Title: r.Title, Sub: r.Sub, Age: r.Age}
	if r.Age > 0 {
		p.Rating = "rated" // an age is only ever held against somebody where there is a rating, and a recording keeps no name of one
	}
	return k.d.Guide.Allowed(who.Profile, r.Channel) && (r.Event == "" || k.d.Guide.Allowed(who.Profile, r.Event)) &&
		k.d.Guide.Suits(who.Profile, p)
}

func (k *Keeper) mayTouch(who model.Viewer, r Rec) error {
	switch {
	case !k.d.Guide.Allowed(who.Profile, r.Channel):
		return errKids
	case k.closed(who, r):
		return play.Locked(keyOf(r.ID))
	}
	return nil
}

// veiled is a recording of a locked channel: that there is one, of which channel and when, and not
// what it is.
func veiled(r api.Recording) api.Recording {
	// That it lost its time to another one is no secret of what it is, and without it a screen would promise it.
	clash, plan := "", ""
	if r.Clash != "" {
		clash, plan = "Overlaps another recording", "Only one can be recorded, and the other one has priority."
	}
	r.ClashTimed, r.PlanTimed, r.NoteTimed = "", "", "" // the same sentences, for an app with a clock of its own
	c := r.Card
	r.Card = api.Card{Key: c.Key, Kind: c.Kind, Title: sayLocked, Sub: r.Name, Logo: c.Logo, Hue: c.Hue, Starts: c.Starts, InHouse: c.InHouse, Play: c.Play, Lock: api.LockShut}
	r.Event, r.Code, r.Aired, r.About, r.Part, r.Clash, r.Plan, r.Note = "", "", "", "", "", clash, plan, ""
	return r
}

const sayLocked = "Locked"

func keyOf(id int64) string { return "r:" + strconv.FormatInt(id, 10) }

// sayMust is what "Record even if someone is watching" does: the same words as beside the switch in both apps (web
// mustSays, TV MUST_ABOUT), which TestTheThreePlacesSayWhatPriorityDoes holds them to.
const sayMust = "Stops what viewers in Tallylamp are watching; they may be asked first and can then skip the recording. Another TV app is stopped only if an adult chooses Start recording."

// ifBusy is what happens when somebody has the line at that hour, told in advance.
func (k *Keeper) ifBusy(r Rec) string {
	switch {
	case k.archived(r, r.Stop):
		return "If something else is streaming then, this is saved from catch-up later."
	case r.Must:
		return sayMust
	}
	return "If something else is streaming then, viewers are asked first. This channel doesn't have catch-up."
}

// wire is a recording as one viewer may read it: the one that is in its way has a name only for somebody who may
// hear of that one too.
func (k *Keeper) wire(who model.Viewer, r Rec, s slot) api.Recording {
	name, logo, hue := "", "", model.HueGeneral
	if ch, ok := k.d.Guide.Channel(r.Channel); ok {
		name, logo, hue = ch.Name, ch.LogoID, ch.Hue
	}
	// A sentence that names a time of day goes out twice: written for this viewer, and with the moment, for an app that
	// writes it on its own clock (Recording.ClashTimed and its neighbors).
	note, noteTimed, h24 := r.Note, "", false
	if s.clash != nil || strings.Contains(note, mark) {
		h24 = k.clock24(who)
		if strings.Contains(note, mark) {
			noteTimed = note
		}
		note = written(note, h24, k.o.Zone())
	}
	out := api.Recording{
		ID: r.ID, Channel: r.Channel, Name: name, Event: r.Event, OfProgram: r.OfProgram, Start: r.Start.Unix(), Stop: r.Stop.Unix(),
		State: string(r.State), Note: note,
		Bytes: r.Bytes, Must: r.Must, Series: r.Series, Code: r.Code, About: r.About, Aired: r.Aired, Keep: r.Held, NoteTimed: noteTimed, Stamp: r.stamp(),
		Card: api.Card{Key: keyOf(r.ID), Kind: "recording", Title: r.Title, Sub: name, Logo: logo, Hue: hue, Starts: r.Start.Unix()},
	}
	if r.Sub != "" {
		out.Card.Sub = r.Sub
	}
	if r.open() {
		out.PadStart, out.PadStop = int(r.PadStart/time.Minute), int(r.PadStop/time.Minute)
	}
	if r.State == Recording {
		to := s.to
		if to.IsZero() {
			to = r.Stop.Add(r.PadStop)
		}
		out.Until, out.Part = to.Unix(), k.partOf(who, r)
	}
	if s.clash != nil {
		over, first, overTimed := "Overlaps another recording", "the other one", ""
		firstTimed := first
		if k.sees(who, *s.clash) && !k.closed(who, *s.clash) {
			title := s.clash.Title
			over = noteClash(title, play.Clock(s.clash.Start.In(k.o.Zone()), h24))
			overTimed = noteClash(title, stamp(s.clash.Start))
			// Two of one channel that nobody named are told apart by their hours here too.
			first = k.called(*s.clash, title, k.clockOf(who))
			firstTimed = k.called(*s.clash, title, stamp)
		}
		if s.later {
			out.Later = true
			out.Plan = over + ", so it is saved from catch-up later."
			if overTimed != "" {
				out.PlanTimed = overTimed + ", so it is saved from catch-up later."
			}
		} else {
			out.Clash, out.ClashTimed = over, overTimed
			out.Plan = "Only one can be recorded, and " + first + " has priority."
			if firstTimed != first {
				out.PlanTimed = "Only one can be recorded, and " + firstTimed + " has priority."
			}
		}
	} else if r.State == Scheduled {
		out.Plan = k.ifBusy(r)
	}
	k.mu.Lock()
	goes, will := k.goes[r.ID]
	k.mu.Unlock()
	if will {
		out.Goes = goes.say(time.Now(), k.o.Zone())
	}
	if r.Series == 0 {
		out.GoAfter = r.GoDays
	}
	switch r.State {
	case Recording, Done, Partial:
		out.Card.Play = &api.Target{Key: out.Card.Key}
		out.Card.InHouse = true
	}
	if r.State == Partial { // how much of it there is: the program was longer
		if kept, err := k.d.Reel.Kept(context.Background(), r.ID); err == nil {
			var have time.Duration
			for _, s := range kept.Stretches {
				have += s.To.Sub(s.From)
			}
			out.Secs = int64(have.Seconds())
		}
	}
	k.mu.Lock()
	since := k.begun[r.ID]
	k.mu.Unlock()
	switch {
	case since.IsZero():
	case r.State == Recording:
		out.Since = since.Unix()
	case r.State == Waiting && r.Archive: // over, and only a part of it is still to come: what is here can be seen
		out.Card.Play = &api.Target{Key: out.Card.Key}
		out.Card.InHouse = true
	}
	return out
}

// Recording is one of them. It is play.Recordings, which asks for nobody in particular and tells nobody what else wants
// its hour.
func (k *Keeper) Recording(_ context.Context, id int64) (api.Recording, error) {
	return k.one(model.Viewer{}, id)
}

// one is the answer to somebody who has just done something to a recording.
func (k *Keeper) one(who model.Viewer, id int64) (api.Recording, error) {
	r, err := k.find(id)
	if err != nil {
		return api.Recording{}, play.ErrNotFound
	}
	all := k.all()
	return k.wire(who, r, plan(all, k.fromArchive(all))[id]), nil
}

// Open reads a recording from the disk.
func (k *Keeper) Open(ctx context.Context, id int64) (model.LiveReader, error) {
	return k.d.Reel.OpenKept(ctx, id)
}

// partOf is what the channel shows now, where the recording keeps only a part of it. A game's recording is the game's.
func (k *Keeper) partOf(who model.Viewer, r Rec) string {
	if r.Event != "" {
		return ""
	}
	now := time.Now()
	for _, p := range k.d.Guide.Listings(r.Channel, now, now.Add(time.Second)) {
		named := strings.EqualFold(r.Title, p.Title)
		switch {
		case model.Covers(r.Start.Unix(), r.Stop.Unix(), p.Start, p.Stop, r.OfProgram && named, named) != model.CoversPart:
		case !k.d.Guide.Suits(who.Profile, p):
			return "a program"
		default:
			return p.Title
		}
	}
	return ""
}

// leading is the running recording that says what the recorder is doing: of those being made, on one source or on any, the
// one that goes on longest, with its slot. of picks whose.
func (k *Keeper) leading(src model.SourceID, of func(Rec) bool) (lead Rec, at slot, ok bool) {
	all := k.all()
	slots := plan(all, k.fromArchive(all))
	if of != nil {
		all = slices.DeleteFunc(all, func(r Rec) bool { return !of(r) })
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, r := range all { // the earliest first, which stays where two end at once
		if j := k.jobs[r.ID]; j == nil || j.src == "" || src != "" && j.src != src {
			continue
		}
		if s := slots[r.ID]; !ok || s.to.After(at.to) {
			lead, at, ok = r, s, true
		}
	}
	return lead, at, ok
}

// Running is the recording being made now.
func (k *Keeper) Running() (api.Recording, bool) {
	r, s, ok := k.leading("", nil)
	if !ok {
		return api.Recording{}, false
	}
	return k.wire(model.Viewer{}, r, s), true
}

// Heard is the one this person may hear of, as they read it. It is play.Recordings.
func (k *Keeper) Heard(who model.Viewer) (api.Recording, bool) {
	r, s, ok := k.leading("", func(r Rec) bool { return k.sees(who, r) && !k.closed(who, r) })
	if !ok {
		return api.Recording{}, false
	}
	return k.wire(who, r, s), true
}

// Upcoming is the next one on the schedule that will be recorded at its hour: what says "Recording at 8" must not name one
// that something else has that hour of.
func (k *Keeper) Upcoming() (api.Recording, bool) {
	all := k.all()
	slots := plan(all, k.fromArchive(all))
	k.mu.Lock()
	var next Rec
	for _, r := range k.recs {
		if r.State == Scheduled && k.jobs[r.ID] == nil && slots[r.ID].clash == nil && (next.ID == 0 || r.Start.Before(next.Start)) {
			next = r
		}
	}
	k.mu.Unlock()
	if next.ID == 0 {
		return api.Recording{}, false
	}
	return k.wire(model.Viewer{}, next, slot{}), true
}
