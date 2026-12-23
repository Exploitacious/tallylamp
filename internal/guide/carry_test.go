package guide

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// A provider lists programs from the moment it is asked. What has passed since the last time
// stays for as long as it is worth something, with its description; what the new guide says
// about a time counts.
func TestCarry(t *testing.T) {
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	at := func(h float64) int64 { return day.Add(time.Duration(h * float64(time.Hour))).Unix() }
	read := func(channel string, from int, titles ...string) string { // one program an hour
		var b strings.Builder
		for i, title := range titles {
			if title != "" {
				b.WriteString(pg(channel, stamp(fmt.Sprintf("%02d00", from+i)), stamp(fmt.Sprintf("%02d00", from+i+1)), title, "<desc>About "+title+"</desc>"))
			}
		}
		return b.String()
	}
	doc := func(parts ...string) *Guide { return parse(t, "<tv>"+strings.Join(parts, "")+"</tv>") }
	since := func(id string) time.Time {
		if id == "short" {
			return time.Unix(at(3), 0)
		}
		return day
	}
	old := doc(read("long", 1, "One", "Two", "Three", "Four", "Five"), read("short", 1, "One", "Two", "Three", "Four", "Five"), read("gone", 2, "Left", "Right", "Later"))
	// Asked again at half past three. The one that is on is listed from its beginning on one
	// channel, and not at all on the other; the last hour has been replaced.
	g := Carry(old, doc(read("long", 3, "Three", "Four", "Special"), read("short", 4, "Four", "Five"), read("new", 4, "Fresh")), time.Unix(at(3.5), 0), since)

	for id, want := range map[string][]string{
		"long": {"One", "Two", "Three", "Four", "Special"}, "short": {"Three", "Four", "Five"}, "gone": {"Left", "Right"}, "new": {"Fresh"},
	} {
		if got := titles(g.Schedule(id, at(0), at(24))); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	if p, ok := g.Program("long", at(1)); !ok || p.Desc != "About One" {
		t.Errorf("the description of what has passed: %+v", p)
	}
	if p, ok := g.Program("long", at(5)); !ok || p.Desc != "About Special" {
		t.Errorf("and of what is new: %+v", p)
	}
	if s := g.Stats(); s.Programs != 6 || s.Kept != 5 || s.From != at(1) || s.Channels != 4 {
		t.Errorf("stats %+v", s)
	}

	// Over a restart and the next reading.
	b, err := g.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	back := &Guide{}
	if err := back.UnmarshalBinary(b); err != nil {
		t.Fatal(err)
	}
	next := Carry(back, doc(read("long", 6, "Six")), time.Unix(at(6.2), 0), func(string) time.Time { return time.Unix(at(2), 0) })
	if got := titles(next.Schedule("long", at(0), at(24))); !slices.Equal(got, []string{"Two", "Three", "Four", "Special", "Six"}) {
		t.Errorf("after the next reading: %q", got)
	}
	if p, ok := next.Program("long", at(2)); !ok || p.Desc != "About Two" {
		t.Errorf("a description carried twice: %+v", p)
	}
	found := 0
	next.Each(at(0), at(24), func(id string, p model.Program) bool { found++; return true })
	if found == 0 || Carry(nil, back, day, since) != back || Carry(back, nil, day, since) != nil {
		t.Error("nothing to carry")
	}
}
