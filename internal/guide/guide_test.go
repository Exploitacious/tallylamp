package guide

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Exploitacious/tallylamp/internal/model"
)

func at(hour, minute int) int64 {
	return time.Date(2026, 3, 1, hour, minute, 0, 0, time.UTC).Unix()
}

func pg(ch, start, stop, title, inner string) string {
	s := fmt.Sprintf(`<programme start="%s" stop="%s" channel="%s"><title>%s</title>%s</programme>`, start, stop, ch, title, inner)
	return strings.ReplaceAll(s, ` stop=""`, "")
}

func stamp(hhmm string) string { return "20260301" + hhmm + "00 +0000" }

func parse(t *testing.T, doc string) *Guide {
	t.Helper()
	g, err := Parse(context.Background(), strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func titles(p []model.Program) []string {
	out := []string{}
	for _, x := range p {
		out = append(out, x.Title)
	}
	return out
}

var sample = "\xef\xbb\xbf" + `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE tv SYSTEM "xmltv.dtd" [ <!ENTITY x "y>z"> ]>
<!-- a guide with <every> awkward thing -->
<tv generator-info-name="test > 1">
  <channel id="1"><display-name>XX - Harbor One HD ◉</display-name><icon src="a>b"/></channel>
  <channel id="a&amp;b"><display-name lang="en">Tide TV</display-name></channel>
  <channel id="3"><display-name>XX - Quiet FHD</display-name></channel>
  ` +
	pg("1", stamp("1000"), stamp("1100"), "Tom &amp; Kit&#x27;s &quot;Show&quot; &#233; &nope; & more", `<sub-title><![CDATA[Part <1> & 2]]></sub-title><desc lang="en">First desc</desc><desc>second</desc><category>Children</category><category>Movie</category><new/><episode-num system="onscreen">E1</episode-num><credits><title>not this</title><actor>A</actor><director>nobody asks</director><presenter> Nora Whitlock</presenter></credits>`) +
	// Out of order, overlapping the one before, and given in another zone.
	pg("1", "20260301113000 +0100", "20260301133000 +01:00", "Harbor Newsᴸᶦᵛᵉ", `<desc>First desc</desc><category>Sports news</category><previously-shown start="x"/><premiere>yes</premiere>`) +
	pg("1", stamp("1200"), "", "No End", "") +
	pg("1", stamp("1400"), stamp("1300"), "Backwards", "") +
	pg("1", stamp("1500"), stamp("1600"), "Twice", "") +
	pg("1", stamp("1500"), stamp("1700"), "Twice With Words", "<desc>words</desc>") +
	pg("1", "nonsense", stamp("1700"), "Bad", "") +
	pg("1", stamp("1900"), stamp("2000"), "Tom &amp; Kit&#x27;s &quot;Show&quot; &#233; &nope; & more", "") +
	pg("a&amp;b", "202603011000", "202603011400", "Tide TV", "<desc>filler</desc>") + // channel's name
	pg("a&amp;b", stamp("1400"), stamp("1430"), "Real Program", "") +
	pg("3", stamp("0000"), stamp("0800"), "Quiet", "") + // bare name, many hours
	pg("3", stamp("0800"), stamp("0900"), "Quiet", "") + // bare name, a real hour
	pg("3", stamp("0900"), stamp("1900"), "No Information", "") +
	// A channel declared after its programs.
	pg("4", stamp("1000"), stamp("1400"), "Late Name", "") +
	`<channel id="4"><display-name>Late Name</display-name></channel>
</tv>`

func TestParseAndRepair(t *testing.T) {
	g := parse(t, sample)
	got := g.Schedule("1", 0, 1<<62)
	long := `Tom & Kit's "Show" é &nope; & more`
	want := []string{long, "Harbor News", "No End", "Backwards", "Twice With Words", long}
	if !reflect.DeepEqual(titles(got), want) {
		t.Fatalf("titles = %q", titles(got))
	}
	times := [][2]int64{{at(10, 0), at(10, 30)}, {at(10, 30), at(12, 0)}, {at(12, 0), at(14, 0)}, {at(14, 0), at(15, 0)}, {at(15, 0), at(17, 0)}, {at(19, 0), at(20, 0)}}
	for i, p := range got {
		if p.Start != times[i][0] || p.Stop != times[i][1] {
			t.Errorf("%s: %v to %v", p.Title, time.Unix(p.Start, 0).UTC(), time.Unix(p.Stop, 0).UTC())
		}
	}
	first, news := got[0], got[1]
	if first.Sub != "Part <1> & 2" || first.Hue != model.HueKids || first.Flags != model.FlagNew|model.FlagMovie || first.Desc != "" {
		t.Errorf("first: %+v", first)
	}
	if news.Hue != model.HueSport || news.Flags != model.FlagLive|model.FlagRepeat|model.FlagPremiere {
		t.Errorf("news: %+v", news)
	}
	if p := g.Listings("1", at(10, 0), at(10, 30)); len(p) != 1 || p[0].Cast != "A, Nora Whitlock" || p[0].Desc != "First desc" || p[0].Code != "E1" {
		t.Errorf("everything about the first: %+v", p)
	}
	if p, ok := g.Program("1", at(10, 45)); !ok || p.Desc != "First desc" || p.Title != "Harbor News" {
		t.Errorf("program: %+v %v", p, ok)
	}
	if _, ok := g.Program("1", at(18, 0)); ok {
		t.Error("a program in a gap")
	}
	if got := titles(g.Schedule("a&b", 0, 1<<62)); !reflect.DeepEqual(got, []string{"Real Program"}) {
		t.Errorf("filler: %q", got)
	}
	if got := g.Schedule("3", 0, 1<<62); len(got) != 1 || got[0].Start != at(8, 0) {
		t.Errorf("bare name: %+v", got)
	}
	if len(g.Schedule("4", 0, 1<<62)) != 0 {
		t.Error("a late channel name did not mark its filler")
	}
	s := g.Stats()
	if s.Channels != 3 || s.Programs != 8 || s.Placeholders != 4 || s.Dropped != 2 || s.From != at(8, 0) || s.To != at(20, 0) {
		t.Errorf("stats: %+v", s)
	}
}

func TestQueries(t *testing.T) {
	g := parse(t, sample)
	rows := g.Window([]string{"1", "nobody", "a&b"}, at(10, 30), at(12, 0))
	if len(rows) != 3 || !reflect.DeepEqual(titles(rows[0]), []string{"Harbor News"}) || rows[1] == nil || len(rows[1]) != 0 || len(rows[2]) != 0 {
		t.Errorf("window: %+v", rows)
	}
	now, next := g.NowNext("1", at(10, 30))
	if now == nil || now.Title != "Harbor News" || next == nil || next.Title != "No End" {
		t.Errorf("now %+v next %+v", now, next)
	}
	now, next = g.NowNext("1", at(18, 0))
	if now != nil || next == nil || next.Start != at(19, 0) {
		t.Errorf("gap: now %+v next %+v", now, next)
	}
	again := g.Airings(`tom kit s show é nope more`, at(11, 0), 5)
	if len(again) != 1 || again[0].ID != "1" || again[0].Program.Start != at(19, 0) {
		t.Errorf("airings: %+v", again)
	}
	if g.Best([]string{"nobody", "a&b", "1"}) != "1" || g.Best([]string{"nobody"}) != "" {
		t.Error("best")
	}
	n := 0
	g.Each(at(10, 0), at(11, 0), func(string, model.Program) bool { n++; return n < 2 })
	if n != 2 {
		t.Errorf("each: %d", n)
	}
	var none *Guide
	if len(none.Window([]string{"1"}, 0, 1)[0]) != 0 || none.Airings("x", 0, 1) != nil || none.Best([]string{"1"}) != "" {
		t.Error("a nil guide is an empty one")
	}
}

// A guide that was saved answers like the one that was parsed; a damaged one is
// an error, not a crash.
func TestSaved(t *testing.T) {
	g := parse(t, sample)
	data, err := g.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back Guide
	if err := back.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g.Stats(), back.Stats()) {
		t.Errorf("stats %+v, want %+v", back.Stats(), g.Stats())
	}
	for _, id := range g.ids {
		if x, y := g.Schedule(id, 0, 1<<40), back.Schedule(id, 0, 1<<40); !reflect.DeepEqual(x, y) {
			t.Errorf("%s: %v, want %v", id, y, x)
		}
	}
	g.Prepare()
	for title := range g.airings {
		if x, y := g.Airings(title, 0, 9), back.Airings(title, 0, 9); !reflect.DeepEqual(x, y) {
			t.Errorf("airings of %q: %v, want %v", title, y, x)
		}
	}
	x, ok := g.Program("1", at(10, 0))
	if y, ok2 := back.Program("1", at(10, 0)); !ok || !ok2 || x != y {
		t.Errorf("program %+v, want %+v", y, x)
	}
	for n := range len(data) {
		var bad Guide
		if bad.UnmarshalBinary(data[:n]) == nil {
			t.Fatalf("%d of %d bytes were read as a guide", n, len(data))
		}
	}
}

// Every token may straddle two reads.
func TestOneByteAtATime(t *testing.T) {
	g, err := Parse(context.Background(), iotest.OneByteReader(strings.NewReader(sample)))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g.Window([]string{"1"}, 0, 1<<62), parse(t, sample).Window([]string{"1"}, 0, 1<<62)) {
		t.Error("differs")
	}
}

func TestLongValuesAreCut(t *testing.T) {
	desc := strings.Repeat("é", 200_000)
	g := parse(t, `<tv>`+pg("1", stamp("1000"), stamp("1100"), strings.Repeat("t", 1000), "<desc>"+desc+"</desc>")+`</tv>`)
	p, ok := g.Program("1", at(10, 0))
	if !ok || len(p.Title) != maxTitle || len(p.Desc) > maxDesc || len(p.Desc) < maxDesc-4 || !strings.HasSuffix(p.Desc, "é") {
		t.Errorf("title %d desc %d", len(p.Title), len(p.Desc))
	}
}

func TestLatin1(t *testing.T) {
	g := parse(t, `<?xml version="1.0" encoding="ISO-8859-1"?><tv>`+pg("1", stamp("1000"), stamp("1100"), "Caf\xe9", "")+`</tv>`)
	if got := titles(g.Schedule("1", 0, 1<<62)); len(got) != 1 || got[0] != "Café" {
		t.Errorf("%q", got)
	}
}

func TestWhatIsNotAGuideIsAnError(t *testing.T) {
	whole := `<tv>` + pg("1", stamp("1000"), stamp("1100"), "A", "") + `</tv>`
	for name, doc := range map[string]string{
		"empty":     "",
		"page":      "<html><body>Bad gateway</body></html>",
		"json":      `{"error":1}`,
		"cut":       whole[:len(whole)-5],
		"cut in":    whole[:60],
		"huge":      `<tv x="` + strings.Repeat("a", 2<<20) + `"></tv>`,
		"open note": `<tv><!-- `,
	} {
		if g, err := Parse(context.Background(), strings.NewReader(doc)); err == nil {
			t.Errorf("%s parsed: %+v", name, g.Stats())
		}
	}
	broke := errors.New("link fell")
	if _, err := Parse(context.Background(), io.MultiReader(strings.NewReader(whole[:40]), iotest.ErrReader(broke))); !errors.Is(err, broke) {
		t.Errorf("read error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Parse(ctx, strings.NewReader(whole)); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

// What the public guides add: episode numbers in both spellings, ratings from several
// countries, first showings, artwork, and marks in front of titles.
func TestDetails(t *testing.T) {
	rate := func(system, value string) string {
		return `<rating system="` + system + `"><value>` + value + `</value><icon src="r.png"/></rating>`
	}
	g := parse(t, `<tv>`+
		pg("1", stamp("0100"), stamp("0200"), "Live: College Football", `<category>Sports</category><category>Football</category><premiere/>`)+
		pg("1", stamp("0200"), stamp("0300"), "New: Harbor Lights", `<sub-title>The Tide</sub-title><episode-num system="onscreen">S4 E66</episode-num><category>Series</category><category>Drama</category><icon src="http://art.invalid/1.jpg?w=960&amp;h=540"/>`+
			rate("Kijkwijzer", "16")+rate("Canadian Parental Rating", "14+")+rate("USA Parental Rating", "TV14")+rate("Motion Picture Association", "R"))+
		pg("1", stamp("0300"), stamp("0400"), "Small Boats", `<date>2024</date><episode-num system="xmltv_ns">2.11.0/1</episode-num><category>Series</category><category>Animated</category><category>Children</category><premiere/>`+rate("BBFC", "PG"))+
		pg("1", stamp("0400"), stamp("0500"), "The Long Reel", `<date>1974</date><category>Movie</category><category>Children</category><previously-shown start="19990102"/>`+rate("", "PG-13"))+
		pg("1", stamp("0500"), stamp("0600"), "Late", `<category>Erotic</category>`+rate("USA Parental Rating", "TVG"))+
		pg("1", stamp("0600"), stamp("0700"), "Studio", `<episode-num system="onscreen">S2026 E122587</episode-num><date>20260301</date><category>News</category><category>Sports talk</category>`)+
		pg("1", stamp("0700"), stamp("1300"), "Next game: Otters at Herons at 04/02/2027", "")+`</tv>`)
	at := func(hour int) model.Program {
		p, _ := g.Program("1", at(hour, 0))
		return p
	}
	if p := at(1); p.Title != "College Football" || p.Flags != model.FlagLive|model.FlagSport || p.Hue != model.HueSport {
		t.Errorf("game: %+v", p)
	}
	if p := at(2); p.Title != "Harbor Lights" || p.Flags != model.FlagNew || p.Code != "S4 E66" || p.Rating != "TV-14" || p.Age != 14 ||
		p.Hue != model.HueGeneral || p.Art != "http://art.invalid/1.jpg?w=960&h=540" {
		t.Errorf("series: %+v", p)
	}
	if p := at(3); p.Code != "S3 E12" || p.Hue != model.HueKids || p.Rating != "PG" || p.Age != 8 || p.Year != 2024 || p.Flags != model.FlagNew {
		t.Errorf("cartoon: %+v", p)
	}
	if p := at(4); p.Hue != model.HueKids || p.Flags != model.FlagMovie|model.FlagRepeat || p.Year != 1974 || p.Aired != "1999-01-02" || p.Rating != "PG-13" {
		t.Errorf("film: %+v", p)
	}
	if p := at(5); p.Age != 18 || p.Rating != "Adults only" {
		t.Errorf("late: %+v", p)
	}
	if p := at(6); p.Code != "" || p.Hue != model.HueNews || p.Aired != "2026-03-01" || p.Flags != 0 {
		t.Errorf("studio: %+v", p)
	}
	if p := at(7); p.Title != "" {
		t.Errorf("the days between games: %+v", p)
	}
	n := 0
	g.Games("1", 0, 1<<40, func(model.Program) { n++ })
	if n != 1 {
		t.Errorf("%d games", n)
	}
}

func TestOnlyWhatIsWanted(t *testing.T) {
	doc := `<tv><channel id="a"><display-name>Alpha HD</display-name><display-name>ALP</display-name></channel><channel id="b"><display-name>Beta</display-name></channel>` +
		pg("a", stamp("1000"), stamp("1100"), "A1", "<desc>x</desc>") + pg("b", stamp("1000"), stamp("1100"), "B1", "<desc>y</desc>") +
		pg("a", stamp("1100"), stamp("1200"), "A2", "") + pg("a", stamp("1500"), stamp("1600"), "A3", "") + `<programme channel="b" start="20260301120000"/>` +
		pg("late", stamp("1000"), stamp("1100"), "L", "") + `<channel id="late"><display-name>Late</display-name></channel></tv>`
	var asked []Named
	o := Options{From: at(10, 30), To: at(14, 0), Want: func(all []Named) map[string]bool { asked = all; return map[string]bool{"a": true, "late": true} }}
	for name, r := range map[string]io.Reader{"whole": strings.NewReader(doc), "byte by byte": iotest.OneByteReader(strings.NewReader(doc))} {
		g, named, err := Read(context.Background(), r, o)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(asked) != 2 || !reflect.DeepEqual(asked[0], Named{"a", []string{"Alpha HD", "ALP"}}) || len(named) != 3 {
			t.Errorf("%s: asked about %v, named %v", name, asked, named)
		}
		if got := titles(g.Schedule("a", 0, 1<<62)); !reflect.DeepEqual(got, []string{"A1", "A2"}) || len(g.ids) != 2 {
			t.Errorf("%s: %q of %q", name, got, g.ids)
		}
	}
	o.Only = map[string]bool{"b": true}
	g, _, err := Read(context.Background(), strings.NewReader(doc), o)
	if err != nil || len(g.ids) != 1 || g.Stats().Late != 1 {
		t.Errorf("only b: %v %q %+v", err, g.ids, g.Stats())
	}
	if _, _, err := Read(context.Background(), strings.NewReader(doc[:strings.Index(doc, "<desc>y")]), Options{Only: map[string]bool{}}); err == nil {
		t.Error("a guide that ends inside a program nobody wants")
	}
}

func TestMerge(t *testing.T) {
	doc := func(progs ...string) *Guide { return parse(t, "<tv>"+strings.Join(progs, "")+"</tv>") }
	own := doc(
		pg("1", stamp("0600"), stamp("0700"), "Before", ""), pg("1", stamp("0700"), stamp("0830"), "Across", ""), pg("1", stamp("0900"), stamp("1000"), "Other Name", ""),
		pg("1", stamp("1000"), stamp("1100"), "In the Hole", ""), pg("1", stamp("1200"), stamp("1300"), "Shared!", ""), pg("1", stamp("1300"), stamp("1400"), "After", ""),
		pg("2", stamp("0600"), stamp("0700"), "Alone", ""))
	extra := doc(
		pg("x", stamp("0800"), stamp("1000"), "Morning", ""), pg("x", stamp("1100"), stamp("1155"), "Noon", ""), pg("x", stamp("1155"), stamp("1255"), "Shared", "<desc>and described</desc>"),
		pg("full", stamp("0500"), stamp("1500"), "All Day", ""))
	g := Merge(own, extra, []Row{{ID: "one", Own: "1", Extra: "x"}, {ID: "2", Own: "2"}, {ID: "west", Extra: "x", Shift: 3 * 3600}, {ID: "all", Own: "1", Extra: "full"}, {ID: "none", Extra: "gone"}})
	p := g.Schedule("one", 0, 1<<62)
	if want := []string{"Before", "Across", "Morning", "In the Hole", "Noon", "Shared", "After"}; !reflect.DeepEqual(titles(p), want) {
		t.Fatalf("merged: %q", titles(p))
	}
	for i := 1; i < len(p); i++ {
		if p[i].Start < p[i-1].Stop {
			t.Errorf("%s overlaps %s", p[i].Title, p[i-1].Title)
		}
	}
	if p[1].Stop != at(8, 0) {
		t.Errorf("the program across the seam ends %v", time.Unix(p[1].Stop, 0).UTC())
	}
	if w := g.Schedule("west", 0, 1<<62); len(w) != 3 || w[0].Start != at(11, 0) || extra.Schedule("x", 0, 1<<62)[0].Start != at(8, 0) {
		t.Errorf("west: %+v", w)
	}
	if &g.byID["all"].progs[0] != &extra.byID["full"].progs[0] {
		t.Error("a channel that needed no filling was copied")
	}
	if len(g.Schedule("none", 0, 1<<62)) != 0 || len(g.Schedule("2", 0, 1<<62)) != 1 || g.Stats().Channels != 4 {
		t.Errorf("others: %+v", g.Stats())
	}
	if a := g.Airings("shared", 0, 9); len(a) != 2 || a[0].ID != "one" || a[0].Program.Desc != "and described" {
		t.Errorf("airings: %+v", a)
	}
}

func TestTimes(t *testing.T) {
	for in, want := range map[string]int64{
		"20260301100000 +0000": at(10, 0),
		"20260301100000":       at(10, 0),
		"202603011000 +0000":   at(10, 0),
		"20260301120000 +0200": at(10, 0),
		"20260301043000 -0530": at(10, 0),
		"20260301100000Z":      at(10, 0),
		"20260228240000":       at(0, 0),
	} {
		if got, ok := parseTime([]byte(in)); !ok || got != want {
			t.Errorf("%q = %d %v, want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "2026030110", "20261301100000", "20260301100000 0000", "20260301100000 +9900", "2026030110000a", "99999999999999"} {
		if _, ok := parseTime([]byte(in)); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(sample)
	f.Add(`<tv><programme start="202603011000" channel="x"><title>&#x;&#0;&;</title></programme></tv>`)
	f.Add(`<tv><![CDATA[`)
	f.Add(`<?xml?><!x[[]><tv a='>'/>`)
	f.Fuzz(func(t *testing.T, doc string) {
		g, err := Parse(context.Background(), strings.NewReader(doc))
		if err != nil {
			return
		}
		for _, id := range g.ids {
			p := g.Schedule(id, -1<<62, 1<<62)
			for i := range p {
				if p[i].Stop < p[i].Start || (i > 0 && p[i].Start < p[i-1].Stop) {
					t.Fatalf("overlap or backwards: %+v", p)
				}
				g.Program(id, p[i].Start)
			}
		}
	})
}

// synthetic writes a guide the size of a real one: 9,300 channels, 143,000
// programs of which most are filler.
func synthetic() string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\"?>\n<tv>\n")
	for c := range 9300 {
		fmt.Fprintf(&b, "  <channel id=\"%d\">\n    <display-name>XX - STATION %d HD</display-name>\n    <icon src=\"http://art.invalid/%d\" />\n  </channel>\n", c, c, c)
	}
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	const layout = "20060102150405 -0700"
	for c := range 9300 {
		n, length, filler := 16, 4*time.Hour, true
		if c%15 == 0 {
			n, length, filler = 40, 90*time.Minute, false
		}
		for i := range n {
			title := fmt.Sprintf("XX - STATION %d HD", c)
			if !filler {
				title = fmt.Sprintf("Program %d and the rest of its name &amp; more", (c+i)%3000)
			}
			start := day.Add(time.Duration(i) * length)
			fmt.Fprintf(&b, "  <programme start=\"%s\" stop=\"%s\" channel=\"%d\">\n    <title>%s</title>\n    <desc>A description of reasonable length, number %d, which says what happens in the program and why anyone would want to watch it at all.</desc>\n  </programme>\n",
				start.Format(layout), start.Add(length).Format(layout), c, title, (c*7+i)%20000)
		}
	}
	b.WriteString("</tv>\n")
	return b.String()
}

func BenchmarkParse(b *testing.B) {
	doc := synthetic()
	b.SetBytes(int64(len(doc)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse(context.Background(), strings.NewReader(doc)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWindow40x6h(b *testing.B) {
	g, err := Parse(context.Background(), strings.NewReader(synthetic()))
	if err != nil {
		b.Fatal(err)
	}
	ids := g.ids[100:140]
	start := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC).Unix()
	b.ReportAllocs()
	for b.Loop() {
		g.Window(ids, start, start+6*3600)
	}
}
