package curate

import (
	"slices"
	"strings"
	"unicode"

	"github.com/Exploitacious/tallylamp/internal/text"
)

// GroupNames words the provider's names of groups: "USA | SPORTS HD" is "Sports HD". What goes is
// a country or a mark in front that something sets apart, and what starts like one of strip, which
// somebody wrote down themselves. Two groups that would read alike keep the word that tells them
// apart, "News (USA)" and "News (UK)", or their whole name when there is none. The answer has an
// entry for every name.
func GroupNames(names []string, strip []string) map[string]string {
	r := rules()
	strip = slices.Clone(strip)
	slices.SortStableFunc(strip, func(a, b string) int { return len(b) - len(a) }) // "USA VIP" before "USA"
	type worded struct{ raw, name, mark string }
	all, alike := make([]worded, 0, len(names)), map[string]int{}
	for _, raw := range names {
		w := worded{raw: raw}
		w.name, w.mark = r.groupName(raw, strip)
		all = append(all, w)
		alike[text.Fold(w.name)]++
	}
	marked := map[string]int{}
	for i := range all {
		if w := &all[i]; alike[text.Fold(w.name)] > 1 && w.mark != "" {
			w.name += " (" + w.mark + ")"
		}
		marked[text.Fold(all[i].name)]++
	}
	out := make(map[string]string, len(names))
	for _, w := range all {
		if out[w.raw] = w.name; marked[text.Fold(w.name)] > 1 {
			out[w.raw] = w.raw
		}
	}
	return out
}

// Between the parts of a group's name.
func groupBar(c rune) bool { return strings.ContainsRune("|┃│▎»›➤►▶:", c) }

// groupName is a name without what is in front of it, and what that was.
func (r *ruleset) groupName(raw string, strip []string) (name, mark string) {
	bare := func(s string) string {
		return strings.TrimFunc(s, func(c rune) bool {
			return unicode.IsSpace(c) || groupBar(c) || strings.ContainsRune("#*=-–—_~•●★✦", c)
		})
	}
	rest := strings.TrimSpace(raw)
	for _, p := range strip {
		if p = strings.TrimSpace(p); p != "" && len(rest) > len(p) && strings.EqualFold(rest[:len(p)], p) {
			mark, rest = bare(p), bare(rest[len(p):])
			break
		}
	}
	// Parts in front that are nothing but a country or a mark, as long as something follows them.
	for {
		at := strings.IndexFunc(rest, groupBar)
		size := 1
		if at < 0 {
			if at = strings.Index(rest, " - "); at < 0 {
				break
			}
			size = 3
		} else {
			for i := range rest[at:] {
				if i > 0 {
					size = i
					break
				}
			}
		}
		front, behind := bare(rest[:at]), bare(rest[at+size:])
		if behind == "" || front != "" && !r.groupMark(front) {
			break
		}
		if front != "" && (mark == "" || r.prefixes[strings.ToUpper(front)].country != "") {
			mark = front // of several the country says most
		}
		rest = behind
	}
	if code, more, ok := strings.Cut(rest, " "); ok && (code == "USA" || code == "UK") && bare(more) != "" { // "USA NEWS", without a bar
		mark, rest = code, bare(more)
	}
	if rest = bare(rest); rest == "" {
		return raw, ""
	}
	return r.proper(rest), mark
}

// groupMark: "USA", "VIP", "[EN]", but no word that says what is in the group.
func (r *ruleset) groupMark(s string) bool {
	s = strings.Trim(s, "[]() ")
	if _, known := r.prefixes[strings.ToUpper(s)]; known {
		return true
	}
	switch text.Fold(s) {
	case "am", "eu", "live", "tv", "ireland", "canada", "united kingdom", "united states":
		return true
	}
	return false
}
