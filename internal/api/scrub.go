package api

// Taking addresses and logins out of what a screen's app wrote down, before it is kept. A log is for a
// grown-up to read, to hand to somebody who helps: nothing in it may open anything or say where
// something is. It errs on the side of taking out; what is left still says what happened.

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	took      = "[removed]"
	tookAddr  = "[address]"
	tookToken = "[token]"
	// leastSecret is the shortest login or name that is looked for by itself: shorter ones are in every other word.
	leastSecret = 4
)

var scrubs = []struct {
	what *regexp.Regexp
	with string
}{
	// Headers that carry a login, to the end of their line.
	{regexp.MustCompile(`(?i)\b(authorization|proxy-authorization|cookie|set-cookie)(["']?\s*[:=]\s*)[^\r\n]+`), "${1}${2}" + took},
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`), "${1} " + took},
	// Anything with a scheme: http, https, rtsp, content, file. A part in brackets belongs to it: an IPv6 host, or
	// a word that was taken out of it a moment ago.
	{regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]{1,15}://(?:\[[^\]\s]*\]|[^\s"'<>)\[\]}])*`), tookAddr},
	// Paths of an Xtream server and of this house that are themselves a login.
	{regexp.MustCompile(`(?i)/(live|movie|series|timeshift|streaming)/[^/\s"']+/[^/\s"']+/[^\s"']*`), "/${1}/" + took},
	{regexp.MustCompile(`/m/[A-Za-z0-9_-]{8,}`), "/m/" + tookToken},
	// Names of things that are secret, and what stands behind them.
	{regexp.MustCompile(`(?i)\b([a-z_.-]*(?:token|secret|password|passwd|pwd|username|apikey|api[_-]key|session[_-]?id|tallylamp_session)|pin|auth)(["']?\s*[:=]\s*["']?)[^\s"'&;,}]+`), "${1}${2}" + took},
	// What a phone or a box says about somebody.
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`), "[email]"},
	{regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)(?::\d{1,5})?\b`), tookAddr},
	{regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`), tookAddr}, // a network card
	{regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){4,7}[0-9a-f]{1,4}\b`), tookAddr},
	{regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){1,6}:(?:[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,5}\b)?(?:%[a-z0-9]+)?`), tookAddr},
	// "Unable to resolve host" and its friends, whatever the name ends in.
	{regexp.MustCompile(`(?i)\b(host|hostname|server)(\s*[:=]?\s*["'])[^"'\s]+(["'])`), "${1}${2}" + tookAddr + "${3}"},
}

var (
	// A name on the internet or in the house. What goes on after it (a Java package, a file name) is no address.
	hostName = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:com|net|org|io|me|tv|xyz|live|to|cc|info|biz|co|uk|us|ca|de|fr|nl|ru|eu|pro|online|site|top|club|app|dev|local|lan|arpa|internal|home|ddns|duckdns)(?::\d{1,5})?`)
	// Long runs of letters and digits are keys, sessions and signatures.
	opaque = regexp.MustCompile(`[A-Za-z0-9_+-]{28,}={0,2}`)
)

// scrub returns text without addresses, logins and tokens. secrets are words that are taken out wherever
// they stand: the logins and addresses the house itself knows.
func scrub(text string, secrets []string) string {
	secrets = slices.DeleteFunc(slices.Clone(secrets), func(s string) bool { return len(s) < leastSecret })
	slices.SortFunc(secrets, func(a, b string) int { return cmp.Compare(len(b), len(a)) }) // the longer one first
	for _, s := range secrets {
		text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(s)).ReplaceAllString(text, took)
	}
	for _, x := range scrubs {
		text = x.what.ReplaceAllString(text, x.with)
	}
	text = replaceHosts(text)
	return opaque.ReplaceAllStringFunc(text, func(run string) string {
		if !strings.ContainsAny(run, "0123456789") || !strings.ContainsFunc(run, func(r rune) bool { return r >= 'A' && r <= 'z' }) {
			return run // a long word, or a long number
		}
		return tookToken
	})
}

func replaceHosts(text string) string {
	var out strings.Builder
	at := 0
	for _, m := range hostName.FindAllStringIndex(text, -1) {
		if m[1] < len(text) {
			if next, _ := utf8.DecodeRuneInString(text[m[1]:]); next == '_' || next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z' || next >= '0' && next <= '9' ||
				next == '.' && m[1]+1 < len(text) && isWord(text[m[1]+1]) {
				continue // "java.io.IOException", "tallylamp.tvplayer"
			}
		}
		out.WriteString(text[at:m[0]])
		out.WriteString(tookAddr)
		at = m[1]
	}
	out.WriteString(text[at:])
	return out.String()
}

func isWord(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
