// Package recognize runs the two programs that listen and look: hear (hear/, on whisper.cpp) names
// the language of a stretch of sound, and tesseract reads the words in a picture. Both get their
// input on stdin, run at the lowest priority with little room and little time, and nothing they do
// touches the disk. What they find means something only to internal/ear.
package recognize

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/child"
	"github.com/Exploitacious/tallylamp/internal/ear"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// Tools are the programs, by their paths. With one of them empty there is no listening.
type Tools struct {
	Hear      string // the recognizer of hear/
	Model     string // its model, ggml-base-q5_1.bin
	Tesseract string

	Limit time.Duration // for one run of hear; 0: two minutes
}

var (
	ErrMissing = errors.New("recognize: the programs are not installed")
	ErrCannot  = errors.New("recognize: this processor cannot run the recognizer")
	ErrFailed  = errors.New("recognize: the recognizer failed")
)

const (
	threads   = 2                // for hear, and tesseracts at once
	soundMost = 16000 * 2 * 30   // bytes: what the model takes
	heardMost = 64 << 10         // of what hear writes
	readMost  = 512 << 10        // of what tesseract writes about one picture
	readLimit = 30 * time.Second // for one picture
	border    = 20               // white around a picture, or letters at its edge are not read
	specks    = 200              // bright points below which there is nothing to read
)

// Check says whether listening can be done here: ErrMissing, ErrCannot or nil.
func (t Tools) Check(ctx context.Context) error {
	if t.Hear == "" || t.Model == "" || t.Tesseract == "" {
		return ErrMissing
	}
	for _, p := range []string{t.Hear, t.Tesseract} {
		if _, err := exec.LookPath(p); err != nil {
			return errors.Join(ErrMissing, err)
		}
	}
	if _, err := os.Stat(t.Model); err != nil {
		return errors.Join(ErrMissing, err)
	}
	_, err := t.hear(ctx, nil, "-check", t.Model)
	return err
}

// Language says how likely each language is for up to 30 s of 16 kHz mono signed 16-bit sound.
// Sound with nothing in it, and less than a few seconds, give no language and no error.
func (t Tools) Language(ctx context.Context, sound []byte) (map[string]float64, error) {
	if len(sound) < 16000*2*5 {
		return nil, nil
	}
	out, err := t.hear(ctx, sound[:min(len(sound), soundMost)], t.Model, strconv.Itoa(threads))
	if err != nil {
		return nil, err
	}
	return languages(out)
}

func (t Tools) hear(ctx context.Context, in []byte, args ...string) ([]byte, error) {
	limit := t.Limit
	if limit <= 0 {
		limit = 2 * time.Minute
	}
	return run(ctx, limit, heardMost, in, nil, t.Hear, args...)
}

var line = regexp.MustCompile(`^([a-z]{2,3}) ([01]\.[0-9]{1,6})$`)

func languages(out []byte) (map[string]float64, error) {
	got := map[string]float64{}
	for l := range strings.Lines(string(out)) {
		m := line.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			return nil, fmt.Errorf("%w: it did not write a language", ErrFailed)
		}
		p, err := strconv.ParseFloat(m[2], 64)
		if err != nil || p > 1 {
			return nil, fmt.Errorf("%w: it did not write how likely", ErrFailed)
		}
		got[m[1]] = p
	}
	return got, nil
}

// Read returns the words in each picture. A picture is cut down to what is bright, black on white:
// subtitles are, and of the rest of a picture hardly anything is, so little is read that is not
// writing.
func (t Tools) Read(ctx context.Context, pictures []model.Picture) ([][]ear.Word, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := make([][]ear.Word, len(pictures))
	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
	)
	at := make(chan int)
	for range threads {
		wg.Go(func() {
			for i := range at {
				words, err := t.read(ctx, pictures[i])
				if err != nil {
					once.Do(func() { first = err; cancel() })
					continue
				}
				out[i] = words
			}
		})
	}
	for i := range pictures {
		at <- i
	}
	close(at)
	wg.Wait()
	if first != nil {
		return nil, first
	}
	return out, nil
}

func (t Tools) read(ctx context.Context, p model.Picture) ([]ear.Word, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	pgm, bright, err := prepare(p)
	if err != nil || bright < specks {
		return nil, err
	}
	out, err := run(ctx, readLimit, readMost, pgm, []string{"OMP_THREAD_LIMIT=1"}, t.Tesseract, "stdin", "stdout", "-l", "eng", "--psm", "6", "tsv")
	if err != nil {
		return nil, err
	}
	return words(out)
}

// prepare makes the picture tesseract reads: what is brighter than ear.Bright black, everything
// else white, and a white border around it. It says how many points are bright.
func prepare(p model.Picture) (pgm []byte, bright int, err error) {
	if p.W <= 0 || p.H <= 0 || p.W > 4096 || p.H > 4096 || len(p.Pix) != p.W*p.H {
		return nil, 0, fmt.Errorf("%w: a picture of %d by %d with %d points", ErrFailed, p.W, p.H, len(p.Pix))
	}
	w, h := p.W+2*border, p.H+2*border
	head := fmt.Sprintf("P5\n%d %d\n255\n", w, h)
	pgm = make([]byte, len(head)+w*h)
	copy(pgm, head)
	body := pgm[len(head):]
	for i := range body {
		body[i] = 255
	}
	for y := range p.H {
		row := body[(y+border)*w+border:][:p.W]
		for x, v := range p.Pix[y*p.W:][:p.W] {
			if v > ear.Bright {
				row[x] = 0
				bright++
			}
		}
	}
	return pgm, bright, nil
}

// words takes the words out of what tesseract writes: a table with a line for every page, block,
// paragraph, line and word, of which the words have level 5.
func words(tsv []byte) ([]ear.Word, error) {
	var out []ear.Word
	header := false
	for l := range strings.Lines(string(tsv)) {
		f := strings.Split(strings.TrimRight(l, "\r\n"), "\t")
		if !header {
			if len(f) < 12 || f[0] != "level" || f[10] != "conf" || f[11] != "text" {
				return nil, fmt.Errorf("%w: tesseract did not write a table", ErrFailed)
			}
			header = true
			continue
		}
		if len(f) < 12 || f[0] != "5" || strings.TrimSpace(f[11]) == "" {
			continue
		}
		sure, err := strconv.ParseFloat(f[10], 64)
		if err != nil {
			return nil, fmt.Errorf("%w: tesseract wrote no number where it is sure", ErrFailed)
		}
		out = append(out, ear.Word{Text: strings.TrimSpace(f[11]), Sure: sure})
	}
	if !header {
		return nil, fmt.Errorf("%w: tesseract wrote nothing", ErrFailed)
	}
	return out, nil
}

// cannot is the exit code by which hear says that the processor lacks what it was built for.
const cannot = 6

// capped keeps what a program writes up to a limit, and ends the program that writes more.
type capped struct {
	b    bytes.Buffer
	most int
	over bool
	stop context.CancelFunc
}

func (c *capped) Write(p []byte) (int, error) {
	if c.over || c.b.Len()+len(p) > c.most {
		c.over = true
		c.stop()
		return len(p), nil
	}
	return c.b.Write(p)
}

// run runs one program over in and returns what it writes.
func run(ctx context.Context, limit time.Duration, most int, in []byte, env []string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "HOME=/nonexistent", "TMPDIR=/tmp"}, env...)
	cmd.Stdin = bytes.NewReader(in)
	out := &capped{most: most, stop: cancel}
	cmd.Stdout = out
	said := &capped{most: 4 << 10, stop: func() {}}
	cmd.Stderr = said
	cmd.WaitDelay = 2 * time.Second
	child.Leash(cmd)
	runtime.LockOSThread() // the leash holds for as long as the thread that started it lives
	defer runtime.UnlockOSThread()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMissing, err)
	}
	child.Lower(cmd)
	err := cmd.Wait()
	switch {
	case out.over:
		return nil, fmt.Errorf("%w: it wrote too much", ErrFailed)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, fmt.Errorf("%w: it took too long: %w", ErrFailed, ctx.Err())
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err == nil:
		return out.b.Bytes(), nil
	}
	note := strings.TrimSpace(said.b.String())
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		status, _ := exit.Sys().(syscall.WaitStatus)
		if exit.ExitCode() == cannot || status.Signaled() && status.Signal() == syscall.SIGILL {
			return nil, ErrCannot
		}
	}
	return nil, fmt.Errorf("%w: %w: %s", ErrFailed, err, note)
}
