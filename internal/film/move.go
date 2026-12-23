package film

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Move follows films to the numbers they have in the provider's lists now, from the old one to
// the new. What is here of them stays here. One that is open or coming in is moved when it no longer
// is; until then, and for whoever still has the old number, both lead to it.
func (s *Store) Move(moves map[model.SourceID]model.SourceID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for from, to := range s.moved {
		if next, ok := moves[to]; ok {
			s.moved[from] = next
		}
	}
	for from := range s.files {
		if to, ok := moves[from]; ok && to != from && sourceName.MatchString(string(to)) {
			s.moved[from] = to
		}
	}
	s.settle()
}

// at is the file of a film, by its number now or an earlier one. Called with the lock held.
func (s *Store) at(src model.SourceID) *file {
	if f := s.files[src]; f != nil {
		return f
	}
	if f := s.files[s.moved[src]]; f != nil {
		return f
	}
	for from, to := range s.moved { // the few that were here when they were moved
		if f := s.files[from]; f != nil && (to == src || to == s.moved[src]) {
			return f
		}
	}
	return nil
}

// settle gives the files that nobody uses their new names. Called with the lock held.
func (s *Store) settle() {
	for from, to := range maps.Clone(s.moved) {
		f := s.files[from]
		if f == nil {
			continue
		}
		f.mu.Lock()
		if len(f.readers) == 0 && f.pull == nil {
			if err := s.rename(f, to); err != nil {
				s.log.Warn("film: a film with another number stays under the old one", "source", from, "err", err)
				delete(s.moved, from)
			}
		}
		f.mu.Unlock()
	}
}

// rename is called with both locks held.
func (s *Store) rename(f *file, to model.SourceID) error {
	if other := s.files[to]; other != nil { // it was begun again under the new number
		other.mu.Lock()
		less := other.have.sum() < f.have.sum() && len(other.readers) == 0 && other.pull == nil
		var err error
		if less {
			err = s.drop(other)
		}
		other.mu.Unlock()
		if err != nil || !less {
			return errors.Join(err, s.drop(f))
		}
	}
	f.closeData()
	from, base := f.src, filepath.Join(s.opt.Dir, strings.ReplaceAll(string(to), ":", "-"))
	if err := os.Rename(f.base+dataSuffix, base+dataSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("film: renaming the house copy: %w", err)
	}
	old := f.base
	delete(s.files, from)
	s.files[to] = f
	f.src, f.base = to, base
	if f.total == 0 && f.queued.IsZero() {
		return nil // nothing of it is on the disk
	}
	if err := f.save(); err != nil {
		return err
	}
	if err := os.Remove(old + metaSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("film: renaming the house copy: %w", err)
	}
	return nil
}
