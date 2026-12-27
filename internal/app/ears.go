package app

import (
	"context"
	"errors"
	"time"

	"github.com/Exploitacious/tallylamp/internal/catalog"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/ear"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/recognize"
)

// Listening. A header often names no language for a film's only sound, and then nobody can say
// whether this household can follow it. So the night job also listens: it takes the sound and
// pictures of two places of such a film, gives the line back, and only then asks the recognizer what
// is spoken and what is written there. While that is unclear, and before another language may count
// against the film, it does so with two more places
// (internal/ear). It goes by the same switch as the glances, and only where the server has
// the programs for it (internal/recognize).

// What it says in Settings when it cannot.
const (
	earMissing = "Audio language detection is unavailable on this server. Movies without a language tag may be missing from filtered lists."
	earCannot  = "This server's processor doesn't support audio language detection. Movies without a language tag may be missing from filtered lists."
	earFailed  = "Audio language detection failed. It will try again when the server restarts."
)

// listenLine is how long a listen may hold the line at most.
const listenLine = 5 * time.Minute

var errLater = errors.New("app: not now")

// listener listens to one film. Everything it needs is a function, so that nights can be played in
// a test.
type listener struct {
	first    func(context.Context, catalog.Doubt) (model.SourceID, string, error) // what is opened for it
	places   func(context.Context, model.SourceID, string, []float64) (model.FilmInfo, []model.Sample, error)
	language func(context.Context, []byte) (map[string]float64, error)
	words    func(context.Context, []model.Picture) ([][]ear.Word, error)
	header   func(context.Context, catalog.Doubt, model.SourceID, model.Facts)
	found    func(context.Context, catalog.Doubt, model.SourceID, model.Ear)
	theirs   func() []string
}

// listen listens to one title until it knows enough, and keeps what came of it. take says whether
// the line may be asked for now, and gives the context that bounds its use; the recognizer runs
// after it is given back.
func (l *listener) listen(ctx context.Context, d catalog.Doubt, take func(context.Context) (context.Context, context.CancelFunc, bool)) error {
	src, ext, err := l.first(ctx, d)
	if err != nil {
		return err
	}
	theirs := l.theirs()
	var windows []ear.Window
	var found model.Ear
	var size int64
	for from, to := 0, ear.First; from < to; from, to = to, min(to+ear.First, len(ear.Places)) {
		held, done, ok := take(ctx)
		if !ok {
			return errLater
		}
		info, samples, err := l.places(held, src, ext, ear.Places[from:to])
		done()
		if err != nil {
			return err
		}
		f := copies.Of(info)
		l.header(ctx, d, src, f)
		if !copies.Nameless(&f) {
			return nil // the file names a language now
		}
		dim := info.Quality.HDR || info.Quality.DV > 0
		for _, s := range samples {
			w := ear.Window{Dim: dim}
			if s.Sound != nil {
				if w.Langs, err = l.language(ctx, s.Sound); err != nil {
					return err
				}
			}
			if w.Words, err = l.words(ctx, s.Pictures); err != nil {
				return err
			}
			windows = append(windows, w)
		}
		size = info.Bytes
		found = ear.Judge(windows, d.Made, theirs)
		if ear.Enough(windows, d.Made, theirs) {
			break
		}
	}
	found.Bytes = size
	l.found(ctx, d, src, found)
	return nil
}

// newListener is the house's own: the film store takes the places out, the recognizer runs over
// them, and the catalog keeps what comes of it.
func (a *App) newListener(tools recognize.Tools) *listener {
	return &listener{
		first: a.first, places: a.Playback.Listen, language: tools.Language, words: tools.Read,
		header: a.learned,
		found: func(ctx context.Context, d catalog.Doubt, src model.SourceID, e model.Ear) {
			a.Catalog.Hear(ctx, src, e)
			if d.Show {
				e.Bytes = 0 // those are the episode's own
				a.Catalog.Hear(ctx, d.Row, e)
			}
		},
		theirs: func() []string { return a.Catalog.Current().Settings.Languages },
	}
}

// deaf says in Settings why the house does not listen.
func (a *App) deaf(err error) {
	why := earFailed
	switch {
	case errors.Is(err, recognize.ErrMissing):
		why = earMissing
		a.cfg.Log.Info("app: there is nothing to listen with", "err", err)
	case errors.Is(err, recognize.ErrCannot):
		why = earCannot
		a.cfg.Log.Warn("app: this processor cannot run the recognizer: films are not listened to")
	default:
		a.cfg.Log.Warn("app: listening to films is off until the next start", "err", err)
	}
	a.ear.Store(&why)
}
