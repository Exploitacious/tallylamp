package play

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/copies"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// This file is everything the player needs from the rest of the server. Nothing
// here may take long unless its comment says so.

// Deps is what New is given. All fields are required but Subtitles and Watcher (house.go).
type Deps struct {
	Line       model.LineDesk // *line.Line
	Catalog    Catalog
	Store      Store
	Live       Live
	Films      Films
	Recordings Recordings
	Hub        Hub
	Subtitles  Subtitles
	Watcher    Watcher
}

// ErrNotFound is returned by any of these for a key or id that does not exist.
var ErrNotFound = errors.New("play: not found")

// Catalog answers from the current snapshot. Every key goes through the aliases.
type Catalog interface {
	Channel(key string) (model.Channel, bool)
	Event(key string) (model.Event, bool)
	Title(key string) (model.Title, bool)
	// Episodes of a show, in order. It may have to ask the engine.
	Episodes(ctx context.Context, show string) ([]model.Episode, error)
	Programs(channel string, from, to time.Time) []model.Program
	// Facts is what is known about a copy of a film or an episode; nil when nothing is.
	Facts(x *model.Copy) *model.Facts
	// Around names the channels before and after one in the everyday lineup.
	Around(channel string) (prev, next string)
	// Allowed is false for a key this profile may not play, or may not hear about.
	Allowed(profile, key string) bool
	// NextUp is the episode of a show this person goes on with, as its page shows it; eps
	// are its episodes, never none.
	NextUp(ctx context.Context, profile, show string, eps []model.Episode) (string, error)
	// Card is how a key looks to this profile: title, art, progress.
	Card(profile, key string) (api.Card, bool)
	// InHouse lists things this profile can play without the line, best first.
	InHouse(profile string, limit int) []api.Card
}

// Chooser may be implemented by a Catalog: the variant an adult chose to try
// first for a channel, "" when nobody did. From memory, like Measured.
type Chooser interface {
	FirstVariant(channel string) model.SourceID
}

// Registry may be implemented by a Catalog: the number a copy is listed under by now, for a
// screen whose page is older than the lists.
type Registry interface {
	Kept(src model.SourceID) model.SourceID
}

// Nursery may be implemented by a Catalog: whether a key is made for small children, which
// is worth a word before somebody ends it.
type Nursery interface {
	ForKids(key string) bool
}

// Guardian may be implemented by a Catalog: whether a profile may watch what a channel
// shows at a moment, and when that changes next (zero when nobody knows). A children's
// channel can have a night of cartoons for grown-ups. From memory, like Measured.
type Guardian interface {
	OpenAt(profile, channel string, at time.Time) (ok bool, until time.Time)
	Suits(profile string, p model.Program) bool
}

// Warden may be implemented by a Catalog: whether the house locked a channel, a game or a recording
// and it is closed to this viewer's screen now, which is a grown-up's PIN away. From memory.
type Warden interface {
	Shut(who model.Viewer, key string) bool
}

// Shelf may be implemented by a Recordings: which recordings of the same show come before and
// after one, for this person. Empty for none.
type Shelf interface {
	Beside(ctx context.Context, profile string, id int64) (prev, next string, err error)
}

// Place is where a person is in a film, an episode, a recording or on the reel.
type Place struct {
	Key     string
	Pos     float64 // seconds; for a channel or event, unix time
	Dur     float64
	Done    bool
	Next    string // the episode that follows, so a finished one can point to it
	Where   string // the screen's name
	Updated time.Time

	Screen string    // id of the screen it belongs to
	Acted  time.Time // when somebody last did something about it there on purpose; zero: not known

	// For saving only.
	Fresh bool  // the first since Acted
	Meant bool  // they chose to be there, however near the start that is
	Left  *Spot // where this screen was before Acted, when that is a long way off
}

// Spot is where somebody was before.
type Spot struct {
	Pos, Dur float64
	Where    string // the screen's name
	At       time.Time
}

// Sitting is one entry in a person's history: one thing, watched once.
type Sitting struct {
	ID     string // the same for every update of one sitting
	Key    string
	Screen string    // id
	Where  string    // name
	At     time.Time // when it began
	Secs   float64   // time watched
}

// Store keeps what people decided and where they are.
type Store interface {
	Prefs(ctx context.Context, profile string) (api.Prefs, error)
	Place(ctx context.Context, profile, key string) (Place, bool, error)
	// SavePlace keeps a place, unless somebody has done something about it since p.Acted:
	// then nothing is saved and later is true. One that is done counts as acted on when it
	// was updated.
	SavePlace(ctx context.Context, profile string, p Place) (later bool, err error)
	// Measure gives everybody's place in a recording its real length, and tells whose changed. What seen says of a
	// position counts as watched.
	Measure(ctx context.Context, key string, dur float64, seen func(pos float64) bool) ([]string, error)
	// Leave notes where a screen was that could not save its place.
	Leave(ctx context.Context, profile, key string, at Spot) error
	// Before is where they were before their place was last moved a long way.
	Before(ctx context.Context, profile, key string) (Spot, bool, error)
	SaveSitting(ctx context.Context, profile string, s Sitting) error
	// SaveScreenChannel keeps a channel as the last one a screen watched.
	SaveScreenChannel(ctx context.Context, screen, channel string, at time.Time) error
	// Measured is what playing a source really showed. From memory: it is asked
	// for every candidate at every press.
	Measured(src model.SourceID) (model.Quality, bool)
	SaveMeasured(ctx context.Context, src model.SourceID, q model.Quality) error
	// Tracks is the sound and the subtitles this person picked last for a show, a film
	// or a channel; zero when they never did.
	Tracks(ctx context.Context, profile, key string) (api.TracksChoice, error)
	SaveTracks(ctx context.Context, profile, key string, c api.TracksChoice) error
	// Picked is the copy this person chose for a film, or the row of the show; "" when they did not.
	Picked(ctx context.Context, profile, key string) (model.SourceID, error)
	SavePicked(ctx context.Context, profile, key string, src model.SourceID) error
	// KeptApart are a film's places in versions of other lengths than the one that holds its place.
	KeptApart(ctx context.Context, profile, key string) ([]Spot, error)
	// Setting and SetSetting keep what the player learns about the household's engine.
	Setting(ctx context.Context, name string, v any) (found bool, err error)
	SetSetting(ctx context.Context, name string, v any) error
}

// View is the screen something is opened for.
type View struct {
	Caps    api.Caps
	Quality string      // as in api.PlayRequest
	Away    bool        // outside the house network
	Safe    bool        // it could not decode the last attempt: convert
	Wish    copies.Wish // what the person prefers, for channels
	Still   *int        // as in api.PlayRequest
	// StillMinutes and External are as in api.PlayRequest.
	StillMinutes *int
	External     bool
}

// Live is the reel, with what the player needs beyond model.Reel. The context
// given to Join, Replay, Catchup and Fit is good for as long as this one viewer
// stays; an ingest others have joined must not end with it.
type Live interface {
	model.Reel
	// Replay reads a stretch of a channel that is on the disk. No grant.
	Replay(ctx context.Context, channel string, from, to time.Time) (model.LiveReader, error)
	// Catchup brings a stretch in from the provider's archive.
	Catchup(ctx context.Context, src model.SourceID, channel string, from, to time.Time, g func() (model.Grant, error)) (model.LiveReader, error)
	// Fit returns a reader this screen can play, whose Close closes r as well. What the
	// screen gets is decided when the first of it is here: a *Problem from the first playlist
	// means that this source cannot be shown there. Fit must not wait for media.
	Fit(r model.LiveReader, v View) model.LiveReader
}

// FilmAsk opens a film or episode.
type FilmAsk struct {
	Source model.SourceID
	Ext    string
	From   float64 // fetch from this second on first
	View   View
	Stereo bool // the person wants no surround sound
	// Surround says that they want it also where the screen counts two loudspeakers.
	Surround bool
	Save     bool // the person wants to save data
	// Original: another app opens it, so the file is served as it is, whatever the household's screens would get.
	Original bool
	// Languages to hear it in, best first: the one chosen for this title, then theirs. A screen that
	// opens the file itself gets it as it is when it takes a sound of the first of them that it has.
	Languages []string
	// Grant asks for the line. Open calls it only when the bytes at From are not in
	// the house and nobody else is bringing this film in already: what is here plays
	// without the line, and a refusal here is the sheet the person sees. It may be called again later, and again after a
	// refusal: a *model.Busy means wait a little and ask again when bytes are
	// still needed. Any other error means the session is over.
	Grant func(model.Priority) (model.Grant, error)
}

// Films is the film side.
type Films interface {
	// Open returns once the file's header is known. It may take seconds.
	Open(ctx context.Context, ask FilmAsk) (Film, error)
	Status(src model.SourceID) model.FilmStatus
	// Ahead is how many seconds after pos are in the house without a gap.
	Ahead(src model.SourceID, pos float64) float64
	// Fetch brings a film in behind everything else.
	Fetch(ctx context.Context, src model.SourceID, ext string) error
	// Unfetch stops that. What has arrived stays.
	Unfetch(src model.SourceID) error
}

// Film is one viewer's open film. ServeHTTP answers everything below the session's
// media URL: "/index.m3u8" and its segments, "/file", "/text/{n}.vtt". ServeFile
// helps with the second. Close must end reads that are waiting for bytes.
type Film interface {
	http.Handler
	Info() model.FilmInfo
	Mode() string // "hls" or "file"
	Path() string // "as is", "repackaged", "converted (GPU)"
	Text() []api.TextTrack
	Credits() float64 // second at which the credits start, 0 when unknown
	// Rest stops bringing it in for this viewer, who may be gone, until Rest(false).
	Rest(away bool)
	Close()
}

// Recordings is the recorder.
type Recordings interface {
	Recording(ctx context.Context, id int64) (api.Recording, error)
	// May says whether a viewer may know of one, and so play it: the rule its lists go by, with the age it keeps.
	May(who model.Viewer, id int64) bool
	// Open reads a recording from the disk, also while it is still growing.
	Open(ctx context.Context, id int64) (model.LiveReader, error)
	// Running is the recording being made now; of two at once, the one that goes on longest.
	Running() (api.Recording, bool)
	// Heard is the same among those this person may hear of, in their words.
	Heard(who model.Viewer) (api.Recording, bool)
	// Length is how long one that is over is to a player, in seconds; false while it is not over.
	Length(ctx context.Context, id int64) (float64, bool)
	// Upcoming is the next one on the schedule.
	Upcoming() (api.Recording, bool)
	// StopRunning ends it and keeps what it has. When it returns the line has been
	// told, so the person who asked can have it.
	StopRunning(ctx context.Context) error
}

// Caller may be implemented by a Hub: it tells the grown-ups something on screens where
// Tallylamp is closed, and says how many it reached. The message is of no use after until.
type Caller interface {
	CallAdults(ctx context.Context, say func(profile string) (title, body string), until time.Time) int
}

// Hub delivers server-sent events.
type Hub interface {
	Send(screen, event string, data any)
	// Online are the screens with an open stream and a chosen profile.
	Online() []model.Viewer
}
