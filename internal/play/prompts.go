package play

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

const (
	askFor     = 20 * time.Second
	agreedFor  = 30 * time.Second // a yes is good for this long
	noFor      = 5 * time.Minute  // and a no: nobody is worn down by being asked again
	restFor    = time.Minute
	freeFor    = 2 * time.Second // the line has to stay free this long before anyone is told
	waitAtMost = 6 * time.Hour
)

var errNoPrompt = &Problem{http.StatusGone, "answered", "This request has ended."}

type prompt struct {
	api.Prompt
	screens []string
	adults  bool   // every grown-up's screen may answer it, also one that is opened later
	profile string // a recording question for the person who was watching
	answer  chan answer

	about string            // the channel its title names something on
	plain string            // and the title for a screen that may not hear of that, "" when there is no such thing
	read  map[string]string // the title each screen has; needs Player.mu
	// timed writes the title, and the plain one, with the time of day as clock writes it: the way its reader reads a
	// clock, or as the moment (Prompt.TitleTimed). Nil when the title names no time.
	timed func(clock func(time.Time) string) (title, plain string)
}

// titles are the two titles as one person writes their times.
func (p *Player) titles(pr *prompt, who model.Viewer) (title, plain string) {
	if pr.timed == nil {
		return pr.Title, pr.plain
	}
	h24 := p.clock24(who)
	return pr.timed(func(t time.Time) string { return Clock(t.In(p.o.Zone()), h24) })
}

// titled is a question as a viewer may read it.
func (p *Player) titled(pr *prompt, who model.Viewer) api.Prompt {
	q := pr.Prompt
	title, plain := p.titles(pr, who)
	q.Title = title
	hidden := plain != "" && !p.may(who, pr.about)
	if hidden {
		q.Title = plain
	}
	if pr.timed != nil {
		timed, timedPlain := pr.timed(Stamp)
		q.TitleTimed = timed
		if hidden {
			q.TitleTimed = timedPlain
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if pr.read == nil {
		pr.read = map[string]string{}
	}
	pr.read[who.Screen] = q.Title
	return q
}

// A shared screen can change hands in the ten minutes before a recording starts.
func (pr *prompt) forViewer(who model.Viewer) bool {
	return (!pr.adults || who.Adult) && (pr.profile == "" || pr.profile == who.Profile) && slices.Contains(pr.screens, who.Screen)
}

type answer struct {
	option string // "" when nobody answered
	by     string // screen
}

// ask puts a question on some screens and waits for the first answer. It is taken
// away everywhere when it is answered, times out or ctx ends.
func (p *Player) ask(ctx context.Context, screens []string, q api.Prompt, wait time.Duration) answer {
	if len(screens) == 0 {
		return answer{}
	}
	return p.put(ctx, &prompt{Prompt: q, screens: screens}, nil, wait)
}

// askAdults asks every grown-up, also those who have closed the app and were told so there:
// the question is still open when they come. A phone shows a message to whoever looks at it, so nothing on a locked
// channel is named in one.
func (p *Player) askAdults(ctx context.Context, pr *prompt, told string, wait time.Duration) answer {
	var on []model.Viewer
	for _, o := range p.d.Hub.Online() {
		if o.Adult && !p.inTheWay(o) {
			on = append(on, o)
			pr.screens = append(pr.screens, o.Screen)
		}
	}
	away := 0
	if c, ok := p.d.Hub.(Caller); ok {
		hidden := pr.plain != "" && p.shut(model.Viewer{Adult: true, Shut: true}, pr.about)
		away = c.CallAdults(ctx, func(profile string) (string, string) {
			title, plain := p.titles(pr, model.Viewer{Profile: profile, Adult: true})
			if hidden {
				title = plain
			}
			return title, told
		}, time.Now().Add(wait))
	}
	if len(on)+away == 0 {
		return answer{}
	}
	pr.adults = true
	return p.put(ctx, pr, on, wait)
}

// put shows a question on its screens, on those of a viewer in on as they may read it, and waits for the first answer.
func (p *Player) put(ctx context.Context, pr *prompt, on []model.Viewer, wait time.Duration) answer {
	pr.ID = random(9)
	pr.Deadline = time.Now().Add(wait).Unix()
	pr.answer = make(chan answer, 1)
	screens, each := pr.screens, map[string]api.Prompt{}
	for _, o := range on {
		each[o.Screen] = p.titled(pr, o)
	}
	p.mu.Lock()
	p.prompts[pr.ID] = pr
	p.mu.Unlock()
	for _, s := range screens {
		q, ok := each[s]
		if !ok {
			q = pr.Prompt
		}
		p.send(s, "prompt", q)
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	var a answer
	select {
	case a = <-pr.answer:
	case <-t.C:
	case <-ctx.Done():
	}
	p.mu.Lock()
	delete(p.prompts, pr.ID)
	screens = pr.screens // some may have come since
	select {
	case a = <-pr.answer: // it crossed with the deadline
	default:
	}
	p.mu.Unlock()
	for _, s := range screens {
		if s != a.by {
			p.send(s, "unprompt", api.Gone{ID: pr.ID})
		}
	}
	return a
}

// Answer answers POST /api/prompts/{id}.
func (p *Player) Answer(who model.Viewer, id, option string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	pr := p.prompts[id]
	if pr == nil || !pr.forViewer(who) {
		return errNoPrompt
	}
	if !slices.ContainsFunc(pr.Options, func(o api.PromptOption) bool { return o.ID == option }) {
		return &Problem{http.StatusBadRequest, "no_such_option", "Choose one of the available options."}
	}
	select {
	case pr.answer <- answer{option, who.Screen}:
		return nil
	default:
		return errNoPrompt
	}
}

// PromptsFor is Prompts for somebody who comes on, who may be a grown-up that a question
// is open for.
func (p *Player) PromptsFor(who model.Viewer) []api.Prompt {
	spared := p.inTheWay(who)
	p.mu.Lock()
	var open []*prompt
	for _, pr := range p.prompts {
		if pr.adults && who.Adult && !spared && !slices.Contains(pr.screens, who.Screen) {
			pr.screens = append(slices.Clone(pr.screens), who.Screen)
		}
		if pr.forViewer(who) {
			open = append(open, pr)
		}
	}
	p.mu.Unlock()
	var out []api.Prompt
	for _, pr := range open {
		out = append(out, p.titled(pr, who))
	}
	return out
}

// Prompts are the questions a screen should be showing, for when it reconnects.
func (p *Player) Prompts(screen string) []api.Prompt {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []api.Prompt
	for _, pr := range p.prompts {
		if slices.Contains(pr.screens, screen) {
			q := pr.Prompt
			q.Title = cmp.Or(pr.read[screen], q.Title)
			out = append(out, q)
		}
	}
	return out
}

// no is an answer that stands for a while.
type no struct {
	until time.Time
	said  bool // they said so; otherwise nobody answered
}

// toldNo is who among the people watching has told somebody no a moment ago, as a sentence.
func (p *Player) toldNo(who model.Viewer, on []model.Viewer) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, v := range on {
		if n := p.nos[[2]string{who.Profile, v.Screen}]; !v.External && time.Now().Before(n.until) {
			return sayNoStands(called(who, v), n.said)
		}
	}
	return ""
}

// askHolder asks everybody watching whether they would switch. Nil, nil means yes,
// or that there is nobody to ask any more, and the line gives way. epoch is the household who asks in: when a file
// replaces it meanwhile, that ends what plays, which is nobody's yes, and the question, which is nobody's no.
func (p *Player) askHolder(ctx context.Context, epoch int, who model.Viewer, it *item) (*api.Conflict, error) {
	st := p.d.Line.Status()
	use := st.Use
	if st.Grant == "" {
		return nil, nil // free, or another app: the claim finds out
	}
	if use.Use == model.UseRecording || use.External != nil {
		return p.busyWith(who, it, &model.Busy{Holder: use, CanTake: who.Adult}), nil
	}
	if p.toldNo(who, use.Viewers) != "" {
		return p.busyWith(who, it, &model.Busy{Holder: use, CanTake: who.Adult}), nil
	}
	minding := p.minding(who, use.Source)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type said struct {
		by   model.Viewer
		yes  bool
		says bool
	}
	answers := make(chan said, len(minding))
	for _, s := range minding {
		p.spawn(func() {
			// Whoever stops watching meanwhile has nothing left to answer.
			ctx, done := context.WithCancel(ctx)
			defer done()
			defer context.AfterFunc(s.ctx, done)()
			a := p.ask(ctx, []string{s.who.Screen}, api.Prompt{
				Title:   sayWants(who.Name, p.askedFor(who, p.asNow(s.who), it)),
				Options: []api.PromptOption{{ID: "let", Label: sayLetThem}, {ID: "keep", Label: sayKeep}},
				Default: "keep",
			}, askFor)
			answers <- said{s.who, a.option == "let" || s.ctx.Err() != nil, a.option != ""}
		})
	}
	for range minding {
		if a := <-answers; !a.yes { // bounded by askFor
			if err := context.Cause(ctx); err != nil {
				return nil, err
			}
			p.mu.Lock()
			if epoch != p.epoch {
				p.mu.Unlock()
				return nil, ErrSuperseded
			}
			p.nos[[2]string{who.Profile, a.by.Screen}] = no{time.Now().Add(noFor), a.says}
			p.mu.Unlock()
			return p.saidNo(who, use, a.by), nil
		}
	}
	if slices.ContainsFunc(p.minding(who, use.Source), func(s *session) bool { return !slices.Contains(minding, s) }) {
		// Somebody joined meanwhile, and nobody asked them.
		p.describe() // the line may not have heard of them yet
		return p.busyWith(who, it, &model.Busy{Holder: p.d.Line.Status().Use, CanTake: who.Adult}), nil
	}
	p.mu.Lock()
	if epoch != p.epoch {
		p.mu.Unlock()
		return nil, ErrSuperseded
	}
	p.agreed[use.Source] = time.Now().Add(agreedFor)
	for _, s := range minding {
		s.gave = true
	}
	p.mu.Unlock()
	p.describe()
	return nil, nil
}

// askedFor is what somebody wants, as the person who is asked to give way may read it.
func (p *Player) askedFor(wants, asked model.Viewer, it *item) string {
	if wants.Private {
		return something
	}
	return p.titleFor(asked, it.key, it.title)
}

// minding lists who would mind losing a source, besides the person who wants it.
func (p *Player) minding(who model.Viewer, src model.SourceID) []*session {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []*session
	for _, s := range p.onSource(src) {
		if s.who.Screen != who.Screen && !s.wouldKeep(now) {
			out = append(out, s)
		}
	}
	return out
}

// restIsWaiting tells somebody whose film ran into the end of what is here.
func (p *Player) restIsWaiting(s *session, line model.LineStatus) {
	h := p.hear(p.asNow(s.who), line.Use)
	p.mu.Lock()
	it, src := s.item, s.src
	if p.besides(s) {
		h.ask = false // with other pictures beside it, the line is taken from nobody for this one
	}
	p.mu.Unlock()
	opts := []api.PromptOption{}
	switch {
	case s.who.First && h.ask && !line.Taken.Keeps(s.who):
		// It let somebody have the line, or went on by itself. One press and it is theirs again.
		opts = append(opts, api.PromptOption{ID: "switch", Label: saySwitchNow, Note: sayStops(s.who, line.Use)})
	case h.ask:
		opts = append(opts, api.PromptOption{ID: "ask", Label: sayAsk})
	}
	opts = append(opts, api.PromptOption{ID: "remind", Label: sayRemind})
	p.spawn(func() {
		a := p.ask(s.ctx, []string{s.who.Screen}, api.Prompt{
			Title: sayRestWaits(it.title, h.heard()), Options: opts, Default: "remind",
		}, restFor)
		switch {
		case s.ctx.Err() != nil:
		case a.option == "switch":
			p.mu.Lock()
			s.there, s.gave, s.anew = true, false, time.Now() // the film asks for the line again by itself
			p.mu.Unlock()
		case a.option == "ask":
			c, err := p.askHolder(s.ctx, s.epoch, s.who, it)
			if err == nil && c != nil {
				p.send(s.who.Screen, "notice", api.Notice{Say: c.Title, Kind: "info"})
			}
		default:
			p.await(&waiter{who: s.who, kind: waitRest, title: it.title, src: src})
		}
	})
}

// ---- telling somebody later ----

type waitKind int

const (
	waitNotify waitKind = iota // tell me when it's free
	waitAfter                  // start when the other film is in
	waitIn                     // tell me when this film is in the house
	waitRest                   // the rest of my film is coming in
)

// waiter is a promise to a screen. One per screen; doing something else ends it.
type waiter struct {
	who    model.Viewer
	kind   waitKind
	title  string // what they want
	before string // what they wait for
	target api.Target
	src    model.SourceID // the film, for waitIn and waitRest
	since  time.Time
	free   time.Time // since when the line has been free
	done   func()    // stop looking at the engine
	// unasked: nobody asked to be told. A screen that comes first and was turned away is.
	unasked bool
}

func (p *Player) await(w *waiter) {
	p.dropWait(w.who.Screen)
	w.since, w.done = time.Now(), p.d.Line.Care()
	p.mu.Lock()
	p.waits[w.who.Screen] = w
	p.mu.Unlock()
}

func (p *Player) dropWait(screen string) {
	p.mu.Lock()
	w := p.waits[screen]
	delete(p.waits, screen)
	p.mu.Unlock()
	if w != nil {
		w.done()
	}
}

// notify answers "Tell me when it's free".
func (p *Player) notify(who model.Viewer, it *item, req api.PlayRequest) *api.Conflict {
	use := p.d.Line.Status().Use
	h := p.hear(who, use)
	before := cmp.Or(h.what, something)
	if use.Use == model.UseExternal {
		before = text.InSentence(appOf(use.Viewers))
	}
	p.await(&waiter{who: who, kind: waitNotify, title: it.title, before: before, target: req.Target})
	return p.sheet(who, sayWillTell(before), "")
}

// after answers "Start when it's in" and "Bring it in later".
func (p *Player) after(ctx context.Context, who model.Viewer, it *item, req api.PlayRequest) (*api.Conflict, error) {
	use := p.d.Line.Status().Use
	if use.Use == model.UseFilm || it.way != wayFilm {
		h := p.hear(who, use)
		before := cmp.Or(h.what, something)
		p.await(&waiter{who: who, kind: waitAfter, title: it.title, before: before, target: req.Target})
		return p.sheet(who, sayWillStart(it.title, before, p.leftOf(use.Source)), ""), nil
	}
	x := it.tries[0]
	if err := p.d.Films.Fetch(ctx, x.src, x.ext); err != nil {
		return nil, err
	}
	p.await(&waiter{who: who, kind: waitIn, title: it.title, target: req.Target, src: x.src})
	return p.sheet(who, sayWillBring(it.title), ""), nil
}

// tellWaiting keeps the promises whose time has come.
func (p *Player) tellWaiting(st model.LineStatus, now time.Time) {
	// Background fetching is nobody's program: a person starts right over it.
	free := p.quiet() || st.Use.Use == model.UseFetch
	p.mu.Lock()
	var due []*waiter
	for screen, w := range p.waits {
		if !free {
			w.free = time.Time{}
		} else if w.free.IsZero() {
			w.free = now
		}
		ready := !w.free.IsZero() && now.Sub(w.free) >= freeFor
		switch w.kind {
		case waitIn:
			ready = false // it waits for the film, below
		case waitRest:
			ready = ready || st.Use.Source == w.src
		}
		if ready || now.Sub(w.since) > waitAtMost {
			due = append(due, w)
			delete(p.waits, screen)
		}
	}
	var films []*waiter
	for _, w := range p.waits {
		if w.kind == waitIn {
			films = append(films, w)
		}
	}
	p.mu.Unlock()
	for _, w := range films {
		if p.d.Films.Status(w.src).Complete {
			p.dropWait(w.who.Screen)
			p.tell(w, sayIsIn(w.title))
		}
	}
	for _, w := range due {
		w.done()
		if now.Sub(w.since) > waitAtMost {
			continue
		}
		switch w.kind {
		case waitNotify:
			p.tell(w, sayNowFree(w.title, w.before))
		case waitRest:
			p.send(w.who.Screen, "notice", api.Notice{Say: sayRestComes(w.title), Kind: "good"})
		case waitAfter:
			p.spawn(func() {
				// The app plays the target of the option that is chosen, or of the default.
				p.ask(p.ctx, []string{w.who.Screen}, api.Prompt{
					Title: sayNextStarts(w.title, w.before),
					Options: []api.PromptOption{
						{ID: "play", Label: sayWatch(w.title), Play: &w.target}, {ID: "no", Label: sayNotNow},
					},
					Default: "play",
				}, askFor)
			})
		}
	}
}

func (p *Player) tell(w *waiter, say string) {
	p.send(w.who.Screen, "notice", api.Notice{
		Say: say, Kind: "good", Action: &api.Action{ID: "watch", Label: sayWatch(w.title), Target: &w.target},
	})
}

// ---- recordings ----

// waitsAnyway tells a screen that comes first when the line is free that a grown-up had taken from it,
// without being asked to: in front of the TV nobody expects to have to press for that.
func (p *Player) waitsAnyway(s *session) {
	h := p.hear(p.asNow(s.who), p.d.Line.Status().Use)
	p.mu.Lock()
	it := s.item
	p.mu.Unlock()
	p.await(&waiter{who: s.who, kind: waitNotify, title: it.title, before: cmp.Or(h.what, something), target: it.target, unasked: true})
}

// Due is a recording that is about to start while the line is used for something
// else.
type Due struct {
	Title   string
	Channel string // key
	On      string // the channel's name
	Start   time.Time
	By      time.Time // when the answer is needed: the start, less the padding
	Must    bool
}

// Verdict is what people said about it.
type Verdict int

const (
	NoAnswer Verdict = iota
	Skip             // do not record it
	Record           // go ahead: the screen that said so switches, or lets the other app be stopped
)

// inTheWay: it is about this screen, which comes first, that the others are asked.
func (p *Player) inTheWay(who model.Viewer) bool {
	return who.First && slices.ContainsFunc(p.d.Line.Status().Use.Viewers, func(v model.Viewer) bool { return v.Screen == who.Screen })
}

// AskAboutRecording asks whoever is in the way of a recording, or the adults when
// it is the TV, and waits for an answer until it starts. by are the screens
// that answered: with Record, the ones that switch, unless the question was about the TV.
func (p *Player) AskAboutRecording(ctx context.Context, d Due) (v Verdict, by []string) {
	use := p.d.Line.Status().Use
	wait := time.Until(d.By)
	if wait <= 0 || use.Use == "" {
		return NoAnswer, nil
	}
	tv := use.First()
	if use.Use == model.UseExternal || tv != nil && !d.Must {
		// One question for all adults: the first answer counts. A screen that comes first is asked itself about a
		// must-have one only; whoever sits there wants to watch.
		where := appOf(use.Viewers)
		if use.Use != model.UseExternal {
			where = tv.Where
		}
		note := "Stops " + text.InSentence(where)
		if p.forKids(use.Key) {
			note = sayStopsKids(where)
		}
		say := func(clock func(time.Time) string) (string, string) {
			at := clock(d.Start)
			return sayRecordingDueApp(d.Title, at, where), sayRecordingDueApp("", at, where)
		}
		title, plain := say(func(t time.Time) string { return Clock(t.In(p.o.Zone()), false) })
		moment, _ := say(Stamp)
		a := p.askAdults(ctx, &prompt{about: d.Channel, plain: plain, timed: say, Prompt: api.Prompt{
			Title: title, TitleTimed: moment,
			Options: []api.PromptOption{
				{ID: "record", Label: sayRecordIt, Note: note}, {ID: "skip", Label: saySkip},
			},
			Default: "skip",
		}}, sayOpenToDecide, wait)
		return verdict(a.option, "record"), answeredBy(a)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	answers := make(chan answer, len(use.Viewers))
	asked := 0
	for _, o := range use.Viewers {
		if o.External || o.Screen == "" {
			continue
		}
		o = p.asNow(o)
		asked++
		at := Clock(d.Start.In(p.o.Zone()), p.clock24(o))
		def := "skip"
		if d.Must {
			def = "switch"
		}
		h := p.hear(o, use)
		say := func(clock func(time.Time) string) (string, string) {
			at := clock(d.Start)
			return sayRecordingDue(d.Title, at, d.On, h.channel), sayRecordingDue("", at, "", h.channel)
		}
		title, plain := say(func(time.Time) string { return at })
		q := api.Prompt{
			Title: title,
			Options: []api.PromptOption{
				{ID: "switch", Label: saySwitchAt(d.On, at), LabelTimed: saySwitchAt(d.On, Stamp(d.Start))}, {ID: "skip", Label: saySkipRec},
			},
			Default: def,
		}
		// A child can give way without being told what records or sent to that channel.
		if !p.may(o, d.Channel) {
			q.Options[0] = api.PromptOption{ID: "record", Label: sayRecordIt}
			if d.Must {
				q.Default = "record"
			}
		}
		p.spawn(func() {
			answers <- p.put(ctx, &prompt{Prompt: q, screens: []string{o.Screen}, profile: o.Profile, about: d.Channel, plain: plain, timed: say}, []model.Viewer{o}, wait)
		})
	}
	// Everybody watching has to agree to switch; one of them can skip it.
	for range asked {
		a := <-answers
		if a.option == "record" {
			v = Record
			continue // they agreed to give way, not to switch
		}
		if v = verdict(a.option, "switch"); v != Record {
			return v, answeredBy(a)
		}
		by = append(by, a.by)
	}
	return v, by
}

func answeredBy(a answer) []string {
	if a.by == "" {
		return nil
	}
	return []string{a.by}
}

func verdict(option, yes string) Verdict {
	switch option {
	case yes:
		return Record
	case "":
		return NoAnswer
	}
	return Skip
}

// Move sends a screen to a channel, for the person who agreed to switch.
func (p *Player) Move(screen, channel string) {
	p.send(screen, "command", api.Command{Do: "play", Target: &api.Target{Key: channel}})
}

func recordingKey(r api.Recording) string { return "r:" + strconv.FormatInt(r.ID, 10) }
