package film

import (
	"io"
	"os"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// hashEnds is how much of each end of a file a hash of it reads.
const hashEnds = 64 << 10

// Hash runs hash over the house's copy of a file when the two ends it reads are here; ok is false
// when they are not. It brings nothing in and takes no line.
func (s *Store) Hash(src model.SourceID, hash func(io.ReaderAt, int64) (string, error)) (string, bool) {
	s.mu.Lock()
	f := s.at(src)
	s.mu.Unlock()
	if f == nil {
		return "", false
	}
	f.mu.Lock()
	total := f.total
	here := !f.gone && total >= 2*hashEnds && f.have.reach(0) >= hashEnds && f.have.reach(total-hashEnds) >= total
	path := f.base + dataSuffix
	f.mu.Unlock()
	if !here {
		return "", false
	}
	d, err := os.Open(path)
	if err != nil {
		s.log.Debug("film: opening the house copy for its hash", "err", err)
		return "", false
	}
	defer d.Close()
	out, err := hash(d, total)
	return out, err == nil
}
