package img

import (
	"context"
	"errors"
	"net/http"
	"path"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/neterr"
)

type picture struct {
	data []byte
	ext  string
}

type source struct {
	data []byte
	kind Kind
}

const (
	// wait is the longest a request stays open for a picture.
	wait = 30 * time.Second
	// How long a failure is remembered.
	goneFor    = 6 * time.Hour
	troubleFor = 2 * time.Minute
	maxMissing = 50_000
)

var (
	errUnknown = errors.New("img: no such picture")
	errClosed  = errors.New("img: closed")
)

// ServeHTTP answers GET and HEAD of .../{id}/{width}, under any prefix. The
// handler that mounts it decides who may ask.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dir, last := path.Split(r.URL.Path)
	id := path.Base(dir)
	width, err := strconv.Atoi(last)
	if err != nil || !slices.Contains(Widths, width) || !validID(id) {
		notFound(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	defer cancel()
	p, err := s.picture(ctx, id, width)
	if err != nil {
		s.none(w, id)
		return
	}
	h := w.Header()
	if p.ext == "png" {
		h.Set("Content-Type", "image/png")
	} else {
		h.Set("Content-Type", "image/jpeg")
	}
	h.Set("Content-Length", strconv.Itoa(len(p.data)))
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	if _, err := w.Write(p.data); err != nil {
		s.log.Debug("img: the browser left", "id", id, "why", neterr.Reason(err))
	}
}

// none says that there is no picture, which is no error: the app draws its own stand-in,
// and a browser would print one for each. It is good for as long as it is not tried again.
func (s *Service) none(w http.ResponseWriter, id string) {
	s.mu.RLock()
	left := time.Until(s.missing[id])
	s.mu.RUnlock()
	w.Header().Set("Cache-Control", "private, max-age="+strconv.Itoa(int(max(left, time.Minute).Seconds())))
	w.WriteHeader(http.StatusNoContent)
}

// notFound is for an address that never names a picture.
func notFound(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.Error(w, "no picture", http.StatusNotFound)
}

func (s *Service) picture(ctx context.Context, id string, width int) (picture, error) {
	name := id + "-" + strconv.Itoa(width)
	if data, ext, ok := s.cache.read(name); ok {
		return picture{data, ext}, nil
	}
	// The quick no: nothing to make it from, or it failed a moment ago.
	if _, known := s.lookup(id); s.isMissing(id) || !known && !s.cache.has(id) && !s.owns(id) {
		return picture{}, errUnknown
	}
	wanted := func() bool { return true } // this request is still open
	return s.variants.do(ctx, name, wanted, s.run, func(waiting func() bool) (picture, error) {
		return s.make(id, name, width, waiting)
	})
}

// queue takes a slot, unless the service closed or everyone who wanted the
// picture has gone: a poster wall scrolled past is not fetched for nobody.
func (s *Service) queue(slots chan struct{}, waiting func() bool) (release func(), err error) {
	select {
	case slots <- struct{}{}:
	case <-s.ctx.Done():
		return nil, errClosed
	}
	release = func() { <-slots }
	switch {
	case s.ctx.Err() != nil:
		release()
		return nil, errClosed
	case !waiting():
		release()
		return nil, errAbandoned
	}
	return release, nil
}

// run starts a job that Close waits for.
func (s *Service) run(job func()) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// After Close the job still runs, to release its waiters; it finds the
	// context ended and does nothing.
	if s.ctx.Err() != nil {
		go job()
		return
	}
	s.work.Go(job)
}

func (s *Service) make(id, name string, width int, waiting func() bool) (picture, error) {
	// Two widths asked at once share one fetch.
	src, err := s.sources.do(s.ctx, id, waiting, s.run, func(func() bool) (source, error) { return s.source(id, waiting) })
	if err != nil {
		return picture{}, err
	}
	release, err := s.queue(s.renders, waiting)
	if err != nil {
		return picture{}, err
	}
	defer release()
	data, ext, meta, err := render(src.data, src.kind, width)
	if err != nil {
		s.cache.drop(id) // a readable head and a missing end: the next try has to fetch it again
		s.fail(id, err)
		return picture{}, err
	}
	s.remember(id, meta)
	if err := s.cache.write(name, ext, data); err != nil {
		s.log.Warn("img: a picture was not cached", "id", id, "error", err)
	}
	return picture{data, ext}, nil
}

// source reads the original from disk, or fetches it.
func (s *Service) source(id string, waiting func() bool) (source, error) {
	if data, ext, ok := s.cache.read(id); ok && len(ext) == 1 {
		return source{data, Kind(ext[0])}, nil
	}
	e, ok := s.lookup(id)
	if !ok {
		if body, own := s.own(id); own {
			return source{body, Logo}, nil
		}
		return source{}, errUnknown // not registered: the catalog may still be loading
	}
	release, err := s.queue(s.fetches, waiting)
	if err != nil {
		return source{}, err
	}
	defer release()
	data, err := s.download(e.ref)
	if err == nil {
		_, err = check(data)
	}
	if err != nil {
		s.fail(id, err)
		return source{}, err
	}
	if err := s.cache.write(id, string(rune(e.kind)), data); err != nil {
		s.log.Warn("img: a picture was not cached", "id", id, "error", err)
	}
	return source{data, e.kind}, nil
}

func (s *Service) own(id string) ([]byte, bool) {
	if s.cfg.Own == nil {
		return nil, false
	}
	return s.cfg.Own(id)
}

func (s *Service) owns(id string) bool { _, ok := s.own(id); return ok }

// fail remembers that a picture could not be made, for hours when the answer
// will not change and for minutes when the trouble may pass.
func (s *Service) fail(id string, err error) {
	if s.ctx.Err() != nil {
		return
	}
	keep := troubleFor
	var gone *refusal
	if errors.As(err, &gone) {
		keep = goneFor
	}
	// Both kinds of error are made of fixed words, so they are safe to log.
	s.log.Debug("img: no picture", "id", id, "why", err)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.missing) >= maxMissing {
		clear(s.missing)
	}
	s.missing[id] = time.Now().Add(keep)
}

func (s *Service) isMissing(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return time.Now().Before(s.missing[id])
}

// warmers is how many pictures Warm gets at once: people looking at a page go first.
const warmers = 3

// Warm gets pictures nobody has asked for yet, so that the first look at a list of
// channels shows their logos, each on the right glass. It ends with ctx or when all
// are here. One that cannot be had is left out.
func (s *Service) Warm(ctx context.Context, ids []string, width int) {
	next := make(chan string)
	var wg sync.WaitGroup
	for range warmers {
		wg.Go(func() {
			for id := range next {
				if _, err := s.picture(ctx, id, width); err != nil && ctx.Err() == nil {
					s.log.Debug("img: a picture was not made ahead", "id", id, "why", neterr.Reason(err))
				}
			}
		})
	}
	for _, id := range ids {
		if _, known := s.About(id); known || id == "" || s.isMissing(id) {
			continue
		}
		select {
		case next <- id:
			continue
		case <-ctx.Done():
		case <-s.ctx.Done():
		}
		break
	}
	close(next)
	wg.Wait()
}
