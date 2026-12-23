package img

import (
	"cmp"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// The disk cache: Dir/ab/abcd....<ext>. A source is stored as "<id>.<kind>",
// a width of it as "<id>-240.jpg". Every write is a rename into place, and the
// least recently used files go when the budget is passed.
type cache struct {
	dir    string
	budget int64
	log    *slog.Logger

	mu    sync.Mutex
	files map[string]*file // by name without extension
	total int64
}

type file struct {
	ext  string
	size int64
	used time.Time
}

// stale is how old a file's time on disk may get before a use refreshes it, so
// that recency survives a restart without a write on every hit.
const stale = time.Hour

const tempPrefix = ".tmp-"

func openCache(dir string, budget int64, log *slog.Logger) (*cache, error) {
	c := &cache{dir: dir, budget: budget, log: log, files: map[string]*file{}}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasPrefix(d.Name(), tempPrefix) {
			return os.Remove(path) // a write that never finished
		}
		base, ext, ok := strings.Cut(d.Name(), ".")
		// meta.log and anything else that is not where we put things is left be.
		if !ok || len(base) < 24 || !validID(base[:24]) || filepath.Clean(path) != filepath.Clean(c.path(base, ext)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		c.files[base] = &file{ext: ext, size: info.Size(), used: info.ModTime()}
		c.total += info.Size()
		return nil
	})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evict()
	return c, nil
}

// path is only ever given names built from a checked id.
func (c *cache) path(base, ext string) string {
	return filepath.Join(c.dir, base[:2], base+"."+ext)
}

func (c *cache) has(base string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files[base] != nil
}

// read returns a cached file and its extension.
func (c *cache) read(base string) (data []byte, ext string, ok bool) {
	c.mu.Lock()
	f := c.files[base]
	if f == nil {
		c.mu.Unlock()
		return nil, "", false
	}
	ext = f.ext
	now := time.Now()
	touch := now.Sub(f.used) > stale
	if touch {
		f.used = now
	}
	c.mu.Unlock()

	path := c.path(base, ext)
	data, err := os.ReadFile(path)
	if err != nil {
		c.log.Warn("img: a cached file could not be read", "error", err)
		c.drop(base)
		return nil, "", false
	}
	if touch {
		if err := os.Chtimes(path, now, now); err != nil {
			c.log.Debug("img: a cached file kept its old time", "error", err)
		}
	}
	return data, ext, true
}

func (c *cache) write(base, ext string, data []byte) error {
	if err := writeAtomic(c.path(base, ext), data); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.files[base]; old != nil {
		c.total -= old.size
		if old.ext != ext {
			c.remove(base, old.ext)
		}
	}
	c.files[base] = &file{ext: ext, size: int64(len(data)), used: time.Now()}
	c.total += int64(len(data))
	c.evict()
	return nil
}

func (c *cache) drop(base string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.files[base]; f != nil {
		c.total -= f.size
		delete(c.files, base)
		c.remove(base, f.ext)
	}
}

func (c *cache) remove(base, ext string) {
	if err := os.Remove(c.path(base, ext)); err != nil && !os.IsNotExist(err) {
		c.log.Warn("img: a cached file could not be removed", "error", err)
	}
}

// evict frees down to nine tenths of the budget. The caller holds mu.
func (c *cache) evict() {
	if c.total <= c.budget {
		return
	}
	names := make([]string, 0, len(c.files))
	for name := range c.files {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(c.files[a].used.Compare(c.files[b].used), cmp.Compare(a, b))
	})
	for _, name := range names {
		if c.total <= c.budget/10*9 {
			return
		}
		f := c.files[name]
		c.total -= f.size
		delete(c.files, name)
		c.remove(name, f.ext)
	}
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		if rerr := os.Remove(tmp.Name()); rerr != nil && !os.IsNotExist(rerr) {
			return rerr
		}
		return err
	}
	return nil
}
