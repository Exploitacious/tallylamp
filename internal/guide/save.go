package guide

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"strings"
)

// saved is a guide flattened into columns: a restart reads it back in a
// fraction of the time the XMLTV takes.
type saved struct {
	IDs     []string
	Count   []uint32 // programs of each id
	Start   []int64  // from here on one per program, in the order of IDs
	Length  []uint32
	Title   []uint32 // into the strings
	Sub     []uint32
	Desc    []uint32
	Art     []uint32
	Cast    []uint32 // empty in a guide saved by an older build
	Aired   []int32
	Season  []uint16
	Episode []uint16
	Year    []uint16
	Hue     []byte
	Flags   []byte
	Rating  []byte
	Text    string   // every string, one after the other
	Ends    []uint32 // where each of them ends in Text
	Stats   Stats
}

// MarshalBinary writes the guide for UnmarshalBinary.
func (g *Guide) MarshalBinary() ([]byte, error) {
	var out saved
	if g != nil {
		var all strings.Builder
		at := map[string]uint32{}
		put := func(s string) uint32 {
			i, ok := at[s]
			if !ok {
				i = uint32(len(out.Ends))
				at[s] = i
				all.WriteString(s)
				out.Ends = append(out.Ends, uint32(all.Len()))
			}
			return i
		}
		for _, id := range g.ids {
			progs := g.byID[id].progs
			out.IDs = append(out.IDs, id)
			out.Count = append(out.Count, uint32(len(progs)))
			for i := range progs {
				p := &progs[i]
				out.Start = append(out.Start, p.start)
				out.Length = append(out.Length, uint32(p.stop-p.start))
				out.Title = append(out.Title, put(p.title))
				out.Sub = append(out.Sub, put(p.sub))
				out.Desc = append(out.Desc, put(p.desc))
				out.Art = append(out.Art, put(p.art))
				out.Cast = append(out.Cast, put(p.cast))
				out.Aired = append(out.Aired, p.aired)
				out.Season = append(out.Season, p.season)
				out.Episode = append(out.Episode, p.episode)
				out.Year = append(out.Year, p.year)
				out.Hue = append(out.Hue, p.hue)
				out.Flags = append(out.Flags, p.flags)
				out.Rating = append(out.Rating, p.rating)
			}
		}
		out.Text, out.Stats = all.String(), g.stats
	}
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(&out); err != nil {
		return nil, fmt.Errorf("guide: saving: %w", err)
	}
	return b.Bytes(), nil
}

var errDamaged = errors.New("guide: the saved guide is damaged")

// UnmarshalBinary reads what MarshalBinary wrote. g must be new.
func (g *Guide) UnmarshalBinary(data []byte) error {
	var in saved
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&in); err != nil {
		return fmt.Errorf("guide: reading the saved guide: %w", err)
	}
	n := len(in.Start)
	if len(in.Count) != len(in.IDs) {
		return errDamaged
	}
	for _, have := range []int{len(in.Length), len(in.Title), len(in.Sub), len(in.Desc), len(in.Art), len(in.Aired), len(in.Season), len(in.Episode),
		len(in.Year), len(in.Hue), len(in.Flags), len(in.Rating)} {
		if have != n {
			return errDamaged
		}
	}
	words := make([]string, len(in.Ends))
	from := uint32(0)
	for i, end := range in.Ends {
		if end < from || int(end) > len(in.Text) {
			return errDamaged
		}
		words[i], from = in.Text[from:end], end
	}
	if len(in.Cast) != 0 && len(in.Cast) != n {
		return errDamaged
	}
	all := make([]prog, n)
	for k := range all {
		if max(int(in.Title[k]), int(in.Sub[k]), int(in.Desc[k]), int(in.Art[k])) >= len(words) || int(in.Hue[k]) >= len(hues) || int(in.Rating[k]) >= len(ratings) {
			return errDamaged
		}
		all[k] = prog{start: in.Start[k], stop: in.Start[k] + int64(in.Length[k]), title: words[in.Title[k]], sub: words[in.Sub[k]], desc: words[in.Desc[k]],
			art: words[in.Art[k]], aired: in.Aired[k], season: in.Season[k], episode: in.Episode[k], year: in.Year[k], hue: in.Hue[k], flags: in.Flags[k], rating: in.Rating[k]}
		if in.Cast != nil {
			if int(in.Cast[k]) >= len(words) {
				return errDamaged
			}
			all[k].cast = words[in.Cast[k]]
		}
	}
	chans := make([]*channel, len(in.IDs))
	k := 0
	for i, id := range in.IDs {
		c := int(in.Count[i])
		if c > n-k {
			return errDamaged
		}
		chans[i] = &channel{id: id, progs: all[k : k+c : k+c]}
		k += c
	}
	if k != n {
		return errDamaged
	}
	back := newGuide(chans, in.Stats)
	g.byID, g.ids, g.stats = back.byID, back.ids, back.stats
	return nil
}

// Showing names the channels that show a program with all these words in its
// title at some point in [start, stop). It is how the guide's filter field finds
// more than channel names.
func (g *Guide) Showing(words []string, start, stop int64) map[string]bool {
	out := map[string]bool{}
	keys := make([]string, 0, len(words))
	for _, w := range words {
		if k := fold(w); k != "" {
			keys = append(keys, k)
		}
	}
	if g == nil || len(keys) == 0 {
		return out
	}
	g.Prepare()
next:
	for title, refs := range g.airings {
		for _, k := range keys {
			if !strings.Contains(title, k) {
				continue next
			}
		}
		for _, r := range refs {
			if p := &r.c.progs[r.i]; p.start < stop && p.stop > start {
				out[r.c.id] = true
			}
		}
	}
	return out
}
