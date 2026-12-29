package keep

// What somebody who has just asked for a recording is told: not that it will be recorded, but what the recorder is going to
// do with it as things stand. An app shows the sentence as it is, so that what decides it stays here, in one place.

import (
	"cmp"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// told is one recording in the answer to whoever has just asked for it, or changed it. had: it was there before they asked.
// series: they asked for every new episode, of which this is the one at hand.
func (k *Keeper) told(who model.Viewer, id int64, had, series bool) (api.Recording, error) {
	r, err := k.find(id)
	if err != nil {
		return api.Recording{}, play.ErrNotFound
	}
	all := k.all()
	slots := plan(all, k.fromArchive(all))
	out := k.wire(who, r, slots[id])
	out.Had = had
	clock := k.clockOf(who)
	out.Say, out.Warn = k.tells(who, r, out, all, slots, series, clock)
	if timed, _ := k.tells(who, r, withMoments(out), all, slots, series, stamp); timed != out.Say {
		out.SayTimed = timed
	}
	return out, nil
}

// withMoments is the recording with its sentences as an app that writes its own times reads them.
func withMoments(r api.Recording) api.Recording {
	r.Clash, r.Plan, r.Note = cmp.Or(r.ClashTimed, r.Clash), cmp.Or(r.PlanTimed, r.Plan), cmp.Or(r.NoteTimed, r.Note)
	return r
}

// tells is what is said of one that was asked for: what becomes of it, and what becomes of another because of it. at
// writes a time of day that is not already in out: this viewer's clock, or the moment for an app with its own.
func (k *Keeper) tells(who model.Viewer, r Rec, out api.Recording, all []Rec, slots map[int64]slot, series bool, at func(time.Time) string) (say string, warn bool) {
	say, warn = k.promise(who, r, out, slots[r.ID], at)
	if other := k.beats(who, r, all, slots, at); other != "" {
		say, warn = say+" "+other, true
	}
	if series {
		// Not "every new episode will be recorded": a rule cannot promise that.
		say += " A rule for new episodes is saved."
	}
	return say, warn
}

// clockOf writes a time of day as this viewer reads a clock.
func (k *Keeper) clockOf(who model.Viewer) func(time.Time) string {
	return func(t time.Time) string { return play.Clock(t.In(k.o.Zone()), k.clock24(who)) }
}

// byChannel: booked by hand, or by a rule by the clock, and never named. It goes by its channel, which does not say which
// one it is: only its hours do.
func (k *Keeper) byChannel(r Rec, title string) bool {
	ch, ok := k.d.Guide.Channel(r.Channel)
	return ok && !r.OfProgram && title == ch.Name
}

// called is what a sentence calls a recording: one that goes by its channel with its hour.
func (k *Keeper) called(r Rec, title string, at func(time.Time) string) string {
	if k.byChannel(r, title) {
		return title + " at " + at(r.Start)
	}
	return title
}

// promise is what will happen to it. warn: that is not simply what was asked for.
func (k *Keeper) promise(who model.Viewer, r Rec, out api.Recording, s slot, at func(time.Time) string) (say string, warn bool) {
	title := k.called(r, out.Card.Title, at)
	// While it runs, until when: the same moment the sheet names that asks another screen about the provider connection.
	running := func() string {
		say := title + " is being recorded until " + at(s.to)
		if part := k.partOf(who, r); part != "" {
			say += ", a part of " + part
		}
		return say + "."
	}
	switch r.State {
	case Done:
		return title + " is saved.", false
	case Partial:
		return "Only part of " + title + " is saved. " + out.Note, true
	case Missed, Skipped:
		return title + " wasn't recorded. " + out.Note, true
	}
	switch {
	case r.Archive:
		return title + " will be saved from catch-up later.", false
	case s.clash != nil && !s.later:
		return "Recording conflict for " + title + ". " + out.Clash + ". " + out.Plan, true
	case s.later:
		return title + " will be recorded. " + out.Plan, false
	case r.State == Recording:
		return running(), false
	case r.State == Waiting:
		return title + " isn't being recorded yet. " + out.Note + ".", true
	case time.Now().Before(s.from):
		return title + " will be recorded.", false
	}
	// It is due: the recorder asks for the provider connection in a moment. What it will meet there is known now.
	use := k.d.Line.Status().Use
	if use.Use != model.UseLive && use.Use != model.UseExternal || use.Channel == r.Channel {
		return running(), false
	}
	switch {
	case r.Must && use.Use == model.UseLive && use.First() == nil:
		return running() + " It takes priority over what was streaming here.", true
	case k.archived(r, r.Stop):
		return "Something else is streaming, so " + title + " will be saved from catch-up later.", false
	}
	return "Something else is streaming, so " + title + " isn't being recorded yet. Viewers are asked first.", true
}

// beats says that another one loses its time to this one.
func (k *Keeper) beats(who model.Viewer, r Rec, all []Rec, slots map[int64]slot, at func(time.Time) string) string {
	for _, o := range all {
		s := slots[o.ID]
		if s.clash == nil || s.clash.ID != r.ID {
			continue
		}
		name := "Another recording"
		if k.sees(who, o) && !k.closed(who, o) {
			name = k.called(o, o.Title, at)
		}
		if s.later {
			return name + " overlaps it and is saved from catch-up later instead."
		}
		return name + " overlaps it. Only one can be recorded, and " + k.called(r, r.Title, at) + " has priority."
	}
	return ""
}

// overlaps says of a rule that was just made or changed which of what it will record has no room. timed is the same with
// moments in place of the day and the times, which a screen in another time zone writes on its own clock.
func (k *Keeper) overlaps(coming []api.Recording) (say, timed string) {
	more := 0
	for _, c := range coming {
		if c.Clash == "" {
			continue
		}
		if say != "" {
			more++
			continue
		}
		day := time.Unix(c.Start, 0).In(k.o.Zone()).Format("Monday")
		say = "Recording conflict for " + day + "'s episode. " + c.Clash + ". " + c.Plan
		m := withMoments(c)
		timed = "Recording conflict for the episode at " + play.Stamp(time.Unix(c.Start, 0)) + ". " + m.Clash + ". " + m.Plan
	}
	rest := ""
	switch {
	case more == 1:
		rest = " 1 more episode overlaps another recording."
	case more > 1:
		rest = " " + strconv.Itoa(more) + " more episodes overlap other recordings."
	}
	if say == "" {
		return "", ""
	}
	return say + rest, timed + rest
}
