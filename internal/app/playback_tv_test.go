package app

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
	"github.com/Exploitacious/tallylamp/internal/api"
	"github.com/Exploitacious/tallylamp/internal/media/ts/tstest"
)

// A TV with a player of its own gets a channel in 1080i as it came, is told what is in it, and asks for the language it
// wants. A browser on the same channel gets a picture that was made for it.
func TestATelevisionTakesTheStream(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	tv, desk := h.signIn("Living room", h.sam), h.signIn("Desk", h.sam)
	var found struct{ Top *api.Card }
	tv.do(http.MethodGet, "/api/search?q="+url.QueryEscape(catalog.StudioFields), nil, &found, http.StatusOK)
	if found.Top == nil {
		t.Fatal("the channel is not there")
	}
	p := tv.play(found.Top.Key, func(r *api.PlayRequest) {
		r.Caps = api.Caps{TS: true, Interlaced: true, Codecs: []string{"mpeg2"}, AC3: true, EAC3: true, HEVC: true, MaxHeight: 2160, Channels: 8}
	})
	var c *api.Comes
	h.until(40*time.Second, "the TV to be told what comes", func() bool {
		r := tv.beat(p.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"})
		if r.Live != nil {
			c = r.Live.Comes
		}
		return c != nil
	})
	if c.Path != "as is" || c.Rate < 59 || c.Rate > 61 || !c.Quality.Interlace || c.Quality.FPS > 31 || c.Here != "" {
		t.Errorf("%+v", c)
	}
	if len(c.Audio) != 3 || c.Audio[0].Codec != "ac3" || c.Audio[0].Channels != 6 || !c.Audio[0].Default || c.Audio[1].Lang != "spa" || c.Audio[2].Lang != "fra" || c.Audio[2].Default {
		t.Fatalf("sound tracks %+v", c.Audio)
	}
	media := strings.TrimSuffix(p.Session.URL, "index.m3u8")
	first := func(list string) []byte {
		b, _, err := tv.get(t.Context(), list, "")
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(b)) {
			if line = strings.TrimSpace(line); line != "" && line[0] != '#' {
				if !strings.HasSuffix(line, ".ts") {
					t.Errorf("the TV is offered %s", line)
				}
				b, _, err := tv.get(t.Context(), media+line, "")
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
		}
		t.Fatalf("an empty playlist:\n%s", b)
		return nil
	}
	langs := func(b []byte) (out []string) {
		for _, s := range tstest.Streams(t, b)[1:] {
			out = append(out, s["codec_name"].(string)+" "+s["tags"].(map[string]any)["language"].(string))
		}
		return out
	}
	whole := first(p.Session.URL)
	heard := func() int {
		return tv.beat(p.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"}).Sound
	}
	if got := heard(); got != c.Audio[0].ID {
		t.Errorf("before it has chosen, the TV is said to hear %d", got)
	}
	if got := strings.Join(langs(whole), ", "); got != "ac3 eng, aac spa, aac fra" || tstest.Probe(t, whole, "v")["field_order"] != "tt" {
		t.Errorf("the TV gets %s", got)
	}
	if got := strings.Join(langs(first(p.Session.URL+"?sound="+strconv.Itoa(c.Audio[2].ID))), ", "); got != "aac fra" {
		t.Errorf("asked for French, the TV gets %s", got)
	}
	if got := heard(); got != c.Audio[2].ID {
		t.Errorf("asked for French, the TV is said to hear %d", got)
	}

	// The TV app asks for it like this before it knows what a channel sends: no track has the number 1.
	if got := strings.Join(langs(first(p.Session.URL+"?sound=1")), ", "); got != "ac3 eng" {
		t.Errorf("asked for the main sound, the TV gets %s", got)
	}

	q := desk.play(found.Top.Key)
	desk.toFirst(q)
	r := desk.beat(q.Session.ID, api.Beat{Pos: float64(time.Now().Unix()), State: "playing"})
	if r.Live == nil || r.Live.Comes == nil || !strings.HasPrefix(r.Live.Comes.Path, "converted") || r.Live.Comes.Rate != c.Rate || r.Live.Comes.Here == "" {
		t.Errorf("the desk: %+v", r.Live)
	}
	h.noTwo()
}
