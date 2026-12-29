package model

import (
	"context"
	"errors"
	"io"
	"net"
	"time"
)

// This file is the seams: the interfaces one package offers another. A package
// depends on these, never on a sibling's concrete type, so each side can be
// built and tested alone.

// ---- upstream (Xtream) ----

// RawCategory, RawLive, RawFilm and RawSeries are rows exactly as listed.
type RawCategory struct{ ID, Name string }

type RawLive struct {
	ID          int
	Num         int
	Name        string
	Icon        string
	EPGID       string
	CategoryIDs []string
	Archive     bool
	ArchiveDays int
	Adult       bool
	Added       time.Time
}

type RawFilm struct {
	ID                                int
	Name                              string
	Icon                              string
	Rating                            float32
	Year                              int
	Added                             time.Time
	CategoryIDs                       []string
	Ext                               string
	Adult                             bool
	Plot, Genre, Cast, Director, TMDB string
}

type RawSeries struct {
	ID          int
	Name        string
	Cover       string
	Backdrops   []string
	Plot        string
	Genre       string
	Cast        string
	Director    string
	ReleaseDate string
	Rating      float32
	RuntimeMin  int
	Modified    time.Time
	CategoryIDs []string
	TMDB        string
}

// ListedRow is what tells rows of one listed name apart.
type ListedRow struct{ ID, Year int }

// File is one of the files an engine holds under one number of a film or an episode.
type File struct {
	Stream int    // the provider's number of it, which stays
	Name   string // as the provider listed it; "" when the engine does not say
	Ext    string
}

// Which is how to open the file a row means.
type Which struct {
	At     SourceID // the number of the engine it is under
	Stream int      // the provider's number of the file; 0: what the engine hands out there
	Unsure bool     // nobody can say that this is the row's file: what is found in it is not kept for the row
	Other  bool     // what the engine says of its number without a file named may be about another file
	Before bool     // from an answer of a little while ago
}

// UnsureFile is Which.Of where nobody can say which file it is.
const UnsureFile = -1

// Of is what tells the bytes of an opening apart, for a copy that keeps them (Range.File): the provider's
// number of the file, 0 where the engine has one per number and none is named, or UnsureFile.
func (w Which) Of() int {
	if w.Unsure {
		return UnsureFile
	}
	return w.Stream
}

// RawFilmInfo and RawSeriesInfo are the per-title calls. The engine may ask the
// provider for them, so they are cached and rate limited by the caller. They
// never use the line.
type RawFilmInfo struct {
	Plot, Genre, Cast, Director, TMDB, ReleaseDate, Trailer string
	RuntimeSec                                              int
	Backdrops                                               []string
	Poster                                                  string
	Ext                                                     string
	Kbps                                                    int
	Facts                                                   *Facts // nil when the provider did not look
}

type RawEpisode struct {
	ID         int
	Season     int
	Number     int
	Title      string
	Plot       string
	Aired      string
	RuntimeSec int
	Still      string
	Ext        string
	Added      time.Time
	Facts      *Facts // nil when the provider did not look
}

type RawSeriesInfo struct {
	Series   RawSeries
	Episodes []RawEpisode
}

// Lister reads the engine's lists. List methods stream: fn is called per row
// and nothing is held in memory for the caller.
type Lister interface {
	LiveCategories(context.Context) ([]RawCategory, error)
	FilmCategories(context.Context) ([]RawCategory, error)
	SeriesCategories(context.Context) ([]RawCategory, error)
	LiveStreams(ctx context.Context, fn func(RawLive) error) error
	Films(ctx context.Context, categoryID string, fn func(RawFilm) error) error // "" = all
	Series(ctx context.Context, categoryID string, fn func(RawSeries) error) error
	FilmInfo(ctx context.Context, id int) (RawFilmInfo, error)
	SeriesInfo(ctx context.Context, id int) (RawSeriesInfo, error)
	Guide(ctx context.Context) (io.ReadCloser, error) // XMLTV
	Account(ctx context.Context) (Account, error)
}

type Account struct {
	Status         string
	Expires        time.Time
	MaxConnections int
	Active         int
	ServerZone     string
}

// Range is an open ranged read of a film or episode.
type Range struct {
	Body  io.ReadCloser
	Start int64
	Total int64 // whole file, -1 when unknown
	Type  string
	File  int // which file it is of (Which.Of)
}

// Opener opens media. Only holders of a Grant may call it.
type Opener interface {
	OpenLive(ctx context.Context, id SourceID) (io.ReadCloser, error)
	OpenCatchup(ctx context.Context, id SourceID, start time.Time, dur time.Duration) (io.ReadCloser, error)
	OpenFilm(ctx context.Context, id SourceID, ext string, from int64) (*Range, error) // open-ended from an offset
}

// HouseOpener is an Opener with a second door. AsTV opens in the name of the TV
// app's own account at the engine, so that the engine ends our stream the moment
// that app wants something else (docs/LINE.md rule 5). It also means that opening
// there ends whatever that app shows now, so only the line's gate may choose it,
// after it looked. Nil when it is not set up, or not known to work.
type HouseOpener interface {
	Opener
	AsTV() Opener
}

// Hold takes charge of a network connection that was just made for an opening. An
// error means that the opening is no longer wanted; the connection is then closed.
type Hold func(net.Conn) (net.Conn, error)

type holdKey struct{}

// WithHold has every connection made for an opening under ctx handed to h, which is
// how whoever allowed the opening can close it and know that it is gone.
func WithHold(ctx context.Context, h Hold) context.Context {
	return context.WithValue(ctx, holdKey{}, h)
}

// HoldFrom returns the Hold of ctx, nil when there is none. An Opener calls it from
// its dialer.
func HoldFrom(ctx context.Context) Hold {
	h, _ := ctx.Value(holdKey{}).(Hold)
	return h
}

// ---- the ear ----

// Picture is the lower part of a picture of a film in gray, a byte for each point, row by row.
type Picture struct {
	W, H int
	Pix  []byte
}

// Sample is what one place of a film gave to listen to and to look at.
type Sample struct {
	Sound    []byte // 16 kHz, one channel, signed 16-bit little endian; nil when the film has none
	Pictures []Picture
}

// Upstream errors that change behaviour. Everything else is a plain failure.
var (
	ErrLineBusy    = errors.New("upstream: every connection is in use") // 503 or 429 from the engine
	ErrGone        = errors.New("upstream: no such stream")             // 404
	ErrDenied      = errors.New("upstream: not allowed")                // 401, 403
	ErrUnavailable = errors.New("upstream: not answering")              // connect failure, timeout, 5xx
	ErrTooLarge    = errors.New("upstream: larger than can be held")    // a list or a guide that is too much for this server
)

// ---- engine extras ----

// Engine is optional: who else is on the line, and stopping them.
type Engine interface {
	Name() string
	InUse(ctx context.Context) ([]ExternalUse, error) // an error means unknown, never "free"
	Stop(ctx context.Context, id string) error
}

// Noticer is an Engine that can be told that a client of ours has hung up. By itself it
// finds out when it next writes to that client, and turns everybody away until then. id is
// that of an entry of InUse, and its stream has to be over.
type Noticer interface {
	Gone(ctx context.Context, id string) error
}

// ---- the line ----

// Priority orders claims. Higher wins without a question only against Fetch.
type Priority int

const (
	PriFetch Priority = iota
	PriRecording
	PriPerson
)

// Claim asks for the line.
type Claim struct {
	Use       Use
	Source    SourceID
	Channel   string // channel key for live, for joining
	Key       string // what it is (channel, event, title or episode key), for cards and for what a kid may hear
	Title     string // for sentences
	Priority  Priority
	Glance    bool // only the header of a file is read: nothing to tell anybody about
	Who       Viewer
	Take      bool           // the person confirmed taking it from someone else
	First     bool           // it is for a screen that always comes first, and somebody is in front of it: nobody here is asked
	Pressed   time.Time      // when somebody asked for this; zero when nobody did just now, as when a film needs the rest of itself
	Recording *LineRecording // a recording says what it records and until when; Title is then the channel
	Reason    string         // the sentence for whoever has to stop, "Sam switched to CNN. Your place is saved."
	// Beside: it is for a picture that stands beside others of the same screen (internal/line/beside.go). It
	// takes the line from nobody, but for Instead, the grant of a picture of that screen that it takes the place of.
	Beside  bool
	Instead string
}

// Grant is permission to hold one upstream connection. Revoked is closed when
// the holder must stop; the holder closes its connection, then calls Release.
// The line opens nothing for anyone else until Release returns or a short
// deadline passes.
type Grant interface {
	ID() string
	Revoked() <-chan struct{}
	Reason() string // why it was revoked, for the holder's screen
	Release()
}

// Busy is returned when a claim is refused. Play turns it into a Conflict.
type Busy struct {
	Holder   LineUse
	CanTake  bool // this viewer could take it by confirming
	Gives    bool // this screen comes first, and would have it as soon as somebody presses there
	Kept     bool // it was taken from this very screen, which has to ask for it like any other until that is over
	Unknown  bool // the engine could not say who has it
	NextFree time.Time
}

func (b *Busy) Error() string { return "line: in use by " + b.Holder.Title }

// LineUse describes the current holder.
type LineUse struct {
	Use      Use
	Source   SourceID
	Channel  string
	Key      string
	Title    string
	Viewers  []Viewer
	Since    time.Time
	Until    time.Time // expected release: film fetch or recording end; zero = open-ended
	External *ExternalUse
	Glance   bool // as in Claim
	Private  bool // everybody on it watches privately: others read that something is on, not what
}

// First is a screen on it that always comes first, nil when there is none.
func (u LineUse) First() *Viewer {
	for i, v := range u.Viewers {
		if v.First {
			return &u.Viewers[i]
		}
	}
	return nil
}

// Line is the coordinator.
type Line interface {
	Claim(ctx context.Context, c Claim) (Grant, error) // *Busy when refused
	State() LineUse                                    // zero Use when free
	Free() bool
}

// ---- live and film, as play sees them ----

// Reel is the live side: one ingest per source at most, many readers.
type Reel interface {
	// Join starts (with a grant) or attaches to the ingest of a source and
	// returns a reader. The reader's playlist blocks until media exists.
	Join(ctx context.Context, src SourceID, channel string, g func() (Grant, error)) (LiveReader, error)
	// OnAir reports the source being ingested, if any.
	OnAir() (src SourceID, channel string, ok bool)
	// Span is what the reel holds of a channel, newest stretch first.
	Span(channel string) []Stretch
}

// LiveReader is one viewer's window onto the reel.
type LiveReader interface {
	Playlist(ctx context.Context, w io.Writer) error // HLS media playlist
	Segment(ctx context.Context, name string) (io.ReadSeekCloser, error)
	Window() (start, edge time.Time)
	Quality() Quality // measured from the stream
	Close()
}

// LiveScreen is what the reel's readers offer beyond LiveReader. A caller asks for
// it with a type assertion.
type LiveScreen interface {
	// PlaylistFor is Playlist for a player that knows the two HLS delivery
	// directives. The handler passes _HLS_msn (-1 when absent) and _HLS_skip. With
	// msn the call returns once that segment is listed, so a player learns of it the
	// moment it exists; with skip it gets only what changed, which keeps a playlist
	// of several hours to a few hundred bytes. Both waits end by themselves.
	PlaylistFor(ctx context.Context, w io.Writer, msn int64, skip bool) error
	// PlaylistWith is PlaylistFor with one of the sound tracks alone, by its Track.ID, for a player that takes the
	// stream as it came and cannot choose among several in it. Where a segment does not have it, it has the main sound.
	PlaylistWith(ctx context.Context, w io.Writer, sound int, msn int64, skip bool) error
	// Behind is where to begin, in seconds from the live edge.
	Behind() float64
	// Main is the first playlist for a player that has to be told beforehand what it gets; it
	// names the other one "live.m3u8". nil when there is only one.
	Main() []byte
	// Path is what happens to the stream: "as is", "repackaged", "sound converted", "converted",
	// "converted (GPU)".
	Path() string
	// Tracks are the sound tracks, subtitles and captions that came, the main sound first. Every screen but one
	// that takes the transport stream gets that one alone.
	Tracks() []Track
	// Sound is the Track.ID of the sound track that this screen hears at a moment: the one it asked for alone, or the main one
	// where that is not sent. The zero time is the newest moment there is. 0 when nobody knows.
	Sound(at time.Time) int
	// RecordingSound uses time played from the beginning of a recording, including one still on the reel.
	RecordingSound(pos time.Duration) int
	// Rate is how many different pictures a second reach the eye, each field of interlaced video being one.
	Rate() float64
	// Err is why the source stopped, nil while it runs.
	Err() error
}

// Films is the film side.
type Films interface {
	// Open makes a source playable. mode is "file" or "hls".
	Open(ctx context.Context, src SourceID, ext string, g func(p Priority) (Grant, error)) (FilmReader, error)
	Status(src SourceID) FilmStatus
	Fetch(ctx context.Context, src SourceID, ext string) error // queue in the background
}

// FilmReader is one viewer's handle on a film.
type FilmReader interface {
	Info() FilmInfo
	File() io.ReadSeeker // the file as it is; reads wait for bytes to arrive
	Close()
}

// LateStart is how much may be missing from the beginning of something that was on, and it is still offered
// and played from the disk. What offers a replay and what plays it go by this one number.
const LateStart = time.Minute
