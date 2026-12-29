package keep

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

const (
	guideAhead   = 14 * 24 * time.Hour
	guideBehind  = 26 * time.Hour // what was on since the guide was last looked at
	followEvery  = 10 * time.Minute
	rememberFor  = 120 * 24 * time.Hour // how long a showing is remembered, to know its repeat by
	mostAbout    = 600                  // letters of a description that are kept with a recording
	mostNames    = 6
	mostName     = 80
	mostKept     = 1000
	showsAhead   = 8 * 24 * time.Hour // how far ahead it is told what is left out
	mostLeftOut  = 12
	stillWorthIt = 5 * time.Minute // of a program that is on, for a series that begins with it
)

var (
	errNoSeries = problem(http.StatusNotFound, "gone", "This series isn't set to record.")
	errNoTitle  = problem(http.StatusBadRequest, "no_title", "Enter the show's name.")
	errAnyTime  = problem(http.StatusBadRequest, "bad_time", "Enter a time such as 23:00, or leave it empty.")
	errClock    = problem(http.StatusBadRequest, "bad_time", "Recording by time needs a start time, such as 18:00.")
	errNights   = problem(http.StatusBadRequest, "bad_nights", "Days are numbered from 0 (Sunday) to 6.")
	errKeepWhat = problem(http.StatusBadRequest, "bad_keep", "Choose to keep all episodes, the latest ones, or each for some days after watching.")
	errNotThere = problem(http.StatusNotFound, "not_listed", "This is no longer in the guide.")
)

// ---- making, changing and ending one ----

// ruleOf reads what a person asked for.
func (k *Keeper) ruleOf(who model.Viewer, q api.SeriesRule) (Rule, model.Channel, error) {
	fail := func(err error) (Rule, model.Channel, error) { return Rule{}, model.Channel{}, err }
	r := Rule{Title: strings.Join(strings.Fields(q.Title), " "), At: anytime, New: !q.Every, Either: q.Either, Must: q.Must && who.Adult, Profile: who.Profile, Created: time.Now()}
	if showOf(r.Title).whole == "" || len([]rune(r.Title)) > mostTitle {
		return fail(errNoTitle)
	}
	ch, ok := k.d.Guide.Channel(q.Channel)
	if !ok {
		return fail(errChannel)
	}
	if !k.d.Guide.Allowed(who.Profile, ch.Key) {
		return fail(errKids)
	}
	if k.shut(who, ch.Key) {
		return fail(play.Locked(ch.Key))
	}
	r.Channel = ch.Key
	for _, n := range q.Nights {
		if n < 0 || n > 6 {
			return fail(errNights)
		}
		r.Nights |= 1 << n
	}
	if r.Nights == 1<<7-1 {
		r.Nights = 0
	}
	if q.At != "" {
		at, err := time.Parse("15:04", q.At)
		if err != nil {
			return fail(errAnyTime)
		}
		r.At = at.Hour()*60 + at.Minute()
	}
	if q.Minutes != 0 {
		if r.At == anytime {
			return fail(errClock)
		}
		if r.Span = time.Duration(q.Minutes) * time.Minute; r.Span < 0 || r.Span > longest {
			return fail(errTimes)
		}
		r.New, r.Either, q.Names = false, false, nil
	}
	for _, n := range q.Names {
		if n = strings.Join(strings.Fields(n), " "); n != "" && len(n) <= mostName && len(r.Names) < mostNames {
			r.Names = append(r.Names, n)
		}
	}
	switch r.Keep, r.KeepN = Keeping(q.Keep), q.KeepN; {
	case r.Keep == KeepAll:
		r.KeepN = 0
	case r.Keep == KeepLast && r.KeepN >= 1 && r.KeepN <= mostKept, r.Keep == KeepWatched && r.KeepN >= 0 && r.KeepN <= mostKept:
	default:
		return fail(errKeepWhat)
	}
	before, after := k.o.Pads()
	r.PadStart, r.PadStop = before, after
	if r.At != anytime {
		r.PadStop = lateStop(time.Date(2000, 1, 1, 0, late5(r.At), 0, 0, time.UTC), time.UTC, after)
	}
	// api.HouseholdPad is what was just filled in.
	r.PadStart, r.PadStop = padded(q.PadStart, r.PadStart, r.PadStart), padded(q.PadStop, r.PadStop, r.PadStop)
	return r, ch, nil
}

// isSet refuses a second rule for what one records. One by the clock that nobody named goes by its channel.
func isSet(o Rule, ch model.Channel) error {
	what := o.Title + " on " + ch.Name + " is already set to record."
	if o.Span > 0 && o.Title == ch.Name {
		what = ch.Name + " is already set to record at that time."
	}
	return problem(http.StatusConflict, "exists", what)
}

// AddSeries answers POST /api/series: a show to record from now on, whether or not the guide has it
// today.
func (k *Keeper) AddSeries(ctx context.Context, who model.Viewer, q api.SeriesRule, h24 bool) (api.Series, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	r, ch, err := k.ruleOf(who, q)
	if err != nil {
		return api.Series{}, err
	}
	if o, ok := k.sameRule(r); ok {
		return api.Series{}, isSet(o, ch)
	}
	if r, err = k.addRule(ctx, r); err != nil {
		return api.Series{}, err
	}
	k.follow(ctx, r.ID, true)
	k.nudge()
	return k.madeSeries(who, r.ID, h24)
}

// ruleFrom is "every episode of this", said about one program: any night, about the hour it begins, new
// episodes. here: it was said while the program was on, and r begins with what the reel has of it.
func (k *Keeper) ruleFrom(r Rec, here bool, now time.Time) Rule {
	z := k.o.Zone()
	begins, before, after := r.Start, r.PadStart, r.PadStop
	if here {
		before, after = k.o.Pads()
		for _, p := range k.d.Guide.Programs(r.Channel, now, now.Add(time.Second)) {
			if sameTitle(p.Title, r.Title) {
				begins = time.Unix(p.Start, 0)
			}
		}
	}
	name, _ := Presented(Unmarked(r.Title))
	return Rule{Channel: r.Channel, Title: name, At: minute(begins, z) % fullDay, New: true, PadStart: before, PadStop: lateStop(begins, z, after),
		Must: r.Must, Profile: r.Profile, Created: now}
}

// EditSeries answers PUT /api/series/{id}. What was recorded stays as it is, what is on the schedule
// follows.
func (k *Keeper) EditSeries(ctx context.Context, who model.Viewer, id int64, q api.SeriesRule, h24 bool) (api.Series, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.chosen.Lock()
	defer k.chosen.Unlock()
	// An app from before rules by the clock leaves their length out. Such a rule stays one: its name is no show to look for.
	if o, ok := k.rule(id); ok && o.Span > 0 && q.Minutes == 0 {
		q.Minutes = int(o.Span / time.Minute)
	}
	n, ch, err := k.ruleOf(who, q)
	if err != nil {
		return api.Series{}, err
	}
	if o, ok := k.sameRule(n); ok && o.ID != id {
		return api.Series{}, isSet(o, ch)
	}
	// It was on another channel until now. Where that is locked as well, the PIN for the new one is good for both: a screen that
	// asks every time opens one of them.
	if o, ok := k.rule(id); ok && who.Opened != n.Channel && k.shut(who, o.Channel) {
		return api.Series{}, play.Locked(o.Channel)
	}
	r, err := k.changeRule(ctx, id, func(r *Rule) {
		n.ID, n.Created, n.Profile = r.ID, r.Created, r.Profile
		if n.Channel == r.Channel && sameTitle(n.Title, r.Title) {
			n.Seen, n.Length = r.Seen, r.Length
		}
		*r = n
	})
	if err != nil {
		return api.Series{}, err
	}
	for _, x := range k.all() {
		if x.Series != id || x.State != Scheduled {
			continue
		}
		if x.Channel != r.Channel {
			if err := k.forget(ctx, x.ID); err != nil {
				return api.Series{}, err
			}
			continue
		}
		k.mark(ctx, x.ID, func(x *Rec) { x.PadStart, x.PadStop, x.Must = r.PadStart, r.PadStop, r.Must })
	}
	k.follow(ctx, id, false)
	k.tidy(ctx, time.Now())
	k.o.Changed()
	k.nudge()
	return k.madeSeries(who, id, h24)
}

// madeSeries is OneSeries in the answer to whoever has just made or changed the rule: with what of it has no room.
func (k *Keeper) madeSeries(who model.Viewer, id int64, h24 bool) (api.Series, error) {
	s, err := k.OneSeries(who, id, h24)
	if err == nil {
		s.Warn, s.WarnTimed = k.overlaps(s.Coming)
	}
	return s, err
}

// sameRule finds the rule there is for a show on a channel.
func (k *Keeper) sameRule(r Rule) (Rule, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, o := range k.rules {
		if o.Channel == r.Channel && sameRules(o, r) {
			return o, true
		}
	}
	return Rule{}, false
}

// sameRules: two wishes for one show, or for one hour. A rule by the clock and one by a show are never the same.
func sameRules(a, b Rule) bool {
	if a.Span > 0 || b.Span > 0 {
		return a.Span > 0 && b.Span > 0 && a.At == b.At && a.Nights == b.Nights
	}
	return sameTitle(a.Title, b.Title)
}

// addRule stores a new rule, or returns the one there is.
func (k *Keeper) addRule(ctx context.Context, r Rule) (Rule, error) {
	if o, ok := k.sameRule(r); ok {
		return o, nil
	}
	id, err := k.d.Store.SaveRule(ctx, r)
	if err != nil {
		return r, fmt.Errorf("keep: saving a series: %w", err)
	}
	r.ID = id
	k.mu.Lock()
	k.rules[id] = r
	k.mu.Unlock()
	return r, nil
}

func (k *Keeper) changeRule(ctx context.Context, id int64, fn func(*Rule)) (Rule, error) {
	k.saving.Lock()
	defer k.saving.Unlock()
	r, ok := k.rule(id)
	if !ok {
		return r, errNoSeries
	}
	was := r.stamp()
	fn(&r)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveLimit)
	defer cancel()
	if _, err := k.d.Store.SaveRule(ctx, r); err != nil {
		return r, fmt.Errorf("keep: saving a series: %w", err)
	}
	model.Wrote(ctx, thing("series", id), was, r.stamp())
	k.mu.Lock()
	k.rules[id] = r
	k.mu.Unlock()
	return r, nil
}

func (k *Keeper) rule(id int64) (Rule, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	r, ok := k.rules[id]
	return r, ok
}

// Rules lists the series that are being recorded.
func (k *Keeper) Rules() []Rule {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make([]Rule, 0, len(k.rules))
	for _, r := range k.rules {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Rule) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func (k *Keeper) all() []Rec {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make([]Rec, 0, len(k.recs))
	for _, r := range k.recs {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Rec) int { return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.ID, b.ID)) })
	return out
}

// RemoveRule ends a series. What was recorded stays; what was only scheduled goes. With a stamp, only a rule that
// nobody has changed since.
func (k *Keeper) RemoveRule(ctx context.Context, who model.Viewer, id int64, stamp string) error {
	k.world.RLock()
	defer k.world.RUnlock()
	k.chosen.Lock()
	defer k.chosen.Unlock()
	k.following.Lock()
	defer k.following.Unlock()
	rule, ok := k.rule(id)
	if !ok {
		return errNoSeries
	}
	if err := k.mayTouchRule(who, rule); err != nil {
		return err
	}
	if model.Changed(ctx, thing("series", id), stamp, rule.stamp()) {
		name := rule.Title
		if k.unnamed(who, rule.Channel) {
			name = "a show on a locked channel"
		} else if ch, ok := k.d.Guide.Channel(rule.Channel); ok && rule.Span > 0 && name == ch.Name {
			name += " at " + play.Clock(time.Date(2000, 1, 1, 0, rule.At, 0, 0, time.UTC), k.clock24(who))
		}
		return problem(http.StatusConflict, "changed", "The rule of "+name+" was changed meanwhile, so it was not ended.")
	}
	if err := k.d.Store.DeleteRule(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("keep: ending a series: %w", err)
	}
	k.mu.Lock()
	delete(k.rules, id)
	var gone []int64
	for _, r := range k.recs {
		if r.Series == id && (r.State == Scheduled || r.State == Skipped) && k.jobs[r.ID] == nil {
			gone = append(gone, r.ID)
		}
		delete(k.goes, r.ID)
	}
	k.mu.Unlock()
	var errs []error
	for _, id := range gone {
		errs = append(errs, k.forget(ctx, id))
	}
	k.o.Changed()
	k.nudge()
	return errors.Join(errs...)
}

// mayTouchRule is mayTouch for a series, which goes by its channel.
func (k *Keeper) mayTouchRule(who model.Viewer, r Rule) error {
	switch {
	case !k.d.Guide.Allowed(who.Profile, r.Channel):
		return errKids
	case k.shut(who, r.Channel):
		return play.Locked(r.Channel)
	}
	return nil
}

// forget drops a recording that has nothing on the disk.
func (k *Keeper) forget(ctx context.Context, id int64) error {
	if err := k.d.Store.DeleteRecording(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("keep: dropping a scheduled recording: %w", err)
	}
	k.mu.Lock()
	delete(k.recs, id)
	k.mu.Unlock()
	return nil
}

// ---- following the guide ----

// GuideChanged matches every series against the guide as it is now. Call it after each refresh; the
// recorder also does so by itself every few minutes, because an hour can come without a guide.
func (k *Keeper) GuideChanged(ctx context.Context) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.guideChanged(ctx)
}

// guideChanged is GuideChanged for who holds k.world already.
func (k *Keeper) guideChanged(ctx context.Context) {
	k.mu.Lock()
	k.followed = time.Now()
	k.mu.Unlock()
	changed := false
	for _, r := range k.Rules() {
		changed = k.follow(ctx, r.ID, false) || changed
	}
	k.reRate(ctx) // after the rules have moved their recordings to where the guide has them
	if changed {
		k.o.Changed()
	}
	k.nudge()
}

// follow brings the schedule of one series in line with the guide. begun takes in a showing that is on
// already.
func (k *Keeper) follow(ctx context.Context, id int64, begun bool) (changed bool) {
	k.following.Lock() // two at once would both schedule what is missing
	defer k.following.Unlock()
	rule, ok := k.rule(id)
	if !ok {
		return false
	}
	now, z := time.Now(), k.o.Zone()
	ps := k.d.Guide.Listings(rule.Channel, now.Add(-guideBehind), now.Add(guideAhead))
	from := now
	for _, p := range ps {
		if start := time.Unix(p.Start, 0); begun && !start.After(now) && time.Unix(p.Stop, 0).After(now.Add(stillWorthIt)) && sameTitle(p.Title, rule.Title) {
			from = start.Add(-time.Second)
		}
	}
	if start := moment(evening(now, z), rule.At, z); begun && rule.Span > stillWorthIt && !start.After(now) && start.Add(rule.Span-stillWorthIt).After(now) {
		from = start.Add(-time.Second)
	}
	f := &fit{k: k, ctx: ctx, rule: rule, now: now, z: z, ps: ps, recs: k.all(), used: map[int64]bool{}}
	picks := rule.choose(ps, f.recs, from, now, z)
	f.run(picks)
	k.remember(ctx, rule, ps, picks, now)
	return f.changed
}

// remember notes what has been on, and how the show is called and how long it is.
func (k *Keeper) remember(ctx context.Context, rule Rule, ps []model.Program, picks []pick, now time.Time) {
	if rule.Span > 0 {
		return // it is about an hour and not about a show
	}
	z := k.o.Zone()
	seen := slices.Clone(rule.Seen)
	for _, p := range ps {
		if time.Unix(p.Start, 0).After(now) || !sameTitle(p.Title, rule.Title) || !rule.hour(time.Unix(p.Start, 0), z) {
			continue
		}
		s := showingOf(p)
		if i := slices.IndexFunc(seen, func(o Showing) bool { return o.At == s.At }); i < 0 {
			seen = append(seen, s)
		} else if s.Code+s.Aired+s.Sub != "" || s.About != 0 {
			seen[i] = s
		}
	}
	seen = slices.DeleteFunc(seen, func(s Showing) bool { return now.Sub(time.Unix(s.At, 0)) > rememberFor })
	slices.SortFunc(seen, func(a, b Showing) int { return cmp.Compare(a.At, b.At) })
	title, length := rule.Title, rule.Length
	if i := slices.IndexFunc(picks, func(x pick) bool { return !x.clock }); i >= 0 {
		p := picks[i].p
		length = time.Duration(p.Stop-p.Start) * time.Second
		if len(rule.Seen) == 0 { // the guide spells it better than somebody in a hurry
			title, _ = Presented(Unmarked(p.Title))
		}
	}
	if title == rule.Title && length == rule.Length && slices.Equal(seen, rule.Seen) {
		return
	}
	if _, err := k.changeRule(ctx, rule.ID, func(r *Rule) { r.Title, r.Length, r.Seen = title, length, seen }); err != nil {
		k.log.Error("keep: remembering what has been on", "series", rule.ID, "error", err)
	}
}

// fit lays what a rule wants over what is on its schedule.
type fit struct {
	k       *Keeper
	ctx     context.Context
	rule    Rule
	now     time.Time
	z       *time.Location
	ps      []model.Program
	recs    []Rec
	used    map[int64]bool // recordings that have found their program
	changed bool
}

func (f *fit) run(picks []pick) {
	var rest []pick
	for _, x := range picks {
		at := time.Unix(x.p.Start, 0)
		if x.why != "" {
			if x.why == noteTakenOff { // it stays off when it moves
				if r, ok := f.find(x.p, func(r Rec) bool { return r.State == Skipped && f.sameNight(r, at) }); ok {
					f.move(r, x.p)
				}
			}
		} else if r, ok := f.find(x.p, func(r Rec) bool { return r.State != Skipped && r.Start.Sub(at).Abs() <= sameStart }); ok {
			f.move(r, x.p)
		} else {
			rest = append(rest, x)
		}
	}
	for _, x := range rest {
		// The one of that evening which the guide has moved, else a new one.
		at := time.Unix(x.p.Start, 0)
		if r, ok := f.find(x.p, func(r Rec) bool {
			return !r.Asked && f.sameNight(r, at) && !f.stands(r) && (r.State == Scheduled || f.k.busy(r.ID) && f.spoken(r))
		}); ok {
			f.move(r, x.p)
		} else {
			f.add(x)
		}
	}
	for _, r := range f.recs {
		switch {
		case r.Series != f.rule.ID || f.used[r.ID]:
		case r.State == Skipped && r.Stop.Before(f.now):
			f.drop(r)
		case r.State != Scheduled && !f.k.busy(r.ID):
		case r.State != Scheduled:
			f.extend(r)
		case f.k.busy(r.ID) || !r.Start.After(f.now): // its time has come, whatever the guide says now
		case r.Asked:
			if p, ok := movedTo(r, f.ps); ok {
				f.move(r, p)
			}
		case r.Channel != f.rule.Channel || f.rule.Span > 0 || f.spoken(r):
			// The guide speaks about that hour and says something else. What it is silent about stays:
			// a guide that reaches less far today than yesterday has not changed its mind.
			f.drop(r)
		}
	}
}

// find returns a recording of this series, or one somebody asked for by itself, that p has not found yet.
func (f *fit) find(p model.Program, ok func(Rec) bool) (Rec, bool) {
	for _, r := range f.recs {
		// One asked for by itself is the series' by its name. A rule by the clock records hours and not a show, and one that
		// only goes by its channel has no name: there it is the series' only at the very same hours, as somebody chose them.
		byItself := r.Series == 0 && r.Event == "" && r.Channel == f.rule.Channel && sameTitle(r.Title, f.rule.Title) &&
			(f.rule.Span == 0 && !f.k.byChannel(r, r.Title) || r.Start.Unix() == p.Start && r.Stop.Unix() == p.Stop)
		if (r.Series == f.rule.ID || byItself) && !f.used[r.ID] && r.State != Missed && ok(r) {
			return r, true
		}
	}
	return Rec{}, false
}

func (f *fit) sameNight(r Rec, at time.Time) bool {
	return evening(r.Start, f.z).Equal(evening(at, f.z)) && r.Start.Sub(at).Abs() < 6*time.Hour
}

// stands reports whether the guide has the show at the very time of this recording.
func (f *fit) stands(r Rec) bool {
	return slices.ContainsFunc(f.ps, func(p model.Program) bool {
		return time.Unix(p.Start, 0).Sub(r.Start).Abs() <= sameStart && sameTitle(p.Title, r.Title)
	})
}

func (f *fit) spoken(r Rec) bool {
	at := r.Start.Unix()
	return slices.ContainsFunc(f.ps, func(p model.Program) bool { return p.Start <= at && p.Stop > at })
}

// move makes a recording follow its program: its times, and what the guide has learned about it.
func (f *fit) move(r Rec, p model.Program) {
	f.used[r.ID] = true
	if r.State != Scheduled && r.State != Skipped && !f.k.busy(r.ID) {
		return // over, or waiting for the archive with its old times
	}
	running := r.State != Scheduled && r.State != Skipped
	n, err := f.k.change(f.ctx, r.ID, func(r *Rec) {
		start, stop := time.Unix(p.Start, 0), time.Unix(p.Stop, 0)
		if running {
			stop = latest(stop, r.Stop) // what runs may run longer, never shorter
		}
		r.Start, r.Stop, r.Title, r.OfProgram = start, stop, p.Title, f.rule.Span == 0 && !f.clocked(p)
		if r.Series == 0 {
			r.Series, r.Asked = f.rule.ID, true
		}
		if (r.Note == noteByClock || r.Note == oldByClock) && !f.clocked(p) {
			r.Note = ""
		}
		r.tell(p)
		f.rate(r)
	})
	if err != nil {
		f.k.log.Error("keep: a series episode moved but could not be saved", "id", r.ID, "error", err)
		return
	}
	if running && (!n.Start.Equal(r.Start) || !n.Stop.Equal(r.Stop)) {
		f.pin(n)
	}
}

// Rater may be implemented by a Guide: from what age a program is, also where only its name says so.
type Rater interface{ FromAge(p model.Program) int }

// reRate takes in what the guide has learned about the hours that recordings hold: a rating may come only when the
// recording is over.
func (k *Keeper) reRate(ctx context.Context) {
	for _, r := range k.all() {
		if r.has() {
			k.mark(ctx, r.ID, k.learn)
		}
	}
}

// learn raises the age of a recording that is here, or coming in, to that of the strictest program that can be played out
// of it. No person sets an age, so whatever is higher counts. What is still to come is left alone: it may yet be moved away
// from what is there now.
func (k *Keeper) learn(r *Rec) {
	if r.has() {
		r.Age = max(r.Age, k.strictest(*r, k.d.Guide.Listings(r.Channel, r.Start.Add(-r.PadStart), r.Stop.Add(r.PadStop))))
	}
}

// strictest is the highest age among the programs that can be played out of a recording: the player winds back
// into the lead and on past the scheduled end.
func (k *Keeper) strictest(r Rec, ps []model.Program) (age int) {
	rater, ok := k.d.Guide.(Rater)
	from, to := r.Start.Add(-r.PadStart).Unix(), r.Stop.Add(r.PadStop).Unix()
	for _, p := range ps {
		switch {
		case p.Start >= to || p.Stop <= from:
		case ok:
			age = max(age, rater.FromAge(p))
		default:
			age = max(age, p.Age)
		}
	}
	return age
}

// rate gives an hour by the clock the age of the strictest program the guide lists in it. Its name is the rule's and says nothing
// of what is on, and a child must not get what the hour turns out to hold. What was learned once is never taken back.
func (f *fit) rate(r *Rec) {
	if f.rule.Span > 0 {
		r.Age = max(r.Age, f.k.strictest(*r, f.ps))
	}
}

// clocked: this program is a rule's own, not the guide's.
func (f *fit) clocked(p model.Program) bool {
	return !slices.ContainsFunc(f.ps, func(q model.Program) bool { return q.Start == p.Start && q.Title == p.Title })
}

// extend follows the end of a program that is being recorded.
func (f *fit) extend(r Rec) {
	if f.rule.Span > 0 {
		// The clock fixes the end, but the guide may only now have rated what is on.
		if r.Channel == f.rule.Channel {
			f.k.mark(f.ctx, r.ID, f.rate)
		}
		return
	}
	for _, p := range f.ps {
		if stop := time.Unix(p.Stop, 0); time.Unix(p.Start, 0).Sub(r.Start).Abs() <= sameStart && sameTitle(p.Title, r.Title) && stop.After(r.Stop) {
			if n, err := f.k.change(f.ctx, r.ID, func(r *Rec) { r.Stop = stop; r.tell(p) }); err != nil {
				f.k.log.Error("keep: a program runs longer but that could not be saved", "id", r.ID, "error", err)
			} else {
				f.pin(n)
			}
			return
		}
	}
}

func (f *fit) pin(r Rec) {
	if err := f.k.pin(f.ctx, r); err != nil {
		f.k.log.Error("keep: a running recording moved", "id", r.ID, "error", err)
	}
}

func (f *fit) add(x pick) {
	r := Rec{
		Channel: f.rule.Channel, Title: x.p.Title, Start: time.Unix(x.p.Start, 0), Stop: time.Unix(x.p.Stop, 0),
		PadStart: f.rule.PadStart, PadStop: f.rule.PadStop, Must: f.rule.Must, Series: f.rule.ID, Profile: f.rule.Profile,
		State: Scheduled, Created: f.now, OfProgram: f.rule.Span == 0 && !x.clock,
	}
	if x.clock {
		r.Note = noteByClock
	}
	r.tell(x.p)
	f.rate(&r)
	r, err := f.k.put(f.ctx, r)
	if err != nil {
		f.k.log.Error("keep: scheduling a series episode", "error", err)
		return
	}
	f.used[r.ID] = true
	if !r.Start.Add(-r.PadStart).After(f.now) {
		f.pin(r) // what the reel has of it is held before anything can delete it
	}
	if x.instead != 0 {
		f.k.mark(f.ctx, x.instead, func(o *Rec) {
			if !strings.HasSuffix(o.Note, noteInstead) {
				o.Note = strings.TrimSpace(o.Note + " " + noteInstead)
			}
		})
	}
}

func (f *fit) drop(r Rec) {
	if err := f.k.forget(f.ctx, r.ID); err != nil {
		f.k.log.Error("keep: a series episode left the guide", "error", err)
	}
	f.changed = true
}

// tell takes in what the guide says about a program. What it does not say is kept: the next guide over
// often knows less.
func (r *Rec) tell(p model.Program) {
	r.Sub, r.Code, r.Aired = cmp.Or(p.Sub, r.Sub), cmp.Or(p.Code, r.Code), cmp.Or(p.Aired, r.Aired)
	// Of what is here a guide never takes an age back. Of what is still to come it may correct one.
	if age := cmp.Or(p.Age, r.Age); age > r.Age || !r.has() {
		r.Age = age
	}
	if about := []rune(p.Desc); len(about) > mostAbout {
		r.About = string(about[:mostAbout-1]) + "…"
	} else if len(about) > 0 {
		r.About = p.Desc
	}
}

// movedTo finds the program somebody asked for, wherever it went: the same hour, else the same episode
// within a day.
func movedTo(r Rec, programs []model.Program) (model.Program, bool) {
	var best model.Program
	found := false
	for _, p := range programs {
		if !sameTitle(p.Title, r.Title) || p.Sub != "" && r.Sub != "" && !strings.EqualFold(p.Sub, r.Sub) {
			continue
		}
		limit := 2 * time.Hour
		if r.Sub != "" && p.Sub != "" {
			limit = 24 * time.Hour
		}
		d := time.Unix(p.Start, 0).Sub(r.Start).Abs()
		if d <= limit && (!found || d < time.Unix(best.Start, 0).Sub(r.Start).Abs()) {
			best, found = p, true
		}
	}
	return best, found
}

const noteInstead = "A repeat is recorded instead."

// Anyway answers POST /api/series/{id}/record: a showing the series left out is recorded all the same.
func (k *Keeper) Anyway(ctx context.Context, who model.Viewer, id, start int64) (api.Recording, error) {
	k.world.RLock()
	defer k.world.RUnlock()
	k.following.Lock()
	defer k.following.Unlock()
	rule, ok := k.rule(id)
	if !ok {
		return api.Recording{}, errNoSeries
	}
	if err := k.mayTouchRule(who, rule); err != nil {
		return api.Recording{}, err
	}
	now := time.Now()
	for _, p := range k.d.Guide.Listings(rule.Channel, now, now.Add(guideAhead)) {
		if p.Start != start {
			continue
		}
		r := Rec{Channel: rule.Channel, Title: p.Title, Start: time.Unix(p.Start, 0), Stop: time.Unix(p.Stop, 0), PadStart: rule.PadStart, PadStop: rule.PadStop,
			Must: rule.Must, Series: id, Asked: true, Profile: who.Profile, State: Scheduled, Created: now, OfProgram: true}
		for _, o := range k.all() {
			if o.Series != id || o.Start.Sub(r.Start).Abs() > sameStart {
				continue
			}
			if o.State != Skipped && o.State != Missed {
				return k.told(who, o.ID, true, false)
			}
			if err := k.forget(ctx, o.ID); err != nil {
				return api.Recording{}, err
			}
		}
		r.tell(p)
		r, err := k.put(ctx, r)
		if err != nil {
			return api.Recording{}, err
		}
		if !r.Start.Add(-r.PadStart).After(now) {
			if err := k.pin(ctx, r); err != nil {
				return api.Recording{}, err
			}
		}
		k.nudge()
		return k.told(who, r.ID, false, false)
	}
	return api.Recording{}, errNotThere
}

// ---- for the API ----

// stamp is the rule as a person can change it. When it was made goes in, so that the stamp of a locked one does not
// give away what show it is to somebody who tries names.
func (r *Rule) stamp() string {
	return model.Stamp(r.Created.Unix(), r.Channel, r.Title, r.Nights, r.At, r.New, r.Span, strings.Join(r.Names, "\n"), r.Either,
		r.PadStart, r.PadStop, r.Must, string(r.Keep), r.KeepN)
}

func (r *Rule) wire() api.SeriesRule {
	before, after := int(r.PadStart/time.Minute), int(r.PadStop/time.Minute)
	out := api.SeriesRule{Channel: r.Channel, Title: r.Title, Every: !r.New, Names: r.Names, Either: r.Either, PadStart: &before, PadStop: &after,
		Must: r.Must, Keep: string(r.Keep), KeepN: r.KeepN}
	for d := range 7 {
		if r.Nights&(1<<d) != 0 {
			out.Nights = append(out.Nights, d)
		}
	}
	if r.At != anytime {
		out.At = fmt.Sprintf("%02d:%02d", r.At/60, r.At%60)
	}
	if out.Minutes = int(r.Span / time.Minute); out.Minutes > 0 {
		out.Every = false
	}
	return out
}

// Series lists the ones this person may see, by name.
func (k *Keeper) Series(who model.Viewer, h24 bool) []api.Series {
	out := []api.Series{}
	for _, r := range k.Rules() {
		if s, err := k.OneSeries(who, r.ID, h24); err == nil {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b api.Series) int { return strings.Compare(a.Title, b.Title) })
	return out
}

// OneSeries is a series with what it will record next, and what it leaves out.
func (k *Keeper) OneSeries(who model.Viewer, id int64, h24 bool) (api.Series, error) {
	r, ok := k.rule(id)
	if !ok || !k.d.Guide.Allowed(who.Profile, r.Channel) {
		return api.Series{}, errNoSeries
	}
	name, archive := "an unavailable channel", false
	if ch, ok := k.d.Guide.Channel(r.Channel); ok {
		name, archive = ch.Name, ch.Catchup > 0
	}
	s := api.Series{ID: r.ID, Title: r.Title, Channel: r.Channel, Name: name, Must: r.Must, Rule: r.wire(), Say: r.Say(name, h24) + ".", Archive: archive,
		Coming: []api.Recording{}, LeftOut: []api.SeriesShowing{}, Stamp: r.stamp()}
	for _, x := range k.List(who) {
		switch {
		case x.Series != r.ID:
		case x.State == string(Done) || x.State == string(Partial):
			s.Kept++
			s.Bytes += x.Bytes
		case x.State != string(Missed):
			s.Bytes += x.Bytes
			s.Coming = append(s.Coming, x)
		}
	}
	for i := range s.Coming {
		if s.Coming[i].State == string(Scheduled) {
			s.Next = &s.Coming[i]
			break
		}
	}
	if k.shut(who, r.Channel) {
		s.Title, s.Say, s.Rule = sayLocked, "", api.SeriesRule{Channel: r.Channel, Title: sayLocked}
		return s, nil
	}
	now, z := time.Now(), k.o.Zone()
	ps := k.d.Guide.Listings(r.Channel, now.Add(-guideBehind), now.Add(guideAhead))
	_, s.LeftOut = wirePicks(r.choose(ps, k.all(), now, now, z), now, h24, z)
	if len(s.Coming) == 0 {
		s.Wait, s.WaitTimed = r.waits(ps, name, now, z, h24)
	}
	return s, nil
}

// TrySeries answers POST /api/series/try: what a rule would record, without making it.
func (k *Keeper) TrySeries(who model.Viewer, q api.SeriesRule, h24 bool) (api.SeriesTry, error) {
	r, ch, err := k.ruleOf(who, q)
	if err != nil {
		return api.SeriesTry{}, err
	}
	now, z := time.Now(), k.o.Zone()
	out := api.SeriesTry{Rule: r.wire(), Say: r.Say(ch.Name, h24) + ".", Archive: ch.Catchup > 0}
	if o, ok := k.sameRule(r); ok {
		out.Exists, r.ID, r.Seen = o.ID, o.ID, o.Seen
	}
	ps := k.d.Guide.Listings(r.Channel, now.Add(-guideBehind), now.Add(guideAhead))
	out.Coming, out.LeftOut = wirePicks(r.choose(ps, k.all(), now, now, z), now, h24, z)
	if len(out.Coming) == 0 {
		out.Wait, out.WaitTimed = r.waits(ps, ch.Name, now, z, h24)
	}
	return out, nil
}

func wirePicks(picks []pick, now time.Time, h24 bool, z *time.Location) (wanted, out []api.SeriesShowing) {
	wanted, out = []api.SeriesShowing{}, []api.SeriesShowing{}
	for _, x := range picks {
		s := api.SeriesShowing{Start: x.p.Start, Stop: x.p.Stop, Title: x.p.Title, Sub: x.p.Sub, Code: x.p.Code, Why: written(x.why, h24, z)}
		if strings.Contains(x.why, mark) {
			s.WhyTimed = x.why
		}
		switch {
		case x.why == "":
			if x.clock {
				s.Note = noteByClock
			}
			wanted = append(wanted, s)
		case len(out) < mostLeftOut && time.Unix(x.p.Start, 0).Before(now.Add(showsAhead)):
			out = append(out, s)
		}
	}
	return wanted, out
}

// waits says why nothing is on the schedule: "No upcoming recordings. The guide goes up to Saturday." timed is that with
// the moment, where it names a time of day.
func (r *Rule) waits(ps []model.Program, channel string, now time.Time, z *time.Location, h24 bool) (say, timed string) {
	const nothing = "No upcoming recordings. "
	if r.Span > 0 {
		return nothing + "This week's recordings were removed.", "" // the guide has no say in it
	}
	reach := now
	for _, p := range ps {
		reach = latest(reach, time.Unix(p.Stop, 0))
	}
	if !reach.After(now) {
		say := nothing + "The guide has no listings for " + channel + "."
		if r.At != anytime {
			say += " It records by time."
		}
		return say, ""
	}
	word, clocked := until(reach, now, z, h24)
	if clocked {
		timed = nothing + "The guide goes up to " + play.Stamp(reach) + "."
	}
	return nothing + "The guide goes up to " + word + ".", timed
}

// until is a moment ahead as people name it: "11 PM tonight", "tomorrow", "Saturday", "January 4". clocked: it names the time.
func until(t, now time.Time, z *time.Location, h24 bool) (word string, clocked bool) {
	switch days := int(evening(t, z).Sub(evening(now, z)) / (24 * time.Hour)); {
	case days == 0 && minute(t, z) < 17*60:
		return oclock(t.In(z), h24) + " today", true
	case days == 0:
		return oclock(t.In(z), h24) + " tonight", true
	case days == 1:
		return "tomorrow", false
	case days < 7:
		return evening(t, z).Format("Monday"), false
	}
	return evening(t, z).Format("January 2"), false
}
