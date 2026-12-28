package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/keep"
	"github.com/Exploitacious/tallylamp/internal/live"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/play"
)

// reel is the live side as the player and the recorder want it.
type reel struct {
	*live.Reel
	kept *drawer
	away func() int // kbps a screen outside the house may use, 0 for no limit
	log  *slog.Logger
}

var (
	_ play.Live = (*reel)(nil)
	_ keep.Reel = (*reel)(nil)
)

// reader keeps a nil *live.Reader from becoming a reader that is not nil.
func reader(r *live.Reader, err error) (model.LiveReader, error) {
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (r *reel) Replay(_ context.Context, channel string, from, to time.Time) (model.LiveReader, error) {
	return reader(r.Past(channel, from, to))
}

func (r *reel) Catchup(ctx context.Context, src model.SourceID, channel string, from, to time.Time, g func() (model.Grant, error)) (model.LiveReader, error) {
	return reader(r.Reel.Catchup(ctx, src, channel, from, to, g))
}

// Fit implements play.Live. What the screen can do and what its person prefers go to the reader, which
// knows what comes in. Away from home the picture is made smaller to fit the connection, unless the person
// chose otherwise.
func (r *reel) Fit(rd model.LiveReader, v play.View) model.LiveReader {
	screen, ok := rd.(*live.Reader)
	if !ok {
		return rd
	}
	screen.For(v.Wish.On(api.AskOf(v.Caps, v.Quality, v.Away, r.away(), v.Safe)))
	return fitted{screen}
}

// fitted gives a refusal the player's shape.
type fitted struct{ *live.Reader }

func (f fitted) PlaylistFor(ctx context.Context, w io.Writer, msn int64, skip bool) error {
	return f.PlaylistWith(ctx, w, 0, msn, skip)
}

func (f fitted) PlaylistWith(ctx context.Context, w io.Writer, sound int, msn int64, skip bool) error {
	return refusal(f.Reader.PlaylistWith(ctx, w, sound, msn, skip))
}

func (f fitted) Segment(ctx context.Context, name string) (io.ReadSeekCloser, error) {
	s, err := f.Reader.Segment(ctx, name)
	return s, refusal(err)
}

func refusal(err error) error {
	if no, ok := errors.AsType[*live.CannotShow](err); ok {
		return &play.Problem{Status: http.StatusUnprocessableEntity, Code: play.CannotShow, Message: no.Say}
	}
	if errors.Is(err, live.ErrBehind) {
		return play.ErrBehind
	}
	return err
}

func (f fitted) Playlist(ctx context.Context, w io.Writer) error {
	return f.PlaylistFor(ctx, w, -1, false)
}

// ---- recordings on the disk ----

// drawer is where recordings are kept: for each a small file that says what it is,
// and once it is over a directory with the segments, independent of the reel.
type drawer struct {
	dir string

	mu    sync.Mutex
	pins  map[int64]*pinned
	aside map[string]*pinned // finished ones that are of no recording in the list there is (playback_aside.go)
}

type pinned struct {
	Channel  string
	From, To time.Time
	Done     bool  // its segments are in the drawer
	Made     int64 `json:",omitempty"` // when the row it belongs to was made, which an export carries along
	pin      *live.Pin
	id       int64 // of one that was put aside
	other    bool  // it is not the recording that has its number, and could not be moved out of the way (playback_aside.go)
}

// of is what is held under a number for the recording that has it, nil when there is nothing. It needs d.mu.
func (d *drawer) of(id int64) *pinned {
	if p := d.pins[id]; p != nil && !p.other {
		return p
	}
	return nil
}

var pinFile = regexp.MustCompile(`^([0-9]{1,18})\.json$`)

func newDrawer(dir string) (*drawer, error) {
	d := &drawer{dir: dir, pins: map[int64]*pinned{}}
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("app: reading the recordings: %w", err)
	}
	for _, e := range list {
		m := pinFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("app: reading the recordings: %w", err)
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("app: reading a recording: %w", err)
		}
		var p pinned
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, fmt.Errorf("app: reading what recording %d is: %w", id, err)
		}
		d.pins[id] = &p
	}
	if err := d.readAside(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *drawer) file(id int64) string {
	return filepath.Join(d.dir, strconv.FormatInt(id, 10)+".json")
}
func (d *drawer) folder(id int64) string { return filepath.Join(d.dir, strconv.FormatInt(id, 10)) }

func (d *drawer) save(id int64, p *pinned) error {
	b, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("app: noting a recording: %w", err)
	}
	path := d.file(id)
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return fmt.Errorf("app: noting a recording: %w", err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		return fmt.Errorf("app: noting a recording: %w", err)
	}
	return nil
}

// hold pins what earlier runs had pinned, before the reel throws anything away.
func (r *reel) hold() {
	r.kept.mu.Lock()
	defer r.kept.mu.Unlock()
	for _, p := range r.kept.pins {
		if !p.Done {
			p.pin = r.Reel.Pin(p.Channel, p.From, p.To)
		}
	}
}

// Pin implements keep.Reel.
func (r *reel) Pin(ctx context.Context, id int64, channel string, from, to time.Time) error {
	d := r.kept
	d.mu.Lock()
	defer d.mu.Unlock()
	old := d.pins[id]
	if old != nil && old.other {
		// What is under this number is of another recording. It would be written over, or taken for this one: it goes
		// first, or nothing is held.
		if err := r.free(ctx, id); err != nil {
			return err
		}
		old = nil
	}
	if old != nil && (old.Done || old.Channel == channel && old.From.Equal(from) && old.To.Equal(to)) {
		return nil
	}
	p := &pinned{Channel: channel, From: from, To: to}
	if err := d.save(id, p); err != nil {
		return err
	}
	p.pin = r.Reel.Pin(channel, from, to)
	d.pins[id] = p
	if old != nil {
		old.pin.Release() // after the new one holds, so that nothing slips through
	}
	return nil
}

// Kept implements keep.Reel.
func (r *reel) Kept(_ context.Context, id int64) (keep.Kept, error) {
	d := r.kept
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.of(id)
	switch {
	case p == nil:
		return keep.Kept{}, keep.ErrNotFound
	case p.Done:
		k, err := live.ReadKept(d.folder(id))
		if err != nil {
			return keep.Kept{}, fmt.Errorf("app: reading a recording: %w", err)
		}
		return keep.Kept{Stretches: k.Stretches, Bytes: k.Bytes}, nil
	}
	have, bytes := p.pin.Have()
	return keep.Kept{Stretches: have, Bytes: bytes}, nil
}

// Finish implements keep.Reel: the segments get a second name in the drawer, which
// takes no time and no room.
func (r *reel) Finish(ctx context.Context, id int64) error {
	r.kept.mu.Lock()
	defer r.kept.mu.Unlock()
	if r.kept.of(id) == nil {
		return keep.ErrNotFound
	}
	return r.finish(ctx, id)
}

// finish needs the drawer's lock.
func (r *reel) finish(ctx context.Context, id int64) error {
	d := r.kept
	p := d.pins[id]
	if p == nil {
		return keep.ErrNotFound
	}
	if p.Done {
		return nil
	}
	if err := p.pin.Export(ctx, d.folder(id)); err != nil && !errors.Is(err, os.ErrExist) { // there already: only the note was lost
		return err
	}
	done := *p
	done.Done, done.pin = true, nil
	if err := d.save(id, &done); err != nil {
		return err
	}
	p.pin.Release()
	d.pins[id] = &done
	return nil
}

// Unpin implements keep.Reel.
func (r *reel) Unpin(_ context.Context, id int64) error {
	d := r.kept
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.of(id)
	if p == nil {
		return keep.ErrNotFound
	}
	// The note goes last: with it a delete that failed can be tried again.
	if err := os.RemoveAll(d.folder(id)); err != nil {
		return fmt.Errorf("app: deleting a recording: %w", err)
	}
	if err := os.Remove(d.file(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("app: deleting a recording: %w", err)
	}
	if p.pin != nil {
		p.pin.Release()
	}
	delete(d.pins, id)
	return nil
}

// OpenKept implements keep.Reel.
func (r *reel) OpenKept(_ context.Context, id int64) (model.LiveReader, error) {
	d := r.kept
	d.mu.Lock()
	p := d.of(id)
	d.mu.Unlock()
	switch {
	case p == nil:
		return nil, keep.ErrNotFound
	case p.Done:
		return reader(r.Reel.OpenKept(d.folder(id)))
	}
	return reader(r.Past(p.Channel, p.From, p.To))
}

// Room implements keep.Reel.
func (r *reel) Room() (int64, error) { return diskRoom(r.kept.dir) }

// Bytes is what finished recordings take, also those that were put aside.
func (d *drawer) Bytes() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	var n int64
	for id, p := range d.pins {
		if !p.Done {
			continue
		}
		if k, err := live.ReadKept(d.folder(id)); err == nil {
			n += k.Bytes // one that cannot be read is reported where it is opened
		}
	}
	for name := range d.aside {
		if k, err := live.ReadKept(d.asideFolder(name)); err == nil {
			n += k.Bytes
		}
	}
	return n
}

func diskRoom(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("app: how much disk is free: %w", err)
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
