package browse

// My list, a program at a time: saved for later with its card, whether it can still be played, and gone
// by itself some days after nothing in the house or the archive can play it any more.

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// goneStays is how long something that nothing can play stays on the list before it leaves by itself.
const goneStays = 7 * 24 * time.Hour

// The states of a saved program (api.SavedProgram).
const (
	coming   = "coming"
	onNow    = "on"
	recorded = "recorded"
	archive  = "archive"
	lost     = "gone"
)

func savedKey(channel string, start int64) string {
	return channel + "@" + strconv.FormatInt(start, 10)
}

// ToSave implements api.ProgramView: the program of a channel that starts then, as it is kept on a list. It
// refuses what this viewer may not hear of, and what is over and can't be played.
func (b *Browse) ToSave(ctx context.Context, who model.Viewer, channel string, start int64) (store.SavedProgram, error) {
	no := store.SavedProgram{}
	v, err := b.view(ctx, who)
	if err != nil {
		return no, err
	}
	i, ok := v.s.ChannelAt(v.s.Resolve(b.st.Resolve(channel)))
	if !ok || v.s.Live.ChannelReach(i) > v.p.reach {
		return no, gone("That channel")
	}
	c := &v.s.Live.Channels[i]
	if v.shut(i) {
		return no, shutAt(c.Key)
	}
	p, ok := v.airedAt(i, start)
	if !ok || p.Start != start || !catalog.Suits(v.p.reach, &p) {
		return no, gone("That program")
	}
	if !v.savable(i, p) {
		return no, &api.Fail{Status: http.StatusConflict, Code: "over", Message: "This program already aired and can't be played."}
	}
	snap := store.Snap{Kind: "program", Title: p.Title, Sub: c.Name, Logo: c.LogoID, Hue: hueOf(p, c)}
	for _, x := range c.Variants {
		snap.Sources = append(snap.Sources, x.Source) // by these the channel is followed when it is renamed
	}
	return store.SavedProgram{Profile: v.p.id, Channel: c.Key, Start: p.Start, Stop: p.Stop, Title: p.Title, Sub: p.Sub, Rating: p.Rating, Age: p.Age, Snap: snap}, nil
}

// savable: it is still to come, on, or can still be played.
func (v *view) savable(i int, p model.Program) bool {
	key := v.s.Live.Channels[i].Key
	if p.Stop > v.now || v.archived(i, p.Start) != 0 || v.onDisk(key, p.Start) {
		return true
	}
	_, ok := v.recordingOf(key, p.Title, p.Start, p.Stop)
	return ok
}

// savedProgram is one entry as this person may see it; false when they may not at all.
func (v *view) savedProgram(x *store.SavedProgram) (api.SavedProgram, bool) {
	key := v.s.Resolve(v.b.st.Resolve(x.Channel))
	i, listed := v.s.ChannelAt(key)
	if v.p.reach != catalog.Everyone {
		// A profile can turn into a child's after things were saved on it. Where the channel is gone nobody
		// can say how far they see.
		p := model.Program{Start: x.Start, Stop: x.Stop, Title: x.Title, Sub: x.Sub, Rating: x.Rating, Age: x.Age}
		if !listed || v.s.Live.ChannelReach(i) > v.p.reach || !catalog.Suits(v.p.reach, &p) {
			return api.SavedProgram{}, false
		}
	}
	card := api.Card{Key: key, Kind: "program", Title: x.Title, Sub: x.Snap.Sub, Logo: x.Snap.Logo, Hue: x.Snap.Hue, Starts: x.Start, Ends: x.Stop, Listed: true}
	if listed {
		c := &v.s.Live.Channels[i]
		card.Sub, card.Number, card.Fav, card.Lock = c.Name, c.Number, v.p.fav[c.Key], v.lock(i)
		v.logo(&card, c)
	}
	out := api.SavedProgram{Key: savedKey(x.Channel, x.Start), Channel: key, Start: x.Start, Stop: x.Stop, State: lost}
	switch r, ok := v.recordingOf(key, x.Title, x.Start, x.Stop); {
	case x.Start > v.now && listed:
		out.State = coming
	case x.Stop > v.now && x.Start <= v.now && listed:
		out.State, card.Play = onNow, &api.Target{Key: key}
		card.On = &api.OnAir{Title: x.Title, Start: x.Start, Stop: x.Stop}
	case ok:
		// What plays is the recording, and the card says so: an app then treats it as one.
		out.State, card.Kind, card.Key, card.Play, card.InHouse = recorded, "recording", r.Card.Key, &api.Target{Key: r.Card.Key}, true
	case listed && x.Stop <= v.now:
		until, disk := v.archived(i, x.Start), v.onDisk(key, x.Start)
		if until != 0 || disk {
			out.State, out.Until, card.InHouse = archive, until, disk
			card.Play = &api.Target{Key: key, Start: x.Start, Stop: x.Stop}
		}
	}
	if out.State == lost && x.Lost != 0 {
		out.Goes = "Will be removed on " + time.Unix(x.Lost, 0).Add(goneStays).In(v.zone()).Format("January 2")
	}
	if v.shutKey(key) { // the channel is no secret, what is on is
		card.Title, card.Lock, card.On = api.SayLocked, api.LockShut, nil
	}
	out.Card = card
	return out, true
}

// programs is this person's list of them.
func (v *view) programs(ctx context.Context) ([]api.SavedProgram, error) {
	all, err := v.b.st.SavedPrograms(ctx, v.p.id)
	if err != nil {
		return nil, fmt.Errorf("browse: reading saved programs: %w", err)
	}
	out := []api.SavedProgram{}
	for i := range all {
		if p, ok := v.savedProgram(&all[i]); ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// SweepSaved notes since when nothing can play what people saved, and takes away what has been like that for a
// week. Before the lists are read nothing can be told, and nothing is touched.
func (b *Browse) SweepSaved(ctx context.Context) error {
	if len(b.cat.Current().Live.Channels) == 0 {
		return nil
	}
	all, err := b.st.AllSavedPrograms(ctx)
	if err != nil {
		return fmt.Errorf("browse: reading saved programs: %w", err)
	}
	views := map[string]*view{}
	for i := range all {
		x := &all[i]
		v := views[x.Profile]
		if v == nil {
			who, err := b.st.Profile(ctx, x.Profile)
			if err != nil {
				return fmt.Errorf("browse: whose program: %w", err)
			}
			if v, err = b.view(ctx, model.Viewer{Profile: x.Profile, Adult: who.Kind == store.Adult}); err != nil {
				return err
			}
			views[x.Profile] = v
		}
		p, ok := v.savedProgram(x)
		switch {
		case !ok: // out of a child's reach: a grown-up's profile once, and theirs again perhaps
		case p.State != lost && x.Lost != 0:
			err = b.st.LoseProgram(ctx, x.Profile, x.Channel, x.Start, 0)
		case p.State != lost:
		case x.Lost == 0:
			err = b.st.LoseProgram(ctx, x.Profile, x.Channel, x.Start, v.now)
		case v.now-x.Lost >= int64(goneStays/time.Second):
			err = b.st.RemoveProgram(ctx, x.Profile, x.Channel, x.Start)
		}
		if err != nil {
			return fmt.Errorf("browse: looking after saved programs: %w", err)
		}
	}
	return nil
}
