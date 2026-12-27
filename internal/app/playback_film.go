package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/film"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// films is the film side as the player wants it.
type films struct {
	*film.Store
	away func() int
}

var _ play.Films = films{}

func (f films) Open(ctx context.Context, ask play.FilmAsk) (play.Film, error) {
	v := ask.View
	p, err := f.Store.Play(ctx, ask.Source, ask.Ext, time.Duration(ask.From*float64(time.Second)), film.Ask{
		Caps: film.Caps(v.Caps), Quality: v.Quality, Away: v.Away, AwayKbps: f.away(), Safe: v.Safe, Stereo: ask.Stereo, Surround: ask.Surround, Save: ask.Save,
		Languages: ask.Languages, Original: ask.Original,
	}, ask.Grant)
	if no, ok := errors.AsType[*film.CannotPlay](err); ok {
		return nil, &play.Problem{Status: http.StatusUnprocessableEntity, Code: "cannot_play", Message: no.Say}
	}
	if errors.Is(err, film.ErrNoRoom) {
		return nil, &play.Problem{Status: http.StatusInsufficientStorage, Code: "no_room", Message: "The disk of the server is full, so this can't come in."}
	}
	if err != nil {
		return nil, err
	}
	return filmPlay{p}, nil
}

// filmPlay adds the shapes of the wire.
type filmPlay struct{ *film.Playback }

// Info has the tracks as this screen gets them, in the order players number them.
func (f filmPlay) Info() model.FilmInfo {
	info := f.Playback.Info()
	var tracks []model.Track
	for _, t := range info.Tracks {
		if t.Kind == "video" {
			tracks = append(tracks, t)
		}
	}
	tracks = append(tracks, f.Playback.Audio()...)
	info.Tracks = append(tracks, f.Playback.Text()...)
	return info
}

// Text are the subtitles; they come with the playlist, so none has an address.
func (f filmPlay) Text() []api.TextTrack {
	var out []api.TextTrack
	for _, t := range f.Playback.Text() {
		out = append(out, api.TextTrack{Track: t})
	}
	return out
}
