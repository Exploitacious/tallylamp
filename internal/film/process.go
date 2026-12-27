package film

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/child"
)

// process is one ffmpeg or ffprobe under supervision: its own process group,
// killed whole; a bounded tail of what it complained about; no inherited
// environment; and it dies with us.
type process struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	tail   *tail
	secret string // the loopback address, taken out of messages
	once   sync.Once
	err    error
}

// spawn starts a program with fixed arguments. stdin may be nil.
func spawn(ctx context.Context, stdin io.Reader, secret, name string, args ...string) (*process, error) {
	p := &process{cmd: exec.CommandContext(ctx, name, args...), tail: &tail{}, secret: secret}
	p.cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "HOME=/nonexistent"}
	p.cmd.Stdin = stdin
	p.cmd.Stderr = p.tail
	p.cmd.WaitDelay = 2 * time.Second // for pipes held open by something it started
	child.Leash(p.cmd)
	var err error
	if p.stdout, err = p.cmd.StdoutPipe(); err != nil {
		return nil, fmt.Errorf("film: starting a conversion: %w", err)
	}
	if err := p.cmd.Start(); err != nil {
		return nil, fmt.Errorf("film: starting a conversion: %w", err)
	}
	return p, nil
}

// wait waits for the program to end. Read stdout to its end first.
func (p *process) wait() error {
	p.once.Do(func() {
		if err := p.cmd.Wait(); err != nil {
			p.err = fmt.Errorf("film: the converter failed: %w%s", err, p.said())
		}
	})
	return p.err
}

// kill ends the whole group and collects it.
func (p *process) kill() {
	if p.cmd.Cancel != nil {
		// An error means it is gone already.
		_ = p.cmd.Cancel()
	}
	// The exit status of something we killed says nothing.
	_ = p.wait()
}

func (p *process) said() string {
	s := strings.TrimSpace(p.tail.String())
	if s == "" {
		return ""
	}
	if p.secret != "" {
		s = strings.ReplaceAll(s, p.secret, "the server's file")
	}
	return ": " + s
}

// tail keeps the last few lines written to it.
type tail struct {
	mu sync.Mutex
	b  []byte
}

const tailSize = 4 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if n := len(t.b) - tailSize; n > 0 {
		t.b = append(t.b[:0], t.b[n:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

// pipe runs a filter to the end: in to its input, its output back.
func pipe(ctx context.Context, limit time.Duration, in []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	p, err := spawn(ctx, bytes.NewReader(in), "", name, args...)
	if err != nil {
		return nil, err
	}
	out, rerr := io.ReadAll(io.LimitReader(p.stdout, 64<<20))
	if err := p.wait(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("film: the converter took too long%s", p.said())
		}
		return nil, err
	}
	return out, rerr
}
