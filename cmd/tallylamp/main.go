// Command tallylamp is the server.
//
//	tallylamp [flags]              serve
//	tallylamp [flags] export       write what people saved to standard output
//	tallylamp [flags] import FILE  replace it from an export
//	tallylamp [flags] password     read a new household password from standard input
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/Exploitacious/tallylamp/internal/app"
	"github.com/Exploitacious/tallylamp/internal/auth"
	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/recognize"
	"github.com/Exploitacious/tallylamp/internal/store"
	"github.com/Exploitacious/tallylamp/web"
)

var version = "dev" // set with -ldflags "-X main.version=..."

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "tallylamp:", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) (err error) {
	cfg, rest, err := config.Load(args, os.Getenv, stderr)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("Can't create %s: %w", cfg.DataDir, err)
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "tallylamp.db"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()

	switch {
	case len(rest) == 0:
	case rest[0] == "export" && len(rest) == 1:
		return st.Export(ctx, stdout)
	case rest[0] == "import" && len(rest) == 2:
		f, err := os.Open(rest[1])
		if err != nil {
			return err
		}
		defer f.Close()
		return st.Import(ctx, f)
	case rest[0] == "password" && len(rest) == 1:
		if cfg.Password != "" {
			return errors.New("The household password is set in TALLYLAMP_PASSWORD, which applies at every start. Change it there and restart Tallylamp.")
		}
		return setPassword(ctx, st, os.Stdin, stderr)
	case rest[0] == "password":
		return errors.New("The new password is read from standard input, not from the command line, where others could see it.")
	default:
		return fmt.Errorf("Unknown command %q. Run without one to serve, or use export, import FILE or password.", rest[0])
	}

	au := auth.New(st, auth.Options{HouseNets: cfg.HouseNets, TrustedProxies: cfg.TrustedProxies})
	au.UnknownProxy(func(addr netip.Addr) {
		log.Warn("requests come through a proxy that is not in TALLYLAMP_TRUSTED_PROXIES, so everybody has the same address: "+
			"one mistyped password slows down the whole house, and nobody is seen to be away. Add it", "proxy", addr)
	})
	if err := fromOutside(ctx, au, st, cfg, log, stderr); err != nil {
		return err
	}
	srv, err := app.New(ctx, app.Config{
		Store: st, Auth: au, Log: log, DataDir: cfg.DataDir, MediaDir: cfg.MediaDir, AppDir: cfg.AppDir, Web: web.Dist(), BasePath: cfg.BasePath,
		PublicURL: cfg.PublicURL, Hosts: cfg.Hosts, Version: version, Demo: cfg.Demo, GPU: cfg.GPU, Engine: cfg.Engine, Provider: cfg.Provider,
		PasswordSet: cfg.Password != "", Services: cfg.Services, Lengths: cfg.Lengths, StillAfter: cfg.TestStillAfter,
		Ear: recognize.Tools{Hear: cfg.Ear.Hear, Model: cfg.Ear.Model, Tesseract: cfg.Ear.Tesseract},
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, srv.Close()) }()

	// No write or read deadline for the whole exchange: event streams and video
	// are long. Handlers set their own.
	hs := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug), // names peers' addresses
	}
	// The saved catalog is open, so the first answer needs nothing that starts below.
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(ln) }()
	log.Info("Tallylamp is listening", "address", ln.Addr().String(), "path", cfg.BasePath, "version", version)
	ran := make(chan struct{})
	go func() { srv.Run(ctx); close(ran) }()

	select {
	case err = <-failed:
	case <-ctx.Done():
		log.Info("stopping")
	}
	// First the provider's connection and everybody's place, then the screens.
	cancel()
	<-ran
	quit, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	if stop := hs.Shutdown(quit); stop != nil {
		return errors.Join(err, hs.Close()) // a screen that would not let go
	}
	return err
}

// fromOutside sets the house up from the environment, or prints the token the setup screen
// asks for. In a house that is set up it applies what the environment says about it: that wins
// at every start (what it says about the engine is internal/app's).
func fromOutside(ctx context.Context, au *auth.Service, st *store.Store, cfg config.Config, log *slog.Logger, stderr io.Writer) error {
	done, err := au.SetUp(ctx)
	if err != nil {
		return err
	}
	if done {
		return applied(ctx, au, st, cfg, log)
	}
	can, err := cfg.CanSetUp()
	if err != nil {
		return err
	}
	if can {
		name := cmp.Or(cfg.Profile, "Home")
		if _, err := au.Setup(ctx, cfg.Password, name, store.Source(cfg.Engine)); err != nil {
			return fmt.Errorf("unattended setup: %w", err)
		}
		log.Info("set up from the environment")
		return nil
	}
	// Printed, not logged: it is a secret, shown once per start.
	_, err = fmt.Fprintf(stderr, "\n  Tallylamp isn't set up yet. Open it in a browser and enter this setup token:\n\n      %s\n\n", au.NewSetupToken())
	return err
}

// applied is the password, and a word about what cannot be applied any more.
func applied(ctx context.Context, au *auth.Service, st *store.Store, cfg config.Config, log *slog.Logger) error {
	if cfg.Password != "" {
		changed, err := au.UsePassword(ctx, cfg.Password)
		if err != nil {
			return fmt.Errorf("TALLYLAMP_PASSWORD: %w", err)
		}
		if changed {
			log.Info("the household password is now the one in TALLYLAMP_PASSWORD")
		}
	}
	if cfg.Profile == "" {
		return nil
	}
	people, err := st.Profiles(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(people, func(p store.Profile) bool { return p.Name == cfg.Profile }) {
		log.Warn("TALLYLAMP_PROFILE is not used: it names the first person when a house is set up, and this one is. Names are changed in Settings, under People")
	}
	return nil
}
