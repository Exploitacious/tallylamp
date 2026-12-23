package media

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/art"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
)

// Generator runs ffmpeg and keeps what it made in a cache directory.
type Generator struct {
	FFmpeg string // path or name; "ffmpeg" by default
	Dir    string // cache directory
	Fast   bool   // shorter and smaller film files
}

var (
	locks    sync.Map                                     // a mutex for each cached file: panels in one process share them
	encoders = make(chan struct{}, runtime.GOMAXPROCS(0)) // most of what makes a film runs on one core
)

// New prepares a generator. It fails when ffmpeg cannot run or the cache
// cannot be written.
func New(ffmpeg, dir string, fast bool) (*Generator, error) {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	path, err := exec.LookPath(ffmpeg)
	if err != nil {
		return nil, fmt.Errorf("find ffmpeg: %w", err)
	}
	g := &Generator{FFmpeg: path, Dir: dir, Fast: fast}
	for _, sub := range []string{"bg", "film", "font"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create media cache: %w", err)
		}
	}
	for name, data := range map[string][]byte{"bold.ttf": gobold.TTF, "mono.ttf": gomono.TTF} {
		if err := writeFile(g.font(name), data); err != nil {
			return nil, fmt.Errorf("write font: %w", err)
		}
	}
	return g, nil
}

func (g *Generator) font(name string) string { return filepath.Join(g.Dir, "font", name) }

func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// once serializes the making of one cached file.
func (g *Generator) once(key string) func() {
	l, _ := locks.LoadOrStore(key, &sync.Mutex{})
	mu := l.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// still caches a picture as PNG and returns its path.
func (g *Generator) still(key string, draw func() image.Image) (string, error) {
	sum := sha1.Sum([]byte(key))
	path := filepath.Join(g.Dir, "bg", hex.EncodeToString(sum[:8])+".png")
	defer g.once(path)()
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	data, err := art.PNG(draw())
	if err != nil {
		return "", fmt.Errorf("encode background: %w", err)
	}
	if err := writeFile(path, data); err != nil {
		return "", fmt.Errorf("cache background: %w", err)
	}
	return path, nil
}

func (g *Generator) sprite(size int) (string, error) {
	return g.still(fmt.Sprintf("sprite2/%d", size), func() image.Image { return art.Sprite(size) })
}

// stderrTail keeps the end of ffmpeg's messages for an error.
type stderrTail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *stderrTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

func (t *stderrTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// process is a running ffmpeg whose output is read from stdout.
type process struct {
	cmd    *exec.Cmd
	out    io.ReadCloser
	cancel context.CancelFunc
	errs   *stderrTail
	done   sync.Once
	err    error
}

func (p *process) Read(b []byte) (int, error) {
	n, err := p.out.Read(b)
	if errors.Is(err, io.EOF) {
		// A generator that died is not a stream that ended.
		if werr := p.wait(); werr != nil {
			return n, fmt.Errorf("ffmpeg: %w: %s", werr, p.errs)
		}
	}
	return n, err
}

func (p *process) wait() error {
	p.done.Do(func() { p.err = p.cmd.Wait() })
	return p.err
}

// Close stops the process and waits for it.
func (p *process) Close() error {
	p.cancel()
	_ = p.wait() // the kill is our own; its exit status says nothing
	return nil
}

func (g *Generator) start(ctx context.Context, args []string, stdin io.Reader) (*process, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, g.FFmpeg, args...)
	leash(cmd)
	cmd.Stdin = stdin
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	errs := &stderrTail{}
	cmd.Stderr = errs
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	return &process{cmd: cmd, out: out, cancel: cancel, errs: errs}, nil
}
