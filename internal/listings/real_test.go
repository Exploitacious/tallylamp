package listings

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/curate"
	"github.com/Exploitacious/tallylamp/internal/curate/curatetest"
	"github.com/Exploitacious/tallylamp/internal/guide"
	"github.com/Exploitacious/tallylamp/internal/model"
)

// TestRealGuides matches a real channel list with real guides and prints every match, to be
// read by somebody who knows the channels:
//
//	TALLYLAMP_CATALOG=dir TALLYLAMP_GUIDES=dir TALLYLAMP_NOW=2026-12-23T06:00:00Z go test ./internal/listings -run RealGuides -v
//
// The first directory is that of the curator's TestRealCatalog plus epg.xml; the second has
// <preset id>.xml.gz files, taken when TALLYLAMP_NOW was.
func TestRealGuides(t *testing.T) {
	dir, guides := os.Getenv("TALLYLAMP_CATALOG"), os.Getenv("TALLYLAMP_GUIDES")
	if dir == "" || guides == "" {
		t.Skip("TALLYLAMP_CATALOG and TALLYLAMP_GUIDES are not set")
	}
	now, err := time.Parse(time.RFC3339, os.Getenv("TALLYLAMP_NOW"))
	if err != nil {
		t.Fatal(err)
	}
	in, err := curatetest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	in.Now, in.Films, in.Series = now, nil, nil
	in.Settings = curate.Settings{Languages: []string{"en"}, Countries: []string{"US", "CA", "UK", "IE"}}
	f, err := os.Open(filepath.Join(dir, "epg.xml"))
	if err != nil {
		t.Fatal(err)
	}
	own, err := guide.Parse(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	var chans []Channel
	for _, c := range curate.Run(in).Channels {
		if c.Type != model.SlotChan && c.Type != model.Loop && !c.Adult {
			chans = append(chans, Channel{Key: c.Key, Name: c.Name, Aliases: c.Aliases, Type: c.Type, Country: c.Country, Network: c.Network, Call: c.Call,
				Raw: c.Variants[0].RawName, Own: own.Best(c.EPGIDs), Days: c.Catchup})
		}
	}
	var sources []source
	for _, p := range presets {
		path := filepath.Join(guides, p.ID+".xml.gz")
		if _, err := os.Stat(path); err == nil {
			sources = append(sources, source{id: p.ID, country: p.Country, open: func() (io.ReadCloser, error) { return open(path) }})
		}
	}
	began := time.Now()
	set, err := build(context.Background(), sources, chans, own, nil, now)
	if err != nil || len(set.Broken) > 0 {
		t.Fatal(err, set.Broken)
	}
	for i := range chans {
		c := &chans[i]
		if m, ok := set.Matches[c.Key]; ok {
			fmt.Printf("%s | %s | %s: %s | %s, %d compared, %.0f%% the same, %+d h\n", c.Key, strings.TrimSpace(c.Raw), m.Guide, m.Name, m.Why, m.Programs, m.Agree*100, m.Shift/3600)
		} else {
			fmt.Printf("%s | %s | none\n", c.Key, strings.TrimSpace(c.Raw))
		}
	}
	t.Logf("%d of %d channels in %v, %+v", len(set.Matches), len(chans), time.Since(began).Round(time.Millisecond), set.Guide.Stats())
}
