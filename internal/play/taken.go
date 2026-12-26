package play

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// The other side of "Switch to CNN: stops the living room TV" (docs/LINE.md, "Taken from the
// TV"). Whoever sits in front of that TV cannot be asked and cannot get the line back by
// themselves, so for as long as it is kept from them the house says so, with a way to give it
// back; and it is not kept for longer than the program it was taken for, unless somebody
// who is watching says that they still are. A TV that runs our app, a screen that always comes first, has no
// right to it in that time either, but it can ask, and what it wants is seen here and not
// through the engine.

const (
	mostTaken  = 4 * time.Hour    // a program that long is not one
	blankTaken = time.Hour        // without listings
	filmTaken  = 2 * time.Hour    // a film has come in long before
	hardlyOn   = 10 * time.Minute // a program that is over sooner is not what it was taken for
	askTaken   = time.Minute      // to answer
	tellTaken  = 45 * time.Second // an app that asks for that long is not just trying by itself
	noneTaken  = 2 * time.Minute  // nobody has asked for so long: nobody is waiting
)

// Finder may be implemented by a Catalog: what a source belongs to.
type Finder interface {
	Find(src model.SourceID) (key string, ok bool)
}

// keeping is what the player remembers about a line that was taken from another app. It
// belongs to one grant and needs Player.mu.
type keeping struct {
	grant string
	what  string    // the program it is kept for, "" when nobody knows
	until time.Time // when to ask
	told  bool      // whoever holds it knows that somebody waits
	drop  context.CancelFunc
}

// tendTaken looks after a line that is kept from another app.
func (p *Player) tendTaken(st model.LineStatus, now time.Time) {
	t := st.Taken
	p.mu.Lock()
	k := &p.kept
	if t == nil || k.grant != st.Grant {
		if k.drop != nil {
			k.drop() // a question about something that is over
		}
		*k = keeping{}
		if t != nil {
			k.grant = st.Grant
			k.what, k.until = p.keptFor(st.Use, now)
		}
	}
	if t == nil || k.drop != nil {
		p.mu.Unlock()
		return
	}
	waits, sure := p.stillWaits(t, now)
	tell := !k.told && waits && (sure || now.Sub(t.Since) >= tellTaken)
	k.told = k.told || tell
	over, what := !now.Before(k.until), k.what
	screens := p.holders(st.Use)
	p.mu.Unlock()

	switch {
	case tell:
		for _, s := range screens {
			p.send(s, "notice", api.Notice{Say: sayWaitsForLine(t.From.Client), Kind: "info", Action: &api.Action{ID: "give-back", Label: sayGiveBack}})
		}
	case !over:
	case t.Told && !waits && now.Sub(later(t.Asked, t.At)) >= noneTaken:
		// Nobody is there to give it to. The TV gets it when it asks, as always.
		if t.Yields {
			p.d.Line.LetIn(st.Use.Source)
		}
		p.keepOn(st, now)
	default:
		p.askTaken(st, what, screens)
	}
}

// stillWaits needs p.mu. It says whether whoever the line was taken from waits for it now: they have just
// asked, or have said on a screen of ours that is still there that they want to hear when it is free. sure means
// that somebody did that with a press; an app may only be trying by itself.
func (p *Player) stillWaits(t *model.Taken, now time.Time) (waits, sure bool) {
	for screen, w := range p.waits {
		if _, here := p.lamps[screen]; here && !w.unasked && (w.kind == waitNotify || w.kind == waitAfter) && t.Keeps(w.who) {
			return true, true
		}
	}
	return t.Waiting(now), t.Waiting(now) && t.Sure
}

func (p *Player) waiting(t *model.Taken, now time.Time) (waits, sure bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stillWaits(t, now)
}

// whyKept tells the TV why it gets a sheet although it always comes first.
func (p *Player) whyKept(who model.Viewer) string {
	p.mu.Lock()
	until := p.kept.what
	p.mu.Unlock()
	if ch := p.d.Line.Status().Use.Channel; until != "" && !who.Adult && !p.d.Catalog.Allowed(who.Profile, ch) {
		until = ""
	}
	return sayTakenHere(until)
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// keptFor is what somebody took the line for, and when that is over.
func (p *Player) keptFor(use model.LineUse, now time.Time) (what string, until time.Time) {
	if use.Use != model.UseLive || use.Channel == "" {
		return "", now.Add(filmTaken)
	}
	for _, pr := range p.d.Catalog.Programs(use.Channel, now, now.Add(mostTaken)) {
		if left := time.Unix(pr.Stop, 0).Sub(now); left > hardlyOn {
			return pr.Title, now.Add(min(left, mostTaken))
		}
	}
	return "", now.Add(blankTaken)
}

func (p *Player) keepOn(st model.LineStatus, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.kept.grant == st.Grant {
		p.kept.what, p.kept.until = p.keptFor(st.Use, now)
		p.kept.told, p.kept.drop = false, nil
	}
}

// holders needs p.mu. They are the screens that watch what has the line: the grown-ups'
// when there are any.
func (p *Player) holders(use model.LineUse) []string {
	var all, adults []string
	for _, s := range p.onUse(use) {
		if all = append(all, s.who.Screen); s.who.Adult {
			adults = append(adults, s.who.Screen)
		}
	}
	if len(adults) > 0 {
		return adults
	}
	return all
}

// askTaken asks whoever watches whether they still do. Without an answer the TV may have the
// line: when the engine can give it to it, only if it still wants it.
func (p *Player) askTaken(st model.LineStatus, what string, screens []string) {
	t := st.Taken
	ctx, drop := context.WithCancel(p.ctx)
	p.mu.Lock()
	if p.kept.grant != st.Grant || p.kept.drop != nil {
		p.mu.Unlock()
		drop()
		return
	}
	p.kept.drop = drop
	p.mu.Unlock()
	p.spawn(func() {
		defer drop()
		waits, _ := p.waiting(t, time.Now())
		a := p.ask(ctx, screens, api.Prompt{
			Title: sayTimeIsUp(what, t.From.Client, waits),
			Options: []api.PromptOption{
				{ID: "back", Label: sayGiveBack, Note: "Your place is kept"}, {ID: "keep", Label: sayKeep},
			},
			Default: "back",
		}, askTaken)
		now := p.d.Line.Status().Taken
		_, sure := p.waiting(now, time.Now())
		switch {
		case ctx.Err() != nil: // it is over
		case a.option == "keep":
			p.keepOn(st, time.Now())
		case a.option == "" && t.Yields && (!sure || st.Use.Use == model.UseRecording):
			// Whoever asks gets it. An app does that by itself; somebody who has pressed on a screen of
			// ours and waits there is given it below.
			p.d.Line.LetIn(st.Use.Source)
		default:
			var by model.Viewer
			for _, o := range p.d.Hub.Online() {
				if o.Screen == a.by {
					by = o
				}
			}
			p.giveBack(by, st)
		}
	})
}

var errNotKept = &Problem{http.StatusConflict, "line_changed", "The line isn't kept from anybody any more."}

// GiveBack answers POST /api/line/back: the line goes to the app it was taken from. A grown-up
// may do that, and whoever is watching.
func (p *Player) GiveBack(who model.Viewer, holder string) (api.LineBack, error) {
	st := p.d.Line.Status()
	if st.Taken == nil {
		return api.LineBack{}, errNotKept
	}
	if holder != "" && holder != holderID(st) {
		return api.LineBack{}, errChanged
	}
	if !who.Adult && !slices.ContainsFunc(st.Use.Viewers, func(v model.Viewer) bool { return v.Screen == who.Screen }) {
		return api.LineBack{}, errNotAllowed
	}
	return api.LineBack{Say: p.giveBack(who, st)}, nil
}

// giveBack ends what holds the line, or, when that is a film with some of it here, only the
// bringing in: it plays on while the TV has the line. by is zero when nobody answered.
func (p *Player) giveBack(by model.Viewer, st model.LineStatus) (say string) {
	where, name := st.Taken.From.Client, cmp.Or(by.Name, "Tallylamp")
	defer p.offer(st.Taken, name)
	if st.Use.Use == model.UseFilm && st.Taken.Yields {
		p.d.Line.LetIn(st.Use.Source)
		return sayGetsItLater(where, st.Use.Title)
	}
	why := sayGaveBack(name, where)
	p.mu.Lock()
	on := p.onUse(st.Use)
	p.mu.Unlock()
	p.d.Line.GiveBack(st.Grant, by, why)
	for _, s := range on {
		if own(s.who, by) {
			p.finish(s, sayGaveBack("You", where))
		} else {
			p.finish(s, why)
		}
	}
	return sayGetsItNow(where)
}

// offer tells whoever waits on a screen of ours that what they wanted is theirs now. An app outside
// finds out by itself.
func (p *Player) offer(t *model.Taken, name string) {
	p.mu.Lock()
	var to []*waiter
	for screen, w := range p.waits {
		if t.Keeps(w.who) && (w.kind == waitNotify || w.kind == waitAfter) {
			to = append(to, w)
			delete(p.waits, screen)
		}
	}
	p.mu.Unlock()
	for _, w := range to {
		w.done()
		p.tell(w, sayYours(name, w.title))
	}
}

// takenFor is the line's Taken as one person may hear of it.
func (p *Player) takenFor(who model.Viewer, st model.LineStatus, mine bool) *api.LineTaken {
	t := st.Taken
	if t == nil {
		return nil
	}
	waits, sure := p.waiting(t, time.Now())
	out := &api.LineTaken{Where: t.From.Client, Since: t.At.Unix(), Waiting: waits, Back: who.Adult || mine, Say: sayTakenFrom(t.From.Client)}
	switch {
	case waits && sure:
		out.Say, out.Note = sayWaits(t.From.Client), sayWantsThere(p.wanted(who, t.Wants))
	case waits:
		out.Say, out.Note = sayWaits(t.From.Client), sayAsksFor(p.wanted(who, t.Wants))
	case !t.Told:
		out.Note = sayCantTell
	case t.Asked.IsZero():
		out.Note = sayHasNotAsked
	default:
		out.Note = sayAsked(Clock(t.Asked.In(p.o.Zone()), p.clock24(who)))
	}
	return out
}

// wanted names what an app was turned away from, "" when this person may not hear it or
// nobody knows.
func (p *Player) wanted(who model.Viewer, src model.SourceID) string {
	f, ok := p.d.Catalog.(Finder)
	if !ok {
		return ""
	}
	key, ok := f.Find(src)
	if !ok || !who.Adult && !p.d.Catalog.Allowed(who.Profile, key) {
		return ""
	}
	c, ok := p.d.Catalog.Card(who.Profile, key)
	if !ok {
		return ""
	}
	return c.Title
}
