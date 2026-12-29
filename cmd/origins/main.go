// Command origins makes the tables of internal/origin: in which language films and shows were
// made, and with -lengths how long films run, by name and year, from Wikidata, whose data is in
// the public domain (CC0). It asks the public query service one question at a time and waits
// between them: some hundreds of questions and about half an hour for the languages, about a quarter
// of an hour for the lengths. `make origins` makes both.
package main

import (
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/origin"
	"github.com/Exploitacious/tallylamp/internal/text"
)

const (
	service = "https://query.wikidata.org/sparql"
	agent   = "title-origin-table/1.0"
	batch   = 2500 // works in one question; it is answered in a second or two
	pause   = time.Second
	tries   = 6
	entity  = "http://www.wikidata.org/entity/"
)

// lists are the questions for what there is: works that a film or show database has a number
// for, and works that are said to be of such a kind.
var lists = []struct {
	name, where string
	kind        model.TitleKind
}{
	{"films", "?f wdt:P4947 []", model.Film},
	{"films-of-kind", "VALUES ?c { wd:Q11424 wd:Q506240 wd:Q202866 wd:Q24869 wd:Q17517379 wd:Q20650540 wd:Q29168811 wd:Q93204 } ?f wdt:P31 ?c", model.Film},
	{"shows", "?f wdt:P4983 []", model.Show},
	{"shows-of-kind", "VALUES ?c { wd:Q5398426 wd:Q15416 wd:Q63952888 wd:Q117467246 wd:Q1259759 wd:Q526877 wd:Q581714 } ?f wdt:P31 ?c", model.Show},
}

// about asks for the language (l), the country (c), the years (y; when it began, z), and the
// names (n) of a batch: its English and its common label, other English names, its own title.
const about = `SELECT ?f ?k ?v WHERE { VALUES ?f { %s }
 { ?f wdt:P364 ?v BIND("l" AS ?k) } UNION { ?f wdt:P495 ?v BIND("c" AS ?k) }
 UNION { ?f wdt:P577|wdt:P580 ?d BIND(YEAR(?d) AS ?v) BIND("y" AS ?k) } UNION { ?f wdt:P571 ?d BIND(YEAR(?d) AS ?v) BIND("z" AS ?k) }
 UNION { ?f rdfs:label ?v FILTER(LANG(?v) = "en") BIND("n" AS ?k) } UNION { ?f rdfs:label ?v FILTER(LANG(?v) = "mul") BIND("n" AS ?k) }
 UNION { ?f skos:altLabel ?v FILTER(LANG(?v) = "en") BIND("n" AS ?k) } UNION { ?f wdt:P1476 ?v BIND("n" AS ?k) } }`

// codes asks for the code of every language and country.
const codes = `SELECT ?f ?k ?v WHERE { { ?f wdt:P218 ?v BIND("2" AS ?k) } UNION { ?f wdt:P220 ?v BIND("3" AS ?k) }
 UNION { ?f wdt:P305 ?v BIND("t" AS ?k) } UNION { ?f wdt:P297 ?v BIND("c" AS ?k) } }`

// spokenIn is what a work of a country is made in when nobody says so. Countries that make
// films in several languages are not here.
var spokenIn = map[string]string{
	"CA": maybe, "ZA": maybe, "US": "en", "GB": "en", "AU": "en", "NZ": "en", "IE": "en", "KR": "ko", "KP": "ko", "JP": "ja", "CN": "zh", "TW": "zh", "HK": "zh", "TH": "th", "VN": "vi", "ID": "id",
	"TR": "tr", "IR": "fa", "PK": "ur", "BD": "bn", "FR": "fr", "DE": "de", "AT": "de", "IT": "it", "ES": "es", "PT": "pt", "BR": "pt", "NL": "nl", "PL": "pl", "RU": "ru",
	"SE": "sv", "NO": "no", "DK": "da", "FI": "fi", "IS": "is", "GR": "el", "RO": "ro", "HU": "hu", "CZ": "cs", "SK": "sk", "BG": "bg", "AL": "sq", "HR": "hr", "RS": "sr",
	"MX": "es", "AR": "es", "CO": "es", "CL": "es", "PE": "es", "VE": "es", "CU": "es", "UY": "es", "EC": "es", "EG": "ar", "SA": "ar", "KW": "ar", "SY": "ar", "LB": "ar",
}

// maybe stands for a country that makes films in English and in others.
const maybe = "en?"

// mended are works whose language is wrong there: Operation Finale is in English.
var mended = map[string]string{"Q42802162": "en"}

// within are languages that go by the name of a larger one here, as they do in a provider's list.
var within = map[string]string{"arz": "ar", "ary": "ar", "aeb": "ar", "arq": "ar", "apc": "ar", "afb": "ar", "acm": "ar", "ajp": "ar", "ayl": "ar", "acw": "ar", "ars": "ar", "nan": "zh", "wuu": "zh",
	"hak": "zh", "prs": "fa", "gsw": "de", "bar": "de", "grk": "el", "cnr": "sh"}

// gone are countries that have no code any more.
var gone = map[string]string{"Q15180": "ru", "Q713750": "de", "Q16957": "de", "Q43287": "de", "Q41304": "de", "Q7318": "de"}

func main() {
	out := flag.String("o", "", "the file to write (default the table's own, in internal/origin)")
	lengths := flag.Bool("lengths", false, "make the table of how long films run instead")
	keep := flag.String("keep", "", "a folder that keeps the answers: a run that broke off goes on where it was")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	s := &source{client: &http.Client{Timeout: 90 * time.Second}, keep: *keep}
	table, build := "origins.bin", run
	if *lengths {
		table, build = "lengths.bin", runLengths
	}
	if err := build(ctx, s, cmp.Or(*out, "internal/origin/"+table)); err != nil {
		fmt.Fprintln(os.Stderr, "origins:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, s *source, out string) error {
	rows, err := s.ask(ctx, "codes", codes)
	if err != nil {
		return err
	}
	places := readCodes(rows)
	var works []work
	done := map[model.TitleKind]map[string]bool{model.Film: {}, model.Show: {}}
	for _, l := range lists {
		rows, err := s.ask(ctx, l.name, "SELECT DISTINCT ?f WHERE { "+l.where+" }")
		if err != nil {
			return err
		}
		var ids []string
		for _, r := range rows {
			if id := strings.TrimPrefix(r[0], entity); !done[l.kind][id] {
				done[l.kind][id] = true
				ids = append(ids, id)
			}
		}
		slices.SortFunc(ids, func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) })
		fmt.Printf("%s: %d works\n", l.name, len(ids))
		n := 0
		for part := range slices.Chunk(ids, batch) {
			rows, err := s.ask(ctx, fmt.Sprintf("%s-%04d", l.name, n), fmt.Sprintf(about, "wd:"+strings.Join(part, " wd:")))
			if err != nil {
				return err
			}
			works = append(works, places.works(l.kind, rows)...)
			n++
		}
	}
	if err := s.leading(ctx, works); err != nil {
		return err
	}
	pure := make([]origin.Work, len(works))
	for i := range works {
		pure[i] = works[i].Work
	}
	b, err := origin.Pack(pure)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return err
	}
	fmt.Printf("%d works, %d bytes\n", len(works), len(b))
	return nil
}

// ---- the service ----

type source struct {
	client *http.Client
	keep   string
}

// ask gets the rows of an answer. The service has a minute for each and says no when it is
// busy, so it is asked again, later each time.
func (s *source) ask(ctx context.Context, name, query string) ([][]string, error) {
	file := filepath.Join(s.keep, name+".csv")
	if s.keep != "" {
		if b, err := os.ReadFile(file); err == nil {
			return read(string(b))
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	wait := 5 * time.Second
	for try := 1; ; try++ {
		body, after, err := s.once(ctx, query)
		if err == nil {
			rows, bad := read(body)
			if bad == nil {
				if s.keep != "" {
					if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
						return nil, err
					}
				}
				return rows, rest(ctx, pause)
			}
			err = bad
		}
		if try == tries || ctx.Err() != nil {
			return nil, fmt.Errorf("asking for %s: %w", name, err)
		}
		fmt.Fprintf(os.Stderr, "%s: %v; asking again\n", name, err)
		if err := rest(ctx, max(wait, after)); err != nil {
			return nil, err
		}
		wait *= 2
	}
}

func (s *source) once(ctx context.Context, query string) (body string, after time.Duration, err error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, service, strings.NewReader(url.Values{"query": {query}}.Encode()))
	if err != nil {
		return "", 0, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "text/csv")
	r.Header.Set("User-Agent", agent)
	res, err := s.client.Do(r)
	if err != nil {
		return "", 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		secs, _ := strconv.Atoi(res.Header.Get("Retry-After")) // none is 0
		return "", time.Duration(min(secs, 300)) * time.Second, errors.New(res.Status)
	}
	b, err := io.ReadAll(res.Body)
	return string(b), 0, err
}

// read takes an answer apart. One that broke off half way has the service's error in it, or no
// end of line.
func read(body string) ([][]string, error) {
	if strings.Contains(body, "Exception: ") || !strings.HasSuffix(body, "\n") {
		return nil, errors.New("the answer broke off")
	}
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, errors.New("the answer is empty")
	}
	return rows[1:], nil
}

func rest(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// ---- reading it ----

// places turns what Wikidata calls a language or a country into the code of a language.
type places struct{ lang, country map[string]string }

func readCodes(rows [][]string) places {
	p := places{map[string]string{}, map[string]string{}}
	best := map[string]string{}
	for _, r := range rows {
		id, kind, code := strings.TrimPrefix(r[0], entity), r[1], r[2]
		if kind == "c" {
			if l := spokenIn[code]; l != "" {
				p.country[id] = l
			}
			continue
		}
		// The two letters before the three before the tag, and of two of a kind the first.
		l := text.Lang(code)
		l = cmp.Or(within[l], l)
		if rank := kind + code; l != "" && (best[id] == "" || rank < best[id]) {
			best[id], p.lang[id] = rank, l
		}
	}
	for id, l := range gone {
		p.country[id] = l
	}
	return p
}

// work is one of them with its item and the languages of its countries.
type work struct {
	origin.Work
	id   string
	home []string
}

// leading puts the language first that most of a work is in, of those with several and no
// English: the one its own title is in, then one of its country, then the one more films are in.
func (s *source) leading(ctx context.Context, works []work) error {
	several := map[string]*work{}
	var ids []string
	n := map[string]int{}
	for i := range works {
		w := &works[i]
		for _, l := range w.Langs {
			n[l]++
		}
		if len(w.Langs) > 1 && !slices.Contains(w.Langs, "en") && several[w.id] == nil {
			several[w.id] = w
			ids = append(ids, w.id)
		}
	}
	own := map[string][]string{}
	k := 0
	for part := range slices.Chunk(ids, batch) {
		rows, err := s.ask(ctx, fmt.Sprintf("titles-%04d", k), "SELECT ?f (LANG(?t) AS ?l) WHERE { VALUES ?f { wd:"+strings.Join(part, " wd:")+" } ?f wdt:P1476 ?t }")
		if err != nil {
			return err
		}
		for _, r := range rows {
			id := strings.TrimPrefix(r[0], entity)
			own[id] = append(own[id], text.Lang(r[1]))
		}
		k++
	}
	for i := range works {
		w := &works[i]
		slices.SortStableFunc(w.Langs, func(a, b string) int {
			return cmp.Or(at(own[w.id], a)-at(own[w.id], b), at(w.home, a)-at(w.home, b), n[b]-n[a])
		})
	}
	return nil
}

func (p places) works(kind model.TitleKind, rows [][]string) []work {
	type facts struct {
		langs, countries, names []string
		years, began            []int
		odd                     bool // a language or country this table has no code for
	}
	all := map[string]*facts{}
	var order []string
	for _, r := range rows {
		id, v := r[0], r[2]
		f := all[id]
		if f == nil {
			f = &facts{}
			all[id] = f
			order = append(order, id)
		}
		code := strings.TrimPrefix(v, entity)
		switch r[1] {
		case "l":
			if l := p.lang[code]; l != "" && text.LangName(l) != strings.ToUpper(l) { // one without a name could not be shown
				f.langs = append(f.langs, l)
			} else {
				f.odd = true
			}
		case "c":
			f.countries = append(f.countries, p.country[code])
		case "y", "z":
			if y, err := strconv.Atoi(v); err == nil && r[1] == "y" {
				f.years = append(f.years, y)
			} else if err == nil {
				f.began = append(f.began, y)
			}
		case "n":
			f.names = append(f.names, v)
		}
	}
	var out []work
	for _, id := range order {
		f := all[id]
		slices.Sort(f.langs)
		slices.Sort(f.countries)
		w := origin.Work{Kind: kind, Names: f.names, Years: f.years, Langs: slices.Compact(f.langs)}
		home := slices.Compact(f.countries)
		if len(w.Langs) == 0 && !f.odd {
			switch {
			case slices.Contains(home, "en"):
				w.Langs = []string{"en"}
			case len(home) == 1 && home[0] != "" && home[0] != maybe:
				w.Langs = home
			}
		}
		if len(w.Langs) > 1 && len(home) == 1 && home[0] == "en" && !slices.Contains(w.Langs, "en") {
			w.Langs = nil // somebody noted the foreign lines of an English film and forgot the English
		}
		if l := mended[strings.TrimPrefix(id, entity)]; l != "" {
			w.Langs = []string{l}
		}
		w.Years = premiere(w.Years, f.began)
		if len(w.Names) > 0 && (len(w.Langs) > 0 || slices.Contains(home, "en") || slices.Contains(home, maybe)) {
			out = append(out, work{w, strings.TrimPrefix(id, entity), home})
		}
	}
	return out
}

// premiere are the years a work came out in: when it was first shown, and in other countries soon after. What is
// later is a new print. began stands in when nobody says when it was shown.
func premiere(years, began []int) []int {
	if len(years) == 0 {
		years = began
	}
	if len(years) > 0 {
		first := slices.Min(years)
		years = slices.DeleteFunc(years, func(y int) bool { return y > first+2 })
	}
	return years
}

func at(home []string, lang string) int {
	if slices.Contains(home, lang) {
		return 0
	}
	return 1
}
