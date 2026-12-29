package origin

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/Exploitacious/tallylamp/internal/model"
)

// The table of lengths in the binary, by films that everybody knows. Lengths there get corrected,
// so each may be a few minutes off what is written here.
func TestTheLengths(t *testing.T) {
	got, err := timings()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.hash) < 200_000 || len(lengthsFile) > 900_000 {
		t.Errorf("%d names in %d bytes", len(got.hash), len(lengthsFile))
	}
	for _, c := range []struct {
		name        string
		year        int
		least, most int // 0: nothing is said
	}{
		{"The Godfather", 1972, 175, 177},
		{"The Martian", 2015, 141, 141}, // not the short of that name
		{"Godfather", 1972, 175, 177},
		{"The Lion King", 1994, 88, 89},
		{"The Lion King", 2019, 118, 118}, // the remake is another film
		{"King Kong", 1933, 100, 100},
		{"King Kong", 2005, 187, 187},
		{"King Kong", 0, 0, 0}, // which one?
		{"Spirited Away", 2001, 125, 125},
		{"Spirited Away", 2002, 125, 125}, // a list goes by the year it came to America
		{"Spirited Away", 2009, 0, 0},
		{"Harbor Dogs of Nowhere", 2019, 0, 0},
		{"", 2019, 0, 0},
	} {
		least, most := Minutes(model.Film, c.year, c.name)
		if c.least == 0 && (least != 0 || most != 0) || c.least != 0 && (max(least-c.least, c.least-least) > 3 || max(most-c.most, c.most-most) > 3) {
			t.Errorf("%q %d runs %d to %d, want %d to %d", c.name, c.year, least, most, c.least, c.most)
		}
	}
	if least, most := Minutes(model.Show, 1972, "The Godfather"); least != 0 || most != 0 {
		t.Errorf("a show runs %d to %d", least, most)
	}
	if least, _ := Minutes(model.Film, 1972, "Harbor Dogs of Nowhere", "The Godfather"); least == 0 {
		t.Error("not found by its other name")
	}
}

// A damaged file says nothing; it never stops the server.
func TestDamagedLengths(t *testing.T) {
	b, err := PackLengths([]Timed{{[]string{"The Godfather"}, []int{1972}, 175, 175}, {[]string{"Harbor"}, []int{1990}, 90, 96}})
	if err != nil {
		t.Fatal(err)
	}
	broken := [][]byte{nil, []byte("something else"), []byte(lengthsMagic)}
	for cut := range b {
		broken = append(broken, b[:cut])
	}
	for i := range b {
		c := slices.Clone(b)
		c[i] ^= 4
		broken = append(broken, c)
	}
	for i, c := range broken {
		if _, err := unpackLengths(string(c)); err == nil {
			t.Fatalf("damaged file %d was taken for a table", i)
		}
	}
	bundle(t, b[:len(b)-1])
	if least, most := Minutes(model.Film, 1972, "The Godfather"); least != 0 || most != 0 {
		t.Errorf("from a damaged file: %d to %d", least, most)
	}
}

// bundle puts a file in place of the one in the binary for the length of a test.
func bundle(t *testing.T, b []byte) {
	kept := timings
	t.Cleanup(func() { timings = kept })
	timings = sync.OnceValues(func() (*timetable, error) { return unpackLengths(string(b)) })
}

// The first name that the table has decides, also when it is that films of this name differ; and only films have a length.
func TestWhichName(t *testing.T) {
	b, err := PackLengths([]Timed{{[]string{"Harbor"}, []int{1990}, 90, 90}, {[]string{"Harbor"}, []int{1990}, 130, 130}, {[]string{"Le Port"}, []int{1990}, 90, 90}})
	if err != nil {
		t.Fatal(err)
	}
	bundle(t, b)
	if least, most := Minutes(model.Film, 1990, "Nowhere", "Le Port"); least != 90 || most != 90 {
		t.Errorf("by its other name: %d to %d", least, most)
	}
	if least, most := Minutes(model.Film, 1990, "Harbor", "Le Port"); least != 0 || most != 0 {
		t.Errorf("by its first name: %d to %d", least, most)
	}
	tab, err := timings()
	if err != nil {
		t.Fatal(err)
	}
	// Whatever a show's name hashes to, also a film's row, it is not asked.
	h := key(model.Show, "Harbor")
	*tab = timetable{[]uint32{h}, []uint8{120}, []uint16{90}, []uint16{90}}
	if least, most := Minutes(model.Show, 1990, "Harbor"); least != 0 || most != 0 {
		t.Errorf("a show runs %d to %d", least, most)
	}
}

func TestPackLengths(t *testing.T) {
	films := []Timed{
		{[]string{"The Harbor", "Le Port"}, []int{1990}, 90, 90},
		{[]string{"Harbor"}, []int{1992}, 130, 130},
		{[]string{"Two Rivers"}, []int{2001}, 100, 100}, // as close as two cuts
		{[]string{"Two Rivers"}, []int{2001}, 107, 107},
		{[]string{"Three Rivers"}, []int{2001}, 100, 100}, // two films
		{[]string{"Three Rivers"}, []int{2001}, 108, 108},
		{[]string{"Four Rivers"}, []int{2001}, 100, 100}, // two films, though one is between them
		{[]string{"Four Rivers"}, []int{2001}, 104, 104},
		{[]string{"Four Rivers"}, []int{2001}, 110, 110},
		{[]string{"Night Bus"}, []int{2010}, 83, 153}, // one film in two cuts
		{[]string{"Late Ferry"}, []int{2016}, 80, 80},
		{[]string{"Late Ferry"}, []int{2018}, 120, 120},
		{[]string{"Early Ferry"}, []int{2016}, 91, 92},
		{[]string{"Early Ferry"}, []int{2018}, 93, 93},
		{[]string{"Long Winter"}, []int{2012}, 100, 100},
		{[]string{"Long Winter"}, []int{2012}, 50, 50},
		{[]string{"Long Winter"}, []int{2013}, 100, 100},
		{[]string{"Wet Summer"}, []int{2012}, 100, 100}, // what cannot be said of one year counts a year off too
		{[]string{"Wet Summer"}, []int{2012}, 50, 50},
		{[]string{"Wet Summer"}, []int{2014}, 100, 100},
		{[]string{"Old Reel"}, nil, 61, 61},
		{[]string{"Red Kite"}, []int{2015}, 25, 25}, // a short film beside a long one
		{[]string{"Red Kite"}, []int{2015}, 140, 141},
		{[]string{"Red Kite"}, []int{2015}, 30, 30},
		{[]string{"Blue Kite"}, []int{2014}, 100, 100},
		{[]string{"Blue Kite"}, []int{2016}, 30, 30},
		{[]string{"Small Kite"}, []int{2015}, 25, 25},
		{[]string{"Very Long Night"}, []int{1999}, 270, 300},
		{[]string{"No Length"}, []int{1999}, 0, 0},
		{[]string{"Grey Mill"}, []int{1980}, 80, 80}, // and another film of the next year that nobody has timed
		{[]string{"Grey Mill"}, []int{1981}, 0, 0},
		{[]string{"Tall Mill"}, []int{1980}, 80, 80}, // one that nobody has timed, of the same year
		{[]string{"Tall Mill"}, []int{1980}, 0, 0},
		{[]string{"Tall Mill"}, []int{1981}, 80, 80},
		{[]string{"Low Mill"}, []int{1982}, 0, 0}, // of the year before a timed one
		{[]string{"Low Mill"}, []int{1983}, 80, 80},
		{[]string{"Far Mill"}, []int{1980}, 80, 80},
		{[]string{"Far Mill"}, []int{1982}, 0, 0},
		{[]string{"Far Mill"}, []int{1983}, 0, 0},
	}
	for i := range 4000 { // enough for steps of all sizes
		films = append(films, Timed{[]string{fmt.Sprint("Number ", i*i)}, []int{1900 + i%100}, 60 + i%200, 60 + i%200})
	}
	b, err := PackLengths(films)
	if err != nil {
		t.Fatal(err)
	}
	other := slices.Clone(films)
	rand.Shuffle(len(other), func(i, j int) { other[i], other[j] = other[j], other[i] })
	if again, err := PackLengths(other); err != nil || !bytes.Equal(b, again) {
		t.Errorf("the same films in another order make another file (%v)", err)
	}
	tab, err := unpackLengths(string(b))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name        string
		year        int
		least, most int
	}{
		{"Harbor", 1990, 90, 90},
		{"Le port", 1990, 90, 90},
		{"Harbor", 1989, 90, 90},
		{"Harbor", 1991, 0, 0}, // both are a year off
		{"Harbor", 1993, 130, 130},
		{"Harbor", 1994, 0, 0},
		{"Harbor", 0, 0, 0},
		{"Two Rivers", 2001, 100, 107},
		{"Three Rivers", 2001, 0, 0},
		{"Four Rivers", 2001, 0, 0},
		{"Night Bus", 2010, 83, 153},
		{"Late Ferry", 2016, 80, 80},
		{"Late Ferry", 2017, 0, 0},
		{"Early Ferry", 2017, 91, 93},
		{"Early Ferry", 0, 91, 93},
		{"Long Winter", 2012, 0, 0}, // the exact year decides, also when it is that it cannot
		{"Long Winter", 2013, 100, 100},
		{"Long Winter", 2011, 0, 0},
		{"Wet Summer", 2013, 0, 0},
		{"Wet Summer", 2014, 100, 100},
		{"Old Reel", 0, 61, 61},
		{"Old Reel", 1931, 0, 0},
		{"Red Kite", 2015, 140, 141},
		{"Red Kite", 0, 140, 141},
		{"Blue Kite", 2015, 100, 100},
		{"Blue Kite", 2016, 30, 30}, // alone in its year
		{"Small Kite", 2015, 25, 25},
		{"Very Long Night", 1999, 270, 300},
		{"No Length", 1999, 0, 0},
		{"Grey Mill", 1980, 80, 80},
		{"Grey Mill", 1981, 0, 0}, // its own film, not the one of the year before
		{"Grey Mill", 1979, 80, 80},
		{"Tall Mill", 1980, 80, 80},
		{"Tall Mill", 1981, 80, 80},
		{"Low Mill", 1982, 0, 0},
		{"Low Mill", 1983, 80, 80},
		{"Far Mill", 1981, 80, 80},
		{"Far Mill", 1982, 0, 0},
		{"Far Mill", 1983, 0, 0},
		{"Number 15992001", 1999, 259, 259},
	} {
		if least, most, _ := tab.of(key(model.Film, c.name), c.year); least != c.least || most != c.most {
			t.Errorf("%q %d runs %d to %d, want %d to %d", c.name, c.year, least, most, c.least, c.most)
		}
	}
}

func BenchmarkMinutes(b *testing.B) {
	for b.Loop() {
		Minutes(model.Film, 1974, "The Godfather Part II")
	}
}
