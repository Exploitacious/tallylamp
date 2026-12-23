package listings

import (
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/text"
)

// networks knows which programs give a network away. Providers file stations under the
// wrong one, and a call sign has more than one signal, so before a station's word is
// taken for it, its programs are held against those of the network's other stations.
type networks struct {
	stations map[string][]*station // network to the stations the catalog's call signs lead to
	marks    map[string]map[string]bool
	shows    map[*station]map[string]bool
	names    map[string]string // key of a network's name to the network
}

const (
	leastStations = 8 // to know what a network shows
	leastMarks    = 6
)

func learnNetworks(chans []Channel, docs []*doc) networks {
	n := networks{stations: map[string][]*station{}, marks: map[string]map[string]bool{}, shows: map[*station]map[string]bool{}, names: map[string]string{}}
	claims := map[*station]map[string]bool{}
	for i := range chans {
		c := &chans[i]
		if c.Network != "" {
			n.names[keyOf(text.Fold(c.Network))] = c.Network
		}
		if c.Call == "" || c.Network == "" {
			continue
		}
		for _, d := range docs {
			_, sub := wanted(c.Raw, c.Call)
			for _, s := range d.byCall[c.Call] {
				if s.sub != sub || len(d.shows.Titles(s.id)) == 0 {
					continue
				}
				if claims[s] == nil {
					claims[s] = map[string]bool{}
					n.shows[s] = d.shows.Titles(s.id)
				}
				if !claims[s][c.Network] {
					claims[s][c.Network] = true
					n.stations[c.Network] = append(n.stations[c.Network], s)
				}
			}
		}
	}
	// A mark is on most of a network's stations and on few others.
	share := map[string]map[string]float64{} // title to network to share of its stations
	for network, list := range n.stations {
		if len(list) < leastStations {
			continue
		}
		for _, s := range list {
			for t := range n.shows[s] {
				if share[t] == nil {
					share[t] = map[string]float64{}
				}
				share[t][network] += 1 / float64(len(list))
			}
		}
	}
	for t, by := range share {
		for network, part := range by {
			mine := part >= 0.6
			for other, x := range by {
				mine = mine && (other == network || x <= 0.3)
			}
			if mine {
				if n.marks[network] == nil {
					n.marks[network] = map[string]bool{}
				}
				n.marks[network][t] = true
			}
		}
	}
	return n
}

// has is the share of a network's marks a station shows, -1 when it has too few to tell.
func (n *networks) has(network string, s *station) float64 {
	marks := n.marks[network]
	if len(marks) < leastMarks {
		return -1
	}
	shows := n.shows[s]
	if shows == nil {
		shows = s.doc.shows.Titles(s.id)
		n.shows[s] = shows
	}
	k := 0
	for t := range marks {
		if shows[t] {
			k++
		}
	}
	return float64(k) / float64(len(marks))
}

// deny reports that a station plainly belongs to another network than the provider says.
func (n *networks) deny(c *Channel, s *station) bool {
	if s.call == "" || c.Network == "" || n.has(c.Network, s) >= 0.25 {
		return false
	}
	for other := range n.marks {
		if other != c.Network && n.has(other, s) >= 0.6 {
			return true
		}
	}
	return false
}

// named is the network a national channel is called after: "NBC" is one, "NBC Sports" is not.
func (n *networks) named(c *Channel) string {
	if c.Type != model.Linear {
		return ""
	}
	return n.names[keyOf(strings.TrimPrefix(text.Fold(c.Name), "the "))]
}
