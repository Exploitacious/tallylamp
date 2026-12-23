package curate

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// bridge connects the last run's keys to this run's, so that a favorite follows
// its channel through a rename. A key that disappeared leads to the key its rows
// moved to, when most of them moved together and the names still have something in
// common: providers reuse row numbers for other channels.
func bridge(in *Input, out *Output) {
	live := make(map[string]bool, len(out.Channels)+len(out.Titles)+len(out.Events))
	alsoKnown := map[string][]string{} // new title key to the slugs of its other names
	for i := range out.Channels {
		live[out.Channels[i].Key] = true
	}
	for i := range out.Dividers {
		live[out.Dividers[i].Key] = true
	}
	for i := range out.Events {
		live[out.Events[i].Key] = true
	}
	for i := range out.Titles {
		t := &out.Titles[i]
		live[t.Key] = true
	}
	aliases := map[string]string{}
	h := &out.Health
	if prev := in.Previous; prev != nil {
		moved := map[string]map[string]int{}
		vanished := map[string]bool{}
		note := func(rows, now map[model.SourceID]string) {
			for src, old := range rows {
				if live[old] {
					continue
				}
				vanished[old] = true
				if to := now[src]; to != "" {
					if moved[old] == nil {
						moved[old] = map[string]int{}
					}
					moved[old][to]++
				}
			}
		}
		note(prev.Rows, out.Rows)
		note(prev.Events, out.Next.Events)
		for i := range out.Titles {
			t := &out.Titles[i]
			if len(t.Aliases) > 0 {
				alsoKnown[t.Key] = t.Aliases
			}
		}
		for old := range vanished {
			total, best := 0, ""
			for to, n := range moved[old] {
				total += n
				if n > moved[old][best] || n == moved[old][best] && to < best {
					best = to
				}
			}
			if best != "" && moved[old][best]*2 > total && related(old, best, alsoKnown[best]) {
				aliases[old] = best
				h.NewAliases++
				continue
			}
			if !strings.HasPrefix(old, "e:") { // events end; that is no loss
				h.LostKeys++
			}
		}
		for old, to := range prev.Aliases {
			if live[old] {
				continue // the name came back and is itself again
			}
			for range 8 { // an alias of an alias; the bound is against a circle
				next, ok := aliases[to]
				if !ok {
					break
				}
				to = next
			}
			if aliases[old] == "" && to != old {
				aliases[old] = to
			}
		}
	}
	out.Aliases = aliases
	numbers := make(map[string]int, len(out.Channels))
	if in.Previous != nil { // a channel that is missing today comes back under its number
		maps.Copy(numbers, in.Previous.Numbers)
	}
	moved := map[string]int{} // a renamed channel takes its number along
	for old, to := range aliases {
		if n := numbers[old]; n != 0 {
			if have := moved[to]; have == 0 || n < have {
				moved[to] = n
			}
			delete(numbers, old)
		}
	}
	for i := range out.Channels {
		c := &out.Channels[i]
		if n := moved[c.Key]; n != 0 && numbers[c.Key] == 0 {
			c.Number = n
		}
		if c.Number != 0 {
			numbers[c.Key] = c.Number
		}
	}
	out.Next.Aliases, out.Next.Rows, out.Next.Numbers, out.Next.Health = aliases, out.Rows, numbers, out.Health
}

// related reports whether two keys plausibly name one thing.
func related(old, now string, names []string) bool {
	ok, os := keyParts(old)
	nk, ns := keyParts(now)
	if ok != nk {
		return false
	}
	if strings.ReplaceAll(os, "-", "") == strings.ReplaceAll(ns, "-", "") {
		return true
	}
	a, b := strings.Split(os, "-"), strings.Split(ns, "-")
	for _, name := range names { // the show is now filed under its English name
		b = append(b, strings.Fields(text.Fold(name))...)
	}
	same := 0
	for _, w := range a {
		if slices.Contains(b, w) {
			same++
		}
	}
	return same*2 >= len(a) && same > 0
}

// keyParts splits "c:us:cnn" into its kind (with the date for events) and slug.
func keyParts(key string) (kind, slug string) {
	kind, slug, _ = strings.Cut(key, ":")
	if kind == "c" || kind == "e" {
		mid, rest, _ := strings.Cut(slug, ":")
		if kind == "e" {
			kind += ":" + mid
		}
		slug = rest
	}
	return kind, slug
}

// compare words what changed since the last run.
func (h *Health) compare(prev *Previous) {
	if prev == nil || prev.Health.LiveRows+prev.Health.FilmRows == 0 {
		return
	}
	p := &prev.Health
	drop := func(what string, was, is int) {
		if was >= 50 && is*2 < was {
			h.Warnings = append(h.Warnings, fmt.Sprintf("%s fell from %d to %d", what, was, is))
		}
	}
	drop("live rows", p.LiveRows, h.LiveRows)
	drop("channels", p.Channels, h.Channels)
	drop("films", p.Films, h.Films)
	drop("shows", p.Shows, h.Shows)
	if h.UnreadEvents > 20 && h.UnreadEvents > 2*p.UnreadEvents {
		h.Warnings = append(h.Warnings, fmt.Sprintf("event names not understood rose from %d to %d", p.UnreadEvents, h.UnreadEvents))
	}
	if h.LostKeys > 100 && h.LostKeys*50 > h.Channels+h.Films+h.Shows {
		h.Warnings = append(h.Warnings, fmt.Sprintf("%d names disappeared", h.LostKeys))
	}
}
