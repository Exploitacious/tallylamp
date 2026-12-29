package catalog

import (
	"bytes"
	"cmp"
	"container/list"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/img"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Detail is what the engine tells about one title when it is asked: more than the
// lists carry. It is kept in the store and laid over the title as it is listed now.
type Detail struct {
	Key      string // the title's, as it was then
	Plot     string
	Cast     []string
	Director string
	Genres   []string
	Runtime  int // minutes
	Year     int
	TMDB     string // the work's number there, when the copies asked about agree
	Trailer  string // a link people can open
	Poster   string // references, resolved only by img
	Backdrop string
	Episodes []model.Episode
	Fetched  time.Time

	posterID, backdropID string
}

// Over lays the detail over a title from the lists.
func (d *Detail) Over(t model.Title) model.Title {
	t.Plot = cmp.Or(d.Plot, t.Plot)
	t.Director = cmp.Or(d.Director, t.Director)
	t.RuntimeMin = cmp.Or(d.Runtime, t.RuntimeMin)
	t.Year = cmp.Or(t.Year, d.Year)
	t.TMDB = cmp.Or(t.TMDB, d.TMDB)
	if len(d.Cast) > 0 {
		t.Cast = d.Cast
	}
	if len(d.Genres) > 0 {
		t.Genres = d.Genres
	}
	if t.PosterID == "" {
		t.PosterRef, t.PosterID = d.Poster, d.posterID
	}
	if d.backdropID != "" {
		t.BackdropRef, t.BackdropID = d.Backdrop, d.backdropID
	}
	return t
}

// How the engine is asked: a few at once at most, a short burst when somebody
// opens page after page, then slowly. The newest question goes first, because that
// is the page being looked at.
const (
	detailJobs  = 3
	detailBurst = 6
	detailPace  = 600 * time.Millisecond
	detailQueue = 40
	detailLimit = 45 * time.Second
	detailKept  = 400 // in memory
	factsAsked  = 8   // copies of one title that are asked about

	filmFresh   = 21 * 24 * time.Hour // when somebody opens the page; the store keeps them for half a year
	showFresh   = 20 * time.Hour      // new episodes
	troubleRest = 3 * time.Minute     // after a failure
)

var (
	// ErrUnknown is a title the catalog does not have.
	ErrUnknown = errors.New("catalog: no such title")
	errDropped = errors.New("catalog: newer questions came first")
	errNoList  = fmt.Errorf("catalog: no engine is connected: %w", model.ErrUnavailable)
)

type flight struct {
	key     string
	done    chan struct{}
	detail  *Detail
	err     error
	waiting int  // somebody cannot go on without it
	quiet   bool // asked for by the house itself, for later
}

// look is one copy whose facts are still to be asked for.
type look struct {
	key string
	src model.SourceID
}

type details struct {
	c *Catalog

	mu        sync.Mutex
	order     *list.List // of *Detail, newest use first
	mem       map[string]*list.Element
	source    map[model.SourceID]string // episode rows to episode keys, of every show ever asked about
	flights   map[string]*flight
	queue     []*flight
	later     []look // copies to ask about when no page waits, the newest last
	running   int
	resting   map[string]time.Time    // failed: not before then
	looking   map[model.SourceID]bool // copies being asked about right now
	lookingAt map[string]int          // and how many, by title
	timed     map[model.SourceID]bool // answered when asked how long they run (lengths.go)
	unknown   map[string]bool         // not in the store either
	slots     []time.Time             // when the last few engine calls went out
	calls     atomic.Int64            // questions put to the engine since the start
}

func (d *details) init(c *Catalog) {
	d.c, d.order, d.mem = c, list.New(), map[string]*list.Element{}
	d.source = map[model.SourceID]string{}
	d.looking, d.lookingAt = map[model.SourceID]bool{}, map[string]int{}
	d.timed = map[model.SourceID]bool{}
	d.flights, d.resting, d.unknown = map[string]*flight{}, map[string]time.Time{}, map[string]bool{}
}

// forget empties the memory, so that artwork is registered again on the next read.
func (d *details) forget() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.order.Init()
	clear(d.mem)
}

// Detail returns what is known about a title, without asking the engine.
func (c *Catalog) Detail(ctx context.Context, key string) (*Detail, bool) {
	d := &c.details
	d.mu.Lock()
	if e := d.mem[key]; e != nil {
		d.order.MoveToFront(e)
		got := e.Value.(*Detail)
		d.mu.Unlock()
		return got, true
	}
	unknown := d.unknown[key]
	d.mu.Unlock()
	if unknown {
		return nil, false
	}
	body, _, err := c.cfg.Store.Title(ctx, key)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			c.log.Warn("catalog: saved details were not read", "err", err)
		}
		if errors.Is(err, store.ErrNotFound) {
			d.mu.Lock()
			if len(d.unknown) > 10_000 {
				clear(d.unknown)
			}
			d.unknown[key] = true
			d.mu.Unlock()
		}
		return nil, false
	}
	var got Detail
	if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&got); err != nil {
		c.log.Warn("catalog: saved details are damaged, they will be asked for again", "err", err)
		return nil, false
	}
	if got.Key != key { // the title has a new name since
		for i := range got.Episodes {
			got.Episodes[i].Key = key + strings.TrimPrefix(got.Episodes[i].Key, got.Key)
		}
		got.Key = key
	}
	for i := range got.Episodes {
		for k := range got.Episodes[i].Copies {
			x := &got.Episodes[i].Copies[k]
			x.Of = c.Now(x.Of)
		}
	}
	c.register(&got)
	d.keep(&got)
	return &got, true
}

func (c *Catalog) register(d *Detail) {
	im := c.cfg.Images()
	if im == nil {
		return
	}
	d.posterID, d.backdropID = im.Register(img.Poster, d.Poster), im.Register(img.Backdrop, d.Backdrop)
	for i := range d.Episodes {
		d.Episodes[i].StillID = im.Register(img.Still, d.Episodes[i].StillRef)
	}
}

func (d *details) keep(got *Detail) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.note(got)
	delete(d.unknown, got.Key)
	if e := d.mem[got.Key]; e != nil {
		e.Value = got
		d.order.MoveToFront(e)
		return
	}
	d.mem[got.Key] = d.order.PushFront(got)
	if d.order.Len() > detailKept {
		last := d.order.Back()
		delete(d.mem, last.Value.(*Detail).Key)
		d.order.Remove(last)
	}
}

// note remembers which episode each row is. The caller holds the lock.
func (d *details) note(got *Detail) {
	for i := range got.Episodes {
		for _, x := range got.Episodes[i].Copies {
			d.source[x.Source] = got.Episodes[i].Key
		}
	}
}

// EpisodeKey names the episode behind a row, when its show has ever been asked
// about. A file on the disk is known by its row alone.
func (c *Catalog) EpisodeKey(src model.SourceID) (string, bool) {
	d := &c.details
	d.mu.Lock()
	defer d.mu.Unlock()
	key, ok := d.source[src]
	return key, ok
}

// recall reads the saved details once after a start, for EpisodeKey.
func (c *Catalog) recall(ctx context.Context) {
	d := &c.details
	err := c.cfg.Store.Titles(ctx, func(key string, body []byte) error {
		var got Detail
		if !strings.HasPrefix(key, "s:") || gob.NewDecoder(bytes.NewReader(body)).Decode(&got) != nil {
			return nil // a film, or damaged: it is asked for again when somebody opens it
		}
		for i := range got.Episodes {
			got.Episodes[i].Key = key + strings.TrimPrefix(got.Episodes[i].Key, got.Key)
		}
		d.mu.Lock()
		d.note(&got)
		d.mu.Unlock()
		return nil
	})
	if err != nil && ctx.Err() == nil {
		c.log.Warn("catalog: saved details were not read", "err", err)
	}
}

// Ask makes sure a title's details are here and not old, in the background. It
// reports whether an answer is on its way; Config.Detailed says when it is here.
func (c *Catalog) Ask(ctx context.Context, key string) bool {
	t, ok := c.Current().Title(key)
	if !ok {
		return false
	}
	if have, ok := c.Detail(ctx, key); ok && !stale(t, have, c.now()) {
		c.details.lookAt(t, factsAsked)
		return false
	}
	_, err := c.details.fly(key, false)
	return err == nil
}

func stale(t *model.Title, d *Detail, now time.Time) bool {
	fresh := filmFresh
	if t.Kind == model.Show {
		if t.Updated.After(d.Fetched) {
			return true
		}
		fresh = showFresh
	}
	return now.Sub(d.Fetched) > fresh
}

// Episodes lists a show's episodes, asking the engine when they are not known yet.
func (c *Catalog) Episodes(ctx context.Context, key string) ([]model.Episode, error) {
	t, ok := c.Current().Title(key)
	if !ok || t.Kind != model.Show {
		return nil, ErrUnknown
	}
	if have, ok := c.Detail(ctx, key); ok && len(have.Episodes) > 0 {
		if stale(t, have, c.now()) {
			_, _ = c.details.fly(key, false) // what is here will do; failing to refresh it is no news
		}
		return have.Episodes, nil
	}
	f, err := c.details.fly(key, true)
	if err != nil {
		return nil, err
	}
	select {
	case <-f.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.detail.Episodes, nil
}

// fly joins the question already on its way, or asks it.
func (d *details) fly(key string, wait bool) (*flight, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f := d.flights[key]
	if f == nil {
		if until, ok := d.resting[key]; ok && !wait {
			if d.c.now().Before(until) {
				return nil, errDropped
			}
			delete(d.resting, key)
		}
		f = &flight{key: key, done: make(chan struct{})}
		d.flights[key] = f
		d.queue = append(d.queue, f)
		if len(d.queue) > detailQueue {
			if i := slices.IndexFunc(d.queue, func(f *flight) bool { return f.waiting == 0 }); i >= 0 {
				old := d.queue[i]
				d.queue = slices.Delete(d.queue, i, i+1)
				delete(d.flights, old.key)
				old.err = errDropped
				close(old.done)
			}
		}
	}
	if wait {
		f.waiting++
	}
	d.pump()
	return f, nil
}

// pump starts what may start. The caller holds the lock.
func (d *details) pump() {
	for d.running < detailJobs && len(d.queue) > 0 {
		at := len(d.queue) - 1
		for i, f := range d.queue {
			if f.waiting > 0 {
				at = i
				break
			}
		}
		f := d.queue[at]
		d.queue = slices.Delete(d.queue, at, at+1)
		d.running++
		go d.run(f)
	}
	for d.running < detailJobs-1 && len(d.later) > 0 { // one place stays free for the next page
		n := len(d.later) - 1
		x := d.later[n]
		d.later = d.later[:n]
		d.running++
		d.looking[x.src] = true // from here on: whoever asks next must find it on its way
		d.lookingAt[x.key]++
		go d.look(x)
	}
}

func (c *Catalog) joins() bool { return c.cfg.Joins != nil && c.cfg.Joins() }

// lookAt asks for what is not known yet about the copies of a film somebody would play. The
// episodes of a show come with their probe in one answer.
func (d *details) lookAt(t *model.Title, most int) {
	if t.Kind == model.Show || d.c.joins() {
		return
	}
	want := d.c.likely(t, most, true)
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, x := range slices.Backward(want) {
		it := look{t.Key, x.Source}
		until, rests := d.resting[string(x.Source)]
		if rests && d.c.now().Before(until) || slices.Contains(d.later, it) || d.looking[x.Source] {
			continue
		}
		d.later = append(d.later, it)
	}
	if n := len(d.later) - detailQueue; n > 0 {
		d.later = slices.Delete(d.later, 0, n)
	}
	d.pump()
}

// Looking says whether the facts of a film's copies are still being asked for.
func (c *Catalog) Looking(key string) bool {
	d := &c.details
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.later, func(x look) bool { return x.key == key }) || d.lookingAt[key] > 0
}

func (d *details) look(x look) {
	ctx, cancel := context.WithTimeout(context.Background(), detailLimit)
	defer cancel()
	err := d.lookOnce(ctx, x.src)
	d.mu.Lock()
	d.running--
	delete(d.looking, x.src)
	if d.lookingAt[x.key]--; d.lookingAt[x.key] == 0 {
		delete(d.lookingAt, x.key)
	}
	if err != nil {
		d.resting[string(x.src)] = d.c.now().Add(troubleRest)
	}
	d.pump()
	d.mu.Unlock()
	if err != nil {
		d.c.log.Debug("catalog: the engine told nothing about a copy", "err", err)
	}
	d.c.cfg.Detailed(x.key)
}

func (d *details) lookOnce(ctx context.Context, src model.SourceID) error {
	d.c.mu.Lock()
	l := d.c.lister
	d.c.mu.Unlock()
	if l == nil {
		return errNoList
	}
	id, err := number(d.c.Now(src))
	if err == nil {
		err = d.turn(ctx)
	}
	if err != nil {
		return err
	}
	d.calls.Add(1)
	info, err := l.FilmInfo(ctx, id)
	if err != nil {
		return err
	}
	d.learn(ctx, src, measured(info))
	d.mu.Lock()
	d.timed[src] = true // whoever answered is not asked again for its length: a record that says none will say none tomorrow
	d.mu.Unlock()
	return nil
}

// learn keeps what a probe found. That it found nothing is worth keeping too, or it would be
// asked for every time.
func (d *details) learn(ctx context.Context, src model.SourceID, f *model.Facts) {
	if f == nil {
		f = &model.Facts{From: model.FromProvider}
	}
	d.c.Learn(ctx, src, *f)
}

func (d *details) run(f *flight) {
	ctx, cancel := context.WithTimeout(context.Background(), detailLimit)
	defer cancel()
	got, err := d.ask(ctx, f.key)
	if err == nil {
		was, had := d.c.Detail(ctx, f.key)
		d.keep(got)
		if had {
			if err := d.c.moveEpisodes(ctx, was, got); err != nil {
				d.c.log.Error("catalog: what is kept about episodes was not moved to their new numbers", "err", err)
			}
		}
		err = d.store(ctx, got)
		if err != nil { // it is in memory; it will be asked for again after a restart
			d.c.log.Error("catalog: details were not saved", "err", err)
			err = nil
		}
	}
	d.mu.Lock()
	d.running--
	delete(d.flights, f.key)
	if err != nil {
		if len(d.resting) > 1000 {
			clear(d.resting)
		}
		d.resting[f.key] = d.c.now().Add(troubleRest)
	}
	f.detail, f.err = got, err
	quiet := f.quiet
	close(f.done)
	d.pump()
	d.mu.Unlock()
	if t, ok := d.c.Current().Title(f.key); ok && err == nil {
		most := factsAsked
		if quiet {
			most = fewCopies
		}
		d.lookAt(t, most)
	}
	if err != nil {
		d.c.log.Warn("catalog: the engine told nothing about a title", "err", err)
	}
	// Also after a failure: a page that shows a wait should stop waiting.
	d.c.cfg.Detailed(f.key)
}

func (d *details) store(ctx context.Context, got *Detail) error {
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(got); err != nil {
		return err
	}
	return d.c.cfg.Store.PutTitle(ctx, got.Key, b.Bytes())
}

// turn waits until the engine may be asked again.
func (d *details) turn(ctx context.Context) error {
	d.mu.Lock()
	now := time.Now()
	at := now
	if n := len(d.slots); n >= detailBurst {
		// The burst is spent: one more call for every pace since the oldest.
		if next := d.slots[n-detailBurst].Add(detailBurst * detailPace); next.After(at) {
			at = next
		}
	}
	d.slots = append(d.slots, at)
	if len(d.slots) > 2*detailBurst {
		d.slots = slices.Clone(d.slots[len(d.slots)-detailBurst:])
	}
	d.mu.Unlock()
	if !at.After(now) {
		return ctx.Err()
	}
	t := time.NewTimer(at.Sub(now))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ask puts the question to the engine for the copies the household would play.
func (d *details) ask(ctx context.Context, key string) (*Detail, error) {
	c := d.c
	c.mu.Lock()
	l := c.lister
	c.mu.Unlock()
	if l == nil {
		return nil, errNoList
	}
	s := c.Current()
	t, ok := s.Title(key)
	if !ok {
		return nil, ErrUnknown
	}
	// Copies stand in the household's order already.
	own := func(x model.Copy) bool { return slices.Contains(s.Settings.Languages, x.Lang) }
	list := make([]model.Copy, 0, 3)
	for i, x := range t.Copies {
		if len(list) < 3 && (i == 0 || own(x)) {
			list = append(list, x)
		}
	}
	if t.Kind == model.Film && c.joins() && len(list) > 0 {
		// The one that was asked about before, else the one that would play: what a TV app does.
		one := t.Copies[0]
		if i := slices.IndexFunc(t.Copies, func(x model.Copy) bool { return c.asked(x.Source) }); i >= 0 {
			one = t.Copies[i]
		}
		list = []model.Copy{one}
	}
	out := &Detail{Key: t.Key, Fetched: c.now()}
	full := model.Title{Key: t.Key, Kind: t.Kind, Name: t.Name, Year: t.Year, Genres: t.Genres}
	infos := map[model.SourceID]model.RawSeriesInfo{}
	var numbers []string
	var failed error
	answered := false
	for _, x := range list {
		at := c.Now(x.Source)
		id, err := number(at)
		if err == nil {
			err = d.turn(ctx)
		}
		if err != nil {
			return nil, err
		}
		d.calls.Add(1)
		if t.Kind == model.Show {
			info, err := l.SeriesInfo(ctx, id)
			if errors.Is(err, model.ErrGone) {
				if now, ok := c.Again(ctx, x.Source, at); ok {
					if id, err = number(now); err == nil {
						info, err = l.SeriesInfo(ctx, id)
					}
				}
			}
			if err != nil {
				failed = errors.Join(failed, err)
				continue
			}
			infos[x.Source] = info
			numbers = append(numbers, info.Series.TMDB)
			eps := make([]*model.Facts, len(info.Episodes))
			for i := range info.Episodes {
				eps[i] = info.Episodes[i].Facts
			}
			common, _ := copies.Common(eps)
			d.learn(ctx, x.Source, common)
			if !answered {
				full = curate.Enrich(full, info)
			}
			answered = true
			continue
		}
		info, err := l.FilmInfo(ctx, id)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		answered = true
		numbers = append(numbers, info.TMDB)
		d.learn(ctx, x.Source, measured(info))
		full = curate.Enrich(full, info)
		out.Trailer = cmp.Or(out.Trailer, trailer(info.Trailer))
		if full.Plot != "" && full.BackdropRef != "" {
			break // the other copies would only say it again
		}
	}
	if !answered {
		return nil, cmp.Or(failed, ErrUnknown)
	}
	out.Plot, out.Cast, out.Director, out.Runtime, out.Year = full.Plot, full.Cast, full.Director, full.RuntimeMin, full.Year
	out.Genres, out.Poster, out.Backdrop = full.Genres, full.PosterRef, full.BackdropRef
	out.TMDB = curate.OneNumber(numbers...)
	if t.Kind == model.Show {
		out.Episodes = curate.Episodes(*t, infos)
	}
	c.register(out)
	return out, nil
}

func number(src model.SourceID) (int, error) {
	var id int
	_, rest, _ := strings.Cut(string(src), ":")
	if _, err := fmt.Sscan(rest, &id); err != nil {
		return 0, fmt.Errorf("catalog: %q is not a row of a list", src)
	}
	return id, nil
}

var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// trailer accepts a YouTube id or link and nothing else: it is shown as a link, and
// a provider must not choose where that leads.
func trailer(s string) string {
	s = strings.TrimSpace(s)
	if !youtubeID.MatchString(s) {
		u, err := url.Parse(s)
		if err != nil || u.User != nil {
			return ""
		}
		switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
		case "youtube.com", "m.youtube.com", "youtube-nocookie.com":
			if s = u.Query().Get("v"); s == "" {
				s = u.Path[strings.LastIndexByte(u.Path, '/')+1:]
			}
		case "youtu.be":
			s = strings.Trim(u.Path, "/")
		default:
			return ""
		}
		if !youtubeID.MatchString(s) {
			return ""
		}
	}
	return "https://www.youtube.com/watch?v=" + s
}

// KeepCurrent refreshes the details of shows people are in the middle of, so that
// a new episode is known without anybody opening the page.
func (c *Catalog) KeepCurrent(ctx context.Context, shows []string) {
	for _, key := range shows {
		c.Ask(ctx, c.Current().Resolve(key))
	}
}
