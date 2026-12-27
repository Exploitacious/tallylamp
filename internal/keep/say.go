package keep

// What somebody who has just asked for a recording is told: not that it will be recorded, but what the recorder is going to
// do with it as things stand. An app shows the sentence as it is, so that what decides it stays here, in one place.

import (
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
	out.Say, out.Warn = k.promise(who, r, out, slots[id])
	if other := k.beats(who, r, all, slots); other != "" {
		out.Say, out.Warn = out.Say+" "+other, true
	}
	if series {
		out.Say += " New episodes will be recorded too."
	}
	return out, nil
}

// promise is what will happen to it. warn: that is not simply what was asked for.
func (k *Keeper) promise(who model.Viewer, r Rec, out api.Recording, s slot) (say string, warn bool) {
	title := out.Card.Title
	// While it runs, until when: the same moment the sheet names that asks another screen about the provider connection.
	running := func() string {
		return title + " is being recorded until " + play.Clock(s.to.In(k.o.Zone()), k.clock24(who)) + "."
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
func (k *Keeper) beats(who model.Viewer, r Rec, all []Rec, slots map[int64]slot) string {
	for _, o := range all {
		s := slots[o.ID]
		if s.clash == nil || s.clash.ID != r.ID {
			continue
		}
		name := "Another recording"
		if k.sees(who, o) && !k.closed(who, o) {
			name = o.Title
		}
		if s.later {
			return name + " overlaps it and is saved from catch-up later instead."
		}
		return name + " overlaps it. Only one can be recorded, and " + r.Title + " has priority."
	}
	return ""
}

// overlaps says of a rule that was just made or changed which of what it will record has no room.
func (k *Keeper) overlaps(who model.Viewer, coming []api.Recording) string {
	var say string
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
	}
	switch more {
	case 0:
		return say
	case 1:
		return say + " 1 more episode overlaps another recording."
	}
	return say + " " + strconv.Itoa(more) + " more episodes overlap other recordings."
}
