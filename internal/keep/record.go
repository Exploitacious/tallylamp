package keep

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

const (
	checkEvery = 5 * time.Second  // on a running recording
	stalled    = 20 * time.Second // the reel has not grown for this long: start again
	starting   = 40 * time.Second // the same before it has grown at all: a slow engine is not a dead one
	roomEvery  = 30 * time.Second
	tailMost   = 25 * time.Second // the longest a recording stays on after its time, for the picture to get there
	tailEvery  = 500 * time.Millisecond
	archiveLag = 5 * time.Minute // the provider's archive needs a moment after the end, unless Options say otherwise
	archiveMax = 3 * time.Hour   // one attempt at fetching from it
)

// askAbout asks whoever is in the way of a recording that is about to start. It
// asks again when somebody else is in the way by then.
func (k *Keeper) askAbout(ctx context.Context, r Rec, s slot) {
	st := k.d.Line.Status()
	use := st.Use
	if use.Use == "" || use.Use == model.UseFetch || use.Use == model.UseRecording || use.Channel == r.Channel {
		return // nobody is in the way
	}
	if k.archived(r, r.Stop) && (!r.Must || use.First() == nil) {
		return // it is fetched later. Only a screen that comes first is not stopped for a must-have one without having been asked
	}
	if use.Use == model.UseFilm {
		return // it is in the house within minutes and gives way by itself
	}
	k.mu.Lock()
	if q := k.asked[r.ID]; q != nil && q.src == use.Source && !q.missed(use) {
		k.mu.Unlock()
		return
	}
	first := use.First() != nil && !r.Must
	q := &question{src: use.Source, tv: use.Use == model.UseExternal || first, once: first}
	k.asked[r.ID] = q
	epoch := k.epoch
	k.mu.Unlock()
	k.wg.Go(func() {
		v, by := k.d.People.AskAboutRecording(ctx, play.Due{
			Title: r.Title, Channel: r.Channel, On: k.channelName(r), Start: r.Start, By: s.from, Must: r.Must,
		})
		k.mu.Lock()
		q.verdict, q.by = v, by
		k.mu.Unlock()
		// After a file has replaced the list, the number is another recording, about which nobody was asked.
		skip := func(fn func(*Rec)) {
			k.mark(ctx, r.ID, func(r *Rec) {
				if k.replacements() == epoch {
					fn(r)
				}
			})
		}
		switch {
		case v == play.Skip && k.archived(r, r.Stop):
			skip(func(r *Rec) { r.State, r.Archive, r.Note = Waiting, true, play.NoteCatchup })
		case v == play.Skip:
			skip(func(r *Rec) { r.State, r.Note = Missed, noteSkipped })
		}
		k.nudge()
	})
}

func (k *Keeper) channelName(r Rec) string {
	if ch, ok := k.d.Guide.Channel(r.Channel); ok {
		return ch.Name
	}
	return r.Title
}

// begin starts the job that makes a recording.
func (k *Keeper) begin(ctx context.Context, r Rec, s slot) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.jobs[r.ID] != nil {
		return
	}
	jctx, cancel := context.WithCancelCause(ctx)
	j := &job{cancel: cancel, done: make(chan struct{})}
	k.jobs[r.ID], k.tried[r.ID] = j, true
	k.wg.Go(func() {
		defer cancel(nil)
		k.record(jctx, r.ID, j)
		k.mu.Lock()
		delete(k.jobs, r.ID)
		k.mu.Unlock()
		close(j.done)
		k.nudge()
	})
}

// now is a recording as it is at this moment, with its slot: both can change while
// it runs.
func (k *Keeper) now(id int64) (Rec, slot, bool) {
	all := k.all()
	s, planned := plan(all, k.fromArchive(all))[id]
	i := slices.IndexFunc(all, func(r Rec) bool { return r.ID == id })
	if i < 0 {
		return Rec{}, slot{}, false
	}
	return all[i], s, planned
}

// record is one recording from its start to its end, through every interruption.
func (k *Keeper) record(ctx context.Context, id int64, j *job) {
	r, _, ok := k.now(id)
	if !ok {
		return
	}
	if err := k.pin(ctx, r); err != nil {
		k.log.Error("keep: a recording could not begin", "id", id, "error", err)
		return // tried again at the next look
	}
	why := "" // the last known reason for anything missing
	if r.State == Recording {
		why = noteOff // it was running when the server went down
	}
	for failures := 0; ; {
		r, s, ok := k.now(id)
		if !ok {
			return
		}
		if stopped := context.Cause(ctx); stopped != nil {
			if errors.Is(stopped, errStopped) {
				k.close(ctx, r, noteStopped(time.Now().In(k.o.Zone())))
			}
			return // shutting down: it goes on after the restart
		}
		if !time.Now().Before(s.to) {
			k.finish(ctx, r, why)
			return
		}
		if full, err := k.full(); err != nil {
			k.log.Error("keep: how much room is left", "error", err)
		} else if full {
			k.close(ctx, r, noteFull)
			return
		}

		err := k.capture(ctx, r, s, j, failures, &why)
		wait := time.Duration(0)
		var busy *model.Busy
		switch {
		case err == nil:
			failures = 0
			continue
		case errors.As(err, &busy) || errors.Is(err, model.ErrLineBusy):
			who := holderName(busy)
			switch {
			case !k.archived(r, r.Stop):
				why = noteLost(who)
				k.mark(ctx, id, func(r *Rec) { r.State, r.Note = Waiting, noteWaiting(who) })
			case k.hasSome(ctx, r):
				// It was interrupted. It goes on when the line is free again, because what is
				// here is here, and the archive fills the hole.
				if why == "" || why == noteDown { // now it is known why it broke off
					why = noteLost(who)
				}
				k.mark(ctx, id, func(r *Rec) { r.State, r.Note = Waiting, noteRest(noteBusy(who)) })
			default:
				k.mark(ctx, id, func(r *Rec) { r.State, r.Archive, r.Note = Waiting, true, play.NoteCatchup })
				return
			}
			k.whenOpen(ctx, r, s)
			continue
		case errors.Is(err, errNoSource):
			why, wait = noteNoSource, 10*time.Second // the lists may still be loading
		default:
			failures++
			why, wait = noteDown, min(30*time.Second, time.Duration(failures)*2*time.Second)
			k.log.Warn("keep: the channel of a recording did not come in", "id", id, "failures", failures)
			k.log.Debug("keep: why it did not come in", "id", id, "error", err) // may name an address
		}
		sleep(ctx, min(wait, time.Until(s.to)))
	}
}

var (
	errNoSource = errors.New("keep: the channel has no source")
	errQuiet    = errors.New("keep: the channel stopped coming in")
)

// capture gets the channel onto the reel, by joining it or by asking for the line,
// and stays until the slot is over or the channel is gone. The pin does the rest.
func (k *Keeper) capture(ctx context.Context, r Rec, s slot, j *job, failures int, why *string) error {
	src, channel, err := k.source(r, failures)
	if err != nil {
		return err
	}
	if channel != r.Channel { // the game moved
		k.mark(ctx, r.ID, func(r *Rec) { r.Channel = channel })
		r.Channel = channel
		if err := k.pin(ctx, r); err != nil {
			return err
		}
	}
	take, agreed, movers := k.consent(r)
	var stopped model.Viewer // whose clock writes the hour, for the screen that is told why it stopped
	if vs := k.d.Line.Status().Use.Viewers; len(vs) > 0 {
		stopped = vs[0]
	}
	grant := func() (model.Grant, error) {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		name := k.channelName(r)
		return k.d.Line.Claim(cctx, model.Claim{
			Use: model.UseRecording, Source: src, Channel: channel, Key: channel, Title: name, Priority: model.PriRecording,
			Take: take, Who: model.Viewer{Adult: agreed}, // a grown-up agreed to stop the TV
			Recording: &model.LineRecording{Title: r.Title, Until: s.to, Must: r.Must},
			Reason:    k.tookOver(r, name, k.clockOf(stopped)(s.to)),
		})
	}
	reader, err := k.d.Reel.Join(ctx, src, channel, grant)
	if err != nil {
		return err
	}
	defer reader.Close()
	k.spent(r.ID)
	for _, screen := range movers {
		k.d.People.Move(screen, channel)
	}

	k.setSource(j, src)
	k.d.Line.Recording(src, k.onLine(r, src, s.to))
	k.mark(ctx, r.ID, func(r *Rec) { r.State, r.Note = Recording, "" })
	defer func() {
		k.setSource(j, "")
		k.d.Line.Recording(src, k.stillOn(src)) // another recording may share the channel
	}()

	began, seen := time.Now(), false
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	_, edge := reader.Window()
	grew, room := began, began
	for {
		r, s, ok := k.now(r.ID)
		if !ok {
			return nil
		}
		over := time.NewTimer(time.Until(s.to))
		select {
		case <-ctx.Done():
			over.Stop()
			return nil
		case <-over.C:
			k.tail(ctx, r, reader, s.to)
			return nil
		case <-tick.C:
			over.Stop()
		}
		now := time.Now()
		k.d.Line.Recording(src, k.onLine(r, src, s.to))
		if _, e := reader.Window(); e.After(edge) {
			edge, grew = e, now
		}
		on, _, ok := k.d.Reel.OnAir()
		here := ok && on == src
		seen = seen || here
		limit := stalled
		if grew.Equal(began) {
			limit = starting
		}
		// Taken right after it began, it was never seen on the air here; the line knows.
		e, taken := k.takenSince(src, began)
		if !here && (seen || taken) || now.Sub(grew) >= limit {
			*why = noteDown
			if taken {
				*why = noteTaken(e.At.In(k.o.Zone()), nameOf(e.By))
			}
			return errQuiet
		}
		if now.Sub(room) >= roomEvery {
			room = now
			if full, err := k.full(); err == nil && full {
				return nil // the caller finds out and closes it
			}
			if kept, err := k.d.Reel.Kept(ctx, r.ID); err == nil {
				k.grown(r.ID, kept.Bytes)
			}
		}
	}
}

// tail stays until the picture has reached the end too. What comes in was on air up to 15 s before
// (internal/live), so by the clock alone every recording would lose its last words. The next
// recording does not wait for them.
func (k *Keeper) tail(ctx context.Context, r Rec, reader model.LiveReader, to time.Time) {
	for last := time.Now().Add(tailMost); time.Now().Before(last) && ctx.Err() == nil; sleep(ctx, tailEvery) {
		if _, edge := reader.Window(); !edge.Before(to) {
			return
		}
		for _, o := range k.all() {
			if o.ID != r.ID && (o.State == Scheduled || o.State == Waiting && !o.Archive) && o.Channel != r.Channel && !o.Start.Add(-o.PadStart).After(time.Now().Add(tailEvery)) {
				return
			}
		}
	}
}

// source is what to try for a recording. After a failure it is the next one.
func (k *Keeper) source(r Rec, failures int) (model.SourceID, string, error) {
	src, onChannel, on := k.d.Reel.OnAir()
	if r.Event != "" {
		if ev, ok := k.d.Guide.Event(r.Event); ok && len(ev.Feeds) > 0 {
			for _, f := range ev.Feeds {
				if on && f.Channel == onChannel {
					return src, onChannel, nil
				}
			}
			f := ev.Feeds[failures%len(ev.Feeds)]
			return f.Source, f.Channel, nil
		}
	}
	// On the channel that is already on, any variant is the right one.
	if on && onChannel == r.Channel {
		return src, onChannel, nil
	}
	for _, u := range k.d.Line.Status().Others {
		if u.Channel == r.Channel && u.Sharable && u.Source != "" {
			return u.Source, r.Channel, nil
		}
	}
	all := k.d.People.Sources(r.Channel)
	if len(all) == 0 {
		return "", "", errNoSource
	}
	return all[failures%len(all)], r.Channel, nil
}

// consent is what people said, as long as the ones who said it still have the
// line. A must-have recording needs none from people here, and always one before
// another app is stopped. agreed: a grown-up who sits elsewhere said it about the TV, another app or a
// screen that comes first, and does not switch anywhere themselves.
func (k *Keeper) consent(r Rec) (take, agreed bool, movers []string) {
	use := k.d.Line.Status().Use
	k.mu.Lock()
	defer k.mu.Unlock()
	q := k.asked[r.ID]
	if q != nil && q.verdict == play.Record && q.src == use.Source && !q.missed(use) {
		if q.tv {
			return true, true, nil
		}
		return true, false, q.by
	}
	return r.Must, false, nil
}

// spent: the line was had with what a grown-up said about a screen that comes first. When somebody gives it
// back to that screen, the recording waits like any other instead of taking it again.
func (k *Keeper) spent(id int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if q := k.asked[id]; q != nil && q.once {
		q.verdict = play.NoAnswer
	}
}

// whenOpen waits until asking for the line makes sense again.
func (k *Keeper) whenOpen(ctx context.Context, r Rec, s slot) {
	end := time.NewTimer(time.Until(s.to))
	defer end.Stop()
	for {
		changed := k.d.Line.Changed()
		st := k.d.Line.Status()
		on := false
		if _, ch, ok := k.d.Reel.OnAir(); ok && ch == r.Channel {
			on = true
		}
		take, agreed, _ := k.consent(r)
		if take && !agreed { // a must-have one stops people here, nothing else
			take = st.Use.Use != model.UseExternal && st.Use.Use != model.UseRecording && st.Use.External == nil
		}
		if on || take || st.State == model.LineFree || (st.State == model.LineUnknown && st.Use.Use == "") || st.Use.Use == model.UseFetch {
			// Not at once: a refusal and its reason can take a moment to agree.
			sleep(ctx, 2*time.Second)
			return
		}
		select {
		case <-changed:
		case <-end.C:
			return
		case <-ctx.Done():
			return
		}
	}
}

// grown notes the size of a running recording. It is stored when it is over.
func (k *Keeper) grown(id, bytes int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if r, ok := k.recs[id]; ok {
		r.Bytes = bytes
		k.recs[id] = r
	}
}

func (k *Keeper) setSource(j *job, src model.SourceID) {
	k.mu.Lock()
	j.src = src
	k.mu.Unlock()
}

// tookOver is for the screen a must-have recording stops: the booking and when it ends, the channel said once.
func (k *Keeper) tookOver(r Rec, channel, until string) string {
	what := r.Title
	if what != channel {
		what += " on " + channel
	}
	return play.SayRecordingTookOver(what, k.partOf(model.Viewer{}, r) != "", until)
}

// onLine is a running recording as the line knows it. Two can share a channel: it goes by the one that goes on longest,
// and one of them being a must is enough.
func (k *Keeper) onLine(r Rec, src model.SourceID, until time.Time) *model.LineRecording {
	title := r.Title
	if lead, s, ok := k.leading(src, nil); ok {
		title, until = lead.Title, s.to
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	must := r.Must
	for id, j := range k.jobs {
		must = must || j.src == src && k.recs[id].Must
	}
	return &model.LineRecording{Title: title, Until: until, Must: must}
}

// stillOn describes another running recording on the same source, if there is one.
func (k *Keeper) stillOn(src model.SourceID) *model.LineRecording {
	r, s, ok := k.leading(src, nil)
	if !ok {
		return nil
	}
	return k.onLine(r, src, s.to)
}

func (k *Keeper) takenSince(src model.SourceID, since time.Time) (model.LineEnd, bool) {
	for _, e := range k.d.Line.Status().Ended {
		if e.Source == src && !e.At.Before(since) && e.By.Name != "" {
			return e, true
		}
	}
	return model.LineEnd{}, false
}

func (k *Keeper) full() (bool, error) {
	room, err := k.d.Reel.Room()
	return err == nil && room < roomNeeded, err
}

func holderName(b *model.Busy) string {
	if b != nil && len(b.Holder.Viewers) > 0 {
		return nameOf(b.Holder.Viewers[0])
	}
	if b != nil && b.Holder.Use == model.UseRecording {
		return b.Holder.Title
	}
	return "something else"
}

func nameOf(v model.Viewer) string {
	if v.First && v.Where != "" { // it stands for the room, on whoever's profile it was left
		return v.Where
	}
	if v.Name != "" {
		return v.Name
	}
	if v.Where != "" {
		return v.Where
	}
	return "Someone"
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(max(0, d))
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// ---- from the archive ----

// archived reports whether the provider keeps this channel long enough to fetch the recording
// later, seen from a moment.
func (k *Keeper) archived(r Rec, at time.Time) bool {
	_, days := k.archiveSource(r)
	return r.Event == "" && days > 0 && at.Before(r.Start.AddDate(0, 0, days))
}

// fromArchive picks the ones to come that the archive will have.
func (k *Keeper) fromArchive(recs []Rec) map[int64]bool {
	out := map[int64]bool{}
	for _, r := range recs {
		if r.open() && k.archived(r, r.Stop) {
			out[r.ID] = true
		}
	}
	return out
}

func (k *Keeper) archiveSource(r Rec) (model.SourceID, int) {
	ch, ok := k.d.Guide.Channel(r.Channel)
	if !ok {
		return "", 0
	}
	var src model.SourceID
	days := 0
	for _, v := range ch.Variants {
		if v.Catchup > days {
			src, days = v.Source, v.Catchup
		}
	}
	return src, days
}

// hasSome reports whether anything of a program is here.
func (k *Keeper) hasSome(ctx context.Context, r Rec) bool {
	kept, err := k.d.Reel.Kept(ctx, r.ID)
	if err != nil {
		return false // then the archive brings all of it
	}
	return slices.ContainsFunc(kept.Stretches, func(s model.Stretch) bool { return s.To.After(r.Start) && s.From.Before(r.Stop) })
}

// finish is the end of a recording's time. What it has missed, whoever had the line and whatever broke,
// is fetched from the archive if there is one; without one it is closed, and says what is missing.
func (k *Keeper) finish(ctx context.Context, r Rec, why string) {
	if !k.archived(r, time.Now()) {
		k.close(ctx, r, why)
		return
	}
	kept, err := k.d.Reel.Kept(ctx, r.ID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		k.log.Error("keep: looking at a recording", "id", r.ID, "error", err)
		return // looked at again
	}
	// Of the program itself everything the archive has is fetched, a few seconds in the middle too. The last of
	// what is kept after its end is not worth the line.
	if from, to, some := missing(r, kept); !some || !from.Before(r.Stop.Add(-joint)) && to.Sub(from) <= enough {
		k.close(ctx, r, why)
		return
	}
	note := play.NoteCatchup
	if len(kept.Stretches) > 0 {
		note = noteRest(why)
	}
	k.mark(ctx, r.ID, func(r *Rec) {
		if r.open() {
			r.State, r.Archive, r.Note = Waiting, true, note
		}
	})
}

// whole: nothing worth a word is missing.
func whole(r Rec, k Kept) bool {
	state, _ := judge(r, k, "")
	return state == Done
}

// hunt is how fetching one recording from the archive is going.
type hunt struct {
	next  time.Time
	fails int
	empty int // times the archive answered and had nothing more
}

const (
	huntRest = 10 * time.Minute // the longest pause between two attempts
	huntMost = 6                // this many answers without anything new: it has no more
)

// archive fetches a recording that was put off, when it is over, the archive has it and nobody
// needs the line. Anyone who does gets it at once; the next attempt goes on from there.
func (k *Keeper) archive(ctx context.Context, r Rec, now time.Time) {
	k.mu.Lock()
	h := k.hunts[r.ID]
	k.mu.Unlock()
	if k.busy(r.ID) || now.Before(r.Stop.Add(r.PadStop+k.o.ArchiveLag)) || now.Before(h.next) {
		return
	}
	if !k.archived(r, now) {
		k.close(ctx, r, noteExpired)
		return
	}
	if h.empty >= huntMost {
		k.close(ctx, r, noteNoHelp)
		return
	}
	st := k.d.Line.Status()
	if st.State == model.LineBusy || (st.State == model.LineUnknown && st.Sees) {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for id := range k.jobs {
		if k.recs[id].Archive {
			return // one at a time
		}
	}
	jctx, cancel := context.WithCancelCause(ctx)
	j := &job{cancel: cancel, done: make(chan struct{})}
	k.jobs[r.ID] = j
	k.wg.Go(func() {
		defer cancel(nil)
		more, err := k.fetch(jctx, r)
		if err != nil && jctx.Err() == nil {
			k.log.Debug("keep: fetching from the archive", "id", r.ID, "error", err) // may name an address
		}
		k.mu.Lock()
		switch h := k.hunts[r.ID]; {
		case more || err == nil:
			delete(k.hunts, r.ID)
		case errors.Is(context.Cause(jctx), errReplaced):
			// It was stopped here, for a file that may yet be refused: that is no answer of the archive's.
		default:
			// A line in use, hours in which nothing may be fetched and a provider that is down
			// say nothing about what the archive has.
			var busy *model.Busy
			if h.fails++; !errors.As(err, &busy) && !errors.Is(err, model.ErrLineBusy) && !errors.Is(err, model.ErrUnavailable) {
				h.empty++
			}
			h.next = time.Now().Add(min(huntRest, time.Duration(h.fails)*lookEvery))
			k.hunts[r.ID] = h
		}
		delete(k.jobs, r.ID)
		k.mu.Unlock()
		close(j.done)
		k.nudge()
	})
}

// fetch brings in the first stretch that is missing. more says that something came.
func (k *Keeper) fetch(ctx context.Context, r Rec) (more bool, err error) {
	if full, err := k.full(); err != nil || full {
		if full {
			k.close(ctx, r, noteFull)
		}
		return false, err
	}
	kept, err := k.d.Reel.Kept(ctx, r.ID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	from, to, some := missing(r, kept)
	if !some {
		k.close(ctx, r, "")
		return true, nil
	}
	if err := k.pin(ctx, r); err != nil {
		return false, err
	}
	src, _ := k.archiveSource(r)
	ctx, cancel := context.WithTimeout(ctx, archiveMax)
	defer cancel()
	var lost <-chan struct{}
	reader, err := k.d.Reel.Catchup(ctx, src, r.Channel, from, to, func() (model.Grant, error) {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		// Background work: it yields to everybody without a word. It says that it is for a
		// recording, because those are fetched also in a house that wants no films in advance.
		g, err := k.d.Line.Claim(cctx, model.Claim{
			Use: model.UseFetch, Source: src, Channel: r.Channel, Key: r.Channel, Title: r.Title, Priority: model.PriFetch,
			Recording: &model.LineRecording{Title: r.Title},
		})
		if err != nil {
			return nil, err
		}
		lost = g.Revoked()
		return g, nil
	})
	if err != nil {
		return false, err
	}
	defer reader.Close()
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	_, edge := reader.Window()
	limit := starting // a slow archive is not an empty one
	for grew := time.Now(); ; {
		select {
		case <-lost:
			return true, nil // somebody wants to watch something: later
		case <-ctx.Done():
			return false, ctx.Err()
		case <-tick.C:
		}
		_, e := reader.Window()
		if e.After(edge) {
			edge, grew, more, limit = e, time.Now(), true, stalled
		}
		if !edge.Before(to.Add(-joint)) {
			break
		}
		if time.Since(grew) >= limit {
			err = errQuiet
			break
		}
	}
	if kept, e := k.d.Reel.Kept(ctx, r.ID); e != nil {
		return more, e
	} else if at, end, some := missing(r, kept); !some || at.After(r.Stop.Add(-joint)) && end.Sub(at) > 0 && err != nil && whole(r, kept) {
		k.close(ctx, r, "") // all of it, or all but what comes after the end
		return true, nil
	}
	return more, err // a further gap is the next attempt's
}
