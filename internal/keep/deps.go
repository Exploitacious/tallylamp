package keep

import (
	"context"
	"errors"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// This file is everything the recorder needs from the rest of the server.

// Deps is what New is given. All fields are required; People may come later, with Meet.
type Deps struct {
	Line   model.LineDesk
	Reel   Reel
	Guide  Guide
	Store  Store
	People People
}

// ErrNotFound is returned for an id that does not exist.
var ErrNotFound = errors.New("keep: not found")

// Rec is one recording as it is stored.
type Rec struct {
	ID       int64
	Channel  string // channel key
	Event    string // event key, when a game was asked for; it may move to another channel
	Title    string
	Sub      string    // the episode's name
	Code     string    // and its number, "S4 E66"
	Aired    string    // and when it was first shown, YYYY-MM-DD
	About    string    // what the guide said about it, which the guide forgets
	Age      int       // from what age it is, when the guide rated it
	Start    time.Time // of the program, without the padding
	Stop     time.Time
	PadStart time.Duration
	PadStop  time.Duration
	Must     bool
	Series   int64     // the rule that made it
	Asked    bool      // a person asked for this very showing: its rule leaves it alone
	Held     bool      // stays whatever its series says about how long episodes do
	GoDays   int       // days it stays when no series governs it: 0 as the house has it, -1 for good
	GoSince  time.Time // when that was chosen
	Profile  string    // who asked
	State    State
	Note     string // why it is what it is
	Archive  bool   // waiting to be fetched from catch-up
	Bytes    int64
	Created  time.Time

	// OfProgram: asked for as the program the guide had then, by that name, so it is that program's recording also where
	// it begins late. Hours somebody chose are not, whatever they called them.
	OfProgram bool
}

// State is where a recording is in its life.
type State string

const (
	Scheduled State = "scheduled"
	Recording State = "recording"
	Waiting   State = "waiting" // for the line, or for the archive
	Done      State = "done"
	Partial   State = "partial"
	Missed    State = "missed"
	Skipped   State = "skipped" // a series episode somebody cancelled; never shown, so it is not scheduled again
)

// open: there is still something to record.
func (r Rec) open() bool { return r.State == Scheduled || r.State == Recording || r.State == Waiting }

// ToCome: there is still something of it to record.
func (r Rec) ToCome(now time.Time) bool { return r.open() && r.Stop.Add(r.PadStop).After(now) }

// has: something of it is here, or will be.
func (r Rec) has() bool {
	return r.State == Recording || r.State == Waiting || r.State == Done || r.State == Partial
}

// Store keeps recordings and rules. An ID of 0 is a new one; the ID comes back.
type Store interface {
	Recordings(ctx context.Context) ([]Rec, error)
	SaveRecording(ctx context.Context, r Rec) (int64, error)
	DeleteRecording(ctx context.Context, id int64) error
	Rules(ctx context.Context) ([]Rule, error)
	SaveRule(ctx context.Context, r Rule) (int64, error)
	DeleteRule(ctx context.Context, id int64) error
	// Viewings tells who has seen which recordings, or is in the middle of one.
	Viewings(ctx context.Context) ([]Viewing, error)
}

// Kept is what a pin really holds.
type Kept struct {
	Stretches []model.Stretch
	Bytes     int64
}

// Reel is the live side as the recorder sees it. A recording is a pin: a stretch
// of a channel that the reel's budget may not delete.
type Reel interface {
	model.Reel
	// Catchup brings a stretch in from the provider's archive. It becomes part of
	// the reel under the time it was broadcast, so a pin over that time holds it.
	Catchup(ctx context.Context, src model.SourceID, channel string, from, to time.Time, g func() (model.Grant, error)) (model.LiveReader, error)
	// Pin keeps what the reel has, and everything it still gets, of a channel
	// between two moments. The same id again moves the bounds, or the channel when a
	// game moved. It survives a restart.
	Pin(ctx context.Context, id int64, channel string, from, to time.Time) error
	Kept(ctx context.Context, id int64) (Kept, error)
	// Finish says that nothing will be added to a pin any more: what it holds is moved
	// to where recordings are kept, for good. Doing it again does nothing.
	Finish(ctx context.Context, id int64) error
	Unpin(ctx context.Context, id int64) error
	// OpenKept reads a pin from the disk, also while it grows.
	OpenKept(ctx context.Context, id int64) (model.LiveReader, error)
	// Room is how many bytes recordings may still take.
	Room() (int64, error)
	// Belong is told which recordings there are. Numbers are only good within one house, and a file can bring another
	// one's: what is held under a number for none of these is put aside, not deleted, and comes back with a list that
	// has it. same says whether two keys are one channel. Trouble with one recording is the reel's to report and no
	// reason to stop: what it cannot sort out it does not serve under that number.
	Belong(ctx context.Context, recs []Rec, same func(a, b string) bool)
}

// Guide answers from the current snapshot. Keys go through the aliases.
type Guide interface {
	Channel(key string) (model.Channel, bool)
	Event(key string) (model.Event, bool)
	Programs(channel string, from, to time.Time) []model.Program
	// Listings is Programs with everything the guide knows about each of them.
	Listings(channel string, from, to time.Time) []model.Program
	Allowed(profile, key string) bool
	// Suits is false for a program this profile is too young for, on a channel it may have.
	Suits(profile string, p model.Program) bool
}

// People is the player: it knows the screens, and what to try first on a channel.
type People interface {
	Sources(channel string) []model.SourceID
	AskAboutRecording(ctx context.Context, d play.Due) (play.Verdict, []string)
	Move(screen, channel string)
	// Watches reports whether a key is on some screen here now.
	Watches(key string) bool
	// Measured is told how long a recording that is over is to a player, in seconds.
	Measured(ctx context.Context, id int64, secs float64)
}

// Viewing is how far one person has come with one recording.
type Viewing struct {
	Profile string
	ID      int64
	Seen    bool
	Begun   bool // in the middle of it
	At      time.Time
}
