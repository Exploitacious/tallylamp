package api

import (
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func concrete(path string) string {
	return strings.NewReplacer(
		"{key...}", "c:us:toons", "{key}", "c:us:toons", "{id}", "nope", "{secret}", "abc",
		"{token}", "tok", "{name}", "1.ts", "{file}", "1.vtt", "{width}", "160",
	).Replace(path)
}

var gateCodes = []string{"signin_needed", "profile_needed", "adult_needed", "already_set_up", "bad_token", "token_needed"}

func expected(level Level, who string) string {
	switch {
	case level == NeedNone:
		return ""
	case level == NeedToken:
		return "token_needed" // whoever is signed in: only a key counts
	case level == NeedSetup:
		return "already_set_up"
	case who == "nobody" || who == "revoked":
		return "signin_needed"
	case level == NeedNoKid && who == "kid":
		return "adult_needed"
	case level == NeedScreen || level == NeedNoKid:
		return ""
	case who == "no profile":
		return "profile_needed"
	case (level == NeedAdult || level == NeedSettings || level == NeedSetupOrAdult) && who == "kid":
		return "adult_needed"
	}
	return ""
}

// T4: every route, with every identity, gets exactly what the policy says.
// Generated from Routes, so a new route is covered the moment it is listed.
func TestEveryRouteWithEveryIdentity(t *testing.T) {
	w := newWorld(t, false)
	token := func(who string) string {
		switch who {
		case "nobody":
			return ""
		case "revoked":
			tok, d := w.screen(w.sam.ID)
			if err := w.au.SignOut(ctx, d.ID); err != nil {
				t.Fatal(err)
			}
			return tok
		case "no profile":
			tok, _ := w.screen("")
			return tok
		case "kid":
			tok, _ := w.screen(w.mila.ID)
			return tok
		}
		tok, _ := w.screen(w.sam.ID)
		return tok
	}
	var tokens []string
	for _, rule := range Routes {
		method, path, _ := strings.Cut(rule.Pattern, " ")
		for _, who := range []string{"nobody", "revoked", "no profile", "kid", "adult"} {
			tok := token(who) // fresh: some routes sign the screen out
			if tok != "" {
				tokens = append(tokens, tok)
			}
			var body any
			if method == http.MethodPost || method == http.MethodPut {
				body = "{}"
			}
			rec := w.do(method, concrete(path), tok, body)
			got := errorCode(rec)
			if !slices.Contains(gateCodes, got) {
				got = ""
			}
			if want := expected(rule.Level, who); got != want {
				t.Errorf("%s as %s (%s): got %d %q, want %q", rule.Pattern, who, rule.Level, rec.Code, errorCode(rec), want)
			}
			if rec.Code == http.StatusInternalServerError {
				t.Errorf("%s as %s: internal error %s", rule.Pattern, who, rec.Body)
			}
			if errorCode(rec) == "no_such_route" {
				t.Errorf("%s: %s does not reach the route", rule.Pattern, concrete(path))
			}
		}
	}
	// T3 over the same walk. A token appears only in its own Set-Cookie.
	w.noSecrets()
	for _, tok := range tokens {
		if strings.Contains(w.log.String(), tok) {
			t.Fatal("the log carries a session token")
		}
	}
}

// Before first run nothing but boot, health, the web app and setup answers.
func TestEveryRouteBeforeSetup(t *testing.T) {
	w := newWorld(t, true)
	for _, rule := range Routes {
		method, path, _ := strings.Cut(rule.Pattern, " ")
		var body any
		if method == http.MethodPost || method == http.MethodPut {
			body = "{}"
		}
		rec := w.do(method, concrete(path), "made-up", body)
		switch rule.Level {
		case NeedNone, NeedSetup:
		case NeedToken:
			if errorCode(rec) != "token_needed" {
				t.Errorf("%s before setup: %d %s", rule.Pattern, rec.Code, rec.Body)
			}
		case NeedSetupOrAdult:
			if errorCode(rec) != "bad_token" {
				t.Errorf("%s without the token: %d %s", rule.Pattern, rec.Code, rec.Body)
			}
		default:
			if errorCode(rec) != "signin_needed" {
				t.Errorf("%s before setup: %d %s", rule.Pattern, rec.Code, rec.Body)
			}
		}
	}
}

var (
	wildcard = regexp.MustCompile(`\{[^}]*\}(\.vtt)?`)
	quoted   = regexp.MustCompile("`([^`]+)`")
)

func shape(method, path string) string { return method + " " + wildcard.ReplaceAllString(path, "{}") }

// The policy table agrees with docs/API.md, route by route and level by level.
func TestPolicyMatchesTheDocumentedRoutes(t *testing.T) {
	doc, err := os.ReadFile("../../docs/API.md")
	if err != nil {
		t.Fatal(err)
	}
	// Where the document says it in words rather than with P or A.
	special := map[string]Level{
		"GET /api/boot": NeedNone, "GET /api/health": NeedNone, "GET /api/app/tallylamp.apk": NeedNone, "POST /api/signout": NeedNoKid,
		"POST /api/setup/test": NeedSetupOrAdult, "POST /api/setup": NeedSetup,
		"POST /api/signin": NeedNone, "POST /api/pair": NeedNone, "GET /api/pair/{}": NeedNone,
		"GET /m/{}/index.m3u8": NeedNone, "GET /m/{}/{}": NeedNone, "GET /m/{}/file": NeedNone, "GET /m/{}/text/{}": NeedNone,
		"GET /": NeedNone,
		// Stricter than "A to delete": shortening a recording stops it.
		"PUT /api/recordings/{}": NeedAdult,
		// Listed without a letter; reading or scheduling needs a person.
		"GET /api/recordings": NeedProfile, "POST /api/recordings": NeedProfile,
		// The P closing that row covers both halves.
		"GET /api/lists": NeedProfile, "POST /api/lists": NeedProfile,
		// Renaming, trusting and revoking screens is an adult's job, and one of the settings.
		"PUT /api/screens/{}": NeedSettings, "DELETE /api/screens/{}": NeedSettings,
	}
	documented := map[string]Level{"POST /api/play/{}": NeedProfile} // in the DELETE row's text
	// Only the table of routes: the page has others.
	_, table, found := strings.Cut(string(doc), "\n| Method and path |")
	if !found {
		t.Fatal("docs/API.md has no table of routes")
	}
	table, _, _ = strings.Cut(table, "\n\n")
	for _, line := range strings.Split(table, "\n")[2:] { // the rest of the head, and the rule under it
		cell, _, _ := strings.Cut(line[2:], " | ")
		if strings.HasPrefix(cell, "GET everything else") {
			documented["GET /"] = NeedNone
			continue
		}
		for _, part := range strings.Split(cell, ";") {
			first := strings.IndexByte(part, '`')
			if first < 0 {
				t.Fatalf("can't read the row %q", line)
			}
			methods := strings.FieldsFunc(part[:first], func(r rune) bool { return r == ',' || r == ' ' })
			marker := strings.TrimSpace(part[strings.LastIndexByte(part, '`')+1:])
			for _, m := range quoted.FindAllStringSubmatch(part, -1) {
				for _, method := range methods {
					var paths []string
					switch path := m[1]; {
					case strings.Contains(path, "{films,shows}"):
						paths = []string{strings.Replace(path, "{films,shows}", "films", 1), strings.Replace(path, "{films,shows}", "shows", 1)}
					case strings.Contains(path, "[/{id}]"):
						base := strings.Replace(path, "[/{id}]", "", 1)
						switch {
						case method == "POST":
							paths = []string{base}
						case slices.Contains(methods, "POST"):
							paths = []string{base + "/{id}"}
						default:
							paths = []string{base, base + "/{id}"}
						}
					default:
						paths = []string{path}
					}
					for _, path := range paths {
						key := shape(method, path)
						level := NeedScreen
						switch {
						case marker == "A" || (marker == "A to delete" && method == "DELETE"):
							level = NeedAdult
						case marker == "S":
							level = NeedSettings
						case marker == "P":
							level = NeedProfile
						case marker == "T":
							level = NeedToken
						}
						if l, ok := special[key]; ok {
							level = l
						}
						documented[key] = level
					}
				}
			}
		}
	}
	have := map[string]Level{}
	for _, r := range Routes {
		method, path, _ := strings.Cut(r.Pattern, " ")
		have[shape(method, path)] = r.Level
	}
	for key, level := range documented {
		if got, ok := have[key]; !ok {
			t.Errorf("documented but not in the policy: %s", key)
		} else if got != level {
			t.Errorf("%s: policy says %s, docs/API.md says %s", key, got, level)
		}
	}
	for key := range have {
		if _, ok := documented[key]; !ok {
			t.Errorf("in the policy but not documented: %s", key)
		}
	}
}
