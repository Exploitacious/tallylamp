// Package words holds the sentences of the server to the words people read (docs/DESIGN.md, "Words"): the
// ones this product used to invent for itself must not come back.
package words

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// out are words that no sentence for a person has, and what is said instead.
var out = []struct{ pattern, instead string }{
	{`(?i)\bthe line\b|\bline is (free|busy)\b`, `"provider connection", or "stream" for what plays`},
	{`(?i)\bgives? way\b|\bcomes? first\b`, `name what stops, or "give this device priority"`},
	{`(?i)\bthe house\b|\bhouse's\b|\bthis house\b|\bhouse (password|log)\b`, `"household" for people, "your server" for the disk and the software`},
	{`(?i)\b(com(e|es|ing)|brings?|bringing|brought) in\b`, `"saved on server", "save to server", "saving to server"`},
	{`(?i)\breel\b|\b(wind|winding|wound) back\b`, `"live TV buffer", "rewind"`},
	{`(?i)\b(this|that|a|the|another|other|new|each|every|kid's|child's) screens?\b|^Screens?$`, `"device"; "screen" only for the display`},
	{`(?i)\bthe box\b`, `"this TV", "this device"`},
	{`(?i)\bgrown-?ups?\b|\bgrown ups?\b`, `"adult"`},
	{`(?i)\ba kid\b|\bkid's\b|\blittle one\b`, `"child"`},
	{`(?i)\bsomebody\b|\bpeople\b`, `"profiles", "someone", or name them`},
	{`(?i)\bin sight\b`, `"shown"`},
	{`(?i)\bas it was\b|\bout of the box\b|\btake (it |them )?back\b`, `"reset to default", "default", "undo"`},
	{`(?i)\bcop(y|ies)\b`, `"version" for movies and shows, "feed" for channels and events`},
	{`(?i)\bfacts\b|\bpictures?\b`, `"playback statistics", "frames", "video"; "picture" only for shape and size`},
	{`(?i)\bsounds?\b`, `"audio"`},
	{`(?i)\bglass\b|\bdaylight\b|\blook and\b`, `"appearance", "background color", "light"`},
	{`(?i)\bbegins? early\b|\bruns? over\b|\bgo(es)? on\b`, `"start early", "end late", "resume", "continue"`},
	{`(?i)\bwhoever\b`, `"even if someone is watching"`},
	{`(?i)\bmy list\b|\ba time of my own\b|\brecord a show\b`, `"Watchlist", "schedule a recording", "record a series"`},
	{`(?i)\b(held|pressed)\b`, `"button", "long press", "short press"`},
	{`(?i)\bread (them |the lists? )?again\b|\bread the lists?\b`, `"refresh"`},
	{`(?i)\blet (this|a) (tv|screen) in\b|^Come in\b`, `"sign in", "pair this TV"`},
	{`(?i)\blabelled\b|\bgrey\b|\bany more\b|\buser name\b|\d %`, `"labeled", "gray", "anymore", "username", "100%"`},
	{`(?i)\b(cancell(ed|ing)|colou?r(s|ed)?\b.*\bcolour|colour|favourite|centre|programme|organis\w+|behaviour|catalogue|licence|whilst|travell\w+|dialogue)`, `US spelling`},
	{`(?i)\b(time-?out|offset|gain|debugger|transition)\b`, `plain words`},
	{`(?i)\b(tuner|slot|stream error|invalid|oops|buffering)\b`, `plain words (docs/DESIGN.md, "Words")`},
	{`(?i)\bengine\b`, `"your server": it is the server's own part, and not the provider`},
	{`(\d|%d) ?(min|mins|h|hrs|sec|secs)\b`, `"minutes", "hours", "seconds"`},
	{`[A-Za-z]!(\s|$)`, `no exclamation marks`},
	{"\u2014", `no em dashes`},
}

// fine are strings that hold such a word and are not a sentence for a person, or use it in its other sense.
var fine = map[string]string{
	"This is a provider or built-in group. Copy its channels to one of your groups.": "the verb: to copy channels",
	"paid programme":                              "a title in a provider's guide that is matched",
	"screen without a kid":                        "the name of a level of the route table",
	"the engine could not say who is on the line": "kept by the line and only asked whether it is there",
	"the engine did not stop the other app":       "the same",
	"no picture":                                  "the body of a missing image, which nothing shows",
	"Sound":                                       "the name MP4 files give their audio handler",
	"invalid token":                               "what OpenSubtitles answers, which is matched",
	"Dialogue:":                                   "a keyword of the ASS subtitle format",
}

// Not for people: queries, routes, patterns, lists of columns, and the errors of a package, "app: ...".
var notProse = regexp.MustCompile(`\b(SELECT|INSERT|UPDATE|DELETE|FROM|WHERE|ORDER BY|PRAGMA|CREATE)\b|^(GET|PUT|POST|DELETE|HEAD) /|\(\?|\\[bsdS]|^/|://|^[a-z][a-z0-9]*: |^[a-z_0-9]+(, [a-z_0-9]+)+$`)

func sentences(t *testing.T, root string, found func(pos, s string)) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasSuffix(d.Name(), "test") || d.Name() == "testdata" { // the pretend providers of the tests
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.CompositeLit: // neterr.Error.Why is for the log, and so is why img refused a logo: handlers put that in words
				if id, ok := x.Type.(*ast.Ident); ok && id.Name == "refusal" {
					return false
				}
				if sel, ok := x.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "neterr" {
						return false
					}
				}
			case *ast.Field:
				x.Tag = nil
			case *ast.CallExpr:
				return !forTheLog(x)
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				s, err := strconv.Unquote(x.Value)
				if err == nil && prose(s) {
					found(fset.Position(x.Pos()).String(), s)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// forTheLog reports whether what a call says is read by whoever runs the server, in its log: log lines, and
// errors in Go's way, which begin in a small letter with the package's name.
func forTheLog(c *ast.CallExpr) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	var from string
	switch x := sel.X.(type) {
	case *ast.Ident:
		from = x.Name
	case *ast.SelectorExpr:
		from = x.Sel.Name
	}
	switch {
	case strings.Contains(strings.ToLower(from), "log"):
		return true
	case from == "errors" && sel.Sel.Name == "New", from == "fmt" && sel.Sel.Name == "Errorf":
		if len(c.Args) > 0 {
			if lit, ok := c.Args[0].(*ast.BasicLit); ok {
				s, err := strconv.Unquote(lit.Value)
				return err == nil && s != "" && !unicode.IsUpper([]rune(s)[0])
			}
		}
	}
	return false
}

// prose is what has words in it: more than one, or one that begins a label.
func prose(s string) bool {
	r := []rune(strings.TrimSpace(s))
	if len(r) < 3 || notProse.MatchString(s) {
		return false
	}
	return strings.Contains(string(r), " ") || unicode.IsUpper(r[0]) && unicode.IsLower(r[1])
}

// wordLists are files whose strings are lists of words that names and titles are compared with.
var wordLists = []string{"internal/text/device.go", "internal/ear/ear.go"}

func TestNoRetiredWordsInWhatPeopleRead(t *testing.T) {
	patterns := make([]*regexp.Regexp, len(out))
	for i, o := range out {
		patterns[i] = regexp.MustCompile(o.pattern)
	}
	seen := 0
	for _, root := range []string{"../../internal", "../../cmd/tallylamp"} {
		sentences(t, root, func(pos, s string) {
			seen++
			for _, list := range wordLists {
				if strings.Contains(filepath.ToSlash(pos), list) && s == strings.ToLower(s) {
					return
				}
			}
			if fine[s] != "" {
				return
			}
			for i, p := range patterns {
				if p.MatchString(s) {
					t.Errorf("%s: %q says %q: say %s", strings.TrimPrefix(pos, "../../"), s, p.FindString(s), out[i].instead)
				}
			}
		})
	}
	if seen < 500 {
		t.Fatalf("only %d strings were looked at: the source was not found", seen)
	}
}

// The check itself: it finds what it looks for, and leaves what has another sense.
func TestTheRetiredWordsAreFound(t *testing.T) {
	hit := func(s string) bool {
		for _, o := range out {
			if regexp.MustCompile(o.pattern).MatchString(s) {
				return true
			}
		}
		return false
	}
	for _, s := range []string{
		"The line is free.", "Nothing is in the house.", "Ask a grown-up.", "That copy doesn't belong.", "Labelled 4K", "This screen can't play it.",
		"Screens", "It is coming in.", "41 min left", "Request timeout", "Done!",
	} {
		if !hit(s) {
			t.Errorf("%q passes", s)
		}
	}
	for _, s := range []string{
		"Sign in to continue.", "This version is made for screens without HDR, like yours.", "Kids and family titles", "Saving the rest of Dune to the server.",
		"You can rewind less live TV than usual.", "Your screen shows up to 1080p.",
	} {
		if hit(s) {
			t.Errorf("%q is refused", s)
		}
	}
}
