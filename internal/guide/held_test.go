package guide

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// endless is a guide that says the next thing for as long as it is asked. It looks at how
// much memory is held on the way, garbage aside.
type endless struct {
	say  func(b []byte, i int) []byte
	i    int
	rest []byte
	read int64
	next int64 // when to look again
	peak uint64
}

func (e *endless) Read(p []byte) (int, error) {
	if e.read >= e.next {
		e.next += 8 << 20
		e.peak = max(e.peak, inUse())
	}
	if len(e.rest) == 0 {
		for e.rest = e.rest[:0]; len(e.rest) < 1<<16; e.i++ {
			e.rest = e.say(e.rest, e.i)
		}
	}
	n := copy(p, e.rest)
	e.rest = e.rest[n:]
	e.read += int64(n)
	return n, nil
}

func inUse() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// A guide without end is an error long before it is a problem for a small server, whatever
// it is made of.
func TestAGuideHasAnEnd(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	long := strings.Repeat("A", 280)
	entry := func(more func(b []byte, i int) []byte) func(b []byte, i int) []byte { // one a minute
		return func(b []byte, i int) []byte {
			at := day.Add(time.Duration(i) * time.Minute)
			b = at.AppendFormat(append(b, `<programme channel="c" start="`...), "20060102150405")
			b = at.Add(time.Minute).AppendFormat(append(b, `" stop="`...), "20060102150405")
			return append(more(append(b, `">`...), i), "</programme>"...)
		}
	}
	for name, say := range map[string]func(b []byte, i int) []byte{
		"every word another": entry(func(b []byte, i int) []byte {
			return fmt.Appendf(b, `<title>%s%09d</title><sub-title>%[1]s-%09[2]d</sub-title><icon src="http://a.example/%[1]s%09[2]d"/><credits><actor>%[1]s%[2]d</actor><actor>B%[1]s%[2]d</actor></credits>`, long, i)
		}),
		"short words":        entry(func(b []byte, i int) []byte { return fmt.Appendf(b, `<title>%d</title>`, i) }),
		"programs all alike": entry(func(b []byte, _ int) []byte { return append(b, `<title>News</title>`...) }),
		"one channel again":  func(b []byte, _ int) []byte { return append(b, `<channel id="c"/>`...) },
		"channels, long names": func(b []byte, i int) []byte {
			return fmt.Appendf(b, `<channel id="%d"><display-name>%s%[1]d</display-name></channel>`, i, long)
		},
	} {
		t.Run(name, func(t *testing.T) {
			doc := &endless{say: say, rest: []byte("<tv>")}
			before := inUse()
			const most = 32 << 20
			_, _, err := Read(context.Background(), doc, Options{most: most})
			held := int64(doc.peak - min(before, doc.peak))
			t.Logf("%d MB held at most, %d MB read: %v", held>>20, doc.read>>20, err)
			if !errors.Is(err, model.ErrTooLarge) || held > most*3/2 {
				t.Errorf("%d MB held: %v", held>>20, err)
			}
		})
	}
}

// What has passed stays for a week, and not all that it was once read with: a guide is read
// every few hours, each time with everything that is to come.
func TestWhatPassedDoesNotPileUp(t *testing.T) {
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	const times, listed, passes = 30, 2000, 50
	long := strings.Repeat("x", 3000)
	var kept *Guide
	before := inUse()
	for n := range times {
		now := day.Add(time.Duration(n*passes) * time.Minute)
		b := []byte("<tv>")
		for i := range listed {
			at := now.Add(time.Duration(i) * time.Minute)
			b = fmt.Appendf(b, `<programme start="%s" stop="%s" channel="c"><title>News</title><desc>%d %s</desc></programme>`,
				at.Format("20060102150405"), at.Add(time.Minute).Format("20060102150405"), n*passes+i, long)
		}
		kept = Carry(kept, parse(t, string(append(b, "</tv>"...))), now, func(string) time.Time { return day })
	}
	held := (inUse() - before) >> 20
	t.Logf("%d MB held after %d readings of %d MB", held, times, listed*len(long)>>20)
	if n := kept.Stats().Kept; n != (times-1)*passes || held > 20 { // 1,450 that have passed and 2,000 to come, of 3 KB
		t.Errorf("%d kept, %d MB held", n, held)
	}
	runtime.KeepAlive(kept)
}
