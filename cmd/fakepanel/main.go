// Command fakepanel is a synthetic Xtream Codes provider with one connection:
// a messy invented catalog, a guide, generated live streams and film files, and
// controls under /_panel/ to make it misbehave. It is for developing, testing
// and demonstrating Tallylamp; never point it at an untrusted network.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/media"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/odd"
	"github.com/Exploitacious/tallylamp/cmd/fakepanel/panel"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "fakepanel:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("fakepanel", flag.ContinueOnError)
	var (
		cfg     panel.Config
		timing  panel.Timing
		listen  = fs.String("listen", "127.0.0.1:9900", "address to listen on (port 0 picks one)")
		scale   = fs.String("scale", "demo", "catalog size: demo, full or empty")
		awkward = fs.Bool("awkward", false, "lists and a guide with everything in them that no page expects: rows twice, names that are empty, endless or in any script, impossible times")
		house   = fs.String("house", "", "also stand between an app and the house at this address, and answer with words nobody knows, rows twice and impossible numbers")
		door    = fs.String("house-listen", "127.0.0.1:9902", "where -house listens")
		seed    = fs.Uint64("seed", 1, "catalog seed")
		anchor  = fs.String("anchor", "", "RFC 3339 time the event dates are relative to (default now)")
		prewarm = fs.Bool("prewarm", false, "make every film file in the background instead of on first play")
		makeAll = fs.Bool("make-media", false, "make every film file into the cache, then exit")
		verbose = fs.Bool("v", false, "log warnings and each generator failure")
	)
	fs.BoolVar(&cfg.Fast, "fast", false, "short delays and small files, for tests")
	fs.StringVar(&cfg.Dir, "cache", "", "cache directory for generated media and art (default: user cache)")
	fs.StringVar(&cfg.FFmpeg, "ffmpeg", "ffmpeg", "ffmpeg binary")
	fs.StringVar(&cfg.User, "user", "demo", "account under test")
	fs.StringVar(&cfg.Password, "pass", "demo", "its password")
	fs.StringVar(&cfg.OutsideUser, "outside-user", "tv", "a second app's account on the same line")
	fs.StringVar(&cfg.OutsidePass, "outside-pass", "tv", "its password")
	fs.StringVar(&cfg.AdminKey, "admin-key", "", "serve Dispatcharr-shaped admin endpoints with this API key")
	fs.BoolVar(&cfg.ShareLive, "share-live", false, "let two accounts share one live channel, as Dispatcharr does")
	fs.BoolVar(&cfg.LimitOutside, "limit-outside", false, "one stream for the outside account: what it opens ends what it had, as Dispatcharr's user limit does")
	fs.IntVar(&cfg.ExpiresIn, "expires", 0, "days until the subscription ends, as the account says it (default three months)")
	fs.IntVar(&cfg.Connections, "connections", 0, "connections the account says it allows (default 1); the line has one all the same")
	firstByte := fs.Duration("first-byte", 0, "live first-byte delay (default 2.3s, fast 50ms)")
	movieFirstByte := fs.Duration("movie-first-byte", 0, "film first-byte delay (default 700ms, fast 20ms)")
	burst := fs.Duration("burst", 0, "media sent at once when a live stream opens (default 15s, fast 6s)")
	fs.BoolVar(&cfg.Catalog.Late, "adult-groups", false, "list groups for adults too")
	movieRate := fs.Int64("movie-rate", -1, "film bytes per second, 0 unlimited (default 4 MB/s)")
	capRate := fs.Int64("cap", 0, "throughput cap for every stream in bytes per second")
	busyWait := fs.Duration("busy-wait", 0, "how long a request waits for the line before 503 (default 3s)")
	grace := fs.Duration("grace", 0, "overlap longer than this is a violation (default 500ms)")
	release := fs.Duration("release", -1, "how long a connection counts after its client hung up (default 1s, fast 0)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	timing = panel.Defaults()
	if cfg.Fast {
		timing = panel.FastTiming()
	}
	for _, o := range []struct {
		set, into *time.Duration
	}{
		{firstByte, &timing.FirstByte}, {movieFirstByte, &timing.MovieFirstByte}, {burst, &timing.Burst},
		{busyWait, &timing.BusyWait}, {grace, &timing.Grace},
	} {
		if *o.set > 0 {
			*o.into = *o.set
		}
	}
	if *movieRate >= 0 {
		timing.MovieRate = *movieRate
	}
	if *release >= 0 {
		timing.Release = *release
	}
	timing.Cap = *capRate
	cfg.Timing = timing

	cfg.Catalog.Scale, cfg.Catalog.Seed, cfg.Catalog.Awkward = catalog.Scale(*scale), *seed, *awkward
	if *anchor != "" {
		t, err := time.Parse(time.RFC3339, *anchor)
		if err != nil {
			return fmt.Errorf("-anchor: %w", err)
		}
		cfg.Catalog.Now = t
	}
	level := slog.LevelError
	if *verbose {
		level = slog.LevelInfo
	}
	cfg.Log = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *makeAll {
		return makeMedia(ctx, cfg)
	}
	p, err := panel.New(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	if *house != "" {
		if err := odd.Serve(ctx, *door, *house); err != nil {
			return err
		}
	}
	c := p.Catalog()
	// Test harnesses read this line for the address.
	fmt.Printf("fakepanel listening on http://%s\n", ln.Addr())
	fmt.Printf("%s catalog: %d live rows, %d films, %d shows. Account %s, state at /_panel/state\n",
		c.Scale, len(c.Channels), len(c.Movies), len(c.Series), cfg.User)

	if *prewarm {
		go func() {
			if err := makeMedia(ctx, cfg); err != nil && ctx.Err() == nil {
				cfg.Log.Error("prewarm", "err", err)
			}
		}()
	}
	srv := &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// Streams end with the server: their contexts descend from this one.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return srv.Close()
	}
	return nil
}

// makeMedia generates every film file, a few at a time.
func makeMedia(ctx context.Context, cfg panel.Config) error {
	dir := cfg.Dir
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return fmt.Errorf("find a cache directory: %w", err)
		}
		dir = filepath.Join(base, "tallylamp", "fakepanel")
	}
	gen, err := media.New(cfg.FFmpeg, dir, cfg.Fast)
	if err != nil {
		return err
	}
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		errs  []error
		slots = make(chan struct{}, max(runtime.NumCPU()/8, 1))
	)
	for _, r := range media.Reels(cfg.Fast) {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if _, err := gen.Path(ctx, r); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errors.Join(append(errs, ctx.Err())...)
}
