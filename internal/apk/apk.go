// Package apk is the TV app this server has to give: one file that somebody copies into a
// folder, what version it says it is, and what it hashes to.
package apk

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileName is the file in the folder that is offered.
const FileName = "tallylamp.apk"

const (
	mostBytes    = 512 << 20 // an app is a few tens of megabytes
	mostManifest = 4 << 20
)

// Info is what an app says about itself, and what it hashes to.
type Info struct {
	VersionCode int64
	VersionName string
	Size        int64
	SHA256      string
	Modified    time.Time
}

// stamp is how a changed file is told from the one that was read.
type stamp struct {
	size int64
	at   time.Time
}

// Shelf offers the app in a folder. Copying a file there offers it, deleting it takes the offer
// back; nothing has to be restarted. A file is read once, until it changes.
type Shelf struct {
	path string
	log  *slog.Logger

	mu   sync.Mutex
	read stamp
	info Info
	good bool // what was read is an app
}

// NewShelf offers what is in dir; with "" there is never anything.
func NewShelf(dir string, log *slog.Logger) *Shelf {
	s := &Shelf{log: log}
	if dir != "" {
		s.path = filepath.Join(dir, FileName)
	}
	return s
}

// Offer is the app there is to give, false when there is none.
func (s *Shelf) Offer() (Info, bool) {
	f, info, ok := s.Open()
	if ok {
		_ = f.Close() // only read
	}
	return info, ok
}

// Open is the file with what was read in it, false when there is none to give. The caller
// closes the file.
func (s *Shelf) Open() (*os.File, Info, bool) {
	if s.path == "" {
		return nil, Info{}, false
	}
	f, err := os.Open(s.path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Warn("the app could not be opened", "err", err)
		}
		return nil, Info{}, false
	}
	info, ok := s.about(f)
	if !ok {
		_ = f.Close() // only read
		return nil, Info{}, false
	}
	return f, info, true
}

// about reads an open file, or remembers what was read of it.
func (s *Shelf) about(f *os.File) (Info, bool) {
	st, err := f.Stat()
	if err != nil {
		s.log.Warn("the app could not be looked at", "err", err)
		return Info{}, false
	}
	now := stamp{st.Size(), st.ModTime()}
	s.mu.Lock()
	defer s.mu.Unlock()
	if now != s.read {
		// Also what is no app is remembered: a file that is half copied is read again when it
		// has grown, not at every question.
		s.info, err = read(f, st.Size())
		s.info.Modified = st.ModTime()
		s.read, s.good = now, err == nil
		if err != nil {
			s.log.Warn("the file of the app is not one that can be given", "file", FileName, "err", err)
		}
	}
	return s.info, s.good
}

// read takes the version out of an app and hashes it.
func read(f io.ReaderAt, size int64) (Info, error) {
	if size > mostBytes {
		return Info{}, fmt.Errorf("apk: %d bytes is too large for an app", size)
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return Info{}, fmt.Errorf("apk: not an app: %w", err)
	}
	m, err := z.Open("AndroidManifest.xml")
	if err != nil {
		return Info{}, fmt.Errorf("apk: no manifest: %w", err)
	}
	defer m.Close()
	body, err := io.ReadAll(io.LimitReader(m, mostManifest+1))
	if err != nil {
		return Info{}, fmt.Errorf("apk: manifest: %w", err)
	}
	if len(body) > mostManifest {
		return Info{}, errors.New("apk: the manifest is too large")
	}
	code, name, err := version(body)
	if err != nil {
		return Info{}, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, size)); err != nil {
		return Info{}, fmt.Errorf("apk: hashing: %w", err)
	}
	return Info{VersionCode: code, VersionName: name, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}
