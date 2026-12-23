package guide

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// Marks providers put on titles: small raised letters anywhere, or a word in front.
var (
	markNew  = []byte("ᴺᵉʷ")
	markLive = []byte("ᴸᶦᵛᵉ")
)

// stripMarks takes the marks off a title and returns them as flags.
func stripMarks(title []byte) ([]byte, uint8) {
	var flags uint8
	if bytes.IndexByte(title, 0xe1) >= 0 { // both raised ones start with this byte
		for _, m := range []struct {
			mark []byte
			flag uint8
		}{{markNew, model.FlagNew}, {markLive, model.FlagLive}} {
			if i := bytes.Index(title, m.mark); i >= 0 {
				title = append(title[:i], title[i+len(m.mark):]...)
				flags |= m.flag
			}
		}
	}
	for { // "Live: College Football", "New: Vera"
		i := bytes.IndexByte(title, ':')
		if i != 3 && i != 4 || len(bytes.TrimSpace(title[i+1:])) == 0 {
			break
		}
		switch strings.ToLower(string(title[:i])) {
		case "live":
			flags |= model.FlagLive
		case "new":
			flags |= model.FlagNew
		default:
			return bytes.TrimSpace(title), flags
		}
		title = bytes.TrimSpace(title[i+1:])
	}
	return bytes.TrimSpace(title), flags
}

// fold reduces a name to its letters and digits in lower case, for comparing.
func fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// bareName folds a channel's display name without its country prefix and
// quality words: "XX - Harbor One FHD" gives "harborone".
func bareName(display string) string {
	s := display
	if i := strings.IndexAny(s, "-:|"); i >= 2 && i <= 6 {
		prefix := strings.TrimSpace(s[:i])
		if len(prefix) >= 2 && len(prefix) <= 4 && strings.ToUpper(prefix) == prefix {
			s = s[i+1:]
		}
	}
	words := strings.Fields(s)
	kept := words[:0]
	for _, w := range words {
		switch strings.ToUpper(w) {
		case "UHD", "FHD", "HD", "SD", "4K", "HEVC", "RAW", "HQ", "LQ", "50FPS", "60FPS":
		default:
			kept = append(kept, w)
		}
	}
	return fold(strings.Join(kept, " "))
}

// Titles that say there is nothing to say.
var blanks = map[string]bool{
	"noinformation": true, "noinformationavailable": true, "noepg": true,
	"noprograminformation": true, "noprogrammeinformation": true, "nodata": true,
	"tobeannounced": true, "tba": true, "programtobeannounced": true, "programmetobeannounced": true, "titlenotavailable": true,
	"offair": true, "signoff": true, "nogametoday": true, "nogame": true, "noevent": true, "noeventtoday": true,
}

// lulls begin the titles that fill the days between a team's games.
var lulls = []string{"nextgame", "nextevent", "nextmatch", "upcominggame", "nogameson", "nogamescheduled", "noeventscheduled"}

// hours a block must last to be read as filler when its title is only roughly
// the channel's name.
const fillerHours = 6 * 3600

// placeholder reports a block that is not a program: the channel's own name, or
// "no information", stretched over hours.
func placeholder(title, display, bare string, seconds int64) bool {
	switch {
	case title == "":
		return true
	case blanks[title], slices.ContainsFunc(lulls, func(l string) bool { return strings.HasPrefix(title, l) }):
		return true
	case title == display:
		return seconds >= 3600
	default:
		return title == bare && seconds >= fillerHours
	}
}

// Category words by hue, checked in this order: a children's film is for
// children, sports news is sport.
var hueWords = []struct {
	hue   model.Hue
	words []string
}{
	{model.HueKids, []string{"kid", "child", "cartoon", "under 5", "preschool", "infantil", "jeunesse", "kinder"}},
	{model.HueSport, []string{"sport", "football", "soccer", "basketball", "baseball", "hockey", "tennis", "golf", "racing", "boxing", "rugby", "cricket", "wrestling",
		"darts", "snooker", "martial arts", "rodeo", "athletics", "cycling", "volleyball", "lacrosse", "softball", "skiing", "gymnastics"}},
	{model.HueNews, []string{"news", "current affairs", "weather"}},
	{model.HueDocs, []string{"documentar", "nature", "natural world", "history", "historical", "science", "wildlife", "animals"}},
	{model.HueMusic, []string{"music", "musique"}},
	{model.HueFilm, []string{"movie", "film", "cinema"}},
}

// entertaining categories say that a program is none of the above, which matters on a
// channel that has a color of its own.
var entertaining = []string{"sitcom", "drama", "comedy", "reality", "game show", "soap", "western", "romance", "mystery", "talk show", "cooking", "cookery"}

// kind is what one category says.
type kind struct {
	hue     model.Hue // "" when it says nothing about color
	flags   uint8     // of a program
	general bool
	docs    bool
	adult   bool
}

func categoryOf(c string) kind {
	c = strings.ToLower(strings.TrimSpace(c))
	var k kind
	switch c {
	case "sports", "sport", "sports event", "sport event":
		k.flags = model.FlagSport
	case "movie", "movies", "film", "feature film", "tv movie":
		k.flags = model.FlagMovie
	case "news & documentary", "news and documentary":
		return kind{docs: true} // one of the two
	case "newsmagazine", "science fiction", "science-fiction", "historical drama", "musical comedy":
		return kind{general: true}
	case "adults only", "adult", "erotic":
		return kind{adult: true}
	}
	if strings.Contains(c, "movie") {
		k.flags |= model.FlagMovie
	}
	if strings.Contains(c, "science fiction") || strings.Contains(c, "science-fiction") {
		return kind{flags: k.flags}
	}
	for _, h := range hueWords {
		for _, w := range h.words {
			if strings.Contains(c, w) {
				k.hue = h.hue
				return k
			}
		}
	}
	k.general = slices.ContainsFunc(entertaining, func(w string) bool { return strings.Contains(c, w) })
	return k
}

// episodeOf reads an episode number: "S4 E66", "E254", "4x12", or xmltv_ns, which
// counts from zero: "3.65.0/1". Numbers that are really dates or codes are nothing.
func episodeOf(system, s string) (season, episode uint16) {
	const most = 2000
	if system == "xmltv_ns" {
		part := strings.Split(s, ".")
		if len(part) < 2 {
			return 0, 0
		}
		read := func(s string) int {
			s, _, _ = strings.Cut(strings.TrimSpace(s), "/")
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil || n < 0 || n >= most {
				return -1
			}
			return n
		}
		se, ep := read(part[0]), read(part[1])
		if ep < 0 {
			return 0, 0
		}
		return uint16(se + 1), uint16(ep + 1)
	}
	if system != "onscreen" && system != "" && system != "common" && system != "SxxExx" {
		return 0, 0
	}
	var n []int
	var before []byte // the letter in front of each number
	last := byte(0)
	for i := 0; i < len(s); {
		c := s[i]
		if c < '0' || c > '9' {
			if c != ' ' && c != '.' {
				last = c | 0x20
			}
			i++
			continue
		}
		v := 0
		for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
			v = min(v*10+int(s[i]-'0'), 1<<30)
		}
		n, before = append(n, v), append(before, last)
		last = 0
	}
	switch {
	case len(n) >= 2 && (before[1] == 'e' || before[1] == 'x' || before[1] == 'p') && n[0] > 0 && n[0] < 200 && n[1] > 0 && n[1] < most:
		return uint16(n[0]), uint16(n[1])
	case len(n) == 1 && (before[0] == 'e' || before[0] == 'p') && n[0] > 0 && n[0] < most:
		return 0, uint16(n[0])
	}
	return 0, 0
}
