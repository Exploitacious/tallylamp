package panel

import (
	"context"
	"errors"
	"testing"
	"time"
)

const (
	testGrace = 40 * time.Millisecond
	testWait  = 150 * time.Millisecond
)

func conn(account, source string) *Conn {
	return &Conn{ID: account + "/" + source, Kind: KindLive, Account: account, Source: source}
}

func open(t *testing.T, l *line, c *Conn, share bool) error {
	t.Helper()
	return l.open(context.Background(), c, testGrace, testWait, share)
}

// The counters are what every other test in the repo trusts for T1.
func TestLineCounts(t *testing.T) {
	t.Run("a second request from the account under test is a violation", func(t *testing.T) {
		l := newLine(1, "demo")
		if err := open(t, l, conn("demo", "live:1"), false); err != nil {
			t.Fatal(err)
		}
		if err := open(t, l, conn("demo", "live:2"), false); !errors.Is(err, errBusy) {
			t.Fatalf("second open: %v, want busy", err)
		}
		if got := l.count; got.Violations != 1 || got.Overlaps != 1 || got.Refusals != 1 || got.Opens != 1 {
			t.Fatalf("counters %+v", got)
		}
	})

	t.Run("a close inside the grace period is a handover", func(t *testing.T) {
		l := newLine(1, "demo")
		first := conn("demo", "live:1")
		if err := open(t, l, first, false); err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(testGrace/4, func() { l.close(first) })
		if err := open(t, l, conn("demo", "live:2"), false); err != nil {
			t.Fatal(err)
		}
		if got := l.count; got.Violations != 0 || got.Overlaps != 1 || got.Refusals != 0 {
			t.Fatalf("counters %+v", got)
		}
	})

	t.Run("an overlap that outlasts the grace is a violation even if it then succeeds", func(t *testing.T) {
		l := newLine(1, "demo")
		first := conn("demo", "live:1")
		if err := open(t, l, first, false); err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(testGrace*2, func() { l.close(first) })
		if err := open(t, l, conn("demo", "live:2"), false); err != nil {
			t.Fatal(err)
		}
		if l.count.Violations != 1 {
			t.Fatalf("counters %+v", l.count)
		}
	})

	t.Run("an outside app's line is a refusal, not a violation", func(t *testing.T) {
		l := newLine(1, "demo")
		if err := l.hold(conn("tv", "live:1"), false, false); err != nil {
			t.Fatal(err)
		}
		if err := open(t, l, conn("demo", "live:2"), false); !errors.Is(err, errBusy) {
			t.Fatal(err)
		}
		if got := l.count; got.Violations != 0 || got.Overlaps != 0 || got.Refusals != 1 {
			t.Fatalf("counters %+v", got)
		}
	})

	// Dispatcharr learns that a client is gone when it next writes to it.
	t.Run("a client that has hung up is in the way, and overlaps with nobody", func(t *testing.T) {
		l := newLine(1, "demo")
		first := conn("demo", "movie:1")
		first.Kind = KindMovie
		if err := open(t, l, first, false); err != nil {
			t.Fatal(err)
		}
		l.hungUp(first)
		began := time.Now()
		film := conn("demo", "movie:2")
		film.Kind = KindMovie
		if err := open(t, l, film, false); !errors.Is(err, errBusy) || time.Since(began) >= testGrace {
			t.Fatalf("a film: %v after %v, want busy at once", err, time.Since(began))
		}
		time.AfterFunc(testWait/2, func() { l.close(first) })
		if err := open(t, l, conn("demo", "live:2"), false); err != nil {
			t.Fatalf("a channel waits for it: %v", err)
		}
		if got := l.count; got.Violations != 0 || got.Overlaps != 0 || got.Refusals != 1 {
			t.Fatalf("counters %+v", got)
		}
	})

	// docs/LINE.md rule 4: open our request first, then stop theirs.
	t.Run("a waiting request gets the line when the outside app is stopped", func(t *testing.T) {
		l := newLine(1, "demo")
		if err := l.hold(conn("tv", "live:1"), false, false); err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(testGrace, func() { l.cut(func(c *Conn) bool { return c.External }, errCut) })
		if err := open(t, l, conn("demo", "live:2"), false); err != nil {
			t.Fatal(err)
		}
		if len(l.active) != 1 || l.active[0].Account != "demo" || l.count.Violations != 0 {
			t.Fatalf("active %d, counters %+v", len(l.active), l.count)
		}
	})

	t.Run("sharing covers the same channel of another account only", func(t *testing.T) {
		l := newLine(1, "demo")
		if err := l.hold(conn("tv", "live:1"), true, false); err != nil {
			t.Fatal(err)
		}
		mine := conn("demo", "live:1")
		if err := open(t, l, mine, true); err != nil || !mine.Shared {
			t.Fatalf("join: %v shared=%v", err, mine.Shared)
		}
		again := conn("demo", "live:1")
		again.ID = "again"
		if err := open(t, l, again, true); !errors.Is(err, errBusy) {
			t.Fatalf("our own second reader of a shared channel: %v", err)
		}
		if l.count.Violations != 1 {
			t.Fatalf("counters %+v", l.count)
		}
		if err := open(t, l, conn("demo", "live:2"), true); !errors.Is(err, errBusy) {
			t.Fatalf("another channel: %v", err)
		}
	})

	t.Run("a queued outside app takes the line between a release and our next open", func(t *testing.T) {
		l := newLine(1, "demo")
		first := conn("demo", "live:1")
		if err := open(t, l, first, false); err != nil {
			t.Fatal(err)
		}
		if err := l.hold(conn("tv", "live:3"), false, true); err != nil {
			t.Fatal(err)
		}
		l.close(first)
		if err := open(t, l, conn("demo", "live:2"), false); !errors.Is(err, errBusy) {
			t.Fatalf("open after release: %v, want busy", err)
		}
		if len(l.active) != 1 || l.active[0].Account != "tv" {
			t.Fatalf("holder %+v", l.active)
		}
	})

	t.Run("a cancelled request does not take the line later", func(t *testing.T) {
		l := newLine(1, "demo")
		first := conn("demo", "live:1")
		if err := open(t, l, first, false); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), testGrace/4)
		defer cancel()
		if err := l.open(ctx, conn("demo", "live:2"), testGrace, testWait, false); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		l.close(first)
		if len(l.active) != 0 {
			t.Fatalf("active %+v", l.active)
		}
	})
}

func TestFaultTimes(t *testing.T) {
	p := &Panel{faults: map[string]*Fault{}}
	if err := p.SetFault("*", Fault{Mode: "refuse", Times: 1}); err != nil {
		t.Fatal(err)
	}
	if p.fault("api") != nil {
		t.Error("a media fault must not reach the lists")
	}
	if p.fault("live:1").mode() != "refuse" || p.fault("live:1") != nil {
		t.Error("a fault with times=1 applies once")
	}
	if err := p.SetFault("live:1", Fault{Mode: "explode"}); err == nil {
		t.Error("an unknown mode must be refused")
	}
}
