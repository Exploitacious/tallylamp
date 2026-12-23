package guide

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Carry is the guide that was just read with what has passed out of it since the last one:
// a provider lists programs from now on, and what was on yesterday is what catch-up is
// for. since says how far back the programs of a channel are worth keeping. What the new
// guide says about a time counts; the old one only speaks for the time before its first
// program. What has passed gets as much room as a guide, or one that lists another week at
// every reading would pile them up.
func Carry(old, read *Guide, now time.Time, since func(id string) time.Time) *Guide {
	if old == nil || read == nil {
		return read
	}
	stats := read.stats
	stats.Kept = 0
	room := maxHeld
	var chans []*channel
	for id := range union(old.byID, read.byID) {
		c := &channel{id: id, progs: read.progs(id)}
		if was := passed(old.progs(id), c.progs, since(id).Unix(), now.Unix(), &room); len(was) > 0 {
			stats.Kept += len(was)
			c.progs = append(was, c.progs...)
		}
		if len(c.progs) == 0 {
			continue
		}
		if r := read.byID[id]; r != nil {
			c.name, c.fold, c.bare = r.name, r.fold, r.bare
		}
		chans = append(chans, c)
	}
	return newGuide(chans, stats)
}

// passed are the programs of was that began at since or later and before anything in is.
// The one that runs into the first new program ends there. room is how many bytes they may
// still take.
func passed(was, is []prog, since, now int64, room *int) []prog {
	end := now
	if len(is) > 0 {
		end = is[0].start
	}
	i, _ := slices.BinarySearchFunc(was, since, func(p prog, t int64) int { return cmp.Compare(p.start, t) })
	j, _ := slices.BinarySearchFunc(was, end, func(p prog, t int64) int { return cmp.Compare(p.start, t) })
	if i >= j {
		return nil
	}
	out := slices.Clone(was[i:j])
	for k := range out {
		p := &out[k]
		p.desc = strings.Clone(p.desc) // or it would hold on to all descriptions of the guide it was read with
		*room -= progCost + len(p.title) + len(p.sub) + len(p.desc) + len(p.art) + len(p.cast)
	}
	if *room < 0 {
		return nil
	}
	if last := &out[len(out)-1]; len(is) > 0 {
		last.stop = min(last.stop, end)
	}
	return out
}

func union[V any](a, b map[string]V) map[string]struct{} {
	out := make(map[string]struct{}, len(b))
	for id := range a {
		out[id] = struct{}{}
	}
	for id := range b {
		out[id] = struct{}{}
	}
	return out
}
