package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/Exploitacious/tallylamp/internal/keep"
)

// What is on the disk goes by the number of its recording, and a number is only good within one house: an imported file
// can give it to another one. What no recording in the list is of is neither played nor deleted. It is put aside, in
// keep/aside, and comes back with a list that has it (docs/INSTALL.md).

var asideNote = regexp.MustCompile(`^([0-9]{1,18})\.-?[0-9]+\.-?[0-9]+(?:\.[0-9]+)?\.json$`)

func (d *drawer) asideFolder(name string) string { return filepath.Join(d.dir, "aside", name) }
func (d *drawer) asideFile(name string) string   { return d.asideFolder(name) + ".json" }

func (d *drawer) readAside() error {
	d.aside = map[string]*pinned{}
	list, err := os.ReadDir(filepath.Join(d.dir, "aside"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("app: reading the recordings put aside: %w", err)
	}
	for _, e := range list {
		m := asideNote.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		name := e.Name()[:len(e.Name())-len(".json")]
		p := pinned{}
		if p.id, err = strconv.ParseInt(m[1], 10, 64); err != nil {
			return fmt.Errorf("app: reading the recordings put aside: %w", err)
		}
		b, err := os.ReadFile(d.asideFile(name))
		if err != nil {
			return fmt.Errorf("app: reading a recording put aside: %w", err)
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return fmt.Errorf("app: reading what recording %d put aside is: %w", p.id, err)
		}
		d.aside[name] = &p
	}
	return nil
}

// belongs says whether what is held under a number is the recording that has the number in a list. The same row says so
// by when it was made. One that was brought in from elsewhere is it when it is of the same channel for mostly the same
// time.
func belongs(r keep.Rec, p *pinned, same func(a, b string) bool, now time.Time) bool {
	// A finished one takes nothing more: a recording of which something is still to come is made anew.
	if p.Done && r.ToCome(now) {
		return false
	}
	if p.Made != 0 && p.Made == r.Created.Unix() {
		return true
	}
	from, to := r.Start.Add(-r.PadStart), r.Stop.Add(r.PadStop)
	shorter := min(to.Sub(from), p.To.Sub(p.From))
	if to.After(p.To) {
		to = p.To
	}
	if from.Before(p.From) {
		from = p.From
	}
	return same(r.Channel, p.Channel) && 2*to.Sub(from) > shorter
}

// Belong implements keep.Reel. What goes wrong with one recording is its own: it is logged and the rest goes on, so
// that neither a file that is brought in nor a start of the server fails on one folder. What could not be moved away
// is not served under its number.
func (r *reel) Belong(ctx context.Context, recs []keep.Rec, same func(a, b string) bool) {
	d := r.kept
	d.mu.Lock()
	defer d.mu.Unlock()
	listed := make(map[int64]keep.Rec, len(recs))
	for _, x := range recs {
		listed[x.ID] = x
	}
	now := time.Now()
	for id, p := range d.pins {
		rec, on := listed[id]
		if p.other = !on || !belongs(rec, p, same, now); p.other {
			// Also when no list has the number: the recorder of a database made anew gives it out again.
			if err := r.free(ctx, id); err != nil {
				r.log.Error("app: what was recorded under a number could not be put aside, and is not played", "id", id, "error", err)
			}
			continue
		}
		if made := rec.Created.Unix(); p.Made != made {
			note := *p
			note.Made = made
			if err := d.save(id, &note); err != nil {
				r.log.Error("app: noting which recording this is", "id", id, "error", err) // by its channel and time it still is
				continue
			}
			p.Made = made
		}
	}
	// Of two that a number could mean the one that was made with that very row comes first.
	for _, row := range []bool{true, false} {
		for name, p := range d.aside {
			rec, on := listed[p.id]
			if !on || d.pins[p.id] != nil || row && p.Made != rec.Created.Unix() || !belongs(rec, p, same, now) {
				continue
			}
			if err := d.bringBack(name); err != nil {
				r.log.Error("app: a recording could not be brought back", "id", p.id, "error", err)
			}
		}
	}
}

// free moves what is under a number, which is not of the recording that has the number, out of its way. Nothing of it
// is lost: what is not finished yet is finished first, and only what holds nothing is let go of. It needs d.mu.
func (r *reel) free(ctx context.Context, id int64) error {
	d := r.kept
	p := d.pins[id]
	if !p.Done {
		// It holds a stretch of the reel for what is on no list any more, or for what is another recording now.
		if have, _ := p.pin.Have(); len(have) == 0 {
			if err := os.Remove(d.file(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("app: letting go of a recording: %w", err)
			}
			p.pin.Release()
			delete(d.pins, id)
			return nil
		}
		if err := r.finish(ctx, id); err != nil {
			return fmt.Errorf("app: putting a recording away: %w", err)
		}
	}
	return d.putAside(id)
}

// The segments are moved before the note, both ways: with the note where it was, a move that broke off is made again.

func (d *drawer) putAside(id int64) error {
	p := d.pins[id]
	plain := fmt.Sprintf("%d.%d.%d", id, p.From.Unix(), p.To.Unix())
	name := plain
	for n := 2; d.aside[name] != nil; n++ { // the same program, recorded under that number in two databases
		name = fmt.Sprintf("%s.%d", plain, n)
	}
	if err := os.MkdirAll(filepath.Join(d.dir, "aside"), 0o700); err != nil {
		return fmt.Errorf("app: putting a recording aside: %w", err)
	}
	if err := os.Rename(d.folder(id), d.asideFolder(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("app: putting a recording aside: %w", err)
	}
	if err := os.Rename(d.file(id), d.asideFile(name)); err != nil {
		return fmt.Errorf("app: putting a recording aside: %w", err)
	}
	delete(d.pins, id)
	p.id = id
	d.aside[name] = p
	return nil
}

func (d *drawer) bringBack(name string) error {
	p := d.aside[name]
	if err := os.Rename(d.asideFolder(name), d.folder(p.id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("app: bringing a recording back: %w", err)
	}
	if err := os.Rename(d.asideFile(name), d.file(p.id)); err != nil {
		return fmt.Errorf("app: bringing a recording back: %w", err)
	}
	delete(d.aside, name)
	p.other = false // it is back because it is the recording that has the number
	d.pins[p.id] = p
	return nil
}
