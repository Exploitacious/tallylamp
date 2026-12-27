package film

import (
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The hash is taken only when both ends of the copy are here, and reads them from the disk.
func TestHashNeedsBothEnds(t *testing.T) {
	s := &Store{opt: Options{Dir: t.TempDir()}, log: slog.New(slog.DiscardHandler), files: map[model.SourceID]*file{}, moved: map[model.SourceID]model.SourceID{}}
	f := s.newFile("movie:7", "mkv")
	f.total = 3 * hashEnds
	s.files["movie:7"] = f
	data := make([]byte, f.total)
	data[0], data[len(data)-1] = 1, 2
	if err := os.WriteFile(f.base+dataSuffix, data, 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(r io.ReaderAt, size int64) (string, error) {
		b := make([]byte, 1)
		if _, err := r.ReadAt(b, size-1); err != nil {
			return "", err
		}
		return string('0' + rune(b[0])), nil
	}
	if _, ok := s.Hash("movie:7", read); ok {
		t.Fatal("nothing has arrived")
	}
	f.have.add(0, hashEnds)
	if _, ok := s.Hash("movie:7", read); ok {
		t.Fatal("the far end has not arrived")
	}
	f.have.add(2*hashEnds, f.total)
	if got, ok := s.Hash("movie:7", read); !ok || got != "2" {
		t.Fatal(got, ok)
	}
	if _, ok := s.Hash("movie:8", read); ok {
		t.Fatal("a file that is not there")
	}
}
